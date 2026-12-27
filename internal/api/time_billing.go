package api

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

// abandonedAfter is when time that was taken for an invoice which never came to be can
// be billed again. An invoice that is being created now is not touched.
const abandonedAfter = 5 * time.Minute

type unbilledProject struct {
	ID             uuid.UUID       `json:"id"`
	Name           string          `json:"name"`
	ClientID       uuid.UUID       `json:"clientId"`
	ClientName     string          `json:"clientName"`
	Currency       string          `json:"currency"`
	Minutes        int             `json:"minutes"`        // approved, billable and not on an invoice
	PendingMinutes int             `json:"pendingMinutes"` // billable, but not approved yet
	Value          decimal.Decimal `json:"value"`
}

type releasableInvoice struct {
	ID      uuid.UUID `json:"id"`
	Number  string    `json:"number"` // empty if the invoice does not exist
	Minutes int       `json:"minutes"`
}

// unbilledTime lists the projects with time to invoice, and credited invoices whose
// time can be billed again.
func (a *API) unbilledTime(r *httpapi.Request) (interface{}, error) {
	ctx, tenantID := r.Context(), r.TenantID()
	filter := bson.M{"billable": true, "invoiceId": nil}
	if err := dateRange(r, filter, "date"); err != nil {
		return nil, err
	}
	fixed, err := a.projects.Find(ctx, tenantID, bson.M{"billing": domain.BillingFixed})
	if err != nil {
		return nil, err
	}
	filter["projectId"] = bson.M{"$nin": mapSlice(fixed, func(p domain.Project) uuid.UUID { return p.ID })}
	var rows []struct {
		ID struct {
			Project uuid.UUID         `bson:"project"`
			Status  domain.TimeStatus `bson:"status"`
			Rate    decimal.Decimal   `bson:"rate"`
		} `bson:"_id"`
		Minutes int `bson:"minutes"`
	}
	if err := a.timeEntries.Aggregate(ctx, tenantID, []bson.M{{"$match": filter}, {"$group": bson.M{
		"_id": bson.M{"project": "$projectId", "status": "$status", "rate": "$rate"}, "minutes": bson.M{"$sum": "$minutes"},
	}}}, &rows); err != nil {
		return nil, err
	}
	byProject := map[uuid.UUID]*unbilledProject{}
	for _, row := range rows {
		project := byProject[row.ID.Project]
		if project == nil {
			project = &unbilledProject{ID: row.ID.Project}
			byProject[row.ID.Project] = project
		}
		if row.ID.Status == domain.TimeStatusApproved {
			project.Minutes += row.Minutes
			project.Value = project.Value.Add(domain.TimeValue(row.Minutes, row.ID.Rate))
		} else {
			project.PendingMinutes += row.Minutes
		}
	}
	ids := []uuid.UUID{}
	for id := range byProject {
		ids = append(ids, id)
	}
	projects, err := a.projects.Find(ctx, tenantID, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	clients, err := a.clientNames(ctx, tenantID, mapSlice(projects, func(p domain.Project) uuid.UUID { return p.ClientID }))
	if err != nil {
		return nil, err
	}
	list := mapSlice(projects, func(p domain.Project) unbilledProject {
		view := *byProject[p.ID]
		view.Name, view.ClientID, view.ClientName, view.Currency, view.Value = p.Name, p.ClientID, clients[p.ClientID], p.Currency, view.Value.Round(2)
		return view
	})
	slices.SortFunc(list, func(x, y unbilledProject) int {
		return cmp.Or(cmp.Compare(x.ClientName, y.ClientName), cmp.Compare(x.Name, y.Name))
	})
	releasable, err := a.releasableInvoices(ctx, tenantID, bson.M{"$ne": nil})
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"projects": list, "releasable": releasable}, nil
}

// releasableInvoices finds invoices that do not charge their time any more: credited in
// full, cancelled or gone.
func (a *API) releasableInvoices(ctx context.Context, tenantID string, invoice interface{}) ([]releasableInvoice, error) {
	var rows []struct {
		ID      uuid.UUID `bson:"_id"`
		Minutes int       `bson:"minutes"`
		Last    time.Time `bson:"last"`
	}
	if err := a.timeEntries.Aggregate(ctx, tenantID, []bson.M{{"$match": bson.M{"invoiceId": invoice}},
		{"$group": bson.M{"_id": "$invoiceId", "minutes": bson.M{"$sum": "$minutes"}, "last": bson.M{"$max": "$invoicedAt"}}}}, &rows); err != nil {
		return nil, err
	}
	ids := []uuid.UUID{}
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	invoices, err := a.invoices.Find(ctx, tenantID, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	known := map[uuid.UUID]domain.Invoice{}
	for _, one := range invoices {
		known[one.ID] = one
	}
	result := []releasableInvoice{}
	for _, row := range rows {
		one, exists := known[row.ID]
		void := one.Status == domain.InvoiceStatusCredited || one.Status == domain.InvoiceStatusCancelled
		if (exists && void) || (!exists && now().Sub(row.Last) > abandonedAfter) {
			result = append(result, releasableInvoice{row.ID, one.InvoiceNumber, row.Minutes})
		}
	}
	slices.SortFunc(result, func(x, y releasableInvoice) int { return cmp.Compare(x.Number, y.Number) })
	return result, nil
}

// releaseTime takes time entries off an invoice, so that they can be billed again.
func (a *API) releaseTime(ctx context.Context, tenantID string, invoiceID uuid.UUID) error {
	_, err := a.timeEntries.UpdateMany(ctx, tenantID, bson.M{"invoiceId": invoiceID},
		bson.M{"$set": bson.M{"invoiceId": nil, "invoicedAt": nil}, "$inc": bson.M{"version": 1}})
	return err
}

// freeTime releases the time of an invoice that was just cancelled or deleted. If that
// fails, the invoice shows up in the list of unbilledTime.
func (a *API) freeTime(r *httpapi.Request, invoiceID uuid.UUID) {
	a.undo(r.Context(), "release time", func(ctx context.Context) error { return a.releaseTime(ctx, r.TenantID(), invoiceID) })
}

func (a *API) releaseTimeInvoice(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	found, err := a.releasableInvoices(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, apperr.Conflict("credit the whole invoice before billing its time again")
	}
	if err := a.releaseTime(r.Context(), r.TenantID(), found[0].ID); err != nil {
		return nil, err
	}
	a.record(r, "time", "released", uuid.Nil, found[0].Number)
	return nil, nil
}

type timeInvoiceInput struct {
	ProjectIDs []uuid.UUID         `json:"projectIds"`
	DateFrom   string              `json:"dateFrom"`
	DateTo     string              `json:"dateTo"`
	GroupBy    domain.TimeGrouping `json:"groupBy"`
	TaxRate    decimal.Decimal     `json:"taxRate"`
}

// timeInvoice checks the input and returns the projects and the filter for their time.
func (a *API) timeInvoice(r *httpapi.Request) (*timeInvoiceInput, []domain.Project, bson.M, error) {
	var in timeInvoiceInput
	if err := r.Decode(&in); err != nil {
		return nil, nil, nil, err
	}
	in.GroupBy = cmp.Or(in.GroupBy, domain.GroupByPosition)
	if !in.GroupBy.IsValid() {
		return nil, nil, nil, apperr.InvalidArgument("grouping is not valid")
	}
	if in.TaxRate.IsNegative() || in.TaxRate.GreaterThan(decimal.NewFromInt(100)) || in.TaxRate.Exponent() < -10 {
		return nil, nil, nil, apperr.InvalidArgument("tax must be between 0 and 100%%")
	}
	if len(in.ProjectIDs) == 0 {
		return nil, nil, nil, apperr.InvalidArgument("choose at least one project")
	}
	projects, err := a.projects.Find(r.Context(), r.TenantID(), bson.M{"_id": bson.M{"$in": in.ProjectIDs}})
	if err != nil {
		return nil, nil, nil, err
	}
	slices.SortFunc(in.ProjectIDs, func(x, y uuid.UUID) int { return cmp.Compare(x.String(), y.String()) })
	in.ProjectIDs = slices.Compact(in.ProjectIDs)
	if len(projects) != len(in.ProjectIDs) {
		return nil, nil, nil, apperr.NotFound("project not found")
	}
	for _, project := range projects {
		if project.Billing == domain.BillingFixed {
			return nil, nil, nil, apperr.Conflict("%s has a fixed price, its time is not invoiced", project.Name)
		}
		if project.ClientID != projects[0].ClientID || project.Currency != projects[0].Currency {
			return nil, nil, nil, apperr.InvalidArgument("the projects on one invoice need the same client and currency")
		}
	}
	filter := bson.M{"projectId": bson.M{"$in": in.ProjectIDs}, "billable": true, "invoiceId": nil}
	return &in, projects, filter, limitDates(filter, "date", in.DateFrom, in.DateTo)
}

func (a *API) timeLines(ctx context.Context, tenantID string, in *timeInvoiceInput, entries []domain.TimeEntry) ([]domain.InvoiceLine, error) {
	known, err := a.namesOfEntries(ctx, tenantID, entries)
	if err != nil {
		return nil, err
	}
	lines := domain.TimeInvoiceLines(entries, in.GroupBy, known, in.TaxRate)
	if len(lines) > maxLines {
		return nil, apperr.Conflict("this would be more than %d lines, choose a shorter period or group the time", maxLines)
	}
	return lines, nil
}

// previewTimeInvoice shows the lines that an invoice would get.
func (a *API) previewTimeInvoice(r *httpapi.Request) (interface{}, error) {
	in, projects, filter, err := a.timeInvoice(r)
	if err != nil {
		return nil, err
	}
	all, err := a.timeEntries.Find(r.Context(), r.TenantID(), filter)
	if err != nil {
		return nil, err
	}
	pending := 0
	entries := slices.DeleteFunc(all, func(e domain.TimeEntry) bool {
		if e.Status == domain.TimeStatusApproved {
			return false
		}
		pending += e.Minutes
		return true
	})
	lines, err := a.timeLines(r.Context(), r.TenantID(), in, entries)
	if err != nil {
		return nil, err
	}
	// An invoice that is not saved adds up the amounts the way the real one will
	draft, err := domain.NewInvoice(r.Tenant, projects[0].ClientID, r.User, domain.InvoiceTypeStandard, projects[0].Currency, domain.PaymentTermNet30, today())
	if err != nil {
		return nil, err
	}
	for _, line := range lines {
		draft.AddLine(line)
	}
	type lineView struct {
		Description string          `json:"description"`
		Hours       decimal.Decimal `json:"hours"`
		Rate        decimal.Decimal `json:"rate"`
		Total       decimal.Decimal `json:"total"`
	}
	return map[string]interface{}{
		"currency": draft.Currency, "subtotal": draft.Subtotal, "tax": draft.TaxTotal, "total": draft.Total, "pendingMinutes": pending,
		"lines": mapSlice(lines, func(l domain.InvoiceLine) lineView {
			return lineView{l.Description, l.Quantity, l.UnitPrice, l.Quantity.Mul(l.UnitPrice).Round(2)}
		}),
	}, nil
}

// invoiceTime creates a draft invoice from approved time. The time is claimed first, so
// that two requests cannot both invoice it.
func (a *API) invoiceTime(r *httpapi.Request) (interface{}, error) {
	if !managesTime(r) {
		return nil, apperr.Forbidden("you do not have permission to do this")
	}
	in, projects, filter, err := a.timeInvoice(r)
	if err != nil {
		return nil, err
	}
	invoice, err := a.newInvoice(r, projects[0].ClientID, projects[0].Currency)
	if err != nil {
		return nil, err
	}
	ctx, tenantID := r.Context(), r.TenantID()
	filter["status"] = domain.TimeStatusApproved
	claimed, err := a.timeEntries.UpdateMany(ctx, tenantID, filter, bson.M{"$set": bson.M{"invoiceId": invoice.ID, "invoicedAt": now()}, "$inc": bson.M{"version": 1}})
	if err == nil && claimed == 0 {
		return nil, apperr.Conflict("there is no approved time to invoice in this period")
	}
	if err == nil {
		err = a.fillTimeInvoice(r, in, projects, invoice)
	}
	if err != nil {
		a.undo(ctx, "release time", func(ctx context.Context) error { return a.releaseTime(ctx, tenantID, invoice.ID) })
		return nil, err
	}
	view, err := a.invoiceView(ctx, invoice)
	return httpapi.Created(view), err
}

// fillTimeInvoice adds the claimed time to an invoice and saves it.
func (a *API) fillTimeInvoice(r *httpapi.Request, in *timeInvoiceInput, projects []domain.Project, invoice *domain.Invoice) error {
	entries, err := a.timeEntries.Find(r.Context(), r.TenantID(), bson.M{"invoiceId": invoice.ID})
	if err != nil {
		return err
	}
	lines, err := a.timeLines(r.Context(), r.TenantID(), in, entries)
	if err != nil {
		return err
	}
	for _, line := range lines {
		invoice.AddLine(line)
	}
	last := entries[0].Date
	for _, entry := range entries {
		if entry.Date.After(last) {
			last = entry.Date
		}
	}
	invoice.SupplyDate = &last
	invoice.PurchaseOrder = projects[0].PurchaseOrder
	for _, project := range projects {
		if project.PurchaseOrder != invoice.PurchaseOrder { // an invoice has room for one
			invoice.PurchaseOrder = ""
		}
	}
	return a.insertInvoice(r, invoice)
}

// timeTotals adds up time. Amounts are per currency and only for those who manage time.
type timeTotals struct {
	Minutes         int                        `json:"minutes"`
	BillableMinutes int                        `json:"billableMinutes"`
	ApprovedMinutes int                        `json:"approvedMinutes"`
	InvoicedMinutes int                        `json:"invoicedMinutes"`
	Value           map[string]decimal.Decimal `json:"value,omitempty"`    // approved and billable
	Invoiced        map[string]decimal.Decimal `json:"invoiced,omitempty"` // the part of it on invoices
}

type timeRow struct {
	ID struct {
		User     uuid.UUID         `bson:"user"`
		Project  uuid.UUID         `bson:"project"`
		Position uuid.UUID         `bson:"position"`
		Status   domain.TimeStatus `bson:"status"`
		Billable bool              `bson:"billable"`
		Invoiced bool              `bson:"invoiced"`
		Rate     decimal.Decimal   `bson:"rate"`
		Currency string            `bson:"currency"`
	} `bson:"_id"`
	Minutes int `bson:"minutes"`
}

func (t *timeTotals) add(row *timeRow, amounts bool) {
	t.Minutes += row.Minutes
	if row.ID.Status == domain.TimeStatusApproved {
		t.ApprovedMinutes += row.Minutes
	}
	if row.ID.Invoiced {
		t.InvoicedMinutes += row.Minutes
	}
	if !row.ID.Billable {
		return
	}
	t.BillableMinutes += row.Minutes
	if !amounts || row.ID.Status != domain.TimeStatusApproved {
		return
	}
	value := domain.TimeValue(row.Minutes, row.ID.Rate)
	if t.Value == nil {
		t.Value, t.Invoiced = map[string]decimal.Decimal{}, map[string]decimal.Decimal{}
	}
	t.Value[row.ID.Currency] = t.Value[row.ID.Currency].Add(value)
	if row.ID.Invoiced {
		t.Invoiced[row.ID.Currency] = t.Invoiced[row.ID.Currency].Add(value)
	}
}

func (t *timeTotals) round() {
	for _, amounts := range []map[string]decimal.Decimal{t.Value, t.Invoiced} {
		for currency, amount := range amounts {
			amounts[currency] = amount.Round(2)
		}
	}
}

type timeGroup struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	timeTotals
}

type developerReport struct {
	timeGroup
	Days      int         `json:"days"` // on which time was entered
	Projects  []timeGroup `json:"projects"`
	Positions []timeGroup `json:"positions"`
}

// timeGroups adds up rows by some ID, with the most time first.
type timeGroups map[uuid.UUID]*timeGroup

func (g timeGroups) add(id uuid.UUID, name string, row *timeRow, amounts bool) {
	if g[id] == nil {
		g[id] = &timeGroup{ID: id, Name: name}
	}
	g[id].add(row, amounts)
}

func (g timeGroups) sorted() []timeGroup {
	list := make([]timeGroup, 0, len(g))
	for _, group := range g {
		group.round()
		list = append(list, *group)
	}
	slices.SortFunc(list, func(x, y timeGroup) int {
		return cmp.Or(cmp.Compare(y.Minutes, x.Minutes), cmp.Compare(x.Name, y.Name), cmp.Compare(x.ID.String(), y.ID.String()))
	})
	return list
}

// timeRows adds up time entries that have everything but their date in common.
func (a *API) timeRows(ctx context.Context, tenantID string, filter bson.M) ([]timeRow, error) {
	var rows []timeRow
	err := a.timeEntries.Aggregate(ctx, tenantID, []bson.M{{"$match": filter}, {"$group": bson.M{"_id": bson.M{
		"user": "$userId", "project": "$projectId", "position": "$positionId", "status": "$status", "billable": "$billable",
		"rate": "$rate", "currency": "$currency", "invoiced": bson.M{"$ne": bson.A{"$invoiceId", nil}},
	}, "minutes": bson.M{"$sum": "$minutes"}}}}, &rows)
	return rows, err
}

// timeReport adds up the time of a period for each developer, project, position and day.
func (a *API) timeReport(r *httpapi.Request) (interface{}, error) {
	filter, err := timeFilter(r)
	if err != nil {
		return nil, err
	}
	amounts := managesTime(r)
	rows, err := a.timeRows(r.Context(), r.TenantID(), filter)
	if err != nil {
		return nil, err
	}
	var daily []struct {
		ID struct {
			Date time.Time `bson:"date"`
			User uuid.UUID `bson:"user"`
		} `bson:"_id"`
		Minutes  int `bson:"minutes"`
		Billable int `bson:"billable"`
	}
	if err := a.timeEntries.Aggregate(r.Context(), r.TenantID(), []bson.M{{"$match": filter}, {"$group": bson.M{
		"_id": bson.M{"date": "$date", "user": "$userId"}, "minutes": bson.M{"$sum": "$minutes"},
		"billable": bson.M{"$sum": bson.M{"$cond": bson.A{"$billable", "$minutes", 0}}},
	}}, {"$sort": bson.M{"_id.date": 1}}}, &daily); err != nil {
		return nil, err
	}

	var projectIDs, positionIDs, userIDs []uuid.UUID
	for _, row := range rows {
		projectIDs, positionIDs, userIDs = append(projectIDs, row.ID.Project), append(positionIDs, row.ID.Position), append(userIDs, row.ID.User)
	}
	known, err := a.timeNames(r.Context(), r.TenantID(), projectIDs, positionIDs, userIDs)
	if err != nil {
		return nil, err
	}

	total := timeTotals{}
	people, projects, positions := timeGroups{}, timeGroups{}, timeGroups{}
	projectsOf, positionsOf := map[uuid.UUID]timeGroups{}, map[uuid.UUID]timeGroups{}
	for i := range rows {
		row := &rows[i]
		id := row.ID
		if projectsOf[id.User] == nil {
			projectsOf[id.User], positionsOf[id.User] = timeGroups{}, timeGroups{}
		}
		total.add(row, amounts)
		people.add(id.User, known.Users[id.User], row, amounts)
		projects.add(id.Project, known.Projects[id.Project], row, amounts)
		positions.add(id.Position, known.Positions[id.Position], row, amounts)
		projectsOf[id.User].add(id.Project, known.Projects[id.Project], row, amounts)
		positionsOf[id.User].add(id.Position, known.Positions[id.Position], row, amounts)
	}
	total.round()

	type dayTotals struct {
		Date            string `json:"date"`
		Minutes         int    `json:"minutes"`
		BillableMinutes int    `json:"billableMinutes"`
	}
	days, daysOf := []dayTotals{}, map[uuid.UUID]int{}
	for _, row := range daily {
		daysOf[row.ID.User]++
		date := row.ID.Date.Format(time.DateOnly)
		if len(days) == 0 || days[len(days)-1].Date != date {
			days = append(days, dayTotals{Date: date})
		}
		days[len(days)-1].Minutes += row.Minutes
		days[len(days)-1].BillableMinutes += row.Billable
	}
	return map[string]interface{}{
		"total": total, "projects": projects.sorted(), "positions": positions.sorted(), "days": days,
		"developers": mapSlice(people.sorted(), func(g timeGroup) developerReport {
			return developerReport{g, daysOf[g.ID], projectsOf[g.ID].sorted(), positionsOf[g.ID].sorted()}
		}),
	}, nil
}
