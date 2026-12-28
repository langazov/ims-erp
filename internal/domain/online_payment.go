package domain

import (
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// RefundStatus tells whether returned money has arrived.
type RefundStatus string

const (
	RefundStatusPending   RefundStatus = "pending"
	RefundStatusSucceeded RefundStatus = "succeeded"
	RefundStatusFailed    RefundStatus = "failed"
)

// PaymentRefund is money returned from a payment. A pending one already counts as
// returned, so that it cannot be returned twice; a failed one does not.
type PaymentRefund struct {
	ID        uuid.UUID       `json:"id" bson:"id"`
	StripeID  string          `json:"-" bson:"stripeId"`
	Amount    decimal.Decimal `json:"amount" bson:"amount"`
	Reason    string          `json:"reason" bson:"reason"`
	Status    RefundStatus    `json:"status" bson:"status"`
	Problem   string          `json:"problem" bson:"problem"` // why it failed
	CreatedAt time.Time       `json:"createdAt" bson:"createdAt"`
}

// Kept is what is left of a payment after refunds and lost disputes.
func (p *Payment) Kept() decimal.Decimal {
	return p.Amount.Sub(p.RefundedAmount).Sub(p.LostAmount)
}

// SetRefund adds a refund or updates the one with the same ID or Stripe ID, and works out
// what is refunded. It reports whether anything changed.
func (p *Payment) SetRefund(r PaymentRefund) bool {
	index := slices.IndexFunc(p.Refunds, func(known PaymentRefund) bool {
		return known.ID == r.ID || r.StripeID != "" && known.StripeID == r.StripeID
	})
	counts := r.Status != RefundStatusFailed
	if index < 0 {
		// The total may be more than the list, as older refunds are only in the total
		if counts {
			p.RefundedAmount = p.RefundedAmount.Add(r.Amount)
		}
		p.Refunds = append(slices.Clone(p.Refunds), r)
	} else {
		known := p.Refunds[index]
		updated := known
		updated.StripeID, updated.Status, updated.Problem = r.StripeID, r.Status, r.Problem
		if updated == known {
			return false
		}
		if counted := known.Status != RefundStatusFailed; counted && !counts {
			p.RefundedAmount = p.RefundedAmount.Sub(known.Amount)
		} else if !counted && counts {
			p.RefundedAmount = p.RefundedAmount.Add(known.Amount)
		}
		p.Refunds = slices.Clone(p.Refunds)
		p.Refunds[index] = updated
	}
	if p.Status == PaymentStatusCompleted || p.Status == PaymentStatusRefunded {
		p.Status = PaymentStatusCompleted
		if !p.RefundedAmount.LessThan(p.Amount) {
			p.Status = PaymentStatusRefunded
		}
	}
	return true
}

// Dispute is a payment that the client challenged at their bank.
type Dispute struct {
	ID          uuid.UUID       `json:"id" bson:"_id"`
	TenantID    uuid.UUID       `json:"-" bson:"tenantId"`
	StripeID    string          `json:"stripeId" bson:"stripeId"`
	PaymentID   uuid.UUID       `json:"paymentId" bson:"paymentId"`
	InvoiceID   uuid.UUID       `json:"invoiceId" bson:"invoiceId"`
	ClientID    uuid.UUID       `json:"clientId" bson:"clientId"`
	Amount      decimal.Decimal `json:"amount" bson:"amount"`
	Currency    string          `json:"currency" bson:"currency"`
	Fee         decimal.Decimal `json:"fee" bson:"fee"`
	FeeCurrency string          `json:"feeCurrency" bson:"feeCurrency"`
	Reason      string          `json:"reason" bson:"reason"`
	Status      string          `json:"status" bson:"status"` // as Stripe names it
	ReplyBy     *time.Time      `json:"replyBy" bson:"replyBy"`
	Applied     bool            `json:"-" bson:"applied"` // the payment and the invoice show this status
	CreatedAt   time.Time       `json:"createdAt" bson:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt" bson:"updatedAt"`
}

// Dispute statuses that need an answer from the company, and those that are final.
var (
	DisputeNeedsReply = []string{"needs_response", "warning_needs_response", "appeal_needs_response"}
	DisputeClosed     = []string{"won", "lost", "prevented", "warning_closed"}
)

// Lost reports whether the money is gone. It also is while a lost dispute is appealed.
func (d *Dispute) Lost() bool { return d.Status == "lost" || strings.HasPrefix(d.Status, "appeal_") }

// Payout is a transfer from the Stripe balance to the bank account.
type Payout struct {
	ID         uuid.UUID       `json:"id" bson:"_id"`
	TenantID   uuid.UUID       `json:"-" bson:"tenantId"`
	StripeID   string          `json:"stripeId" bson:"stripeId"`
	Amount     decimal.Decimal `json:"amount" bson:"amount"`
	Currency   string          `json:"currency" bson:"currency"`
	Status     string          `json:"status" bson:"status"` // as Stripe names it
	Automatic  bool            `json:"automatic" bson:"automatic"`
	Problem    string          `json:"problem" bson:"problem"`
	ArrivesAt  time.Time       `json:"arrivesAt" bson:"arrivesAt"`
	Itemized   bool            `json:"itemized" bson:"itemized"` // the amounts below are known
	Payments   decimal.Decimal `json:"payments" bson:"payments"`
	Refunds    decimal.Decimal `json:"refunds" bson:"refunds"`
	Disputes   decimal.Decimal `json:"disputes" bson:"disputes"`
	Fees       decimal.Decimal `json:"fees" bson:"fees"`
	Other      decimal.Decimal `json:"other" bson:"other"`
	Difference decimal.Decimal `json:"difference" bson:"difference"` // what its lines do not explain
	BankLineID *uuid.UUID      `json:"bankLineId" bson:"bankLineId"` // the transaction on the bank account
	CreatedAt  time.Time       `json:"createdAt" bson:"createdAt"`
	UpdatedAt  time.Time       `json:"updatedAt" bson:"updatedAt"`
}

// PayoutLine is one part of a payout. Net is Amount less Fee.
type PayoutLine struct {
	ID          string          `json:"id" bson:"_id"` // of Stripe
	TenantID    uuid.UUID       `json:"-" bson:"tenantId"`
	PayoutID    uuid.UUID       `json:"-" bson:"payoutId"`
	PaymentID   *uuid.UUID      `json:"paymentId" bson:"paymentId"` // nil if it is not for a payment of this system
	Kind        string          `json:"kind" bson:"kind"`           // payment, refund, dispute, fee or other
	Description string          `json:"description" bson:"description"`
	Amount      decimal.Decimal `json:"amount" bson:"amount"`
	Fee         decimal.Decimal `json:"fee" bson:"fee"`
	Net         decimal.Decimal `json:"net" bson:"net"`
	Currency    string          `json:"currency" bson:"currency"`
	CreatedAt   time.Time       `json:"createdAt" bson:"createdAt"`
}

// Itemize adds up the lines of the payout.
func (p *Payout) Itemize(lines []PayoutLine) {
	p.Payments, p.Refunds, p.Disputes, p.Fees, p.Other = decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero
	sum := decimal.Zero
	for _, line := range lines {
		sum = sum.Add(line.Net)
		p.Fees = p.Fees.Add(line.Fee)
		switch line.Kind {
		case "payment":
			p.Payments = p.Payments.Add(line.Amount)
		case "refund":
			p.Refunds = p.Refunds.Add(line.Amount)
		case "dispute":
			p.Disputes = p.Disputes.Add(line.Amount)
		case "fee": // a fee of its own is a negative amount
			p.Fees = p.Fees.Sub(line.Amount)
		default:
			p.Other = p.Other.Add(line.Amount)
		}
	}
	p.Itemized, p.Difference = true, p.Amount.Sub(sum)
}
