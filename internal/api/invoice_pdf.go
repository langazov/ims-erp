package api

import (
	"bytes"
	"fmt"

	"github.com/go-pdf/fpdf"
	"github.com/ims-erp/system/internal/domain"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

// renderInvoice draws an invoice as a PDF. The embedded Go fonts cover Latin, Greek
// and Cyrillic, which the built-in PDF fonts do not.
func renderInvoice(invoice *domain.Invoice, client *domain.Client) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	pdf.AddUTF8FontFromBytes("Go", "B", gobold.TTF)
	pdf.SetTitle("Invoice "+invoice.InvoiceNumber, true)
	pdf.SetMargins(18, 18, 18)
	pdf.SetAutoPageBreak(true, 20)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-14)
		pdf.SetFont("Go", "", 8)
		pdf.CellFormat(0, 6, fmt.Sprintf("%s, page %d", invoice.InvoiceNumber, pdf.PageNo()), "", 0, "R", false, 0, "")
	})
	pdf.AddPage()

	pdf.SetFont("Go", "B", 20)
	pdf.CellFormat(0, 10, "Invoice "+invoice.InvoiceNumber, "", 1, "L", false, 0, "")
	pdf.SetFont("Go", "", 10)
	if invoice.Status == domain.InvoiceStatusDraft || invoice.Status == domain.InvoiceStatusCancelled {
		pdf.CellFormat(0, 6, "This invoice is "+string(invoice.Status)+".", "", 1, "L", false, 0, "")
	}
	pdf.CellFormat(0, 6, "Issued "+invoice.IssueDate.Format("2 January 2006"), "", 1, "L", false, 0, "")
	if invoice.DueDate != nil {
		pdf.CellFormat(0, 6, "Due "+invoice.DueDate.Format("2 January 2006"), "", 1, "L", false, 0, "")
	}
	pdf.Ln(6)
	pdf.SetFont("Go", "B", 10)
	pdf.CellFormat(0, 6, "Bill to", "", 1, "L", false, 0, "")
	pdf.SetFont("Go", "", 10)
	address := client.BillingAddress
	for _, text := range []string{client.Name, address.Street, address.PostalCode + " " + address.City, address.State, address.Country, client.Email} {
		if text != "" && text != " " {
			pdf.MultiCell(0, 5.5, text, "", "L", false)
		}
	}
	pdf.Ln(8)

	widths := []float64{74, 20, 28, 22, 30}
	drawRow := func(style string, values ...string) {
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
	drawRow("B", "Description", "Quantity", "Unit price", "Tax", "Amount")
	for _, line := range invoice.Lines {
		description := line.Description
		if line.Discount.IsPositive() {
			description += "\nDiscount " + line.Discount.StringFixed(2)
		}
		drawRow("", description, line.Quantity.String(), line.UnitPrice.StringFixed(2), line.TaxRate.String()+"%", line.Total.StringFixed(2))
	}
	pdf.Ln(3)
	total := func(style, label, value string) {
		pdf.SetFont("Go", style, 10)
		pdf.CellFormat(144, 6.5, label, "", 0, "R", false, 0, "")
		pdf.CellFormat(30, 6.5, value, "", 1, "R", false, 0, "")
	}
	total("", "Subtotal", invoice.Subtotal.StringFixed(2))
	total("", "Tax", invoice.TaxTotal.StringFixed(2))
	total("B", "Total "+invoice.Currency, invoice.Total.StringFixed(2))
	if invoice.AmountPaid.IsPositive() {
		total("", "Paid", invoice.AmountPaid.StringFixed(2))
		total("B", "Amount due", invoice.AmountDue.StringFixed(2))
	}
	if invoice.Notes != "" {
		pdf.Ln(8)
		pdf.SetFont("Go", "", 9.5)
		pdf.MultiCell(0, 5.5, invoice.Notes, "", "L", false)
	}
	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, fmt.Errorf("failed to create PDF: %w", err)
	}
	return out.Bytes(), nil
}
