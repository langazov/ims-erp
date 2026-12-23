package api

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

type invoiceItemView struct {
	Description string          `json:"description"`
	Quantity    float64         `json:"quantity"`
	UnitPrice   decimal.Decimal `json:"unitPrice"`
	Discount    decimal.Decimal `json:"discount"`
	TaxRate     decimal.Decimal `json:"taxRate"`
	Total       decimal.Decimal `json:"total"`
	ProductID   *uuid.UUID      `json:"productId"`
}

type invoiceView struct {
	ID            uuid.UUID            `json:"id"`
	TenantID      uuid.UUID            `json:"tenantId"`
	InvoiceNumber string               `json:"invoiceNumber"`
	ClientID      uuid.UUID            `json:"clientId"`
	ClientName    string               `json:"clientName"`
	Status        domain.InvoiceStatus `json:"status"`
	Items         []invoiceItemView    `json:"items"`
	Subtotal      decimal.Decimal      `json:"subtotal"`
	Discount      decimal.Decimal      `json:"discount"`
	Tax           decimal.Decimal      `json:"tax"`
	Total         decimal.Decimal      `json:"total"`
	AmountPaid    decimal.Decimal      `json:"amountPaid"`
	AmountDue     decimal.Decimal      `json:"amountDue"`
	Currency      string               `json:"currency"`
	IssueDate     time.Time            `json:"issueDate"`
	DueDate       *time.Time           `json:"dueDate"`
	PaidDate      *time.Time           `json:"paidDate"`
	Notes         string               `json:"notes"`
	Terms         string               `json:"terms"`
	CreatedAt     time.Time            `json:"createdAt"`
	UpdatedAt     time.Time            `json:"updatedAt"`
}

type invoiceInput struct {
	ClientID *uuid.UUID `json:"clientId"`
	Items    *[]struct {
		Description string          `json:"description"`
		Quantity    decimal.Decimal `json:"quantity"`
		UnitPrice   decimal.Decimal `json:"unitPrice"`
		Discount    decimal.Decimal `json:"discount"` // amount, not percent
		TaxRate     decimal.Decimal `json:"taxRate"`  // percent
		ProductID   *uuid.UUID      `json:"productId"`
	} `json:"items"`
	Currency *string `json:"currency"`
	// IssueDate is today when it is left out.
	IssueDate *string               `json:"issueDate"`
	DueDate   *string               `json:"dueDate"`
	Notes     *string               `json:"notes"`
	Terms     *string               `json:"terms"`
	Status    *domain.InvoiceStatus `json:"status"`
}

func invoiceVersion(i *domain.Invoice) *int64 { return &i.Version }

// RegisterInvoices adds the invoice endpoints.
func (a *API) RegisterInvoices(rt *httpapi.Router) {
	invoices := base + "/invoices"
	rt.Handle("GET "+invoices, "invoice:read", a.listInvoices)
	rt.Handle("POST "+invoices, "invoice:write", a.createInvoice)
	rt.Handle("GET "+invoices+"/stats", "invoice:read", a.invoiceStats)
	rt.Handle("GET "+invoices+"/{id}", "invoice:read", a.getInvoice)
	rt.Handle("PATCH "+invoices+"/{id}", "invoice:write", a.updateInvoice)
	rt.Handle("DELETE "+invoices+"/{id}", "invoice:delete", a.deleteInvoice)
	rt.Handle("POST "+invoices+"/{id}/pay", "payment:write", a.payInvoice)
	rt.Handle("GET "+invoices+"/{id}/pdf", "invoice:read", a.invoiceFile)
}

// today is the start of the current day. An invoice is overdue from the day after its due date.
func today() time.Time { return now().Truncate(24 * time.Hour) }

func invoiceStatus(i *domain.Invoice) domain.InvoiceStatus {
	if i.Status == domain.InvoiceStatusSent && i.DueDate != nil && i.DueDate.Before(today()) {
		return domain.InvoiceStatusOverdue
	}
	return i.Status
}

func (a *API) invoiceViews(ctx context.Context, tenantID string, invoices []domain.Invoice) ([]invoiceView, error) {
	clients, err := a.clientNames(ctx, tenantID, mapSlice(invoices, func(i domain.Invoice) uuid.UUID { return i.ClientID }))
	if err != nil {
		return nil, err
	}
	return mapSlice(invoices, func(i domain.Invoice) invoiceView {
		return invoiceView{
			ID: i.ID, TenantID: i.TenantID, InvoiceNumber: i.InvoiceNumber, ClientID: i.ClientID, ClientName: clients[i.ClientID],
			Status: invoiceStatus(&i), Subtotal: i.Subtotal, Discount: i.DiscountTotal, Tax: i.TaxTotal, Total: i.Total,
			AmountPaid: i.AmountPaid, AmountDue: i.AmountDue, Currency: i.Currency, IssueDate: i.IssueDate, DueDate: i.DueDate,
			PaidDate: i.PaidDate, Notes: i.Notes, Terms: i.Terms, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
			Items: mapSlice(i.Lines, func(l domain.InvoiceLine) invoiceItemView {
				return invoiceItemView{l.Description, l.Quantity.InexactFloat64(), l.UnitPrice, l.Discount, l.TaxRate, l.Total, l.ProductID}
			}),
		}
	}), nil
}

func (a *API) invoiceView(ctx context.Context, invoice *domain.Invoice) (*invoiceView, error) {
	views, err := a.invoiceViews(ctx, invoice.TenantID.String(), []domain.Invoice{*invoice})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (a *API) listInvoices(r *httpapi.Request) (interface{}, error) {
	filter, err := a.clientSearch(r.Context(), r.TenantID(), r.Query("search"), "invoiceNumber")
	if err != nil {
		return nil, err
	}
	if client := r.Query("clientId"); client != "" {
		filter["clientId"] = client
	}
	switch status := domain.InvoiceStatus(r.Query("status")); status {
	case "":
	case domain.InvoiceStatusOverdue:
		filter["status"], filter["dueDate"] = domain.InvoiceStatusSent, bson.M{"$lt": today()}
	case domain.InvoiceStatusSent:
		filter["status"], filter["dueDate"] = status, bson.M{"$not": bson.M{"$lt": today()}}
	default:
		filter["status"] = status
	}
	if err := dateRange(r, filter, "issueDate"); err != nil {
		return nil, err
	}
	page, err := a.invoices.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{
		"invoiceNumber": "invoiceNumber", "status": "status", "total": "total", "dueDate": "dueDate", "issueDate": "issueDate", "createdAt": "createdAt",
	}))
	if err != nil {
		return nil, err
	}
	views, err := a.invoiceViews(r.Context(), r.TenantID(), page.Data)
	if err != nil {
		return nil, err
	}
	index := 0
	return convertPage(page, func(domain.Invoice) invoiceView { index++; return views[index-1] }), nil
}

func (a *API) loadInvoice(r *httpapi.Request) (*domain.Invoice, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	return a.invoices.Get(r.Context(), r.TenantID(), id)
}

func (a *API) getInvoice(r *httpapi.Request) (interface{}, error) {
	invoice, err := a.loadInvoice(r)
	if err != nil {
		return nil, err
	}
	return a.invoiceView(r.Context(), invoice)
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

func (in *invoiceInput) apply(i *domain.Invoice) error {
	if i.Status != domain.InvoiceStatusDraft && (in.Items != nil || in.ClientID != nil || in.Currency != nil || in.IssueDate != nil || in.DueDate != nil || in.Terms != nil) {
		return apperr.Conflict("only a draft invoice can be edited")
	}
	set(&i.ClientID, in.ClientID)
	if in.Currency != nil {
		i.Currency = strings.ToUpper(*in.Currency)
	}
	if !currencyCode.MatchString(i.Currency) {
		return apperr.InvalidArgument("currency is not valid")
	}
	if in.Notes != nil {
		if err := checkText("notes", *in.Notes, false); err != nil {
			return err
		}
		i.SetNotes(*in.Notes)
	}
	if in.Terms != nil {
		if err := checkText("terms", *in.Terms, false); err != nil {
			return err
		}
		i.SetTerms(*in.Terms)
	}
	if in.IssueDate != nil {
		issued, err := parseDate("issue date", *in.IssueDate)
		if err != nil {
			return err
		}
		if issued == nil {
			return apperr.InvalidArgument("issue date is required")
		}
		i.IssueDate = *issued
		if in.DueDate == nil && i.DueDate != nil && i.DueDate.Before(i.IssueDate) {
			i.SetDueDate(i.CalculateDueDate())
		}
	}
	if in.DueDate != nil {
		due, err := parseDate("due date", *in.DueDate)
		if err != nil {
			return err
		}
		if due == nil {
			i.SetDueDate(i.CalculateDueDate())
		} else {
			i.SetDueDate(*due)
		}
		if i.DueDate.Before(i.IssueDate) {
			return apperr.InvalidArgument("the due date cannot be before the issue date")
		}
	}
	if in.Items == nil {
		return nil
	}
	if len(*in.Items) == 0 || len(*in.Items) > maxLines {
		return apperr.InvalidArgument("an invoice needs between 1 and %d items", maxLines)
	}
	i.Lines = []domain.InvoiceLine{}
	hundred := decimal.NewFromInt(100)
	for n, item := range *in.Items {
		if err := cmp.Or(checkText("description", strings.TrimSpace(item.Description), true), checkAmount("unit price", item.UnitPrice), checkAmount("discount", item.Discount), checkAmount("quantity", item.Quantity)); err != nil {
			return apperr.InvalidArgument("item %d: %s", n+1, err)
		}
		if !item.Quantity.IsPositive() {
			return apperr.InvalidArgument("item %d: quantity must be above 0", n+1)
		}
		if item.Discount.GreaterThan(item.Quantity.Mul(item.UnitPrice)) {
			return apperr.InvalidArgument("item %d: the discount is larger than the price", n+1)
		}
		if item.TaxRate.IsNegative() || item.TaxRate.GreaterThan(hundred) {
			return apperr.InvalidArgument("item %d: tax must be between 0 and 100%%", n+1)
		}
		i.AddLine(domain.InvoiceLine{Description: strings.TrimSpace(item.Description), Quantity: item.Quantity, UnitPrice: item.UnitPrice,
			Discount: item.Discount.Round(2), TaxRate: item.TaxRate, ProductID: item.ProductID, SortOrder: n + 1})
	}
	return nil
}

func (a *API) newInvoice(r *httpapi.Request, clientID uuid.UUID, currency string) (*domain.Invoice, error) {
	if _, err := a.activeClient(r.Context(), r.TenantID(), clientID); err != nil {
		return nil, err
	}
	invoice, err := domain.NewInvoice(r.Tenant, clientID, r.User, domain.InvoiceTypeStandard, currency, domain.PaymentTermNet30, today())
	if err != nil {
		return nil, err
	}
	invoice.SetDueDate(invoice.CalculateDueDate())
	return invoice, nil
}

func (a *API) insertInvoice(r *httpapi.Request, invoice *domain.Invoice) error {
	number, err := a.counter.Next(r.Context(), r.TenantID(), fmt.Sprintf("invoice-%d", now().Year()))
	if err != nil {
		return err
	}
	invoice.SetInvoiceNumber(fmt.Sprintf("INV-%d-%05d", now().Year(), number))
	if err := a.invoices.Insert(r.Context(), invoice); err != nil {
		return err
	}
	a.record(r, "invoice", "created", invoice.ID, invoice.InvoiceNumber)
	return nil
}

func (a *API) createInvoice(r *httpapi.Request) (interface{}, error) {
	var in invoiceInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.ClientID == nil || in.Items == nil {
		return nil, apperr.InvalidArgument("client and items are required")
	}
	invoice, err := a.newInvoice(r, *in.ClientID, "USD")
	if err != nil {
		return nil, err
	}
	if err := in.apply(invoice); err != nil {
		return nil, err
	}
	if err := a.insertInvoice(r, invoice); err != nil {
		return nil, err
	}
	view, err := a.invoiceView(r.Context(), invoice)
	return httpapi.Created(view), err
}

// invoiceOrder creates a draft invoice with the lines of an order. An order can only
// have one invoice that is not cancelled.
func (a *API) invoiceOrder(r *httpapi.Request) (interface{}, error) {
	orderID, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	order, err := a.orders.Get(r.Context(), r.TenantID(), orderID)
	if err != nil {
		return nil, err
	}
	if order.Status == domain.OrderStatusPending || order.Status == domain.OrderStatusCancelled {
		return nil, apperr.Conflict("confirm the order before invoicing it")
	}
	if order.InvoiceID != nil {
		existing, err := a.invoices.Get(r.Context(), r.TenantID(), order.InvoiceID.String())
		if err == nil && existing.Status != domain.InvoiceStatusCancelled {
			return nil, apperr.Conflict("this order already has invoice %s", existing.InvoiceNumber)
		}
		if err != nil && !apperr.Is(err, apperr.CodeNotFound) {
			return nil, err
		}
	}
	invoice, err := a.newInvoice(r, order.ClientID, order.Currency)
	if err != nil {
		return nil, err
	}
	taxRate := decimal.Zero
	for _, tax := range order.Taxes {
		taxRate = taxRate.Add(tax.Rate)
	}
	for n, line := range order.Lines {
		invoiceLine := domain.InvoiceLine{Description: line.Name, Quantity: decimal.NewFromInt(int64(line.Quantity)), UnitPrice: line.UnitPrice, Discount: line.Discount, TaxRate: taxRate, SortOrder: n + 1}
		if line.ProductID != uuid.Nil {
			invoiceLine.ProductID = &line.ProductID
		}
		invoice.AddLine(invoiceLine)
	}
	invoice.Notes = "Order " + order.OrderNumber

	previous := order.InvoiceID
	// Claim the order first, so that two requests cannot both invoice it.
	if _, err := a.orders.UpdateWhere(r.Context(), r.TenantID(), bson.M{"_id": order.ID, "invoiceId": previous},
		bson.M{"$set": bson.M{"invoiceId": invoice.ID}, "$inc": bson.M{"version": 1}}); err != nil {
		return nil, err
	}
	if err := a.insertInvoice(r, invoice); err != nil {
		a.undo(r.Context(), "unlink invoice", func(ctx context.Context) error {
			_, err := a.orders.UpdateWhere(ctx, r.TenantID(), bson.M{"_id": order.ID}, bson.M{"$set": bson.M{"invoiceId": previous}, "$inc": bson.M{"version": 1}})
			return err
		})
		return nil, err
	}
	view, err := a.invoiceView(r.Context(), invoice)
	return httpapi.Created(view), err
}

func (a *API) updateInvoice(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in invoiceInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.ClientID != nil {
		if _, err := a.activeClient(r.Context(), r.TenantID(), *in.ClientID); err != nil {
			return nil, err
		}
	}
	action := "updated"
	invoice, err := mutate(r.Context(), a.invoices, r.TenantID(), id, invoiceVersion, func(i *domain.Invoice) error {
		if err := in.apply(i); err != nil {
			return err
		}
		if in.Status == nil || *in.Status == invoiceStatus(i) {
			return nil
		}
		switch *in.Status {
		case domain.InvoiceStatusSent:
			if i.Status != domain.InvoiceStatusDraft {
				return apperr.Conflict("this invoice is already %s", invoiceStatus(i))
			}
			i.Send()
			if i.Total.IsZero() { // nothing to collect
				i.MarkAsPaid(decimal.Zero)
			}
		case domain.InvoiceStatusCancelled:
			if i.Status != domain.InvoiceStatusDraft && i.Status != domain.InvoiceStatusSent {
				return apperr.Conflict("an invoice that is %s cannot be cancelled", i.Status)
			}
			if i.AmountPaid.IsPositive() {
				return apperr.Conflict("refund the payments of this invoice first")
			}
			open, err := a.payments.Count(r.Context(), r.TenantID(), bson.M{"invoiceId": i.ID, "status": domain.PaymentStatusProcessing})
			if err != nil {
				return err
			}
			if open > 0 {
				return apperr.Conflict("cancel the open payment of this invoice first")
			}
			i.SetStatus(domain.InvoiceStatusCancelled)
		default:
			return apperr.InvalidArgument("record a payment to mark an invoice as paid")
		}
		action = string(*in.Status)
		return nil
	})
	if err != nil {
		return nil, err
	}
	a.record(r, "invoice", action, invoice.ID, invoice.InvoiceNumber)
	return a.invoiceView(r.Context(), invoice)
}

// deleteInvoice only removes drafts. Issued invoices are kept and can be cancelled.
func (a *API) deleteInvoice(r *httpapi.Request) (interface{}, error) {
	invoice, err := a.loadInvoice(r)
	if err != nil {
		return nil, err
	}
	if invoice.Status != domain.InvoiceStatusDraft {
		return nil, apperr.Conflict("only a draft can be deleted, cancel this invoice instead")
	}
	if err := a.invoices.Delete(r.Context(), r.TenantID(), invoice.ID.String(), bson.M{"status": domain.InvoiceStatusDraft}); err != nil {
		return nil, err
	}
	a.record(r, "invoice", "deleted", invoice.ID, invoice.InvoiceNumber)
	return nil, nil
}

// payInvoice records a payment of the whole amount due.
func (a *API) payInvoice(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Method domain.PaymentMethod `json:"method"`
		Notes  string               `json:"notes"`
		PaidAt string               `json:"paidAt"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	invoice, err := a.loadInvoice(r)
	if err != nil {
		return nil, err
	}
	method := cmp.Or(in.Method, domain.PaymentMethodBankTransfer)
	if !recordedMethod(method) {
		return nil, apperr.InvalidArgument("use the payments page to collect an online payment")
	}
	if _, err := a.startPayment(r, paymentInput{InvoiceID: invoice.ID, Amount: invoice.AmountDue, Method: method, Notes: in.Notes, PaidAt: in.PaidAt}); err != nil {
		return nil, err
	}
	invoice, err = a.invoices.Get(r.Context(), r.TenantID(), invoice.ID.String())
	if err != nil {
		return nil, err
	}
	return a.invoiceView(r.Context(), invoice)
}

func (a *API) invoiceStats(r *httpapi.Request) (interface{}, error) {
	var rows []struct {
		Status  domain.InvoiceStatus `bson:"_id"`
		Count   int                  `bson:"count"`
		Overdue int                  `bson:"overdue"`
		Total   decimal.Decimal      `bson:"total"`
		Paid    decimal.Decimal      `bson:"paid"`
		Due     decimal.Decimal      `bson:"due"`
	}
	late := bson.M{"$and": bson.A{bson.M{"$ne": bson.A{"$dueDate", nil}}, bson.M{"$lt": bson.A{"$dueDate", today()}}}}
	err := a.invoices.Aggregate(r.Context(), r.TenantID(), []bson.M{{"$group": bson.M{
		"_id": "$status", "count": bson.M{"$sum": 1}, "overdue": bson.M{"$sum": bson.M{"$cond": bson.A{late, 1, 0}}},
		"total": bson.M{"$sum": "$total"}, "paid": bson.M{"$sum": "$amountPaid"}, "due": bson.M{"$sum": "$amountDue"},
	}}}, &rows)
	if err != nil {
		return nil, err
	}
	counts := map[domain.InvoiceStatus]int{}
	count, overdue := 0, 0
	total, paid, due := decimal.Zero, decimal.Zero, decimal.Zero
	for _, row := range rows {
		counts[row.Status] = row.Count
		count += row.Count
		if row.Status == domain.InvoiceStatusCancelled {
			continue
		}
		total, paid = total.Add(row.Total), paid.Add(row.Paid)
		if row.Status == domain.InvoiceStatusSent {
			overdue, due = row.Overdue, row.Due
		}
	}
	return map[string]interface{}{
		"total": count, "draft": counts[domain.InvoiceStatusDraft], "sent": counts[domain.InvoiceStatusSent] - overdue,
		"paid": counts[domain.InvoiceStatusPaid], "overdue": overdue, "cancelled": counts[domain.InvoiceStatusCancelled],
		"totalAmount": total, "paidAmount": paid, "outstandingAmount": due,
	}, nil
}

func (a *API) invoiceFile(r *httpapi.Request) (interface{}, error) {
	invoice, err := a.loadInvoice(r)
	if err != nil {
		return nil, err
	}
	client, err := a.clients.Get(r.Context(), r.TenantID(), invoice.ClientID.String())
	if err != nil {
		return nil, err
	}
	data, err := renderInvoice(invoice, client)
	if err != nil {
		return nil, err
	}
	return &httpapi.File{Name: invoice.InvoiceNumber + ".pdf", ContentType: "application/pdf", Data: data}, nil
}
