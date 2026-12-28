package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/payments"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

type paymentView struct {
	ID                uuid.UUID            `json:"id"`
	TenantID          uuid.UUID            `json:"tenantId"`
	PaymentNumber     string               `json:"paymentNumber"`
	InvoiceID         uuid.UUID            `json:"invoiceId"`
	InvoiceNumber     string               `json:"invoiceNumber"`
	ClientID          uuid.UUID            `json:"clientId"`
	ClientName        string               `json:"clientName"`
	Amount            decimal.Decimal      `json:"amount"`
	RefundedAmount    decimal.Decimal      `json:"refundedAmount"`
	Currency          string               `json:"currency"`
	Method            domain.PaymentMethod `json:"method"`
	Status            domain.PaymentStatus `json:"status"`
	GatewayReference  *string              `json:"gatewayReference"`
	ProcessorResponse *string              `json:"processorResponse"`
	CheckoutURL       string               `json:"checkoutUrl"` // where the client pays, while the payment is open
	StripeURL         string               `json:"stripeUrl"`   // the payment in Stripe's Dashboard
	Submitted         bool                 `json:"submitted"`   // the client is done, the money is on its way

	Refunds            []domain.PaymentRefund `json:"refunds"`
	LostAmount         decimal.Decimal        `json:"lostAmount"` // taken back by lost disputes
	DisputeStatus      string                 `json:"disputeStatus"`
	Fee                decimal.Decimal        `json:"fee"`                // in settlementCurrency
	NetAmount          decimal.Decimal        `json:"netAmount"`          // in settlementCurrency
	SettlementCurrency string                 `json:"settlementCurrency"` // empty until the fee is known
	ExchangeRate       decimal.Decimal        `json:"exchangeRate"`
	PayoutID           *uuid.UUID             `json:"payoutId"`

	Notes     string     `json:"notes"`
	PaidAt    *time.Time `json:"paidAt"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

type paymentInput struct {
	InvoiceID uuid.UUID            `json:"invoiceId"`
	Amount    decimal.Decimal      `json:"amount"`
	Currency  string               `json:"currency"`
	Method    domain.PaymentMethod `json:"method"`
	Notes     string               `json:"notes"`
	PaidAt    string               `json:"paidAt"`
}

// RegisterPayments adds the payment endpoints.
func (a *API) RegisterPayments(rt *httpapi.Router) {
	path := base + "/payments"
	rt.Handle("GET "+path, "payment:read", a.listPayments)
	rt.Handle("POST "+path, "payment:write", a.createPayment)
	rt.Handle("GET "+path+"/stats", "payment:read", a.paymentStats)
	rt.Handle("GET "+path+"/invoice/{invoiceId}", "payment:read", a.invoicePayments)
	rt.Handle("GET "+path+"/{id}", "payment:read", a.getPayment)
	rt.Handle("POST "+path+"/{id}/process", "payment:write", a.processPayment)
	rt.Handle("POST "+path+"/{id}/refund", auth.PaymentRefund, a.refundPayment)
	rt.Handle("POST "+path+"/{id}/cancel", "payment:write", a.cancelPayment)
	a.registerStripe(rt)
	a.registerPayPages(rt)
}

// recordedMethod reports whether the money is received outside this system, for example
// in cash or on a card terminal, so that the payment only has to be noted.
func recordedMethod(method domain.PaymentMethod) bool {
	return slices.Contains([]domain.PaymentMethod{domain.PaymentMethodCash, domain.PaymentMethodCheck, domain.PaymentMethodBankTransfer, domain.PaymentMethodWire, domain.PaymentMethodCard}, method)
}

func (a *API) paymentViews(ctx context.Context, tenantID string, list []domain.Payment) ([]paymentView, error) {
	clients, err := a.clientNames(ctx, tenantID, mapSlice(list, func(p domain.Payment) uuid.UUID { return p.ClientID }))
	if err != nil {
		return nil, err
	}
	invoices, err := names(ctx, a.invoices, tenantID, mapSlice(list, func(p domain.Payment) uuid.UUID { return p.InvoiceID }),
		func(i domain.Invoice) (uuid.UUID, string) { return i.ID, i.InvoiceNumber })
	if err != nil {
		return nil, err
	}
	optional := func(text string) *string {
		if text == "" {
			return nil
		}
		return &text
	}
	return mapSlice(list, func(p domain.Payment) paymentView {
		view := paymentView{
			ID: p.ID, TenantID: p.TenantID, PaymentNumber: p.PaymentNumber, InvoiceID: p.InvoiceID, InvoiceNumber: invoices[p.InvoiceID],
			ClientID: p.ClientID, ClientName: clients[p.ClientID], Amount: p.Amount, RefundedAmount: p.RefundedAmount, Currency: p.Currency,
			Method: p.Method, Status: p.Status, GatewayReference: optional(cmp.Or(p.TransactionID, p.ProviderID)),
			ProcessorResponse: optional(p.FailureMessage), Notes: p.Description, PaidAt: p.ProcessedAt, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
			Refunds: slices.Concat([]domain.PaymentRefund{}, p.Refunds), LostAmount: p.LostAmount, DisputeStatus: p.DisputeStatus, Submitted: p.Submitted,
			Fee: p.Fee, NetAmount: p.NetAmount, SettlementCurrency: p.SettlementCurrency, ExchangeRate: p.ExchangeRate, PayoutID: p.PayoutID,
		}
		if p.Status == domain.PaymentStatusProcessing && !p.Submitted {
			view.CheckoutURL = p.Metadata["checkoutUrl"]
		}
		if stripe := a.stripeFor(tenantID); stripe != nil && p.Provider == "stripe" && p.TransactionID != "" {
			view.StripeURL = stripe.DashboardURL(p.TransactionID)
		}
		return view
	}), nil
}

func (a *API) paymentView(ctx context.Context, payment *domain.Payment) (*paymentView, error) {
	views, err := a.paymentViews(ctx, payment.TenantID.String(), []domain.Payment{*payment})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (a *API) listPayments(r *httpapi.Request) (interface{}, error) {
	filter, err := a.clientSearch(r.Context(), r.TenantID(), r.Query("search"), "paymentNumber", "transactionId")
	if err != nil {
		return nil, err
	}
	for _, field := range []string{"status", "method", "clientId", "invoiceId"} {
		if value := r.Query(field); value != "" {
			filter[field] = value
		}
	}
	if err := dateRange(r, filter, "createdAt"); err != nil {
		return nil, err
	}
	page, err := a.payments.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{
		"paymentNumber": "paymentNumber", "amount": "amount", "status": "status", "method": "method", "paidAt": "processedAt", "createdAt": "createdAt",
	}))
	if err != nil {
		return nil, err
	}
	views, err := a.paymentViews(r.Context(), r.TenantID(), page.Data)
	if err != nil {
		return nil, err
	}
	index := 0
	return convertPage(page, func(domain.Payment) paymentView { index++; return views[index-1] }), nil
}

func (a *API) loadPayment(r *httpapi.Request) (*domain.Payment, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	return a.payments.Get(r.Context(), r.TenantID(), id)
}

func (a *API) getPayment(r *httpapi.Request) (interface{}, error) {
	payment, err := a.loadPayment(r)
	if err != nil {
		return nil, err
	}
	return a.paymentView(r.Context(), payment)
}

func (a *API) invoicePayments(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("invoiceId")
	if err != nil {
		return nil, err
	}
	list, err := a.payments.Find(r.Context(), r.TenantID(), bson.M{"invoiceId": id})
	if err != nil {
		return nil, err
	}
	return a.paymentViews(r.Context(), r.TenantID(), list)
}

func (a *API) createPayment(r *httpapi.Request) (interface{}, error) {
	var in paymentInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	payment, err := a.startPayment(r, in)
	if err != nil {
		return nil, err
	}
	view, err := a.paymentView(r.Context(), payment)
	return httpapi.Created(view), err
}

// startPayment records a payment that was received, or opens an online payment.
func (a *API) startPayment(r *httpapi.Request, in paymentInput) (*domain.Payment, error) {
	ctx := r.Context()
	if err := cmp.Or(checkText("notes", in.Notes, false), checkAmount("amount", in.Amount)); err != nil {
		return nil, err
	}
	if !in.Amount.IsPositive() || !in.Amount.Equal(in.Amount.Round(2)) {
		return nil, apperr.InvalidArgument("enter a valid amount")
	}
	if !recordedMethod(in.Method) {
		if in.Method != domain.PaymentMethodStripe {
			return nil, apperr.InvalidArgument("payment by %s is not available", cmp.Or(in.Method, "this method"))
		}
		if _, err := a.needStripe(r.TenantID()); err != nil {
			return nil, err
		}
	}
	invoice, err := a.invoices.Get(ctx, r.TenantID(), in.InvoiceID.String())
	if err != nil {
		return nil, err
	}
	if invoice.Status != domain.InvoiceStatusSent {
		return nil, apperr.Conflict("invoice %s is %s and cannot be paid", invoice.InvoiceNumber, invoice.Status)
	}
	if in.Currency != "" && !strings.EqualFold(in.Currency, invoice.Currency) {
		return nil, apperr.InvalidArgument("this invoice must be paid in %s", invoice.Currency)
	}
	if in.Amount.GreaterThan(invoice.AmountDue) {
		return nil, apperr.InvalidArgument("only %s %s is due on this invoice", invoice.AmountDue.StringFixed(2), invoice.Currency)
	}
	paidAt, err := parseDate("payment date", in.PaidAt)
	if err != nil {
		return nil, err
	}
	if paidAt != nil && paidAt.After(now().Add(24*time.Hour)) {
		return nil, apperr.InvalidArgument("the payment date is in the future")
	}

	if in.Method == domain.PaymentMethodStripe {
		return a.collectOnline(ctx, invoice, in.Amount, in.Notes, false)
	}
	payment, err := a.newPayment(ctx, invoice, in.Amount, in.Method, in.Notes, false)
	if err != nil {
		return nil, err
	}
	at := now()
	if paidAt != nil {
		at = *paidAt
	}
	payment, err = a.finishPayment(ctx, payment, at, "", false)
	if err != nil {
		return nil, err
	}
	a.record(r, "payment", "completed", payment.ID, payment.PaymentNumber)
	a.closeNeedlessCheckouts(ctx, r.TenantID(), invoice.ID)
	return payment, nil
}

// newPayment adds a pending payment with the next number.
func (a *API) newPayment(ctx context.Context, invoice *domain.Invoice, amount decimal.Decimal, method domain.PaymentMethod, notes string, byLink bool, change ...func(*domain.Payment)) (*domain.Payment, error) {
	payment := domain.NewPayment(invoice.TenantID, invoice.ID, invoice.ClientID, amount, invoice.Currency, method)
	payment.Description, payment.ByLink = notes, byLink
	for _, set := range change {
		set(payment)
	}
	number, err := a.counter.Next(ctx, invoice.TenantID.String(), fmt.Sprintf("payment-%d", now().Year()))
	if err != nil {
		return nil, err
	}
	payment.PaymentNumber = fmt.Sprintf("PAY-%d-%05d", now().Year(), number)
	return payment, a.payments.Insert(ctx, payment)
}

// processPayment opens the payment page again if that failed before.
func (a *API) processPayment(r *httpapi.Request) (interface{}, error) {
	payment, err := a.loadPayment(r)
	if err != nil {
		return nil, err
	}
	if payment.Status != domain.PaymentStatusPending || payment.Method != domain.PaymentMethodStripe {
		return nil, apperr.Conflict("this payment is %s", payment.Status)
	}
	ctx, tenantID, invoiceID := r.Context(), r.TenantID(), payment.InvoiceID.String()
	if _, err := a.needStripe(tenantID); err != nil {
		return nil, err
	}
	unlock, err := a.lockCheckout(ctx, tenantID, invoiceID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	submitted, err := a.closeCheckouts(ctx, tenantID, invoiceID, func(domain.Payment) bool { return false })
	if err != nil {
		return nil, err
	}
	if submitted {
		return nil, apperr.Conflict("a payment of this invoice is being processed, wait until it is finished")
	}
	invoice, err := a.ensurePayToken(ctx, tenantID, invoiceID)
	if err != nil {
		return nil, err
	}
	if payment.Amount.GreaterThan(invoice.AmountDue) {
		return nil, apperr.Conflict("this amount is no longer due on invoice %s", invoice.InvoiceNumber)
	}
	if payment, err = a.openCheckout(ctx, payment, invoice); err != nil {
		return nil, err
	}
	return a.paymentView(ctx, payment)
}

// finishPayment completes a payment and updates its invoice. Only one caller can
// complete a payment. With collected set the money was already taken by a provider, so
// it is recorded even if the invoice has been paid in the meantime.
func (a *API) finishPayment(ctx context.Context, payment *domain.Payment, at time.Time, transactionID string, collected bool) (*domain.Payment, error) {
	tenantID := payment.TenantID.String()
	open := bson.A{domain.PaymentStatusPending, domain.PaymentStatusProcessing}
	if collected { // the client may have paid just before the payment was cancelled
		open = append(open, domain.PaymentStatusCancelled, domain.PaymentStatusFailed)
	}
	done, err := a.payments.UpdateWhere(ctx, tenantID, bson.M{"_id": payment.ID, "status": bson.M{"$in": open}},
		bson.M{"$set": bson.M{"status": domain.PaymentStatusCompleted, "processedAt": at, "transactionId": transactionID, "failureMessage": "", "submitted": false, "updatedAt": now()}})
	if err != nil {
		return nil, err
	}
	if err := a.settleInvoice(ctx, tenantID, payment.InvoiceID, collected); err != nil {
		if collected {
			return nil, err
		}
		a.undo(ctx, "revert payment", func(ctx context.Context) error {
			_, err := a.payments.UpdateWhere(ctx, tenantID, bson.M{"_id": payment.ID, "status": domain.PaymentStatusCompleted},
				bson.M{"$set": bson.M{"status": domain.PaymentStatusFailed, "processedAt": nil, "failureMessage": "The invoice could not be updated"}})
			return err
		})
		return nil, err
	}
	return done, nil
}

var errBalanced = errors.New("the invoice is up to date")

// settleInvoice works out what is paid on an invoice from its payments. It can be
// repeated safely.
func (a *API) settleInvoice(ctx context.Context, tenantID string, invoiceID uuid.UUID, allowOverpaid bool) error {
	if allowOverpaid { // money has already moved, so this must not stop because the caller went away
		ctx = context.WithoutCancel(ctx)
	}
	_, err := mutate(ctx, a.invoices, tenantID, invoiceID.String(), invoiceVersion, func(i *domain.Invoice) error {
		before := *i
		if err := a.balanceInvoice(ctx, tenantID, i, allowOverpaid); err != nil {
			return err
		}
		if i.Status == before.Status && i.AmountPaid.Equal(before.AmountPaid) && i.AmountDue.Equal(before.AmountDue) {
			return errBalanced
		}
		return nil
	})
	if errors.Is(err, errBalanced) {
		return nil
	}
	return err
}

func (a *API) cancelPayment(r *httpapi.Request) (interface{}, error) {
	payment, err := a.loadPayment(r)
	if err != nil {
		return nil, err
	}
	if payment.Status == domain.PaymentStatusProcessing && a.stripeFor(r.TenantID()) != nil {
		state, err := a.refreshPayment(r.Context(), payment)
		if err != nil {
			return nil, err
		}
		if state == payments.SessionOpen {
			state, err = a.closeCheckout(r.Context(), payment)
		}
		if err == nil && state == payments.SessionSubmitted {
			err = apperr.Conflict("the client has already paid, wait until Stripe confirms it")
		}
		if err != nil {
			return nil, err
		}
		if payment, err = a.loadPayment(r); err != nil {
			return nil, err
		}
		if payment.Status == domain.PaymentStatusCancelled {
			a.record(r, "payment", "cancelled", payment.ID, payment.PaymentNumber)
			return a.paymentView(r.Context(), payment)
		}
	}
	payment, err = a.payments.UpdateWhere(r.Context(), r.TenantID(),
		bson.M{"_id": payment.ID, "status": bson.M{"$in": bson.A{domain.PaymentStatusPending, domain.PaymentStatusProcessing}}},
		bson.M{"$set": bson.M{"status": domain.PaymentStatusCancelled, "updatedAt": now()}})
	if err != nil {
		return nil, err
	}
	a.record(r, "payment", "cancelled", payment.ID, payment.PaymentNumber)
	return a.paymentView(r.Context(), payment)
}

func (a *API) paymentStats(r *httpapi.Request) (interface{}, error) {
	var rows []struct {
		Status domain.PaymentStatus `bson:"_id"`
		Count  int                  `bson:"count"`
		Net    decimal.Decimal      `bson:"net"`
		Today  decimal.Decimal      `bson:"today"`
		Month  decimal.Decimal      `bson:"month"`
	}
	net := netPayment
	since := func(start time.Time) bson.M {
		return bson.M{"$sum": bson.M{"$cond": bson.A{bson.M{"$gte": bson.A{"$processedAt", start}}, net, decimal.Zero}}}
	}
	month := time.Date(today().Year(), today().Month(), 1, 0, 0, 0, 0, time.UTC)
	err := a.payments.Aggregate(r.Context(), r.TenantID(), []bson.M{{"$group": bson.M{
		"_id": "$status", "count": bson.M{"$sum": 1}, "net": bson.M{"$sum": net}, "today": since(today()), "month": since(month),
	}}}, &rows)
	if err != nil {
		return nil, err
	}
	counts := map[domain.PaymentStatus]int{}
	total := 0
	var collected, day, thisMonth decimal.Decimal
	for _, row := range rows {
		counts[row.Status] = row.Count
		total += row.Count
		if row.Status == domain.PaymentStatusCompleted {
			collected, day, thisMonth = row.Net, row.Today, row.Month
		}
	}
	return map[string]interface{}{
		"total": total, "pending": counts[domain.PaymentStatusPending] + counts[domain.PaymentStatusProcessing],
		"completed": counts[domain.PaymentStatusCompleted], "failed": counts[domain.PaymentStatusFailed],
		"totalAmountCollected": collected, "totalAmountToday": day, "totalAmountThisMonth": thisMonth,
	}, nil
}
