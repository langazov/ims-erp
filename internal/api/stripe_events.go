package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/payments"
	apperr "github.com/ims-erp/system/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
)

const (
	maxEventAttempts = 10
	maxEventWait     = time.Hour
	eventLease       = 3 * time.Minute     // longer than handling one can take
	stripeEventAge   = 90 * 24 * time.Hour // then they are removed
	firstSync        = 30 * 24 * time.Hour // how far the first comparison looks back
	syncOverlap      = 3 * 24 * time.Hour  // Stripe repeats messages for so long
	payoutWait       = 60 * 24 * time.Hour // for the lines of a payout
	refundWatch      = 45 * 24 * time.Hour // refunds can still fail for so long
	refundGrace      = 2 * time.Minute     // a refund that is just being asked for
	manualSyncTime   = 25 * time.Second    // less than a request may take
)

type eventStatus string

const (
	eventQueued eventStatus = "queued"
	eventDone   eventStatus = "done"
	eventFailed eventStatus = "failed"
)

// StripeEvent is a message from Stripe. Its ID is the one Stripe gave it, so a repeated
// message is stored only once.
type StripeEvent struct {
	ID          string      `json:"id" bson:"_id"`
	TenantID    string      `json:"-" bson:"tenantId"`
	Type        string      `json:"type" bson:"type"`
	ObjectID    string      `json:"objectId" bson:"objectId"`
	Status      eventStatus `json:"status" bson:"status"`
	Attempts    int         `json:"attempts" bson:"attempts"`
	Error       string      `json:"error" bson:"error"`
	NextAttempt time.Time   `json:"-" bson:"nextAttempt"`
	CreatedAt   time.Time   `json:"createdAt" bson:"createdAt"`
}

// StripeSync is the last comparison with Stripe.
type StripeSync struct {
	ID        string    `bson:"_id"`
	TenantID  string    `bson:"tenantId"`
	Complete  time.Time `bson:"complete"` // start of the last one without problems
	LastRun   time.Time `bson:"lastRun"`
	LastError string    `bson:"lastError"`
}

func (a *API) registerStripe(rt *httpapi.Router) {
	path := base + "/payments/stripe"
	rt.Handle("POST "+base+"/payments/webhooks/stripe", httpapi.Public, a.stripeWebhook)
	rt.Handle("GET "+path+"/status", "payment:read", a.stripeStatus)
	rt.Handle("GET "+path+"/disputes", "payment:read", a.listDisputes)
	rt.Handle("GET "+path+"/payouts", "payment:read", a.listPayouts)
	rt.Handle("GET "+path+"/payouts/{id}", "payment:read", a.getPayout)
	rt.Handle("GET "+path+"/fees", "payment:read", a.stripeFees)
	rt.Handle("GET "+path+"/events", auth.PaymentStripe, a.listStripeEvents)
	rt.Handle("POST "+path+"/events/{id}/retry", auth.PaymentStripe, a.retryStripeEvent)
	rt.Handle("POST "+path+"/sync", auth.PaymentStripe, a.syncStripeNow)
}

// stripeWebhook stores a message from Stripe and answers at once, as Stripe wants. The
// message is handled by HandleStripeEvents.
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
	if eventSubject(event.Type) == "" {
		return received, nil
	}
	err = a.stripeEvents.Insert(r.Context(), &StripeEvent{ID: event.ID, TenantID: a.stripeTenant, Type: event.Type, ObjectID: event.ObjectID,
		Status: eventQueued, NextAttempt: now(), CreatedAt: now()})
	if err != nil && !apperr.Is(err, apperr.CodeAlreadyExists) {
		return nil, err
	}
	return received, nil
}

// eventSubject tells what kind of object a message is about, or nothing if it does not matter.
func eventSubject(kind string) string {
	switch {
	case strings.HasPrefix(kind, "checkout.session."):
		return "session"
	case strings.HasPrefix(kind, "refund."), kind == "charge.refund.updated":
		return "refund"
	case strings.HasPrefix(kind, "charge.dispute."):
		return "dispute"
	case strings.HasPrefix(kind, "payout."):
		return "payout"
	}
	return ""
}

// HandleStripeEvents works through the stored messages. It runs in the background.
func (a *API) HandleStripeEvents(ctx context.Context) error {
	if a.stripe == nil {
		return nil
	}
	due := bson.M{"tenantId": a.stripeTenant, "status": eventQueued, "nextAttempt": bson.M{"$lte": now()}}
	list, err := a.stripeEvents.FindInAllTenants(ctx, due, 50)
	if err != nil {
		return err
	}
	for _, event := range list {
		// Take it, so that another copy of the service does not handle it as well
		taken, err := a.stripeEvents.UpdateWhere(ctx, a.stripeTenant, merge(due, bson.M{"_id": event.ID}),
			bson.M{"$set": bson.M{"nextAttempt": now().Add(eventLease)}, "$inc": bson.M{"attempts": 1}})
		if apperr.Is(err, apperr.CodeConflict) {
			continue
		}
		if err != nil {
			return err
		}
		if err := a.finishEvent(ctx, taken, a.handleEvent(ctx, taken)); err != nil {
			return err
		}
	}
	return nil
}

func (a *API) finishEvent(ctx context.Context, event *StripeEvent, problem error) error {
	if ctx.Err() != nil { // the service stops; the message is taken up again after the lease
		return ctx.Err()
	}
	result := bson.M{"status": eventDone, "error": ""}
	if problem != nil {
		a.log.New(ctx).Error("Failed to handle a message from Stripe", "event", event.ID, "type", event.Type, "attempt", event.Attempts, "error", problem)
		result = bson.M{"error": shownError(problem), "nextAttempt": now().Add(min(time.Minute<<(event.Attempts-1), maxEventWait))}
		if payments.Refused(problem) || event.Attempts >= maxEventAttempts {
			result["status"] = eventFailed
		}
	}
	_, err := a.stripeEvents.UpdateWhere(ctx, a.stripeTenant, bson.M{"_id": event.ID}, bson.M{"$set": result})
	return err
}

// shownError is the text of an error that people may see.
func shownError(err error) string {
	var known *apperr.Error
	if errors.As(err, &known) {
		return known.Message
	}
	return "internal error"
}

// handleEvent asks Stripe for the current state of what a message is about and notes it.
func (a *API) handleEvent(ctx context.Context, event *StripeEvent) error {
	switch eventSubject(event.Type) {
	case "session":
		session, err := a.stripe.GetSession(ctx, event.ObjectID)
		if err != nil {
			return err
		}
		if session.PaymentID == "" || session.TenantID != a.stripeTenant {
			return nil // of another program that uses the same Stripe account
		}
		payment, err := a.payments.Get(ctx, a.stripeTenant, session.PaymentID)
		if apperr.Is(err, apperr.CodeNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if payment.ProviderID != "" && payment.ProviderID != session.ID && session.State != payments.SessionPaid {
			return nil // an older page of the same payment
		}
		if err := a.applySession(ctx, payment, session); err != nil {
			return err
		}
		return a.noteFee(ctx, payment.ID.String())
	case "refund":
		refund, err := a.stripe.GetRefund(ctx, event.ObjectID)
		if err != nil {
			return err
		}
		return a.applyRefund(ctx, refund)
	case "dispute":
		dispute, err := a.stripe.GetDispute(ctx, event.ObjectID)
		if err != nil {
			return err
		}
		return a.applyDispute(ctx, dispute)
	case "payout":
		payout, err := a.stripe.GetPayout(ctx, event.ObjectID)
		if err != nil {
			return err
		}
		return a.applyPayout(ctx, payout)
	}
	return nil
}

// noteFee notes what Stripe kept of a payment. It is not known at once for every method.
func (a *API) noteFee(ctx context.Context, paymentID string) error {
	payment, err := a.payments.Get(ctx, a.stripeTenant, paymentID)
	if err != nil || payment.TransactionID == "" || payment.SettlementCurrency != "" {
		return err
	}
	settlement, err := a.stripe.GetSettlement(ctx, payment.TransactionID)
	if err != nil || settlement == nil {
		return err
	}
	_, err = a.payments.UpdateWhere(ctx, a.stripeTenant, bson.M{"_id": payment.ID}, bson.M{"$set": bson.M{
		"fee": settlement.Fee, "netAmount": settlement.Net, "settlementCurrency": settlement.Currency, "exchangeRate": settlement.ExchangeRate}})
	return err
}

// SyncStripe compares open payments and everything recent with Stripe, in case a message
// was lost. It runs every hour. One problem does not stop the rest.
func (a *API) SyncStripe(ctx context.Context) error {
	if a.stripe == nil {
		return nil
	}
	started := now()
	last, err := a.lastSync(ctx)
	if err != nil {
		return err
	}
	since := started.Add(-firstSync)
	if !last.Complete.IsZero() {
		since = last.Complete.Add(-syncOverlap)
	}
	problem := errors.Join(a.syncPayments(ctx, since), a.syncRefunds(ctx, since), a.syncDisputes(ctx, since), a.syncPayouts(ctx, since), a.syncFees(ctx))
	result := bson.M{"lastRun": started, "lastError": ""}
	if problem == nil {
		result["complete"] = started
	} else {
		result["lastError"] = shownError(problem)
	}
	_, err = a.stripeSyncs.Save(context.WithoutCancel(ctx), a.stripeTenant, bson.M{"_id": a.stripeTenant}, result, bson.M{})
	return errors.Join(problem, err)
}

func (a *API) lastSync(ctx context.Context) (*StripeSync, error) {
	last, err := a.stripeSyncs.Get(ctx, a.stripeTenant, a.stripeTenant)
	if apperr.Is(err, apperr.CodeNotFound) {
		return &StripeSync{}, nil
	}
	return last, err
}

// each handles all items and joins their errors.
func each[T any](ctx context.Context, items []T, handle func(*T) error) error {
	var problems []error
	for i := range items {
		if ctx.Err() != nil {
			return errors.Join(append(problems, ctx.Err())...)
		}
		problems = append(problems, handle(&items[i]))
	}
	return errors.Join(problems...)
}

func (a *API) syncPayments(ctx context.Context, since time.Time) error {
	open, err := a.payments.Find(ctx, a.stripeTenant, bson.M{"provider": "stripe", "status": domain.PaymentStatusProcessing})
	if err != nil {
		return err
	}
	problem := each(ctx, open, func(p *domain.Payment) error {
		state, err := a.refreshPayment(ctx, p)
		if err != nil || state != payments.SessionOpen {
			return err
		}
		invoice, err := a.invoices.Get(ctx, a.stripeTenant, p.InvoiceID.String())
		if err != nil || invoice.Status == domain.InvoiceStatusSent && !p.Amount.GreaterThan(invoice.AmountDue) {
			return err
		}
		_, err = a.closeCheckout(ctx, p)
		return err
	})
	// The invoice may not have been updated when the payment arrived
	done, err := a.payments.Find(ctx, a.stripeTenant, bson.M{"provider": "stripe", "updatedAt": bson.M{"$gte": since},
		"status": bson.M{"$in": bson.A{domain.PaymentStatusCompleted, domain.PaymentStatusRefunded}}})
	if err != nil {
		return errors.Join(problem, err)
	}
	return errors.Join(problem, each(ctx, done, func(p *domain.Payment) error { return a.settleInvoice(ctx, a.stripeTenant, p.InvoiceID, true) }))
}

func (a *API) syncRefunds(ctx context.Context, since time.Time) error {
	waiting, err := a.payments.Find(ctx, a.stripeTenant, bson.M{"provider": "stripe", "refunds.status": domain.RefundStatusPending})
	if err != nil {
		return err
	}
	problem := each(ctx, waiting, func(p *domain.Payment) error {
		return each(ctx, p.Refunds, func(r *domain.PaymentRefund) error {
			if r.Status != domain.RefundStatusPending || r.CreatedAt.After(now().Add(-refundGrace)) {
				return nil
			}
			return a.resolveRefund(ctx, p, *r)
		})
	})
	// A bank can send a refund back weeks after it succeeded
	if watched := now().Add(-refundWatch); watched.Before(since) {
		since = watched
	}
	recent, err := a.stripe.RefundsSince(ctx, since)
	if err != nil {
		return errors.Join(problem, err)
	}
	return errors.Join(problem, each(ctx, recent, func(r *payments.Refund) error { return a.applyRefund(ctx, r) }))
}

func (a *API) syncDisputes(ctx context.Context, since time.Time) error {
	recent, err := a.stripe.DisputesSince(ctx, since)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	problem := each(ctx, recent, func(d *payments.Dispute) error { seen[d.ID] = true; return a.applyDispute(ctx, d) })
	open, err := a.disputes.Find(ctx, a.stripeTenant, bson.M{"$or": []bson.M{{"status": bson.M{"$nin": domain.DisputeClosed}}, {"applied": false}}})
	if err != nil {
		return errors.Join(problem, err)
	}
	return errors.Join(problem, each(ctx, open, func(d *domain.Dispute) error {
		if seen[d.StripeID] {
			return nil
		}
		current, err := a.stripe.GetDispute(ctx, d.StripeID)
		if err != nil {
			return err
		}
		return a.applyDispute(ctx, current)
	}))
}

// syncFees looks for fees that were not known when the payment arrived.
func (a *API) syncFees(ctx context.Context) error {
	missing, err := a.payments.Find(ctx, a.stripeTenant, bson.M{"provider": "stripe", "settlementCurrency": bson.M{"$in": bson.A{nil, ""}},
		"status": bson.M{"$in": bson.A{domain.PaymentStatusCompleted, domain.PaymentStatusRefunded}}, "processedAt": bson.M{"$gte": now().Add(-firstSync)}})
	if err != nil {
		return err
	}
	return each(ctx, missing, func(p *domain.Payment) error { return a.noteFee(ctx, p.ID.String()) })
}

type stripeStatusView struct {
	Connected     bool       `json:"connected"`
	Live          bool       `json:"live"`
	Webhook       bool       `json:"webhook"` // its secret is set
	LastEventAt   *time.Time `json:"lastEventAt"`
	LastSyncAt    *time.Time `json:"lastSyncAt"`
	LastSyncError string     `json:"lastSyncError"`
	WaitingEvents int64      `json:"waitingEvents"`
	FailedEvents  int64      `json:"failedEvents"`
	OpenDisputes  int64      `json:"openDisputes"`
}

func (a *API) stripeStatus(r *httpapi.Request) (interface{}, error) {
	stripe := a.stripeFor(r.TenantID())
	if stripe == nil {
		return stripeStatusView{}, nil
	}
	ctx, tenantID := r.Context(), r.TenantID()
	view := stripeStatusView{Connected: true, Live: stripe.Live(), Webhook: stripe.HasWebhook()}
	last, err := a.lastSync(ctx)
	if err != nil {
		return nil, err
	}
	if !last.LastRun.IsZero() {
		view.LastSyncAt, view.LastSyncError = &last.LastRun, last.LastError
	}
	events, err := a.stripeEvents.List(ctx, tenantID, bson.M{}, latestOnly)
	if err != nil {
		return nil, err
	}
	if len(events.Data) > 0 {
		view.LastEventAt = &events.Data[0].CreatedAt
	}
	if view.WaitingEvents, err = a.stripeEvents.Count(ctx, tenantID, bson.M{"status": eventQueued}); err != nil {
		return nil, err
	}
	if view.FailedEvents, err = a.stripeEvents.Count(ctx, tenantID, bson.M{"status": eventFailed}); err != nil {
		return nil, err
	}
	view.OpenDisputes, err = a.disputes.Count(ctx, tenantID, bson.M{"status": bson.M{"$nin": domain.DisputeClosed}})
	return view, err
}

func (a *API) listStripeEvents(r *httpapi.Request) (interface{}, error) {
	filter := bson.M{}
	if status := r.Query("status"); status != "" {
		filter["status"] = status
	}
	return a.stripeEvents.List(r.Context(), r.TenantID(), filter, r.ListOptions(nil))
}

func (a *API) retryStripeEvent(r *httpapi.Request) (interface{}, error) {
	event, err := a.stripeEvents.UpdateWhere(r.Context(), r.TenantID(), bson.M{"_id": r.PathValue("id"), "status": eventFailed},
		bson.M{"$set": bson.M{"status": eventQueued, "attempts": 0, "nextAttempt": now()}})
	if err != nil {
		return nil, err
	}
	a.record(r, "payment", "stripe_event_retried", uuid.Nil, event.Type)
	return event, nil
}

// syncStripeNow runs the comparison at once.
func (a *API) syncStripeNow(r *httpapi.Request) (interface{}, error) {
	if _, err := a.needStripe(r.TenantID()); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(r.Context(), manualSyncTime)
	defer cancel()
	if err := a.SyncStripe(ctx); err != nil { // the status tells what went wrong
		a.log.New(ctx).Error("Failed to compare with Stripe", "error", fmt.Sprint(err))
	}
	a.record(r, "payment", "stripe_compared", uuid.Nil, stripeName)
	return a.stripeStatus(r)
}
