package api

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/payments"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

var latestOnly = repository.ListOptions{PageSize: 1}

// applyPayout notes a payout and, once Stripe has finished it, what it consists of.
func (a *API) applyPayout(ctx context.Context, from *payments.Payout) error {
	payout, err := a.payouts.Save(ctx, a.stripeTenant, bson.M{"stripeId": from.ID}, bson.M{
		"amount": from.Amount, "currency": from.Currency, "status": from.Status, "automatic": from.Automatic, "problem": from.Problem,
		"arrivesAt": from.ArrivesAt, "createdAt": from.CreatedAt, "updatedAt": now(),
	}, bson.M{"_id": uuid.New(), "itemized": false})
	if err != nil || payout.Itemized || !from.Reconciled {
		return err
	}
	parts, err := a.stripe.PayoutLines(ctx, from.ID)
	if err != nil {
		return err
	}
	intents := bson.A{}
	for _, part := range parts {
		if part.PaymentIntent != "" {
			intents = append(intents, part.PaymentIntent)
		}
	}
	known, err := a.payments.Find(ctx, a.stripeTenant, bson.M{"provider": "stripe", "transactionId": bson.M{"$in": intents}})
	if err != nil {
		return err
	}
	byIntent := map[string]uuid.UUID{}
	for _, payment := range known {
		byIntent[payment.TransactionID] = payment.ID
	}
	lines, paid := []domain.PayoutLine{}, bson.A{}
	for _, part := range parts {
		line := domain.PayoutLine{ID: part.ID, TenantID: payout.TenantID, PayoutID: payout.ID, Kind: string(part.Kind), Description: part.Description,
			Amount: part.Amount, Fee: part.Fee, Net: part.Net, Currency: part.Currency, CreatedAt: part.CreatedAt}
		if id, ok := byIntent[part.PaymentIntent]; ok {
			line.PaymentID = &id
			if part.Kind == payments.LinePayment {
				paid = append(paid, id)
			}
		}
		if err := a.payoutLines.Insert(ctx, &line); err != nil && !apperr.Is(err, apperr.CodeAlreadyExists) {
			return err
		}
		lines = append(lines, line)
	}
	if _, err := a.payments.UpdateMany(ctx, a.stripeTenant, bson.M{"_id": bson.M{"$in": paid}}, bson.M{"$set": bson.M{"payoutId": payout.ID}}); err != nil {
		return err
	}
	payout.Itemize(lines)
	_, err = a.payouts.UpdateWhere(ctx, a.stripeTenant, bson.M{"_id": payout.ID}, bson.M{"$set": bson.M{"itemized": true, "payments": payout.Payments, "refunds": payout.Refunds,
		"disputes": payout.Disputes, "fees": payout.Fees, "other": payout.Other, "difference": payout.Difference}})
	return err
}

func (a *API) syncPayouts(ctx context.Context, since time.Time) error {
	recent, err := a.stripe.PayoutsSince(ctx, since)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	problem := each(ctx, recent, func(p *payments.Payout) error { seen[p.ID] = true; return a.applyPayout(ctx, p) })
	unfinished, err := a.payouts.Find(ctx, a.stripeTenant, bson.M{"createdAt": bson.M{"$gte": now().Add(-payoutWait)},
		"$or": []bson.M{{"status": bson.M{"$in": bson.A{"pending", "in_transit"}}}, {"automatic": true, "itemized": false}}})
	if err != nil {
		return errors.Join(problem, err)
	}
	return errors.Join(problem, each(ctx, unfinished, func(p *domain.Payout) error {
		if seen[p.StripeID] {
			return nil
		}
		current, err := a.stripe.GetPayout(ctx, p.StripeID)
		if err != nil {
			return err
		}
		return a.applyPayout(ctx, current)
	}))
}

func (a *API) listPayouts(r *httpapi.Request) (interface{}, error) {
	filter := bson.M{}
	if err := dateRange(r, filter, "arrivesAt"); err != nil {
		return nil, err
	}
	return a.payouts.List(r.Context(), r.TenantID(), filter, repository.ListOptions{Page: r.QueryInt("page", 1), PageSize: r.QueryInt("pageSize", 20), SortBy: "arrivesAt"})
}

type payoutLineView struct {
	domain.PayoutLine
	PaymentNumber string `json:"paymentNumber"`
}

func (a *API) getPayout(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	payout, err := a.payouts.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	lines, err := a.payoutLines.Find(r.Context(), r.TenantID(), bson.M{"payoutId": payout.ID})
	if err != nil {
		return nil, err
	}
	ids := []uuid.UUID{}
	for _, line := range lines {
		if line.PaymentID != nil {
			ids = append(ids, *line.PaymentID)
		}
	}
	numbers, err := names(r.Context(), a.payments, r.TenantID(), ids, func(p domain.Payment) (uuid.UUID, string) { return p.ID, p.PaymentNumber })
	if err != nil {
		return nil, err
	}
	return struct {
		domain.Payout
		Lines []payoutLineView `json:"lines"`
	}{*payout, mapSlice(lines, func(line domain.PayoutLine) payoutLineView {
		view := payoutLineView{PayoutLine: line}
		if line.PaymentID != nil {
			view.PaymentNumber = numbers[*line.PaymentID]
		}
		return view
	})}, nil
}

type monthlyFee struct {
	Month    string          `json:"month"` // e.g. 2026-01
	Currency string          `json:"currency"`
	Total    decimal.Decimal `json:"total"`
}

// stripeFees adds up the fees of each month, to compare with the invoice of Stripe. They
// belong to the month of the transaction, and are known once it is paid out.
func (a *API) stripeFees(r *httpapi.Request) (interface{}, error) {
	var rows []struct {
		Key struct {
			Month    string `bson:"month"`
			Currency string `bson:"currency"`
		} `bson:"_id"`
		Total decimal.Decimal `bson:"total"`
	}
	fee := bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$kind", string(payments.LineFee)}}, bson.M{"$subtract": bson.A{"$fee", "$amount"}}, "$fee"}}
	err := a.payoutLines.Aggregate(r.Context(), r.TenantID(), []bson.M{
		{"$match": bson.M{"createdAt": bson.M{"$gte": time.Date(today().Year(), today().Month()-11, 1, 0, 0, 0, 0, time.UTC)}}},
		{"$group": bson.M{"_id": bson.M{"month": bson.M{"$dateToString": bson.M{"date": "$createdAt", "format": "%Y-%m"}}, "currency": "$currency"}, "total": bson.M{"$sum": fee}}},
		{"$sort": bson.D{{Key: "_id.month", Value: -1}, {Key: "_id.currency", Value: 1}}},
	}, &rows)
	if err != nil {
		return nil, err
	}
	result := []monthlyFee{}
	for _, row := range rows {
		result = append(result, monthlyFee{row.Key.Month, row.Key.Currency, row.Total})
	}
	return result, nil
}
