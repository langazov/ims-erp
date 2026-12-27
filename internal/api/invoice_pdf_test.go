package api

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/lang"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func printedInvoice() *domain.Invoice {
	day := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	amount := decimal.RequireFromString
	return &domain.Invoice{
		ID: uuid.New(), InvoiceNumber: "0000000007", Status: domain.InvoiceStatusDraft, Currency: "EUR", IssueDate: day, SupplyDate: &day, DueDate: &day,
		Seller: &domain.InvoiceParty{Name: "Фирма ООД", VATNumber: "BG123456789", IBAN: "BG80BNBG96611020345678"},
		Buyer:  &domain.InvoiceParty{Name: "Müller GmbH", VATNumber: "DE123456789"},
		Lines: []domain.InvoiceLine{{Description: "Consulting", Quantity: amount("2.5"), UnitCode: "HUR", UnitPrice: amount("100"),
			Discount: amount("10"), VATCategory: domain.VATReverseCharge, Total: amount("240")}},
		Subtotal: amount("240"), Total: amount("240"), AmountPaid: amount("40"), AmountDue: amount("200"),
		VATBreakdown: []domain.VATSubtotal{{Category: domain.VATReverseCharge, Reason: domain.VATReverseCharge.Reason(), Taxable: amount("240")}},
	}
}

func TestRenderInvoice_Languages(t *testing.T) {
	tests := map[lang.Language][]string{
		lang.English:   {"Invoice 0000000007", "This invoice is draft.", "Issued 5 December 2026", "2.5 h", "240.00", "Reverse charge", "Фирма ООД", "page 1", "Pay online:", "https://erp.example.com/pay/abc"},
		lang.Bulgarian: {"Фактура 0000000007", "Тази фактура е чернова.", "Дата на издаване: 05.12.2026 г.", "2,5 ч", "240,00", "Обратно начисляване", "Müller GmbH", "страница 1", "Платете онлайн:", "https://erp.example.com/pay/abc"},
	}
	for language, wanted := range tests {
		t.Run(string(language), func(t *testing.T) {
			data, err := renderInvoice(printedInvoice(), "https://erp.example.com/pay/abc", language)
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(string(data), "%PDF-"))
			tool, err := exec.LookPath("pdftotext")
			if err != nil {
				t.Skip("pdftotext is not installed")
			}
			file := filepath.Join(t.TempDir(), "invoice.pdf")
			require.NoError(t, os.WriteFile(file, data, 0o600))
			text, err := exec.Command(tool, "-layout", file, "-").Output()
			require.NoError(t, err)
			for _, part := range wanted {
				assert.Contains(t, string(text), part)
			}
		})
	}
}

func TestInvoiceTexts_AreAllTranslated(t *testing.T) {
	source, err := os.ReadFile("invoice_pdf.go")
	require.NoError(t, err)
	found := regexp.MustCompile(`(?:w\.text\(|\bline\(|labelled\(|total\("B?", |drawParty\(pdf, w, )"([^"]+)"`).FindAllStringSubmatch(string(source), -1)
	require.Greater(t, len(found), 30)
	for _, match := range found {
		assert.Contains(t, bulgarianInvoice, match[1])
	}
	for _, unit := range unitNames {
		assert.Contains(t, bulgarianInvoice, unit)
	}
}
