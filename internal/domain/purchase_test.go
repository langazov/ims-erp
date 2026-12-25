package domain

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func amount(text string) decimal.Decimal { return decimal.RequireFromString(text) }

func testBill() *Bill {
	return &Bill{Type: InvoiceTypeStandard, Status: BillStatusReceived, Number: " a 1", Currency: "EUR", IssueDate: time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC),
		TaxTotal: amount("20"), VATBreakdown: []VATSubtotal{{Category: VATStandard, Rate: amount("20"), Taxable: amount("100"), Tax: amount("20")},
			{Category: VATExempt, Taxable: amount("7")}, {Category: VATReverseCharge, Taxable: amount("50")}}}
}

func approval(period string) Approval {
	return Approval{VATPeriod: period, VATCredit: VATCreditFull, LocalCurrency: "EUR", By: "a@example.com", At: time.Now()}
}

func TestSupplierKey(t *testing.T) {
	assert.Equal(t, "vat:BG1", SupplierKey("BG1", "2", "BG", "A"))
	assert.Equal(t, "registration:BG:2A", SupplierKey("", "2a", "BG", "A"))
	assert.Equal(t, "name:a b", SupplierKey("", "", "BG", " A  b "))
}

func TestBillNumberKey(t *testing.T) {
	b := testBill()
	b.SetNumberKey()
	assert.Equal(t, "standard:A1:2026", b.NumberKey)
}

func TestBillSteps(t *testing.T) {
	b := testBill()
	assert.ErrorIs(t, b.Pay(time.Now(), ""), ErrBillStatus)
	assert.ErrorIs(t, b.Reopen(), ErrBillStatus)
	for _, period := range []string{"", "2026", "2026-13", "2026-02", "2027-04"} {
		assert.Error(t, b.Approve(approval(period)), period)
	}
	noCredit := approval("2026-03")
	noCredit.VATCredit = "all"
	assert.Error(t, b.Approve(noCredit))
	foreign := approval("2026-03")
	foreign.LocalCurrency = "PLN"
	assert.ErrorContains(t, b.Approve(foreign), "PLN")

	require.NoError(t, b.Approve(approval("2027-03")))
	assert.ErrorIs(t, b.Approve(approval("2026-03")), ErrBillStatus)
	require.NoError(t, b.Pay(time.Now(), "bank"))
	assert.ErrorIs(t, b.Reject("no"), ErrBillStatus)
	require.NoError(t, b.Reopen())
	assert.Equal(t, BillStatusApproved, b.Status)
	assert.Nil(t, b.PaidDate)
	require.NoError(t, b.Reject("wrong price"))
	assert.Empty(t, b.VATPeriod, "a rejected bill leaves the ledger")
	require.NoError(t, b.Reopen())
	assert.Equal(t, BillStatusReceived, b.Status)
	assert.Empty(t, b.RejectReason)
}

func TestBillLedger(t *testing.T) {
	b := testBill()
	require.NoError(t, b.Approve(approval("2026-03")))
	row := b.Ledger()
	assert.Equal(t, "100 20 7 50", row.FullBase.String()+" "+row.FullVAT.String()+" "+row.NoCreditBase.String()+" "+row.SelfAssessed.String())
	b.VATCredit = VATCreditPartial
	row = b.Ledger()
	assert.Equal(t, "100 20 0", row.PartialBase.String()+" "+row.PartialVAT.String()+" "+row.FullVAT.String())
	b.VATCredit = VATCreditNone
	row = b.Ledger()
	assert.Equal(t, "107 20", row.NoCreditBase.String()+" "+row.NoCreditVAT.String())

	b.Type, b.ExchangeRate, b.VATCredit = InvoiceTypeCreditNote, amount("0.5"), VATCreditFull
	row = b.Ledger()
	assert.Equal(t, "-50 -10", row.FullBase.String()+" "+row.FullVAT.String(), "a credit note in another currency")
	b.TaxCurrency, b.TaxTotalLocal = "EUR", amount("9.99")
	assert.Equal(t, "-9.99", b.Ledger().FullVAT.String(), "the VAT that the supplier declared")
	assert.True(t, row.Add(row).FullVAT.Equal(amount("-20")))
}

func TestBillWarnings(t *testing.T) {
	b := testBill()
	assert.Empty(t, b.Warnings("X"))
	b.IBAN = "A"
	assert.Empty(t, b.Warnings("A"))
	assert.Contains(t, b.Warnings("")[0], "first bill")
	assert.Contains(t, b.Warnings("B")[0], "changed from B to A")
	b.Payee, b.Problems = "Bank", []string{"Wrong sum"}
	assert.Len(t, b.Warnings("A"), 2)
}
