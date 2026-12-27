package api

import (
	"cmp"
	"context"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

const maxImport = 1000

type clientView struct {
	domain.Client
	OrderCount   int `json:"orderCount"`
	InvoiceCount int `json:"invoiceCount"`
}

type clientInput struct {
	Name               *string           `json:"name"`
	Email              *string           `json:"email"`
	Phone              *string           `json:"phone"`
	Status             *string           `json:"status"`
	CreditLimit        *decimal.Decimal  `json:"creditLimit"`
	BillingAddress     *domain.Address   `json:"billingAddress"`
	ShippingAddresses  *[]domain.Address `json:"shippingAddresses"`
	Tags               *[]string         `json:"tags"`
	VATNumber          *string           `json:"vatNumber"`
	RegistrationNumber *string           `json:"registrationNumber"`
	ElectronicAddress  *string           `json:"electronicAddress"`
}

func clientVersion(c *domain.Client) *int64 { return &c.Version }

// RegisterClientQueries adds the endpoints that read clients.
func (a *API) RegisterClientQueries(rt *httpapi.Router) {
	rt.Handle("GET "+base+"/clients", "client:read", a.listClients)
	rt.Handle("GET "+base+"/clients/{id}", "client:read", a.getClient)
	rt.Handle("GET "+base+"/clients/{id}/credit-status", "client:read", a.clientCreditStatus)
	rt.Handle("GET "+base+"/clients/{id}/credit-history", "client:read", a.clientCreditHistory)
}

// RegisterClientCommands adds the endpoints that change clients.
func (a *API) RegisterClientCommands(rt *httpapi.Router) {
	rt.Handle("POST "+base+"/clients", "client:write", a.createClient)
	rt.Handle("PATCH "+base+"/clients/{id}", "client:write", a.updateClient)
	rt.Handle("DELETE "+base+"/clients/{id}", "client:delete", a.deleteClient)
	rt.Handle("POST "+base+"/clients/{id}/credit-limit", auth.ClientCredit, a.setCreditLimit)
	rt.Handle("POST "+base+"/clients/bulk-status", "client:write", a.bulkClientStatus)
	rt.Handle("POST "+base+"/clients/import", "client:write", a.importClients)
	rt.Handle("POST "+base+"/clients/merge", "client:delete", a.mergeClients)
}

func (a *API) listClients(r *httpapi.Request) (interface{}, error) {
	filter := repository.SearchFilter(r.Query("search"), "name", "email", "code", "phone")
	filter["status"] = bson.M{"$ne": domain.ClientStatusMerged}
	if status := r.Query("status"); status != "" {
		filter["status"] = status
	}
	page, err := a.clients.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{
		"name": "name", "email": "email", "code": "code", "status": "status", "creditLimit": "creditLimit", "createdAt": "createdAt",
	}))
	if err != nil {
		return nil, err
	}
	views, err := a.clientViews(r.Context(), r.TenantID(), page.Data)
	if err != nil {
		return nil, err
	}
	index := 0
	return convertPage(page, func(domain.Client) clientView { index++; return views[index-1] }), nil
}

// clientViews adds what each client owes and how much business they did.
func (a *API) clientViews(ctx context.Context, tenantID string, clients []domain.Client) ([]clientView, error) {
	ids := mapSlice(clients, func(c domain.Client) uuid.UUID { return c.ID })
	type row struct {
		ID      uuid.UUID       `bson:"_id"`
		Count   int             `bson:"count"`
		Balance decimal.Decimal `bson:"balance"`
	}
	totals := func(rows []row) map[uuid.UUID]row {
		result := make(map[uuid.UUID]row, len(rows))
		for _, r := range rows {
			result[r.ID] = r
		}
		return result
	}
	match := bson.M{"$match": bson.M{"clientId": bson.M{"$in": ids}}}

	var invoiceRows, orderRows []row
	err := a.invoices.Aggregate(ctx, tenantID, []bson.M{match, {"$group": bson.M{
		"_id": "$clientId", "count": bson.M{"$sum": 1},
		"balance": bson.M{"$sum": bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$status", domain.InvoiceStatusSent}}, "$amountDue", 0}}},
	}}}, &invoiceRows)
	if err != nil {
		return nil, err
	}
	err = a.orders.Aggregate(ctx, tenantID, []bson.M{match,
		{"$group": bson.M{"_id": "$clientId", "count": bson.M{"$sum": 1}}}}, &orderRows)
	if err != nil {
		return nil, err
	}
	invoices, orders := totals(invoiceRows), totals(orderRows)
	return mapSlice(clients, func(c domain.Client) clientView {
		c.CurrentBalance = invoices[c.ID].Balance
		return clientView{Client: c, OrderCount: orders[c.ID].Count, InvoiceCount: invoices[c.ID].Count}
	}), nil
}

func (a *API) clientView(ctx context.Context, client *domain.Client) (*clientView, error) {
	views, err := a.clientViews(ctx, client.TenantID.String(), []domain.Client{*client})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (a *API) loadClient(r *httpapi.Request) (*clientView, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	client, err := a.clients.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	return a.clientView(r.Context(), client)
}

func (a *API) getClient(r *httpapi.Request) (interface{}, error) { return a.loadClient(r) }

func (in *clientInput) apply(client *domain.Client) error {
	set(&client.Name, in.Name)
	set(&client.Phone, in.Phone)
	set(&client.BillingAddress, in.BillingAddress)
	set(&client.ShippingAddresses, in.ShippingAddresses)
	set(&client.Tags, in.Tags)
	if in.BillingAddress != nil {
		// Invoices need the code; an unknown name is kept and reported when one is sent
		if country, err := domain.NormalizeCountry(client.BillingAddress.Country); err == nil {
			client.BillingAddress.Country = country
		}
	}
	set(&client.VATNumber, in.VATNumber)
	set(&client.RegistrationNumber, in.RegistrationNumber)
	set(&client.ElectronicAddress, in.ElectronicAddress)
	client.RegistrationNumber = strings.TrimSpace(client.RegistrationNumber)
	if err := cmp.Or(checkText("registration number", client.RegistrationNumber, false), normalize(
		normalized{&client.VATNumber, domain.NormalizeVATNumber}, normalized{&client.ElectronicAddress, domain.NormalizeElectronicAddress})); err != nil {
		return err
	}
	client.Name = strings.TrimSpace(client.Name)
	if err := checkText("name", client.Name, true); err != nil {
		return err
	}
	if in.Email != nil {
		client.Email = strings.ToLower(strings.TrimSpace(*in.Email))
	}
	if _, err := mail.ParseAddress(client.Email); err != nil {
		return apperr.InvalidArgument("enter a valid email address")
	}
	if in.Status != nil {
		status := domain.ClientStatus(*in.Status)
		if !status.IsValid() || status == domain.ClientStatusMerged && client.Status != status {
			return apperr.InvalidArgument("status is not valid")
		}
		client.Status = status
	}
	if in.CreditLimit != nil {
		if err := checkAmount("credit limit", *in.CreditLimit); err != nil {
			return err
		}
		client.CreditLimit = in.CreditLimit.Round(2)
	}
	client.UpdatedAt = now()
	return nil
}

// mayLimit refuses a changed credit limit. The same limit is fine, as forms send it back.
func (in *clientInput) mayLimit(r *httpapi.Request, current decimal.Decimal) error {
	if in.CreditLimit != nil && !in.CreditLimit.Round(2).Equal(current) && !r.May(auth.ClientCredit) {
		return apperr.Forbidden("you do not have permission to change credit limits")
	}
	return nil
}

func (a *API) insertClient(ctx context.Context, tenant uuid.UUID, in *clientInput) (*domain.Client, error) {
	client := domain.NewClient(tenant, "", "")
	if err := in.apply(client); err != nil {
		return nil, err
	}
	number, err := a.counter.Next(ctx, tenant.String(), "client")
	if err != nil {
		return nil, err
	}
	client.Code = fmt.Sprintf("CL-%05d", number)
	return client, a.clients.Insert(ctx, client)
}

func (a *API) createClient(r *httpapi.Request) (interface{}, error) {
	var in clientInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := in.mayLimit(r, decimal.Zero); err != nil {
		return nil, err
	}
	client, err := a.insertClient(r.Context(), r.Tenant, &in)
	if err != nil {
		return nil, err
	}
	a.record(r, "client", "created", client.ID, client.Name)
	return httpapi.Created(clientView{Client: *client}), nil
}

func (a *API) updateClient(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in clientInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	var previous decimal.Decimal
	client, err := mutate(r.Context(), a.clients, r.TenantID(), id, clientVersion, func(c *domain.Client) error {
		previous = c.CreditLimit
		if err := in.mayLimit(r, previous); err != nil {
			return err
		}
		return in.apply(c)
	})
	if err != nil {
		return nil, err
	}
	a.record(r, "client", "updated", client.ID, client.Name)
	a.recordLimit(r, client, previous, "")
	return a.clientView(r.Context(), client)
}

func (a *API) recordLimit(r *httpapi.Request, client *domain.Client, previous decimal.Decimal, reason string) {
	if previous.Equal(client.CreditLimit) {
		return
	}
	detail := fmt.Sprintf("Credit limit changed from %s to %s", previous.StringFixed(2), client.CreditLimit.StringFixed(2))
	if reason != "" {
		detail += ": " + reason
	}
	a.record(r, "client", "credit_limit_changed", client.ID, client.Name, detail)
}

func (a *API) deleteClient(r *httpapi.Request) (interface{}, error) {
	client, err := a.loadClient(r)
	if err != nil {
		return nil, err
	}
	if client.OrderCount+client.InvoiceCount > 0 {
		return nil, apperr.Conflict("this client has orders or invoices, set them to inactive instead")
	}
	projects, err := a.projects.Count(r.Context(), r.TenantID(), bson.M{"clientId": client.ID})
	if err != nil {
		return nil, err
	}
	if projects > 0 {
		return nil, apperr.Conflict("this client has projects, set them to inactive instead")
	}
	if err := a.clients.Delete(r.Context(), r.TenantID(), client.ID.String(), nil); err != nil {
		return nil, err
	}
	a.record(r, "client", "deleted", client.ID, client.Name)
	return nil, nil
}

func (a *API) clientCreditStatus(r *httpapi.Request) (interface{}, error) {
	client, err := a.loadClient(r)
	if err != nil {
		return nil, err
	}
	status := "good"
	utilization := client.CreditUtilization()
	switch {
	case client.CreditLimit.IsZero():
		status = "no_limit"
	case client.CurrentBalance.GreaterThan(client.CreditLimit):
		status = "exceeded"
	case utilization.GreaterThanOrEqual(decimal.NewFromInt(80)):
		status = "warning"
	}
	return map[string]interface{}{
		"creditLimit": client.CreditLimit, "currentBalance": client.CurrentBalance,
		"availableCredit": client.AvailableCredit(), "utilization": utilization.Round(1).InexactFloat64(), "status": status,
	}, nil
}

func (a *API) setCreditLimit(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		Limit  *decimal.Decimal `json:"limit"`
		Reason string           `json:"reason"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.Limit == nil {
		return nil, apperr.InvalidArgument("limit is required")
	}
	if err := checkText("reason", in.Reason, false); err != nil {
		return nil, err
	}
	var previous decimal.Decimal
	client, err := mutate(r.Context(), a.clients, r.TenantID(), id, clientVersion, func(c *domain.Client) error {
		previous = c.CreditLimit
		return (&clientInput{CreditLimit: in.Limit}).apply(c)
	})
	if err != nil {
		return nil, err
	}
	a.recordLimit(r, client, previous, in.Reason)
	return a.clientView(r.Context(), client)
}

type creditEntry struct {
	ID          string          `json:"id"`
	Date        time.Time       `json:"date"`
	Type        string          `json:"type"`
	Description string          `json:"description"`
	Amount      decimal.Decimal `json:"amount"`
	Balance     decimal.Decimal `json:"balance"`
}

// clientCreditHistory lists what changed a client's balance, newest first.
func (a *API) clientCreditHistory(r *httpapi.Request) (interface{}, error) {
	client, err := a.loadClient(r)
	if err != nil {
		return nil, err
	}
	invoices, err := a.invoices.Find(r.Context(), r.TenantID(), bson.M{"clientId": client.ID, "sentDate": bson.M{"$ne": nil}})
	if err != nil {
		return nil, err
	}
	payments, err := a.payments.Find(r.Context(), r.TenantID(), bson.M{"clientId": client.ID, "processedAt": bson.M{"$ne": nil}})
	if err != nil {
		return nil, err
	}
	changes, err := a.eventLog.Find(r.Context(), r.TenantID(), bson.M{"entityId": client.ID, "action": "credit_limit_changed"})
	if err != nil {
		return nil, err
	}

	entries := []creditEntry{}
	for _, invoice := range invoices {
		if invoice.Status != domain.InvoiceStatusCancelled {
			entry := creditEntry{invoice.ID.String(), *invoice.SentDate, "invoice", "Invoice " + invoice.InvoiceNumber, invoice.Total, decimal.Zero}
			if invoice.Type == domain.InvoiceTypeCreditNote {
				entry.Type, entry.Description, entry.Amount = "credit_note", "Credit note "+invoice.InvoiceNumber, invoice.Total.Neg()
			}
			entries = append(entries, entry)
		}
	}
	for _, payment := range payments {
		entries = append(entries, creditEntry{payment.ID.String(), *payment.ProcessedAt, "payment", "Payment " + payment.PaymentNumber, payment.Amount.Neg(), decimal.Zero})
		if payment.RefundedAmount.IsPositive() {
			entries = append(entries, creditEntry{payment.ID.String() + "-refund", payment.UpdatedAt, "refund", "Refund of " + payment.PaymentNumber, payment.RefundedAmount, decimal.Zero})
		}
		if payment.LostAmount.IsPositive() {
			entries = append(entries, creditEntry{payment.ID.String() + "-dispute", payment.UpdatedAt, "dispute", "Lost dispute of " + payment.PaymentNumber, payment.LostAmount, decimal.Zero})
		}
	}
	for _, change := range changes {
		entries = append(entries, creditEntry{change.ID.String(), change.CreatedAt, "credit_limit_change", change.Detail, decimal.Zero, decimal.Zero})
	}
	slices.SortStableFunc(entries, func(x, y creditEntry) int { return x.Date.Compare(y.Date) })
	balance := decimal.Zero
	for i := range entries {
		balance = balance.Add(entries[i].Amount)
		entries[i].Balance = balance
	}
	slices.Reverse(entries)
	return entries, nil
}

func (a *API) bulkClientStatus(r *httpapi.Request) (interface{}, error) {
	var in struct {
		IDs    []uuid.UUID `json:"ids"`
		Status string      `json:"status"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	status := domain.ClientStatus(in.Status)
	if !status.IsValid() || status == domain.ClientStatusMerged {
		return nil, apperr.InvalidArgument("status is not valid")
	}
	if len(in.IDs) == 0 || len(in.IDs) > maxImport {
		return nil, apperr.InvalidArgument("select between 1 and %d clients", maxImport)
	}
	updated, err := a.clients.UpdateMany(r.Context(), r.TenantID(),
		bson.M{"_id": bson.M{"$in": in.IDs}, "status": bson.M{"$ne": domain.ClientStatusMerged}},
		bson.M{"$set": bson.M{"status": status, "updatedAt": now()}, "$inc": bson.M{"version": 1}})
	if err != nil {
		return nil, err
	}
	a.record(r, "client", "bulk_updated", uuid.Nil, fmt.Sprintf("%d clients set to %s", updated, status))
	return map[string]int64{"updated": updated}, nil
}

type importError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

func (a *API) importClients(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Clients []clientInput `json:"clients"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if len(in.Clients) == 0 || len(in.Clients) > maxImport {
		return nil, apperr.InvalidArgument("import between 1 and %d clients at a time", maxImport)
	}
	for i := range in.Clients {
		if err := in.Clients[i].mayLimit(r, decimal.Zero); err != nil {
			return nil, err
		}
	}
	created, failed := 0, []importError{}
	seen := map[string]bool{}
	for i := range in.Clients {
		row := &in.Clients[i]
		email := strings.ToLower(strings.TrimSpace(cmp.Or(deref(row.Email), "")))
		existing, err := a.clients.Count(r.Context(), r.TenantID(), bson.M{"email": email, "status": bson.M{"$ne": domain.ClientStatusMerged}})
		if err != nil {
			return nil, err
		}
		if email != "" && (existing > 0 || seen[email]) {
			failed = append(failed, importError{i + 1, "a client with this email already exists"})
			continue
		}
		if _, err := a.insertClient(r.Context(), r.Tenant, row); err != nil {
			if !apperr.Is(err, apperr.CodeInvalidArgument) {
				return nil, err
			}
			failed = append(failed, importError{i + 1, err.(*apperr.Error).Message})
			continue
		}
		seen[email] = true
		created++
	}
	if created > 0 {
		a.record(r, "client", "imported", uuid.Nil, fmt.Sprintf("%d clients imported", created))
	}
	return map[string]interface{}{"created": created, "errors": failed}, nil
}

func deref[T any](value *T) T {
	if value == nil {
		var zero T
		return zero
	}
	return *value
}

// mergeClients moves the orders, invoices, payments and contact details of duplicates
// to one client. Every step can be repeated, so a failed merge can be run again.
func (a *API) mergeClients(r *httpapi.Request) (interface{}, error) {
	var in struct {
		TargetID  uuid.UUID   `json:"targetId"`
		SourceIDs []uuid.UUID `json:"sourceIds"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if len(in.SourceIDs) == 0 || len(in.SourceIDs) > 50 || slices.Contains(in.SourceIDs, in.TargetID) {
		return nil, apperr.InvalidArgument("choose one client to keep and the duplicates to merge into it")
	}
	ctx, tenantID := r.Context(), r.TenantID()
	target, err := a.clients.Get(ctx, tenantID, in.TargetID.String())
	if err != nil {
		return nil, err
	}
	if target.Status == domain.ClientStatusMerged {
		return nil, apperr.Conflict("%s was already merged into another client", target.Name)
	}
	sources, err := a.clients.Find(ctx, tenantID, bson.M{"_id": bson.M{"$in": in.SourceIDs}, "status": bson.M{"$ne": domain.ClientStatusMerged}})
	if err != nil {
		return nil, err
	}
	if len(sources) != len(in.SourceIDs) {
		return nil, apperr.Conflict("one of the clients does not exist or was already merged")
	}

	target, err = mutate(ctx, a.clients, tenantID, target.ID.String(), clientVersion, func(target *domain.Client) error {
		for i := range sources {
			source := &sources[i]
			if !source.BillingAddress.IsEmpty() && source.BillingAddress != target.BillingAddress {
				target.AddShippingAddress(source.BillingAddress)
			}
			source.MergeInto(target)
		}
		unique := []domain.Address{}
		for _, address := range target.ShippingAddresses {
			if !slices.Contains(unique, address) {
				unique = append(unique, address)
			}
		}
		target.ShippingAddresses = unique
		return nil
	})
	if err != nil {
		return nil, err
	}

	match := bson.M{"clientId": bson.M{"$in": in.SourceIDs}}
	move := bson.M{"$set": bson.M{"clientId": target.ID}, "$inc": bson.M{"version": 1}}
	if _, err := a.orders.UpdateMany(ctx, tenantID, match, move); err != nil {
		return nil, err
	}
	if _, err := a.invoices.UpdateMany(ctx, tenantID, match, move); err != nil {
		return nil, err
	}
	if _, err := a.projects.UpdateMany(ctx, tenantID, match, move); err != nil {
		return nil, err
	}
	if _, err := a.payments.UpdateMany(ctx, tenantID, match, bson.M{"$set": bson.M{"clientId": target.ID}}); err != nil {
		return nil, err
	}
	_, err = a.clients.UpdateMany(ctx, tenantID, bson.M{"_id": bson.M{"$in": in.SourceIDs}}, bson.M{
		"$set": bson.M{"status": domain.ClientStatusMerged, "mergedInto": target.ID, "updatedAt": now()},
		"$inc": bson.M{"version": 1},
	})
	if err != nil {
		return nil, err
	}
	a.record(r, "client", "merged", target.ID, target.Name, fmt.Sprintf("%d duplicates merged", len(sources)))
	return a.clientView(ctx, target)
}
