package api

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/lang"
	"github.com/shopspring/decimal"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

// renderInvoice draws an invoice as a PDF. The embedded Go fonts cover Latin, Greek
// and Cyrillic, which the built-in PDF fonts do not. What the user typed is not translated.
func renderInvoice(invoice *domain.Invoice, payURL string, language lang.Language) ([]byte, error) {
	w := wording{language}
	title := w.text("Invoice") + " "
	if invoice.Type == domain.InvoiceTypeCreditNote {
		title = w.text("Credit note") + " "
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
		pdf.CellFormat(0, 6, fmt.Sprintf(w.text("%s, page %d"), invoice.InvoiceNumber, pdf.PageNo()), "", 0, "R", false, 0, "")
	})
	pdf.AddPage()

	line := func(format string, args ...interface{}) {
		pdf.CellFormat(0, 5.5, fmt.Sprintf(w.text(format), args...), "", 1, "L", false, 0, "")
	}
	pdf.SetFont("Go", "B", 20)
	pdf.CellFormat(0, 10, title+invoice.InvoiceNumber, "", 1, "L", false, 0, "")
	pdf.SetFont("Go", "", 10)
	if invoice.Status == domain.InvoiceStatusDraft || invoice.Status == domain.InvoiceStatusCancelled {
		line("This invoice is %s.", w.text(string(invoice.Status)))
	}
	line("Issued %s", w.date(invoice.IssueDate))
	if invoice.SupplyDate != nil {
		line("Supplied %s", w.date(*invoice.SupplyDate))
	}
	if invoice.CorrectsDate != nil {
		line("Corrects invoice %s of %s", invoice.CorrectsNumber, w.date(*invoice.CorrectsDate))
		pdf.MultiCell(0, 5.5, w.text("Reason: ")+invoice.CreditReason, "", "L", false)
	} else if invoice.DueDate != nil {
		line("Due %s", w.date(*invoice.DueDate))
	}
	if invoice.PurchaseOrder != "" {
		line("Your order %s", invoice.PurchaseOrder)
	}
	if invoice.BuyerReference != "" {
		line("Your reference %s", invoice.BuyerReference)
	}
	pdf.Ln(6)

	top := pdf.GetY()
	bottom := drawParty(pdf, w, "Seller", invoice.Seller, 18, top)
	bottom = max(bottom, drawParty(pdf, w, "Bill to", invoice.Buyer, 108, top))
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
	table(items, "B", w.text("Description"), w.text("Quantity"), w.text("Unit price"), w.text("VAT"), w.text("Net amount"))
	for _, item := range invoice.Lines {
		description := item.Description
		if item.Discount.IsPositive() {
			description += "\n" + w.text("Discount") + " " + w.amount(item.Discount)
		}
		table(items, "", description, w.number(item.Quantity.String())+w.text(unitNames[item.UnitCode]), w.number(price(item.UnitPrice)), w.number(item.TaxRate.String())+"%", w.amount(item.Total))
	}
	pdf.Ln(3)
	total := func(style, label, value string) {
		pdf.SetFont("Go", style, 10)
		pdf.CellFormat(144, 6.5, w.text(label), "", 0, "R", false, 0, "")
		pdf.CellFormat(30, 6.5, value, "", 1, "R", false, 0, "")
	}
	total("", "Total without VAT", w.amount(invoice.Subtotal))
	total("", "VAT", w.amount(invoice.TaxTotal))
	total("B", w.text("Total")+" "+invoice.Currency, w.amount(invoice.Total))
	if invoice.CreditedTotal.IsPositive() {
		total("", "Credited", w.amount(invoice.CreditedTotal))
	}
	if invoice.AmountPaid.IsPositive() {
		total("", "Paid", w.amount(invoice.AmountPaid))
	}
	if invoice.AmountPaid.IsPositive() || invoice.CreditedTotal.IsPositive() {
		total("B", "Amount due", w.amount(invoice.AmountDue))
	}

	if len(invoice.VATBreakdown) > 0 {
		pdf.Ln(5)
		vat := []float64{104, 35, 35}
		table(vat, "B", w.text("VAT rate"), w.text("Taxable amount"), w.text("VAT amount"))
		for _, group := range invoice.VATBreakdown {
			label := w.number(group.Rate.String()) + "%"
			if group.Reason != "" {
				label += "  " + w.text(group.Reason)
			}
			table(vat, "", label, w.amount(group.Taxable), w.amount(group.Tax))
		}
	}
	pdf.SetFont("Go", "", 9.5)
	if invoice.TaxCurrency != "" {
		line("VAT in %s: %s (1 %s = %s %s)", invoice.TaxCurrency, w.amount(invoice.TaxTotalLocal), invoice.Currency, w.number(invoice.ExchangeRate.String()), invoice.TaxCurrency)
	}
	if invoice.Seller.IBAN != "" && invoice.Type != domain.InvoiceTypeCreditNote {
		pdf.Ln(4)
		line("Pay to IBAN %s  %s", invoice.Seller.IBAN, invoice.Seller.BIC)
	}
	if payURL != "" {
		pdf.Ln(2)
		line("Pay online:")
		pdf.SetTextColor(29, 78, 216)
		pdf.SetFont("Go", "", 8.5) // the address fits on one line, so it can be copied
		pdf.CellFormat(0, 5.5, payURL, "", 1, "L", false, 0, payURL)
		pdf.SetTextColor(0, 0, 0)
		pdf.SetFont("Go", "", 9.5)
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
func drawParty(pdf *fpdf.Fpdf, w wording, title string, p *domain.InvoiceParty, x, y float64) float64 {
	pdf.SetXY(x, y)
	pdf.SetFont("Go", "B", 10)
	pdf.CellFormat(84, 6, w.text(title), "", 2, "L", false, 0, "")
	pdf.SetFont("Go", "", 10)
	labelled := func(label, value string) string {
		if value == "" {
			return ""
		}
		return w.text(label) + value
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

// wording writes texts, dates and numbers in one language.
type wording struct{ language lang.Language }

// text returns the translation of an English text, or the text itself if there is none.
func (w wording) text(english string) string {
	if w.language == lang.Bulgarian {
		if translated, ok := bulgarianInvoice[english]; ok {
			return translated
		}
	}
	return english
}

func (w wording) date(day time.Time) string {
	if w.language == lang.Bulgarian {
		return day.Format("02.01.2006") + " г."
	}
	return day.Format("2 January 2006")
}

// number writes a plain decimal number with the decimal sign of the language.
func (w wording) number(value string) string {
	if w.language == lang.Bulgarian {
		return strings.Replace(value, ".", ",", 1)
	}
	return value
}

func (w wording) amount(value decimal.Decimal) string { return w.number(value.StringFixed(2)) }

// bulgarianInvoice holds the Bulgarian texts of a printed invoice.
var bulgarianInvoice = map[string]string{
	"Invoice":                      "Фактура",
	"Credit note":                  "Кредитно известие",
	"%s, page %d":                  "%s, страница %d",
	"This invoice is %s.":          "Тази фактура е %s.",
	"draft":                        "чернова",
	"cancelled":                    "анулирана",
	"Issued %s":                    "Дата на издаване: %s",
	"Supplied %s":                  "Дата на данъчното събитие: %s",
	"Corrects invoice %s of %s":    "Към фактура %s от %s",
	"Reason: ":                     "Основание: ",
	"Due %s":                       "Краен срок за плащане: %s",
	"Your order %s":                "Ваша поръчка: %s",
	"Your reference %s":            "Ваша референция: %s",
	"Seller":                       "Доставчик",
	"Bill to":                      "Получател",
	"VAT number ":                  "ДДС номер ",
	"Registration number ":         "ЕИК ",
	"Description":                  "Описание",
	"Quantity":                     "Количество",
	"Unit price":                   "Ед. цена",
	"VAT":                          "ДДС",
	"Net amount":                   "Стойност",
	"Discount":                     "Отстъпка",
	"Total without VAT":            "Общо без ДДС",
	"Total":                        "Общо",
	"Credited":                     "Кредитирано",
	"Paid":                         "Платено",
	"Amount due":                   "Сума за плащане",
	"VAT rate":                     "Ставка на ДДС",
	"Taxable amount":               "Данъчна основа",
	"VAT amount":                   "Сума на ДДС",
	"VAT in %s: %s (1 %s = %s %s)": "ДДС в %s: %s (1 %s = %s %s)",
	"Pay to IBAN %s  %s":           "Плащане по IBAN %s  %s",
	"Pay online:":                  "Платете онлайн:",

	" h": " ч", " days": " дни", " months": " мес.", " kg": " кг", " t": " т", " m": " м", " km": " км", " m²": " м²", " m³": " м³", " l": " л", " kWh": " кВтч",

	domain.VATReverseCharge.Reason():  "Обратно начисляване",
	domain.VATIntraCommunity.Reason(): "Вътреобщностна доставка, освободена съгласно чл. 138 от Директива 2006/112/ЕО",
	domain.VATExport.Reason():         "Износ извън ЕС, освободен съгласно чл. 146 от Директива 2006/112/ЕО",
	domain.VATOutOfScope.Reason():     "Извън обхвата на ДДС",
}
