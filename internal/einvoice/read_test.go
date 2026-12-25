package einvoice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func issued(t *testing.T) *domain.Invoice {
	t.Helper()
	invoice, err := domain.NewInvoice(uuid.New(), uuid.New(), uuid.New(), domain.InvoiceTypeStandard, "USD", domain.PaymentTermNet30, time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	number := decimal.RequireFromString
	invoice.AddLine(domain.InvoiceLine{Description: "Болт & гайка", Quantity: number("3"), UnitCode: "KGM", UnitPrice: number("33.335"), Discount: number("1.5"), TaxRate: number("20"), VATCategory: domain.VATStandard})
	invoice.AddLine(domain.InvoiceLine{Description: "Care", Quantity: number("1"), UnitPrice: number("10"), VATCategory: domain.VATExempt, VATReason: "Article 132"})
	invoice.SetInvoiceNumber("INV-1")
	invoice.SetDueDate(invoice.CalculateDueDate())
	invoice.PurchaseOrder, invoice.ExchangeRate = "PO-7", number("0.85")
	invoice.Issue(&domain.InvoiceParty{Name: "Продавач", VATNumber: "BG123456789", RegistrationNumber: "123456789", ElectronicAddress: "9926:BG123456789",
		IBAN: "BG80BNBG96611020345678", BIC: "BNBGBGSD", Address: domain.Address{Street: "1 Vitosha", City: "Sofia", PostalCode: "1000", Country: "BG"}},
		&domain.InvoiceParty{Name: "Käufer", VATNumber: "DE123456789", ElectronicAddress: "9930:DE123456789", Address: domain.Address{Street: "1 Weg", City: "Bonn", Country: "DE"}})
	return invoice
}

func TestReadWhatWeWrite(t *testing.T) {
	invoice := issued(t)
	data, err := UBL(invoice)
	require.NoError(t, err)
	received, err := Read(data)
	require.NoError(t, err)
	bill := received.Bill
	assert.Empty(t, bill.Problems)
	assert.Equal(t, []string{"INV-1", "USD", "PO-7", "BG80BNBG96611020345678", "BNBGBGSD", "INV-1", "EUR"},
		[]string{bill.Number, bill.Currency, bill.PurchaseOrder, bill.IBAN, bill.BIC, bill.Reference, bill.TaxCurrency})
	assert.Equal(t, invoice.IssueDate, bill.IssueDate)
	assert.Equal(t, invoice.DueDate.Format(time.DateOnly), bill.DueDate.Format(time.DateOnly))
	for name, pair := range map[string][2]decimal.Decimal{"total": {invoice.Total, bill.Total}, "VAT": {invoice.TaxTotal, bill.TaxTotal}, "net": {invoice.Subtotal, bill.Subtotal}, "local": {invoice.TaxTotalLocal, bill.TaxTotalLocal}} {
		assert.True(t, pair[0].Equal(pair[1]), "%s: %s, %s", name, pair[0], pair[1])
	}
	assert.Equal(t, invoice.Seller, bill.Seller)
	assert.Equal(t, "9930:DE123456789", received.Buyer.ElectronicAddress)
	assert.Equal(t, "Болт & гайка", bill.Lines[0].Description)
	assert.Equal(t, "Article 132", bill.VATBreakdown[1].Reason)
}

func TestReadFindsProblems(t *testing.T) {
	data, err := UBL(issued(t))
	require.NoError(t, err)
	valid := string(data)
	change := func(from, to string) string {
		require.Contains(t, valid, from)
		return strings.Replace(valid, from, to, 1)
	}
	for problem, document := range map[string]string{
		"amount due is":        change(`<cbc:PayableAmount currencyID="USD">`, `<cbc:PayableAmount currencyID="USD">1`),
		"items add up to":      change(`<cbc:LineExtensionAmount currencyID="USD">`, `<cbc:LineExtensionAmount currencyID="USD">1`),
		"VAT category":         change("<cbc:ID>S</cbc:ID>", "<cbc:ID>Q</cbc:ID>"),
		"valid format":         change("<cbc:CompanyID>BG123456789</cbc:CompanyID>", "<cbc:CompanyID>BG1</cbc:CompanyID>"),
		"follows EN 16931":     change("urn:cen.eu:en16931:2017", "urn:other"),
		"country of the buyer": change("<cbc:IdentificationCode>DE<", "<cbc:IdentificationCode><"),
	} {
		received, err := Read([]byte(document))
		require.NoError(t, err, problem)
		assert.Contains(t, strings.Join(received.Bill.Problems, "\n"), problem)
	}
	for reason, document := range map[string]string{
		"number is missing":      change("<cbc:ID>INV-1</cbc:ID>", "<cbc:ID></cbc:ID>"),
		"not a valid date":       change("<cbc:IssueDate>2026-03-10", "<cbc:IssueDate>10.03.2026"),
		"issue date is missing":  change("<cbc:IssueDate>2026-03-10", "<cbc:IssueDate>"),
		"currency is missing":    change("<cbc:DocumentCurrencyCode>USD", "<cbc:DocumentCurrencyCode>"),
		"is not a valid number":  change(`<cbc:PayableAmount currencyID="USD">`, `<cbc:PayableAmount currencyID="USD">1e999999999 `),
		"UBL invoice or credit ": "<html/>",
	} {
		_, err := Read([]byte(document))
		assert.ErrorContains(t, err, reason)
	}
	for _, document := range []string{"", "%PDF-1.7", valid[:500], `<!DOCTYPE a [<!ENTITY x SYSTEM "file:///etc/passwd">]>` + change("INV-1", "&x;")[len(`<?xml version="1.0" encoding="UTF-8"?>`):]} {
		_, err := Read([]byte(document))
		assert.ErrorIs(t, err, ErrNotUBL)
	}
}

// Set ERP_TEST_EXAMPLES to the UBL examples of the official EN 16931 rules to read them all.
func TestReadOfficialExamples(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(os.Getenv("ERP_TEST_EXAMPLES"), "*.[xX][mM][lL]"))
	if os.Getenv("ERP_TEST_EXAMPLES") == "" {
		t.Skip("set ERP_TEST_EXAMPLES to run this test")
	}
	require.NotEmpty(t, files)
	for _, file := range files {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		received, err := Read(data)
		if err != nil {
			t.Logf("%s: ERROR %v", filepath.Base(file), err)
			continue
		}
		t.Logf("%s: %s %s %s problems %q", filepath.Base(file), received.Bill.Number, received.Bill.Total, received.Bill.Currency, received.Bill.Problems)
	}
}
