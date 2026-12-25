package api

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/go-pdf/fpdf"
	"github.com/ims-erp/system/internal/domain"
	"github.com/shopspring/decimal"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

// renderInvoice draws an invoice as a PDF. The embedded Go fonts cover Latin, Greek
// and Cyrillic, which the built-in PDF fonts do not.
func renderInvoice(invoice *domain.Invoice) ([]byte, error) {
	title := "Invoice "
	if invoice.Type == domain.InvoiceTypeCreditNote {
		title = "Credit note "
	}
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	pdf.AddUTF8FontFromBytes("Go", "B", gobold.TTF)
	pdf.SetTitle(title+invoice.InvoiceNumber, true)
	pdf.SetMargins(18, 18, 18)
	pdf.SetAutoPageBreak(true, 20)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-14)
		pdf.SetFont("Go", "", 8)
		pdf.CellFormat(0, 6, fmt.Sprintf("%s, page %d", invoice.InvoiceNumber, pdf.PageNo()), "", 0, "R", false, 0, "")
	})
	pdf.AddPage()

	line := func(format string, args ...interface{}) {
		pdf.CellFormat(0, 5.5, fmt.Sprintf(format, args...), "", 1, "L", false, 0, "")
	}
	const long = "2 January 2006"
	pdf.SetFont("Go", "B", 20)
	pdf.CellFormat(0, 10, title+invoice.InvoiceNumber, "", 1, "L", false, 0, "")
	pdf.SetFont("Go", "", 10)
	if invoice.Status == domain.InvoiceStatusDraft || invoice.Status == domain.InvoiceStatusCancelled {
		line("This invoice is %s.", invoice.Status)
	}
	line("Issued %s", invoice.IssueDate.Format(long))
	if invoice.SupplyDate != nil {
		line("Supplied %s", invoice.SupplyDate.Format(long))
	}
	if invoice.CorrectsDate != nil {
		line("Corrects invoice %s of %s", invoice.CorrectsNumber, invoice.CorrectsDate.Format(long))
		pdf.MultiCell(0, 5.5, "Reason: "+invoice.CreditReason, "", "L", false)
	} else if invoice.DueDate != nil {
		line("Due %s", invoice.DueDate.Format(long))
	}
	if invoice.PurchaseOrder != "" {
		line("Your order %s", invoice.PurchaseOrder)
	}
	if invoice.BuyerReference != "" {
		line("Your reference %s", invoice.BuyerReference)
	}
	pdf.Ln(6)

	top := pdf.GetY()
	bottom := drawParty(pdf, "Seller", invoice.Seller, 18, top)
	bottom = max(bottom, drawParty(pdf, "Bill to", invoice.Buyer, 108, top))
	pdf.SetXY(18, bottom+8)

	table := func(widths []float64, style string, values ...string) {
		pdf.SetFont("Go", style, 9.5)
		lines := pdf.SplitText(values[0], widths[0]-2)
		if len(lines) == 0 {
			lines = []string{""}
		}
		if _, height := pdf.GetPageSize(); pdf.GetY()+float64(len(lines))*5.5 > height-22 && len(lines) < 40 {
			pdf.AddPage()
		}
		for n, text := range lines {
			pdf.CellFormat(widths[0], 5.5, text, "", 0, "L", false, 0, "")
			for column := 1; column < len(widths); column++ {
				value := ""
				if n == 0 {
					value = values[column]
				}
				pdf.CellFormat(widths[column], 5.5, value, "", 0, "R", false, 0, "")
			}
			pdf.Ln(5.5)
		}
		pdf.SetDrawColor(215, 215, 215)
		left, _, right, _ := pdf.GetMargins()
		width, _ := pdf.GetPageSize()
		pdf.Line(left, pdf.GetY()+1, width-right, pdf.GetY()+1)
		pdf.Ln(2.5)
	}
	items := []float64{74, 24, 28, 18, 30}
	table(items, "B", "Description", "Quantity", "Unit price", "VAT", "Net amount")
	for _, item := range invoice.Lines {
		description := item.Description
		if item.Discount.IsPositive() {
			description += "\nDiscount " + item.Discount.StringFixed(2)
		}
		table(items, "", description, item.Quantity.String()+unitNames[item.UnitCode], price(item.UnitPrice), item.TaxRate.String()+"%", item.Total.StringFixed(2))
	}
	pdf.Ln(3)
	total := func(style, label, value string) {
		pdf.SetFont("Go", style, 10)
		pdf.CellFormat(144, 6.5, label, "", 0, "R", false, 0, "")
		pdf.CellFormat(30, 6.5, value, "", 1, "R", false, 0, "")
	}
	total("", "Total without VAT", invoice.Subtotal.StringFixed(2))
	total("", "VAT", invoice.TaxTotal.StringFixed(2))
	total("B", "Total "+invoice.Currency, invoice.Total.StringFixed(2))
	if invoice.CreditedTotal.IsPositive() {
		total("", "Credited", invoice.CreditedTotal.StringFixed(2))
	}
	if invoice.AmountPaid.IsPositive() {
		total("", "Paid", invoice.AmountPaid.StringFixed(2))
	}
	if invoice.AmountPaid.IsPositive() || invoice.CreditedTotal.IsPositive() {
		total("B", "Amount due", invoice.AmountDue.StringFixed(2))
	}

	if len(invoice.VATBreakdown) > 0 {
		pdf.Ln(5)
		vat := []float64{104, 35, 35}
		table(vat, "B", "VAT rate", "Taxable amount", "VAT amount")
		for _, group := range invoice.VATBreakdown {
			label := group.Rate.String() + "%"
			if group.Reason != "" {
				label += "  " + group.Reason
			}
			table(vat, "", label, group.Taxable.StringFixed(2), group.Tax.StringFixed(2))
		}
	}
	pdf.SetFont("Go", "", 9.5)
	if invoice.TaxCurrency != "" {
		line("VAT in %s: %s (1 %s = %s %s)", invoice.TaxCurrency, invoice.TaxTotalLocal.StringFixed(2), invoice.Currency, invoice.ExchangeRate, invoice.TaxCurrency)
	}
	if invoice.Seller.IBAN != "" && invoice.Type != domain.InvoiceTypeCreditNote {
		pdf.Ln(4)
		line("Pay to IBAN %s  %s", invoice.Seller.IBAN, invoice.Seller.BIC)
	}
	for _, text := range []string{invoice.Terms, invoice.Notes} {
		if text != "" {
			pdf.Ln(5)
			pdf.MultiCell(0, 5.5, text, "", "L", false)
		}
	}
	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, fmt.Errorf("failed to create PDF: %w", err)
	}
	return out.Bytes(), nil
}

// drawParty writes the seller or buyer in a column and returns where it ends.
func drawParty(pdf *fpdf.Fpdf, title string, p *domain.InvoiceParty, x, y float64) float64 {
	pdf.SetXY(x, y)
	pdf.SetFont("Go", "B", 10)
	pdf.CellFormat(84, 6, title, "", 2, "L", false, 0, "")
	pdf.SetFont("Go", "", 10)
	labelled := func(label, value string) string {
		if value == "" {
			return ""
		}
		return label + value
	}
	for _, text := range []string{p.Name, p.Address.Street, strings.TrimSpace(p.Address.PostalCode + " " + p.Address.City), p.Address.State, p.Address.Country,
		labelled("VAT number ", p.VATNumber), labelled("Registration number ", p.RegistrationNumber), p.Email} {
		if text != "" {
			pdf.SetX(x)
			pdf.MultiCell(84, 5.5, text, "", "L", false)
		}
	}
	return pdf.GetY()
}

// unitNames follow a quantity. Pieces need no name.
var unitNames = map[string]string{"HUR": " h", "DAY": " days", "MON": " months", "KGM": " kg", "TNE": " t", "MTR": " m", "KMT": " km", "MTK": " m²", "MTQ": " m³", "LTR": " l", "KWH": " kWh"}

// price shows at least two decimals, and more if the unit price has them.
func price(value decimal.Decimal) string {
	if value.Equal(value.Round(2)) {
		return value.StringFixed(2)
	}
	return value.String()
}
