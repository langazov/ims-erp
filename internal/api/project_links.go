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

// Orders, bills and the lines of invoices can belong to a project. Documents point to
// one with their entity type "project".

const projectEntity = "project"

type projectLink struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type projectLinkInput struct {
	ProjectID *uuid.UUID `json:"projectId"` // null takes the project off
}

func (a *API) projectNames(ctx context.Context, tenantID string, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	return names(ctx, a.projects, tenantID, ids, func(p domain.Project) (uuid.UUID, string) { return p.ID, p.Name })
}

// checkProject reports whether the user may put something of a client on a project.
// The client is nil for bills, which come from suppliers.
func (a *API) checkProject(r *httpapi.Request, projectID, clientID *uuid.UUID) error {
	if projectID == nil {
		return nil
	}
	project, err := a.projects.Get(r.Context(), r.TenantID(), projectID.String())
	if err != nil {
		return err
	}
	if !managesTime(r) && !project.HasUser(r.User) {
		return apperr.NotFound("project not found")
	}
	if clientID != nil && project.ClientID != *clientID {
		return apperr.InvalidArgument("this project is for another client")
	}
	return nil
}

// checkLineProjects checks the projects of the lines of an invoice.
func (a *API) checkLineProjects(r *httpapi.Request, i *domain.Invoice) error {
	for _, id := range i.ProjectIDs() {
		if err := a.checkProject(r, &id, &i.ClientID); err != nil {
			return err
		}
	}
	return nil
}

// moveInvoice puts all lines of an invoice and of its credit notes on a project.
func (a *API) moveInvoice(ctx context.Context, tenantID string, invoiceID uuid.UUID, projectID *uuid.UUID) error {
	_, err := a.invoices.UpdateMany(ctx, tenantID, bson.M{"$or": []bson.M{{"_id": invoiceID}, {"correctsId": invoiceID}}},
		bson.M{"$set": bson.M{"lines.$[].projectId": projectID}, "$inc": bson.M{"version": 1}})
	return err
}

// setOrderProject puts an order, together with its invoice, on a project.
func (a *API) setOrderProject(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in projectLinkInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	order, err := mutate(r.Context(), a.orders, r.TenantID(), id, orderVersion, func(o *domain.Order) error {
		if err := a.checkProject(r, in.ProjectID, &o.ClientID); err != nil {
			return err
		}
		o.ProjectID, o.UpdatedBy, o.UpdatedAt = in.ProjectID, r.User, now()
		return nil
	})
	if err != nil {
		return nil, err
	}
	if order.InvoiceID != nil {
		if err := a.moveInvoice(r.Context(), r.TenantID(), *order.InvoiceID, in.ProjectID); err != nil {
			return nil, err
		}
	}
	a.record(r, "order", "updated", order.ID, order.OrderNumber)
	return a.orderView(r.Context(), order)
}

// setInvoiceProject puts all lines of an invoice on a project. The project is not
// printed, so this is possible after the invoice was sent.
func (a *API) setInvoiceProject(r *httpapi.Request) (interface{}, error) {
	invoice, err := a.loadInvoice(r)
	if err != nil {
		return nil, err
	}
	var in projectLinkInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := a.checkProject(r, in.ProjectID, &invoice.ClientID); err != nil {
		return nil, err
	}
	target := invoice.ID
	if invoice.CorrectsID != nil { // a credit note stays with its invoice
		target = *invoice.CorrectsID
	}
	timed, err := a.timeEntries.Count(r.Context(), r.TenantID(), bson.M{"invoiceId": target})
	if err != nil {
		return nil, err
	}
	if timed > 0 {
		return nil, apperr.Conflict("this invoice charges the time of its project, so the project cannot be changed")
	}
	if err := a.moveInvoice(r.Context(), r.TenantID(), target, in.ProjectID); err != nil {
		return nil, err
	}
	a.record(r, "invoice", "updated", invoice.ID, invoice.InvoiceNumber)
	return a.getInvoice(r)
}

// setBillProject puts the cost of a bill on a project. It does not change the bill
// itself, so it is possible for e-invoices and after approval.
func (a *API) setBillProject(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in projectLinkInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := a.checkProject(r, in.ProjectID, nil); err != nil {
		return nil, err
	}
	bill, err := mutate(r.Context(), a.bills, r.TenantID(), id, billVersion, func(b *domain.Bill) error {
		b.ProjectID, b.UpdatedAt = in.ProjectID, now()
		return nil
	})
	if err != nil {
		return nil, err
	}
	a.record(r, "bill", "updated", bill.ID, bill.Number, bill.Seller.Name)
	return a.billDetail(r.Context(), bill)
}

// projectUse counts the orders and invoices of a project, and with everything also its
// bills and documents.
func (a *API) projectUse(ctx context.Context, tenantID, id string, everything bool) (int64, error) {
	orders, err := a.orders.Count(ctx, tenantID, bson.M{"projectId": id})
	if err != nil {
		return 0, err
	}
	invoices, err := a.invoices.Count(ctx, tenantID, bson.M{"lines.projectId": id})
	if err != nil || !everything {
		return orders + invoices, err
	}
	bills, err := a.bills.Count(ctx, tenantID, bson.M{"projectId": id})
	if err != nil {
		return 0, err
	}
	documents, err := a.documents.Count(ctx, tenantID, bson.M{"entityType": projectEntity, "entityId": id})
	return orders + invoices + bills + documents, err
}

type perCurrency map[string]decimal.Decimal

func (p perCurrency) add(currency string, amount decimal.Decimal) {
	p[currency] = p[currency].Add(amount)
}

// projectRecord is an order, invoice or bill of a project. Amounts are without VAT.
// Those of credit notes are negative.
type projectRecord struct {
	ID       uuid.UUID       `json:"id"`
	Number   string          `json:"number"`
	Type     string          `json:"type,omitempty"`
	Name     string          `json:"name,omitempty"` // of the supplier
	Status   string          `json:"status"`
	Date     time.Time       `json:"date"`
	Currency string          `json:"currency"`
	Amount   decimal.Decimal `json:"amount"`
}

type projectSummary struct {
	Time     timeTotals      `json:"time"`
	Orders   []projectRecord `json:"orders"`   // null without permission to see orders, and so on
	Invoices []projectRecord `json:"invoices"` // only what they charge for this project
	Bills    []projectRecord `json:"bills"`
	Ordered  perCurrency     `json:"ordered"`
	Invoiced perCurrency     `json:"invoiced"` // sent, less credit notes
	Drafts   perCurrency     `json:"drafts"`
	Unbilled perCurrency     `json:"unbilled"` // approved time that is not on an invoice
	Costs    perCurrency     `json:"costs"`    // approved bills
	Balance  perCurrency     `json:"balance"`  // invoiced less costs; null unless both are visible
}

func newestFirst(records []projectRecord) []projectRecord {
	slices.SortFunc(records, func(x, y projectRecord) int {
		return cmp.Or(y.Date.Compare(x.Date), cmp.Compare(y.Number, x.Number))
	})
	return records
}

// projectSummary brings together what the modules know about a project.
func (a *API) projectSummary(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	ctx, tenantID := r.Context(), r.TenantID()
	project, err := a.projects.Get(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	allowed := func(module string) bool { return httpapi.Allowed(r.Identity.Permissions, module+":read") }
	summary := &projectSummary{Ordered: perCurrency{}, Invoiced: perCurrency{}, Drafts: perCurrency{}, Unbilled: perCurrency{}, Costs: perCurrency{}}

	rows, err := a.timeRows(ctx, tenantID, bson.M{"projectId": id})
	if err != nil {
		return nil, err
	}
	for i := range rows {
		summary.Time.add(&rows[i], true)
	}
	if project.Billing != domain.BillingFixed {
		for currency, value := range summary.Time.Value {
			summary.Unbilled.add(currency, value.Sub(summary.Time.Invoiced[currency]).Round(2))
		}
	}
	summary.Time.round()

	if allowed("order") {
		orders, err := a.orders.Find(ctx, tenantID, bson.M{"projectId": id})
		if err != nil {
			return nil, err
		}
		summary.Orders = newestFirst(mapSlice(orders, func(o domain.Order) projectRecord {
			amount := o.Total.Sub(o.TaxTotal)
			if o.Status != domain.OrderStatusCancelled {
				summary.Ordered.add(o.Currency, amount)
			}
			return projectRecord{ID: o.ID, Number: o.OrderNumber, Status: string(o.Status), Date: o.CreatedAt, Currency: o.Currency, Amount: amount}
		}))
	}
	if allowed("invoice") {
		invoices, err := a.invoices.Find(ctx, tenantID, bson.M{"lines.projectId": id})
		if err != nil {
			return nil, err
		}
		summary.Invoices = newestFirst(mapSlice(invoices, func(i domain.Invoice) projectRecord {
			amount := i.ProjectAmount(project.ID)
			switch i.Status {
			case domain.InvoiceStatusDraft:
				summary.Drafts.add(i.Currency, amount)
			case domain.InvoiceStatusCancelled:
			default:
				summary.Invoiced.add(i.Currency, amount)
			}
			return projectRecord{ID: i.ID, Number: i.InvoiceNumber, Type: string(i.Type), Status: string(invoiceStatus(&i)), Date: i.IssueDate, Currency: i.Currency, Amount: amount}
		}))
	}
	if allowed("purchase") {
		bills, err := a.bills.Find(ctx, tenantID, bson.M{"projectId": id})
		if err != nil {
			return nil, err
		}
		summary.Bills = newestFirst(mapSlice(bills, func(b domain.Bill) projectRecord {
			amount := b.Subtotal
			if b.Type == domain.InvoiceTypeCreditNote {
				amount = amount.Neg()
			}
			if b.Status == domain.BillStatusApproved || b.Status == domain.BillStatusPaid {
				summary.Costs.add(b.Currency, amount)
			}
			record := projectRecord{ID: b.ID, Number: b.Number, Type: string(b.Type), Status: string(b.Status), Date: b.IssueDate, Currency: b.Currency, Amount: amount}
			if b.Seller != nil {
				record.Name = b.Seller.Name
			}
			return record
		}))
	}
	if allowed("invoice") && allowed("purchase") {
		summary.Balance = perCurrency{}
		for currency, amount := range summary.Invoiced {
			summary.Balance.add(currency, amount)
		}
		for currency, amount := range summary.Costs {
			summary.Balance.add(currency, amount.Neg())
		}
	}
	return summary, nil
}
