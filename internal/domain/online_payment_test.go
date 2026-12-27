package domain

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
)

func TestPayment_SetRefund(t *testing.T) {
	amount := decimal.NewFromInt
	check := func(p *Payment, refunded int64, status PaymentStatus) {
		t.Helper()
		assert.True(t, p.RefundedAmount.Equal(amount(refunded)), p.RefundedAmount.String())
		assert.Equal(t, status, p.Status)
	}
	p := &Payment{Amount: amount(100), Status: PaymentStatusCompleted}
	refund := PaymentRefund{ID: uuid.New(), Amount: amount(40), Status: RefundStatusPending}
	assert.True(t, p.SetRefund(refund))
	check(p, 40, PaymentStatusCompleted)
	assert.False(t, p.SetRefund(refund), "nothing new")
	refund.StripeID, refund.Status = "re_1", RefundStatusSucceeded
	assert.True(t, p.SetRefund(refund))
	check(p, 40, PaymentStatusCompleted)

	assert.True(t, p.SetRefund(PaymentRefund{ID: uuid.New(), StripeID: "re_2", Amount: amount(60), Status: RefundStatusSucceeded}))
	check(p, 100, PaymentStatusRefunded)
	assert.True(t, p.SetRefund(PaymentRefund{ID: uuid.New(), StripeID: "re_1", Status: RefundStatusFailed, Problem: "lost card"}), "found by its Stripe ID")
	check(p, 60, PaymentStatusCompleted)
	assert.Equal(t, "lost card", p.Refunds[0].Problem)
	assert.True(t, p.SetRefund(refund))
	check(p, 100, PaymentStatusRefunded)
	assert.Len(t, p.Refunds, 2)

	assert.True(t, p.SetRefund(PaymentRefund{ID: uuid.New(), StripeID: "re_3", Amount: amount(5), Status: RefundStatusFailed}))
	check(p, 100, PaymentStatusRefunded)
}

func TestPayment_SetRefund_KnownOnlyInTotal(t *testing.T) {
	p := &Payment{Amount: decimal.NewFromInt(100), RefundedAmount: decimal.NewFromInt(30), Status: PaymentStatusCompleted}
	p.SetRefund(PaymentRefund{ID: uuid.New(), StripeID: "re_new", Amount: decimal.NewFromInt(20), Status: RefundStatusSucceeded})
	assert.Equal(t, "50", p.RefundedAmount.String())
	p.LostAmount = decimal.NewFromInt(10)
	assert.Equal(t, "40", p.Kept().String())
}

func TestDispute_Lost(t *testing.T) {
	for status, lost := range map[string]bool{"lost": true, "appeal_needs_response": true, "appeal_under_review": true,
		"won": false, "needs_response": false, "under_review": false, "warning_closed": false, "prevented": false} {
		assert.Equal(t, lost, (&Dispute{Status: status}).Lost(), status)
	}
}

func TestPayout_Itemize(t *testing.T) {
	line := func(kind string, amount, fee int64) PayoutLine {
		return PayoutLine{Kind: kind, Amount: decimal.NewFromInt(amount), Fee: decimal.NewFromInt(fee), Net: decimal.NewFromInt(amount - fee)}
	}
	p := &Payout{Amount: decimal.NewFromInt(90)}
	p.Itemize([]PayoutLine{line("payment", 200, 4), line("refund", -50, 0), line("dispute", -30, 20), line("fee", -1, 0), line("other", -6, 0)})
	for name, got := range map[string][2]decimal.Decimal{
		"payments": {p.Payments, decimal.NewFromInt(200)}, "refunds": {p.Refunds, decimal.NewFromInt(-50)}, "disputes": {p.Disputes, decimal.NewFromInt(-30)},
		"fees": {p.Fees, decimal.NewFromInt(25)}, "other": {p.Other, decimal.NewFromInt(-6)}, "difference": {p.Difference, decimal.NewFromInt(1)}} {
		assert.True(t, got[0].Equal(got[1]), "%s: %s", name, got[0])
	}
	assert.True(t, p.Itemized)
}
