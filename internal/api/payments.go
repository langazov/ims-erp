package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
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
	Notes             string               `json:"notes"`
	PaidAt            *time.Time           `json:"paidAt"`
	CreatedAt         time.Time            `json:"createdAt"`
	UpdatedAt         time.Time            `json:"updatedAt"`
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
	rt.Handle("POST "+path+"/{id}/refund", "payment:delete", a.refundPayment)
	rt.Handle("POST "+path+"/{id}/cancel", "payment:write", a.cancelPayment)
	rt.Handle("POST "+path+"/webhooks/stripe", httpapi.Public, a.stripeWebhook)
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
		}
		if p.Status == domain.PaymentStatusProcessing {
			view.CheckoutURL = p.Metadata["checkoutUrl"]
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
		if a.stripe == nil {
			return nil, apperr.ServiceUnavailable("Stripe is not set up, add its secret key to the payment service")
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

	payment := domain.NewPayment(r.Tenant, invoice.ID, invoice.ClientID, in.Amount, invoice.Currency, in.Method)
	payment.Description = in.Notes
	number, err := a.counter.Next(ctx, r.TenantID(), fmt.Sprintf("payment-%d", now().Year()))
	if err != nil {
		return nil, err
	}
	payment.PaymentNumber = fmt.Sprintf("PAY-%d-%05d", now().Year(), number)
	if err := a.payments.Insert(ctx, payment); err != nil {
		return nil, err
	}
	if in.Method == domain.PaymentMethodStripe {
		return a.openCheckout(r, payment, invoice)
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
	return payment, nil
}

func (a *API) openCheckout(r *httpapi.Request, payment *domain.Payment, invoice *domain.Invoice) (*domain.Payment, error) {
	client, err := a.clients.Get(r.Context(), r.TenantID(), payment.ClientID.String())
	if err != nil {
		return nil, err
	}
	session, err := a.stripe.CreateSession(r.Context(), payments.Checkout{
		PaymentID: payment.ID.String(), TenantID: r.TenantID(), Description: "Invoice " + invoice.InvoiceNumber, Email: client.Email,
		Amount: payment.Amount, Currency: payment.Currency, ReturnURL: a.publicURL + "/payments/" + payment.ID.String(),
	})
	if err != nil {
		message := "the payment page could not be created"
		var known *apperr.Error
		if errors.As(err, &known) {
			message = known.Message
		}
		a.undo(r.Context(), "note failed payment", func(ctx context.Context) error {
			_, err := a.payments.UpdateWhere(ctx, r.TenantID(), bson.M{"_id": payment.ID, "status": domain.PaymentStatusPending},
				bson.M{"$set": bson.M{"failureMessage": message, "updatedAt": now()}})
			return err
		})
		return nil, err
	}
	return a.payments.UpdateWhere(r.Context(), r.TenantID(), bson.M{"_id": payment.ID, "status": domain.PaymentStatusPending},
		bson.M{"$set": bson.M{"status": domain.PaymentStatusProcessing, "provider": "stripe", "providerId": session.ID, "failureMessage": "",
			"metadata": bson.M{"checkoutUrl": session.URL}, "updatedAt": now()}})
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
	if a.stripe == nil {
		return nil, apperr.ServiceUnavailable("Stripe is not set up, add its secret key to the payment service")
	}
	invoice, err := a.invoices.Get(r.Context(), r.TenantID(), payment.InvoiceID.String())
	if err != nil {
		return nil, err
	}
	if invoice.Status != domain.InvoiceStatusSent || payment.Amount.GreaterThan(invoice.AmountDue) {
		return nil, apperr.Conflict("this amount is no longer due on invoice %s", invoice.InvoiceNumber)
	}
	payment, err = a.openCheckout(r, payment, invoice)
	if err != nil {
		return nil, err
	}
	return a.paymentView(r.Context(), payment)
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
		bson.M{"$set": bson.M{"status": domain.PaymentStatusCompleted, "processedAt": at, "transactionId": transactionID, "failureMessage": "", "updatedAt": now()}})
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

// settleInvoice works out what is paid on an invoice from its payments. It can be
// repeated safely.
func (a *API) settleInvoice(ctx context.Context, tenantID string, invoiceID uuid.UUID, allowOverpaid bool) error {
	_, err := mutate(ctx, a.invoices, tenantID, invoiceID.String(), invoiceVersion, func(i *domain.Invoice) error {
		list, err := a.payments.Find(ctx, tenantID, bson.M{"invoiceId": invoiceID, "status": bson.M{"$in": bson.A{domain.PaymentStatusCompleted, domain.PaymentStatusRefunded}}})
		if err != nil {
			return err
		}
		paid, refunded := decimal.Zero, decimal.Zero
		var last *time.Time
		for _, payment := range list {
			paid = paid.Add(payment.Amount).Sub(payment.RefundedAmount)
			refunded = refunded.Add(payment.RefundedAmount)
			if payment.ProcessedAt != nil && (last == nil || payment.ProcessedAt.After(*last)) {
				last = payment.ProcessedAt
			}
		}
		if paid.GreaterThan(i.Total) && !allowOverpaid {
			return domain.ErrPaymentExceedsAmount
		}
		i.AmountPaid, i.AmountDue, i.PaidDate, i.UpdatedAt = paid, i.Total.Sub(paid), nil, now()
		switch {
		case !i.AmountDue.IsPositive():
			i.Status, i.PaidDate = domain.InvoiceStatusPaid, last
		case refunded.IsPositive() && !paid.IsPositive():
			i.Status = domain.InvoiceStatusRefunded
		case i.Status == domain.InvoiceStatusPaid || i.Status == domain.InvoiceStatusRefunded:
			i.Status = domain.InvoiceStatusSent
		}
		return nil
	})
	return err
}

func (a *API) refundPayment(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Amount decimal.Decimal `json:"amount"`
		Reason string          `json:"reason"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := checkText("reason", strings.TrimSpace(in.Reason), true); err != nil {
		return nil, err
	}
	if !in.Amount.IsPositive() || !in.Amount.Equal(in.Amount.Round(2)) {
		return nil, apperr.InvalidArgument("enter a valid amount")
	}
	payment, err := a.loadPayment(r)
	if err != nil {
		return nil, err
	}
	if payment.Status != domain.PaymentStatusCompleted {
		return nil, apperr.Conflict("this payment is %s and cannot be refunded", payment.Status)
	}
	left := payment.Amount.Sub(payment.RefundedAmount)
	if in.Amount.GreaterThan(left) {
		return nil, apperr.InvalidArgument("at most %s can be refunded", left.StringFixed(2))
	}
	if payment.Provider == "stripe" && a.stripe == nil {
		return nil, apperr.ServiceUnavailable("Stripe is not set up, add its secret key to the payment service")
	}

	ctx, tenantID := r.Context(), r.TenantID()
	refunded := payment.RefundedAmount.Add(in.Amount)
	status := domain.PaymentStatusCompleted
	if refunded.Equal(payment.Amount) {
		status = domain.PaymentStatusRefunded
	}
	// Claiming the amount first means that two refunds at once cannot return too much.
	updated, err := a.payments.UpdateWhere(ctx, tenantID,
		bson.M{"_id": payment.ID, "status": domain.PaymentStatusCompleted, "refundedAmount": payment.RefundedAmount},
		bson.M{"$set": bson.M{"refundedAmount": refunded, "status": status, "updatedAt": now()}})
	if err != nil {
		return nil, err
	}
	if payment.Provider == "stripe" {
		key := fmt.Sprintf("refund-%s-%s", payment.ID, refunded.StringFixed(2))
		if err := a.stripe.Refund(ctx, payment.TransactionID, in.Amount, payment.Currency, key); err != nil {
			a.undo(ctx, "revert refund", func(ctx context.Context) error {
				_, err := a.payments.UpdateWhere(ctx, tenantID, bson.M{"_id": payment.ID, "refundedAmount": refunded},
					bson.M{"$set": bson.M{"refundedAmount": payment.RefundedAmount, "status": domain.PaymentStatusCompleted}})
				return err
			})
			return nil, err
		}
	}
	if err := a.settleInvoice(ctx, tenantID, payment.InvoiceID, true); err != nil {
		return nil, err
	}
	a.record(r, "payment", "refunded", payment.ID, payment.PaymentNumber, in.Amount.StringFixed(2), payment.Currency+":", strings.TrimSpace(in.Reason))
	return a.paymentView(ctx, updated)
}

func (a *API) cancelPayment(r *httpapi.Request) (interface{}, error) {
	payment, err := a.loadPayment(r)
	if err != nil {
		return nil, err
	}
	if payment.Status == domain.PaymentStatusProcessing && a.stripe != nil {
		// Close the payment page first. Stripe refuses if it was just paid.
		if err := a.stripe.ExpireSession(r.Context(), payment.ProviderID); err != nil {
			return nil, err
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

// stripeWebhook is called by Stripe when a payment page was paid or has expired.
// Stripe repeats messages, so handling one twice must not change anything.
func (a *API) stripeWebhook(r *httpapi.Request) (interface{}, error) {
	if a.stripe == nil {
		return nil, apperr.ServiceUnavailable("Stripe is not set up")
	}
	payload, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return nil, apperr.InvalidArgument("invalid request")
	}
	event, err := a.stripe.ParseEvent(payload, r.Header.Get("Stripe-Signature"), time.Now())
	if err != nil {
		return nil, err
	}
	received := map[string]bool{"received": true}
	session := event.Data.Object
	if !strings.HasPrefix(event.Type, "checkout.session.") || session.Metadata.PaymentID == "" {
		return received, nil
	}
	tenantID := session.Metadata.TenantID
	payment, err := a.payments.FindOne(r.Context(), tenantID, bson.M{"_id": session.Metadata.PaymentID})
	if err != nil {
		return nil, err
	}
	switch event.Type {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
		if session.PaymentStatus != "paid" {
			return received, nil
		}
		if payment.Status == domain.PaymentStatusCompleted || payment.Status == domain.PaymentStatusRefunded {
			return received, a.settleInvoice(r.Context(), tenantID, payment.InvoiceID, true)
		}
		payment, err = a.finishPayment(r.Context(), payment, now(), session.PaymentIntent, true)
		if err != nil {
			return nil, err
		}
		if payment.ProviderID == "" {
			if _, err := a.payments.UpdateWhere(r.Context(), tenantID, bson.M{"_id": payment.ID}, bson.M{"$set": bson.M{"provider": "stripe", "providerId": session.ID}}); err != nil {
				return nil, err
			}
		}
		a.recordAs(r.Context(), payment.TenantID, uuid.Nil, "Stripe", "payment", "completed", payment.ID, payment.PaymentNumber)
	case "checkout.session.expired", "checkout.session.async_payment_failed":
		_, err := a.payments.UpdateWhere(r.Context(), tenantID, bson.M{"_id": payment.ID, "status": domain.PaymentStatusProcessing},
			bson.M{"$set": bson.M{"status": domain.PaymentStatusFailed, "failureMessage": "The client did not complete the payment", "updatedAt": now()}})
		if err != nil && !apperr.Is(err, apperr.CodeConflict) {
			return nil, err
		}
	}
	return received, nil
}

func (a *API) paymentStats(r *httpapi.Request) (interface{}, error) {
	var rows []struct {
		Status domain.PaymentStatus `bson:"_id"`
		Count  int                  `bson:"count"`
		Net    decimal.Decimal      `bson:"net"`
		Today  decimal.Decimal      `bson:"today"`
		Month  decimal.Decimal      `bson:"month"`
	}
	net := bson.M{"$subtract": bson.A{"$amount", "$refundedAmount"}}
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
