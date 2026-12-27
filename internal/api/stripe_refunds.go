package api

import (
	"context"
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

// saveRefund adds a refund to a payment or updates it. It returns the payment and whether
// anything changed. Check can refuse the change.
func (a *API) saveRefund(ctx context.Context, tenantID, paymentID string, refund domain.PaymentRefund, check func(*domain.Payment) error) (*domain.Payment, bool, error) {
	var err error
	for range maxRetries {
		var payment, saved *domain.Payment
		if payment, err = a.payments.Get(ctx, tenantID, paymentID); err != nil {
			return nil, false, err
		}
		if check != nil {
			if err = check(payment); err != nil {
				return nil, false, err
			}
		}
		if !payment.SetRefund(refund) {
			return payment, false, nil
		}
		unchanged := bson.M{"_id": paymentID, "refundVersion": payment.RefundVersion, "lostAmount": payment.LostAmount}
		if payment.RefundVersion == 0 {
			unchanged["refundVersion"] = nil // also matches a missing one
		}
		if payment.LostAmount.IsZero() { // older payments have none
			unchanged["lostAmount"] = bson.M{"$in": bson.A{nil, decimal.Zero}}
		}
		saved, err = a.payments.UpdateWhere(ctx, tenantID, unchanged, bson.M{
			"$set": bson.M{"refunds": payment.Refunds, "refundedAmount": payment.RefundedAmount, "status": payment.Status, "updatedAt": now()},
			"$inc": bson.M{"refundVersion": 1}})
		if err == nil {
			return saved, true, nil
		}
		if !apperr.Is(err, apperr.CodeConflict) {
			return nil, false, err
		}
	}
	return nil, false, err
}

func (a *API) refundPayment(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Amount decimal.Decimal `json:"amount"`
		Reason string          `json:"reason"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if err := checkText("reason", in.Reason, true); err != nil {
		return nil, err
	}
	if err := checkAmount("amount", in.Amount); err != nil {
		return nil, err
	}
	if !in.Amount.IsPositive() || !in.Amount.Equal(in.Amount.Round(2)) {
		return nil, apperr.InvalidArgument("enter a valid amount")
	}
	payment, err := a.loadPayment(r)
	if err != nil {
		return nil, err
	}
	ctx, tenantID := r.Context(), r.TenantID()
	online := payment.Provider == "stripe"
	refund := domain.PaymentRefund{ID: uuid.New(), Amount: in.Amount, Reason: in.Reason, Status: domain.RefundStatusSucceeded, CreatedAt: now()}
	var stripe *payments.Stripe
	if online {
		refund.Status = domain.RefundStatusPending
		if stripe, err = a.needStripe(tenantID); err != nil {
			return nil, err
		}
	}
	// Claiming the amount first means that two refunds at once cannot return too much.
	payment, _, err = a.saveRefund(ctx, tenantID, payment.ID.String(), refund, func(p *domain.Payment) error {
		if p.Status != domain.PaymentStatusCompleted {
			return apperr.Conflict("this payment is %s and cannot be refunded", p.Status)
		}
		if in.Amount.GreaterThan(p.Kept()) {
			return apperr.InvalidArgument("at most %s can be refunded", p.Kept().StringFixed(2))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if online {
		reply, err := stripe.CreateRefund(ctx, payment.TransactionID, refund.ID.String(), in.Amount, payment.Currency)
		switch {
		case err == nil:
			refund.StripeID, refund.Status, refund.Problem = reply.ID, domain.RefundStatus(reply.State), reply.Problem
		case payments.Refused(err):
			refund.Status, refund.Problem = domain.RefundStatusFailed, err.Error()
			a.undo(ctx, "revert refund", func(ctx context.Context) error {
				_, _, err := a.saveRefund(ctx, tenantID, payment.ID.String(), refund, nil)
				return err
			})
			return nil, err
		default: // Stripe may have made it, so it stays pending until the comparison finds out
			a.log.New(ctx).Error("Stripe did not confirm a refund", "payment", payment.ID.String(), "refund", refund.ID.String(), "error", err)
		}
		// A refund that is made must not be lost because the caller went away
		if payment, _, err = a.saveRefund(context.WithoutCancel(ctx), tenantID, payment.ID.String(), refund, nil); err != nil {
			return nil, err
		}
	}
	if err := a.settleInvoice(context.WithoutCancel(ctx), tenantID, payment.InvoiceID, true); err != nil {
		return nil, err
	}
	a.record(r, "payment", "refunded", payment.ID, payment.PaymentNumber, in.Amount.StringFixed(2), payment.Currency+":", in.Reason)
	return a.paymentView(ctx, payment)
}

// paymentAt returns the payment that an object at Stripe belongs to, or nil if it was not
// made by this system. A payment that Stripe did not announce yet is completed first.
func (a *API) paymentAt(ctx context.Context, intent string, owner payments.Owner) (*domain.Payment, error) {
	if intent == "" {
		return nil, nil
	}
	payment, err := a.payments.FindOne(ctx, a.stripeTenant, bson.M{"transactionId": intent, "provider": "stripe"})
	if !apperr.Is(err, apperr.CodeNotFound) {
		return payment, err
	}
	if owner.PaymentID == "" || owner.TenantID != a.stripeTenant {
		return nil, nil
	}
	payment, err = a.payments.Get(ctx, a.stripeTenant, owner.PaymentID)
	if apperr.Is(err, apperr.CodeNotFound) || err == nil && payment.ProviderID == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := a.refreshPayment(ctx, payment); err != nil {
		return nil, err
	}
	payment, err = a.payments.FindOne(ctx, a.stripeTenant, bson.M{"transactionId": intent})
	if apperr.Is(err, apperr.CodeNotFound) {
		return nil, nil
	}
	return payment, err
}

// applyRefund notes the state of a refund at Stripe, also of one made in the Dashboard.
func (a *API) applyRefund(ctx context.Context, from *payments.Refund) error {
	payment, err := a.paymentAt(ctx, from.PaymentIntent, from.Owner)
	if err != nil || payment == nil {
		return err
	}
	refund := domain.PaymentRefund{ID: uuid.New(), StripeID: from.ID, Amount: from.Amount, Reason: "Refunded in Stripe", Status: domain.RefundStatus(from.State), Problem: from.Problem, CreatedAt: from.CreatedAt}
	if id, err := uuid.Parse(from.RefundID); err == nil {
		refund.ID = id
	}
	known := slices.ContainsFunc(payment.Refunds, func(r domain.PaymentRefund) bool { return r.ID == refund.ID || r.StripeID == refund.StripeID })
	payment, changed, err := a.saveRefund(ctx, a.stripeTenant, payment.ID.String(), refund, nil)
	if err != nil {
		return err
	}
	// Also if nothing changed, in case this failed before
	if err := a.settleInvoice(ctx, a.stripeTenant, payment.InvoiceID, true); err != nil {
		return err
	}
	detail := refund.Amount.StringFixed(2) + " " + payment.Currency
	switch {
	case changed && refund.Status == domain.RefundStatusFailed:
		a.recordAs(ctx, payment.TenantID, uuid.Nil, stripeName, "payment", "refund_failed", payment.ID, payment.PaymentNumber, detail)
	case changed && !known:
		a.recordAs(ctx, payment.TenantID, uuid.Nil, stripeName, "payment", "refunded", payment.ID, payment.PaymentNumber, detail)
	}
	return nil
}

// resolveRefund finds out about a refund that is still pending here.
func (a *API) resolveRefund(ctx context.Context, payment *domain.Payment, refund domain.PaymentRefund) error {
	if refund.StripeID != "" {
		reply, err := a.stripe.GetRefund(ctx, refund.StripeID)
		if err != nil {
			return err
		}
		return a.applyRefund(ctx, reply)
	}
	// Stripe did not answer when it was asked for. Look before asking again.
	list, err := a.stripe.RefundsOf(ctx, payment.TransactionID)
	if err != nil {
		return err
	}
	for _, made := range list {
		if made.RefundID == refund.ID.String() {
			return a.applyRefund(ctx, &made)
		}
	}
	reply, err := a.stripe.CreateRefund(ctx, payment.TransactionID, refund.ID.String(), refund.Amount, payment.Currency)
	if err != nil {
		if !payments.Refused(err) {
			return err
		}
		reply = &payments.Refund{RefundID: refund.ID.String(), State: payments.RefundFailed, Problem: err.Error()}
	}
	reply.PaymentIntent = payment.TransactionID // it is not in the reply in full
	return a.applyRefund(ctx, reply)
}

// applyDispute notes the state of a dispute. The invoice stays paid until it is lost.
func (a *API) applyDispute(ctx context.Context, from *payments.Dispute) error {
	payment, err := a.paymentAt(ctx, from.PaymentIntent, from.Owner)
	if err != nil || payment == nil {
		return err
	}
	before, err := a.disputes.FindOne(ctx, a.stripeTenant, bson.M{"stripeId": from.ID})
	if err != nil && !apperr.Is(err, apperr.CodeNotFound) {
		return err
	}
	dispute, err := a.disputes.Save(ctx, a.stripeTenant, bson.M{"stripeId": from.ID}, bson.M{
		"paymentId": payment.ID, "invoiceId": payment.InvoiceID, "clientId": payment.ClientID, "amount": from.Amount, "currency": from.Currency,
		"fee": from.Fee, "feeCurrency": from.FeeCurrency, "reason": from.Reason, "status": from.Status, "replyBy": from.ReplyBy, "createdAt": from.CreatedAt, "updatedAt": now(), "applied": false,
	}, bson.M{"_id": uuid.New()})
	if err != nil {
		return err
	}
	if err := a.sumDisputes(ctx, payment.ID.String()); err != nil {
		return err
	}
	if err := a.settleInvoice(ctx, a.stripeTenant, payment.InvoiceID, true); err != nil {
		return err
	}
	// Until this is noted, the hourly comparison repeats the steps above
	if _, err := a.disputes.UpdateWhere(ctx, a.stripeTenant, bson.M{"_id": dispute.ID, "status": dispute.Status}, bson.M{"$set": bson.M{"applied": true}}); err != nil && !apperr.Is(err, apperr.CodeConflict) {
		return err
	}
	if before == nil || before.Status != dispute.Status {
		action := "disputed"
		if slices.Contains(domain.DisputeClosed, dispute.Status) {
			action = "dispute_closed"
		}
		a.recordAs(ctx, payment.TenantID, uuid.Nil, stripeName, "payment", action, payment.ID, payment.PaymentNumber, strings.ReplaceAll(dispute.Status, "_", " "))
	}
	return nil
}

// sumDisputes notes on a payment what its disputes took back.
func (a *API) sumDisputes(ctx context.Context, paymentID string) error {
	var err error
	for range maxRetries {
		var payment *domain.Payment
		if payment, err = a.payments.Get(ctx, a.stripeTenant, paymentID); err != nil {
			return err
		}
		var all []domain.Dispute
		if all, err = a.disputes.Find(ctx, a.stripeTenant, bson.M{"paymentId": payment.ID}); err != nil {
			return err
		}
		lost, status := decimal.Zero, ""
		for _, one := range all {
			if one.Lost() {
				lost = lost.Add(one.Amount)
			}
			status = one.Status
		}
		// Someone who read the disputes earlier must not overwrite a newer sum
		unchanged := bson.M{"_id": payment.ID, "disputeVersion": payment.DisputeVersion}
		if payment.DisputeVersion == 0 {
			unchanged["disputeVersion"] = nil
		}
		_, err = a.payments.UpdateWhere(ctx, a.stripeTenant, unchanged,
			bson.M{"$set": bson.M{"lostAmount": lost, "disputeStatus": status, "updatedAt": now()}, "$inc": bson.M{"disputeVersion": 1}})
		if !apperr.Is(err, apperr.CodeConflict) {
			return err
		}
	}
	return err
}

type disputeView struct {
	domain.Dispute
	PaymentNumber string `json:"paymentNumber"`
	InvoiceNumber string `json:"invoiceNumber"`
	ClientName    string `json:"clientName"`
	NeedsReply    bool   `json:"needsReply"`
	StripeURL     string `json:"stripeUrl"`
}

func (a *API) listDisputes(r *httpapi.Request) (interface{}, error) {
	filter := bson.M{}
	if r.Query("open") == "true" {
		filter["status"] = bson.M{"$nin": domain.DisputeClosed}
	}
	page, err := a.disputes.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{"createdAt": "createdAt", "replyBy": "replyBy", "amount": "amount"}))
	if err != nil {
		return nil, err
	}
	ids := func(get func(domain.Dispute) uuid.UUID) []uuid.UUID { return mapSlice(page.Data, get) }
	clients, err := a.clientNames(r.Context(), r.TenantID(), ids(func(d domain.Dispute) uuid.UUID { return d.ClientID }))
	if err != nil {
		return nil, err
	}
	invoices, err := names(r.Context(), a.invoices, r.TenantID(), ids(func(d domain.Dispute) uuid.UUID { return d.InvoiceID }), func(i domain.Invoice) (uuid.UUID, string) { return i.ID, i.InvoiceNumber })
	if err != nil {
		return nil, err
	}
	found, err := a.payments.Find(r.Context(), r.TenantID(), bson.M{"_id": bson.M{"$in": ids(func(d domain.Dispute) uuid.UUID { return d.PaymentID })}})
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]domain.Payment{}
	for _, payment := range found {
		byID[payment.ID] = payment
	}
	return convertPage(page, func(d domain.Dispute) disputeView {
		view := disputeView{Dispute: d, PaymentNumber: byID[d.PaymentID].PaymentNumber, InvoiceNumber: invoices[d.InvoiceID], ClientName: clients[d.ClientID],
			NeedsReply: slices.Contains(domain.DisputeNeedsReply, d.Status)}
		if stripe := a.stripeFor(r.TenantID()); stripe != nil {
			view.StripeURL = stripe.DashboardURL(byID[d.PaymentID].TransactionID)
		}
		return view
	}), nil
}

// paymentNotifications point out disputes that need an answer, refunds that did not
// arrive and messages of Stripe that could not be handled.
func (a *API) paymentNotifications(ctx context.Context, tenantID string) ([]Notification, error) {
	result := []Notification{}
	disputes, err := a.disputes.Find(ctx, tenantID, bson.M{"status": bson.M{"$in": domain.DisputeNeedsReply}})
	if err != nil {
		return nil, err
	}
	for _, d := range disputes {
		message := d.Amount.StringFixed(2) + " " + d.Currency
		if d.ReplyBy != nil {
			message = "Reply in Stripe by " + d.ReplyBy.Format(time.DateOnly)
		}
		result = append(result, Notification{ID: "dispute-" + d.Status + "-" + d.ID.String(), Type: "error", Title: "A client disputes a payment", Message: message, URL: "/payments/" + d.PaymentID.String(), Timestamp: d.CreatedAt})
	}
	month := now().AddDate(0, -1, 0)
	failed, err := a.payments.Find(ctx, tenantID, bson.M{"updatedAt": bson.M{"$gte": month}, "refunds": bson.M{"$elemMatch": bson.M{"status": domain.RefundStatusFailed, "stripeId": bson.M{"$ne": ""}, "createdAt": bson.M{"$gte": month}}}})
	if err != nil {
		return nil, err
	}
	for _, p := range failed {
		for _, refund := range p.Refunds {
			if refund.Status == domain.RefundStatusFailed && refund.StripeID != "" && refund.CreatedAt.After(month) {
				result = append(result, Notification{ID: "refund-" + refund.ID.String(), Type: "error", Title: "The refund of " + p.PaymentNumber + " failed",
					Message: refund.Amount.StringFixed(2) + " " + p.Currency + " did not reach the client", URL: "/payments/" + p.ID.String(), Timestamp: p.UpdatedAt.Truncate(time.Second)})
			}
		}
	}
	broken, err := a.stripeEvents.Find(ctx, tenantID, bson.M{"status": eventFailed})
	if err != nil {
		return nil, err
	}
	if len(broken) > 0 {
		last := broken[len(broken)-1]
		result = append(result, Notification{ID: "stripe-" + last.ID, Type: "warning", Title: "Messages from Stripe could not be handled", Message: last.Error, URL: "/settings", Timestamp: last.CreatedAt})
	}
	return result, nil
}
