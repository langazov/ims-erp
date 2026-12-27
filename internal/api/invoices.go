package api

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/lang"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

type invoiceItemView struct {
	ID               uuid.UUID          `json:"id"`
	Description      string             `json:"description"`
	Quantity         float64            `json:"quantity"`
	UnitPrice        decimal.Decimal    `json:"unitPrice"`
	Discount         decimal.Decimal    `json:"discount"`
	TaxRate          decimal.Decimal    `json:"taxRate"`
	Total            decimal.Decimal    `json:"total"`
	ProductID        *uuid.UUID         `json:"productId"`
	UnitCode         string             `json:"unitCode"`
	VATCategory      domain.VATCategory `json:"vatCategory"`
	VATReason        string             `json:"vatReason"`
	CreditedQuantity float64            `json:"creditedQuantity"`
	ProjectID        *uuid.UUID         `json:"projectId"`
}

type invoiceView struct {
	ID             uuid.UUID            `json:"id"`
	TenantID       uuid.UUID            `json:"tenantId"`
	InvoiceNumber  string               `json:"invoiceNumber"`
	ClientID       uuid.UUID            `json:"clientId"`
	ClientName     string               `json:"clientName"`
	Projects       []projectLink        `json:"projects"` // of the items
	Status         domain.InvoiceStatus `json:"status"`
	Items          []invoiceItemView    `json:"items"`
	Subtotal       decimal.Decimal      `json:"subtotal"`
	Discount       decimal.Decimal      `json:"discount"`
	Tax            decimal.Decimal      `json:"tax"`
	Total          decimal.Decimal      `json:"total"`
	AmountPaid     decimal.Decimal      `json:"amountPaid"`
	AmountDue      decimal.Decimal      `json:"amountDue"`
	Currency       string               `json:"currency"`
	IssueDate      time.Time            `json:"issueDate"`
	DueDate        *time.Time           `json:"dueDate"`
	PaidDate       *time.Time           `json:"paidDate"`
	Notes          string               `json:"notes"`
	Terms          string               `json:"terms"`
	Type           domain.InvoiceType   `json:"type"`
	SupplyDate     *time.Time           `json:"supplyDate"`
	BuyerReference string               `json:"buyerReference"`
	PurchaseOrder  string               `json:"purchaseOrder"`
	ExchangeRate   decimal.Decimal      `json:"exchangeRate"`
	TaxCurrency    string               `json:"taxCurrency"`
	TaxTotalLocal  decimal.Decimal      `json:"taxTotalLocal"`
	VATBreakdown   []domain.VATSubtotal `json:"vatBreakdown"`
	Seller         *domain.InvoiceParty `json:"seller"`
	Buyer          *domain.InvoiceParty `json:"buyer"`
	CreditedTotal  decimal.Decimal      `json:"creditedTotal"`
	CorrectsID     *uuid.UUID           `json:"correctsId"`
	CorrectsNumber string               `json:"correctsNumber"`
	CreditReason   string               `json:"creditReason"`
	Delivery       *domain.Delivery     `json:"delivery"`
	PayURL         string               `json:"payUrl"`       // where the client can pay, empty without a payment link
	CanPayOnline   bool                 `json:"canPayOnline"` // a payment link can be created
	CreatedAt      time.Time            `json:"createdAt"`
	UpdatedAt      time.Time            `json:"updatedAt"`
}

type invoiceInput struct {
	ClientID *uuid.UUID `json:"clientId"`
	Items    *[]struct {
		Description string             `json:"description"`
		Quantity    decimal.Decimal    `json:"quantity"`
		UnitPrice   decimal.Decimal    `json:"unitPrice"`
		Discount    decimal.Decimal    `json:"discount"` // amount, not percent
		TaxRate     decimal.Decimal    `json:"taxRate"`  // percent
		ProductID   *uuid.UUID         `json:"productId"`
		UnitCode    string             `json:"unitCode"`
		VATCategory domain.VATCategory `json:"vatCategory"` // needed when tax is 0
		VATReason   string             `json:"vatReason"`
		ProjectID   *uuid.UUID         `json:"projectId"`
	} `json:"items"`
	Currency *string `json:"currency"`
	// IssueDate is today when it is left out.
	IssueDate      *string               `json:"issueDate"`
	DueDate        *string               `json:"dueDate"`
	Notes          *string               `json:"notes"`
	Terms          *string               `json:"terms"`
	SupplyDate     *string               `json:"supplyDate"`
	BuyerReference *string               `json:"buyerReference"`
	PurchaseOrder  *string               `json:"purchaseOrder"`
	ExchangeRate   *decimal.Decimal      `json:"exchangeRate"`
	Status         *domain.InvoiceStatus `json:"status"`
}

func invoiceVersion(i *domain.Invoice) *int64 { return &i.Version }

// RegisterInvoices adds the invoice endpoints.
func (a *API) RegisterInvoices(rt *httpapi.Router) {
	invoices := base + "/invoices"
	rt.Handle("GET "+invoices, "invoice:read", a.listInvoices)
	rt.Handle("POST "+invoices, "invoice:write", a.createInvoice)
	rt.Handle("GET "+invoices+"/stats", "invoice:read", a.invoiceStats)
	rt.Handle("GET "+invoices+"/company", "invoice:read", a.getCompany)
	rt.Handle("PUT "+invoices+"/company", "company:write", a.updateCompany)
	rt.Handle("POST "+invoices+"/{id}/credit-note", auth.InvoiceCredit, a.createCreditNote)
	rt.Handle("POST "+invoices+"/{id}/deliver", auth.InvoiceIssue, a.deliverInvoice)
	rt.Handle("POST "+invoices+"/{id}/pay-link", auth.InvoiceIssue, a.createPayLink)
	rt.Handle("DELETE "+invoices+"/{id}/pay-link", auth.InvoiceIssue, a.deletePayLink)
	rt.Handle("POST "+invoices+"/{id}/email", auth.InvoiceIssue, a.emailInvoice)
	rt.Handle("GET "+invoices+"/{id}/xml", "invoice:read", a.invoiceXML)
	rt.Handle("GET "+invoices+"/{id}", "invoice:read", a.getInvoice)
	rt.Handle("PATCH "+invoices+"/{id}", "invoice:write", a.updateInvoice)
	rt.Handle("PUT "+invoices+"/{id}/project", "invoice:write", a.setInvoiceProject)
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
	var projectIDs []uuid.UUID
	for _, invoice := range invoices {
		projectIDs = append(projectIDs, invoice.ProjectIDs()...)
	}
	projects, err := a.projectNames(ctx, tenantID, projectIDs)
	if err != nil {
		return nil, err
	}
	return mapSlice(invoices, func(i domain.Invoice) invoiceView {
		return invoiceView{Projects: mapSlice(i.ProjectIDs(), func(id uuid.UUID) projectLink { return projectLink{id, projects[id]} }),
			ID: i.ID, TenantID: i.TenantID, InvoiceNumber: i.InvoiceNumber, ClientID: i.ClientID, ClientName: clients[i.ClientID],
			Status: invoiceStatus(&i), Subtotal: i.Subtotal, Discount: i.DiscountTotal, Tax: i.TaxTotal, Total: i.Total,
			AmountPaid: i.AmountPaid, AmountDue: i.AmountDue, Currency: i.Currency, IssueDate: i.IssueDate, DueDate: i.DueDate,
			PaidDate: i.PaidDate, Notes: i.Notes, Terms: i.Terms, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt,
			Type: i.Type, SupplyDate: i.SupplyDate, BuyerReference: i.BuyerReference, PurchaseOrder: i.PurchaseOrder, ExchangeRate: i.ExchangeRate,
			TaxCurrency: i.TaxCurrency, TaxTotalLocal: i.TaxTotalLocal, VATBreakdown: i.VATBreakdown, Seller: i.Seller, Buyer: i.Buyer,
			CreditedTotal: i.CreditedTotal, CorrectsID: i.CorrectsID, CorrectsNumber: i.CorrectsNumber, CreditReason: i.CreditReason, Delivery: i.Delivery,
			PayURL: a.payURL(&i), CanPayOnline: canHaveLink(&i) && a.stripeFor(tenantID) != nil,
			Items: mapSlice(i.Lines, func(l domain.InvoiceLine) invoiceItemView {
				return invoiceItemView{l.ID, l.Description, l.Quantity.InexactFloat64(), l.UnitPrice, l.Discount, l.TaxRate, l.Total, l.ProductID, l.UnitCode, l.VATCategory, l.VATReason, l.CreditedQuantity.InexactFloat64(), l.ProjectID}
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
	for _, field := range []string{"type", "correctsId"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	if project := r.Query("projectId"); project != "" {
		filter["lines.projectId"] = project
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

var (
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
	unitCode     = regexp.MustCompile(`^[A-Z0-9]{2,3}$`) // UN/ECE Recommendation 20
)

// lockedChange reports whether the input changes what is printed on an invoice.
func (in *invoiceInput) lockedChange() bool {
	return in.Items != nil || in.ClientID != nil || in.Currency != nil || in.IssueDate != nil || in.DueDate != nil || in.Notes != nil || in.Terms != nil ||
		in.SupplyDate != nil || in.BuyerReference != nil || in.PurchaseOrder != nil || in.ExchangeRate != nil
}

func (in *invoiceInput) apply(i *domain.Invoice) error {
	if i.Status != domain.InvoiceStatusDraft && in.lockedChange() {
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
	if in.SupplyDate != nil {
		supplied, err := parseDate("supply date", *in.SupplyDate)
		if err != nil {
			return err
		}
		i.SupplyDate = supplied
	}
	for field, change := range map[string]struct{ target, value *string }{"buyer reference": {&i.BuyerReference, in.BuyerReference}, "purchase order": {&i.PurchaseOrder, in.PurchaseOrder}} {
		if change.value == nil {
			continue
		}
		*change.target = strings.TrimSpace(*change.value)
		if err := checkText(field, *change.target, false); err != nil {
			return err
		}
	}
	if in.ExchangeRate != nil {
		if err := checkAmount("exchange rate", *in.ExchangeRate); err != nil {
			return err
		}
		i.ExchangeRate = *in.ExchangeRate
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
		if item.TaxRate.IsPositive() {
			item.VATCategory = cmp.Or(item.VATCategory, domain.VATStandard)
		}
		if item.VATCategory != "" && (!item.VATCategory.IsValid() || (item.VATCategory == domain.VATStandard) != item.TaxRate.IsPositive()) {
			return apperr.InvalidArgument("item %d: the VAT rate does not fit its category", n+1)
		}
		if item.VATCategory != domain.VATExempt {
			item.VATReason = ""
		}
		if err := checkText("the reason for the exemption", item.VATReason, false); err != nil {
			return apperr.InvalidArgument("item %d: %s", n+1, err)
		}
		if item.UnitCode != "" && !unitCode.MatchString(item.UnitCode) {
			return apperr.InvalidArgument("item %d: the unit is not valid", n+1)
		}
		i.AddLine(domain.InvoiceLine{UnitCode: item.UnitCode, VATCategory: item.VATCategory, VATReason: strings.TrimSpace(item.VATReason), Description: strings.TrimSpace(item.Description), Quantity: item.Quantity, UnitPrice: item.UnitPrice,
			Discount: item.Discount.Round(2), TaxRate: item.TaxRate, ProductID: item.ProductID, ProjectID: item.ProjectID, SortOrder: n + 1})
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
	// The real number is given when the invoice is sent, so that deleted drafts leave no gaps
	number, err := a.counter.Next(r.Context(), r.TenantID(), "invoice-draft")
	if err != nil {
		return err
	}
	invoice.SetInvoiceNumber(fmt.Sprintf("DRAFT-%05d", number))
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
	company, err := a.company(r)
	if err != nil {
		return nil, err
	}
	invoice, err := a.newInvoice(r, *in.ClientID, newCompanyView(company).Currency)
	if err != nil {
		return nil, err
	}
	if err := cmp.Or(in.apply(invoice), a.checkLineProjects(r, invoice)); err != nil {
		return nil, err
	}
	if in.DueDate == nil {
		invoice.SetDueDate(invoice.CalculateDueDate())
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
		if err == nil && existing.Status != domain.InvoiceStatusCancelled && existing.Status != domain.InvoiceStatusCredited {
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
		invoiceLine := domain.InvoiceLine{Description: line.Name, Quantity: decimal.NewFromInt(int64(line.Quantity)), UnitPrice: line.UnitPrice, Discount: line.Discount, TaxRate: taxRate, ProjectID: order.ProjectID, SortOrder: n + 1}
		if line.ProductID != uuid.Nil {
			invoiceLine.ProductID = &line.ProductID
		}
		invoice.AddLine(invoiceLine)
	}
	invoice.Notes = "Order " + order.OrderNumber
	if invoice.SupplyDate = order.DeliveredDate; invoice.SupplyDate == nil {
		invoice.SupplyDate = order.ShippedDate
	}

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
	change := func(i *domain.Invoice) error {
		before := i.ProjectIDs()
		if err := in.apply(i); err != nil {
			return err
		}
		if in.ClientID != nil || !slices.Equal(before, i.ProjectIDs()) {
			if err := a.checkLineProjects(r, i); err != nil {
				return err
			}
		}
		if in.Status == nil || *in.Status == invoiceStatus(i) {
			return nil
		}
		switch *in.Status {
		case domain.InvoiceStatusSent:
			if !r.May(auth.InvoiceIssue) {
				return apperr.Forbidden("you may prepare invoices, but not issue them")
			}
			if i.Status != domain.InvoiceStatusDraft {
				return apperr.Conflict("this invoice is already %s", invoiceStatus(i))
			}
			if err := a.issueInvoice(r, i); err != nil {
				return err
			}
			if i.Total.IsZero() { // nothing to collect
				i.MarkAsPaid(decimal.Zero)
			}
		case domain.InvoiceStatusCancelled:
			if i.Status != domain.InvoiceStatusDraft {
				return apperr.Conflict("an invoice that was sent cannot be cancelled, create a credit note instead")
			}
			i.SetStatus(domain.InvoiceStatusCancelled)
		default:
			return apperr.InvalidArgument("record a payment to mark an invoice as paid")
		}
		action = string(*in.Status)
		return nil
	}
	invoice, err := retryNumber(func() (*domain.Invoice, error) {
		return mutate(r.Context(), a.invoices, r.TenantID(), id, invoiceVersion, change)
	})
	if err != nil {
		return nil, err
	}
	if invoice.Status == domain.InvoiceStatusCancelled {
		a.freeTime(r, invoice.ID)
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
	a.freeTime(r, invoice.ID)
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
		Status   domain.InvoiceStatus `bson:"_id"`
		Count    int                  `bson:"count"`
		Overdue  int                  `bson:"overdue"`
		Total    decimal.Decimal      `bson:"total"`
		Credited decimal.Decimal      `bson:"credited"`
		Paid     decimal.Decimal      `bson:"paid"`
		Due      decimal.Decimal      `bson:"due"`
	}
	late := bson.M{"$and": bson.A{bson.M{"$ne": bson.A{"$dueDate", nil}}, bson.M{"$lt": bson.A{"$dueDate", today()}}}}
	err := a.invoices.Aggregate(r.Context(), r.TenantID(), []bson.M{{"$match": bson.M{"type": bson.M{"$ne": domain.InvoiceTypeCreditNote}}}, {"$group": bson.M{
		"credited": bson.M{"$sum": "$creditedTotal"},
		"_id":      "$status", "count": bson.M{"$sum": 1}, "overdue": bson.M{"$sum": bson.M{"$cond": bson.A{late, 1, 0}}},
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
		total, paid = total.Add(row.Total).Sub(row.Credited), paid.Add(row.Paid)
		if row.Status == domain.InvoiceStatusSent {
			overdue, due = row.Overdue, row.Due
		}
	}
	return map[string]interface{}{
		"total": count, "draft": counts[domain.InvoiceStatusDraft], "sent": counts[domain.InvoiceStatusSent] - overdue,
		"paid": counts[domain.InvoiceStatusPaid], "overdue": overdue, "cancelled": counts[domain.InvoiceStatusCancelled], "credited": counts[domain.InvoiceStatusCredited],
		"totalAmount": total, "paidAmount": paid, "outstandingAmount": due,
	}, nil
}

func (a *API) invoiceFile(r *httpapi.Request) (interface{}, error) {
	invoice, err := a.loadInvoice(r)
	if err != nil {
		return nil, err
	}
	return a.invoicePDF(r, invoice)
}

// invoicePDF prints an invoice, with the address where it can be paid.
func (a *API) invoicePDF(r *httpapi.Request, invoice *domain.Invoice) (*httpapi.File, error) {
	company, err := a.company(r)
	if err != nil {
		return nil, err
	}
	if err := a.fillParties(r, invoice, company); err != nil {
		return nil, err
	}
	data, err := renderInvoice(invoice, a.payURL(invoice), lang.From(r.Context()))
	if err != nil {
		return nil, err
	}
	return &httpapi.File{Name: invoice.InvoiceNumber + ".pdf", ContentType: "application/pdf", Data: data}, nil
}
