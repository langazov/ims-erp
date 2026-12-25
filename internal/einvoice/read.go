package einvoice

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/ims-erp/system/internal/domain"
	"github.com/shopspring/decimal"
	"golang.org/x/text/encoding/htmlindex"
)

// Received is an e-invoice that was read from a file.
type Received struct {
	Bill  domain.Bill // without IDs and state
	Buyer domain.InvoiceParty
}

// Limits on documents from outside.
const (
	maxLines = 10_000
	maxText  = 10_000
)

type xmlID struct {
	Value    string `xml:",chardata"`
	Scheme   string `xml:"schemeID,attr"`
	Unit     string `xml:"unitCode,attr"`
	Currency string `xml:"currencyID,attr"`
}

type xmlCategory struct {
	ID      string `xml:"ID"`
	Percent string `xml:"Percent"`
	Reason  string `xml:"TaxExemptionReason"`
}

type xmlParty struct {
	Party struct {
		Endpoint xmlID  `xml:"EndpointID"`
		Name     string `xml:"PartyName>Name"`
		Address  struct {
			Street  string `xml:"StreetName"`
			City    string `xml:"CityName"`
			Zone    string `xml:"PostalZone"`
			State   string `xml:"CountrySubentity"`
			Country string `xml:"Country>IdentificationCode"`
		} `xml:"PostalAddress"`
		Tax []struct {
			CompanyID string `xml:"CompanyID"`
			Scheme    string `xml:"TaxScheme>ID"`
		} `xml:"PartyTaxScheme"`
		Legal struct {
			Name      string `xml:"RegistrationName"`
			CompanyID string `xml:"CompanyID"`
		} `xml:"PartyLegalEntity"`
		Contact struct {
			Phone string `xml:"Telephone"`
			Email string `xml:"ElectronicMail"`
		} `xml:"Contact"`
	} `xml:"Party"`
}

type xmlAllowance struct {
	Charge string `xml:"ChargeIndicator"`
	Amount string `xml:"Amount"`
}

type xmlLine struct {
	Invoiced xmlID  `xml:"InvoicedQuantity"`
	Credited xmlID  `xml:"CreditedQuantity"`
	Net      string `xml:"LineExtensionAmount"`
	Item     struct {
		Name        string      `xml:"Name"`
		Description string      `xml:"Description"`
		Category    xmlCategory `xml:"ClassifiedTaxCategory"`
	} `xml:"Item"`
	Price string `xml:"Price>PriceAmount"`
}

// document covers both the Invoice and the CreditNote of UBL.
type document struct {
	XMLName     xml.Name
	Profile     string         `xml:"CustomizationID"`
	ID          string         `xml:"ID"`
	IssueDate   string         `xml:"IssueDate"`
	DueDate     string         `xml:"DueDate"`
	TypeCode    string         `xml:"InvoiceTypeCode"`
	Notes       []string       `xml:"Note"`
	Currency    string         `xml:"DocumentCurrencyCode"`
	TaxCurrency string         `xml:"TaxCurrencyCode"`
	Order       string         `xml:"OrderReference>ID"`
	Corrects    []string       `xml:"BillingReference>InvoiceDocumentReference>ID"`
	Seller      xmlParty       `xml:"AccountingSupplierParty"`
	Buyer       xmlParty       `xml:"AccountingCustomerParty"`
	Payee       string         `xml:"PayeeParty>PartyName>Name"`
	SupplyDate  string         `xml:"Delivery>ActualDeliveryDate"`
	Means       []xmlMeans     `xml:"PaymentMeans"`
	Allowances  []xmlAllowance `xml:"AllowanceCharge"`
	Taxes       []struct {
		Amount    xmlID `xml:"TaxAmount"`
		Subtotals []struct {
			Taxable  string      `xml:"TaxableAmount"`
			Tax      string      `xml:"TaxAmount"`
			Category xmlCategory `xml:"TaxCategory"`
		} `xml:"TaxSubtotal"`
	} `xml:"TaxTotal"`
	Totals struct {
		Lines     string `xml:"LineExtensionAmount"`
		Exclusive string `xml:"TaxExclusiveAmount"`
		Inclusive string `xml:"TaxInclusiveAmount"`
		Prepaid   string `xml:"PrepaidAmount"`
		Rounding  string `xml:"PayableRoundingAmount"`
		Payable   string `xml:"PayableAmount"`
	} `xml:"LegalMonetaryTotal"`
	InvoiceLines []xmlLine `xml:"InvoiceLine"`
	CreditLines  []xmlLine `xml:"CreditNoteLine"`
}

type xmlMeans struct {
	DueDate   string `xml:"PaymentDueDate"`
	Reference string `xml:"PaymentID"`
	Account   string `xml:"PayeeFinancialAccount>ID"`
	Bank      string `xml:"PayeeFinancialAccount>FinancialInstitutionBranch>ID"`
}

// Errors of Read. Its other errors name a value that is missing or cannot be read.
var (
	ErrNotUBL = errors.New("this is not a UBL invoice or credit note")
	// An exponent or a very long number would take the memory of the server.
	plainNumber  = regexp.MustCompile(`^[+-]?(\d{1,18}(\.\d{0,18})?|\.\d{1,18})$`)
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
)

// reader collects what is wrong with a document.
type reader struct {
	problems []string
	err      error
}

func (r *reader) problem(ok bool, format string, args ...interface{}) {
	if !ok && len(r.problems) < 50 {
		r.problems = append(r.problems, fmt.Sprintf(format, args...))
	}
}

func (r *reader) fail(format string, args ...interface{}) {
	if r.err == nil {
		r.err = fmt.Errorf(format, args...)
	}
}

func (r *reader) number(name, value string) decimal.Decimal {
	value = strings.TrimSpace(value)
	if value == "" {
		return decimal.Zero
	}
	if !plainNumber.MatchString(value) {
		r.fail("%s is not a valid number", name)
		return decimal.Zero
	}
	number, err := decimal.NewFromString(value)
	if err != nil {
		r.fail("%s is not a valid number", name)
	}
	return number
}

func (r *reader) date(name, value string) *time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if len(value) > len(time.DateOnly) { // a time zone may follow
		value = value[:len(time.DateOnly)]
	}
	date, err := time.Parse(time.DateOnly, value)
	if err != nil {
		r.fail("%s is not a valid date", name)
		return nil
	}
	return &date
}

func clean(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > maxText {
		value = strings.ToValidUTF8(value[:maxText], "")
	}
	return value
}

// tidy returns the usual form of a value, or the text itself if it is not valid.
func tidy(value string, normalize func(string) (string, error)) (string, bool) {
	value = clean(value)
	result, err := normalize(value)
	if err != nil {
		return strings.ToUpper(value), false
	}
	return result, true
}

func (r *reader) party(who string, p xmlParty) domain.InvoiceParty {
	in := p.Party
	result := domain.InvoiceParty{Name: clean(in.Legal.Name), RegistrationNumber: clean(in.Legal.CompanyID), Phone: clean(in.Contact.Phone), Email: clean(in.Contact.Email),
		Address: domain.Address{Street: clean(in.Address.Street), City: clean(in.Address.City), PostalCode: clean(in.Address.Zone), State: clean(in.Address.State)}}
	if result.Name == "" {
		result.Name = clean(in.Name)
	}
	var ok bool
	result.Address.Country, ok = tidy(in.Address.Country, domain.NormalizeCountry)
	r.problem(ok && result.Address.Country != "", "The country of the %s is missing or not valid.", who)
	for _, tax := range in.Tax {
		if strings.EqualFold(strings.TrimSpace(tax.Scheme), "VAT") && result.VATNumber == "" {
			result.VATNumber, ok = tidy(tax.CompanyID, domain.NormalizeVATNumber)
			r.problem(ok, "The VAT number %s of the %s does not have a valid format.", result.VATNumber, who)
		}
	}
	if scheme, address := clean(in.Endpoint.Scheme), clean(in.Endpoint.Value); scheme != "" && address != "" {
		result.ElectronicAddress = scheme + ":" + address
	}
	return result
}

// Read reads a UBL 2.1 invoice or credit note. A value that cannot be read is an error.
// What breaks the rules of EN 16931 on required content and sums is listed in the
// problems of the bill; this covers its main rules, not every one of them.
func Read(data []byte) (*Received, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		encoding, err := htmlindex.Get(charset)
		if err != nil {
			return nil, fmt.Errorf("unknown encoding: %w", err)
		}
		return encoding.NewDecoder().Reader(input), nil
	}
	var doc document
	if err := decoder.Decode(&doc); err != nil {
		return nil, ErrNotUBL
	}
	const namespace = "urn:oasis:names:specification:ubl:schema:xsd:"
	credit := doc.XMLName.Local == "CreditNote"
	if doc.XMLName.Space != namespace+doc.XMLName.Local+"-2" || !credit && doc.XMLName.Local != "Invoice" {
		return nil, ErrNotUBL
	}

	r := &reader{}
	bill := domain.Bill{Type: domain.InvoiceTypeStandard, Number: clean(doc.ID), Currency: clean(doc.Currency), PurchaseOrder: clean(doc.Order),
		Notes: clean(strings.Join(doc.Notes, "\n")), Payee: clean(doc.Payee), CorrectsNumber: clean(strings.Join(doc.Corrects, ", "))}
	lines := doc.InvoiceLines
	if credit {
		lines = doc.CreditLines
	}
	if credit || strings.TrimSpace(doc.TypeCode) == "381" {
		bill.Type = domain.InvoiceTypeCreditNote
	}
	if len(lines) > maxLines {
		return nil, fmt.Errorf("the document has more than %d items", maxLines)
	}
	seller, buyer := r.party("supplier", doc.Seller), r.party("buyer", doc.Buyer)
	bill.Seller = &seller
	if issued := r.date("the issue date", doc.IssueDate); issued != nil {
		bill.IssueDate = *issued
	}
	bill.DueDate, bill.SupplyDate = r.date("the due date", doc.DueDate), r.date("the delivery date", doc.SupplyDate)
	for _, means := range doc.Means {
		if bill.DueDate == nil {
			bill.DueDate = r.date("the due date", means.DueDate)
		}
		if bill.IBAN == "" {
			bill.IBAN, _ = tidy(means.Account, domain.NormalizeIBAN)
			bill.BIC, bill.Reference = strings.ToUpper(clean(means.Bank)), clean(means.Reference)
		}
	}
	seller.IBAN, seller.BIC = bill.IBAN, bill.BIC
	switch {
	case bill.Number == "" || len(bill.Number) > 200:
		r.fail("the invoice number is missing or too long")
	case bill.IssueDate.IsZero():
		r.fail("the issue date is missing")
	case !currencyCode.MatchString(bill.Currency):
		r.fail("the currency is missing or not valid")
	case seller.Name == "":
		r.fail("the name of the supplier is missing")
	}

	bill.Subtotal, bill.Total = r.number("the total without VAT", doc.Totals.Exclusive), r.number("the total", doc.Totals.Inclusive)
	bill.Payable = r.number("the amount due", doc.Totals.Payable)
	r.taxes(&doc, &bill)
	r.lines(&doc, &bill, lines)
	r.problem(strings.HasPrefix(clean(doc.Profile), coreProfile), "The document does not say that it follows EN 16931.")
	r.problem(buyer.Name != "", "The name of the buyer is missing.")
	r.problem(bill.Total.Equal(bill.Subtotal.Add(bill.TaxTotal)), "The total %s is not the net amount %s plus VAT %s.", bill.Total, bill.Subtotal, bill.TaxTotal)
	due := bill.Total.Sub(r.number("the prepaid amount", doc.Totals.Prepaid)).Add(r.number("the rounding", doc.Totals.Rounding))
	r.problem(bill.Payable.Equal(due), "The amount due is %s but should be %s.", bill.Payable, due)
	if r.err != nil {
		return nil, r.err
	}
	bill.Problems = r.problems
	return &Received{Bill: bill, Buyer: buyer}, nil
}

func (r *reader) taxes(doc *document, bill *domain.Bill) {
	bill.VATBreakdown = []domain.VATSubtotal{}
	found := false
	for _, tax := range doc.Taxes {
		amount, currency := r.number("the VAT", tax.Amount.Value), clean(tax.Amount.Currency)
		if currency != bill.Currency || found {
			if currency != "" && currency == clean(doc.TaxCurrency) {
				bill.TaxCurrency, bill.TaxTotalLocal = currency, amount
			}
			continue
		}
		found, bill.TaxTotal = true, amount
		sum, taxable := decimal.Zero, decimal.Zero
		for _, part := range tax.Subtotals {
			vat := domain.VATSubtotal{Category: domain.VATCategory(clean(part.Category.ID)), Rate: r.number("a VAT rate", part.Category.Percent),
				Taxable: r.number("a taxable amount", part.Taxable), Tax: r.number("a VAT amount", part.Tax), Reason: clean(part.Category.Reason)}
			sum, taxable = sum.Add(vat.Tax), taxable.Add(vat.Taxable)
			bill.VATBreakdown = append(bill.VATBreakdown, vat)
		}
		r.problems = append(r.problems, VATProblems(bill.VATBreakdown)...)
		r.problem(sum.Equal(amount), "The VAT is %s but its parts add up to %s.", amount, sum)
		r.problem(taxable.Equal(bill.Subtotal), "VAT is worked out on %s but the net amount is %s.", taxable, bill.Subtotal)
	}
	r.problem(found && len(bill.VATBreakdown) > 0, "The VAT breakdown is missing.")
}

func (r *reader) lines(doc *document, bill *domain.Bill, lines []xmlLine) {
	bill.Lines = make([]domain.BillLine, 0, len(lines))
	sum := decimal.Zero
	for _, line := range lines {
		quantity := line.Invoiced
		if doc.XMLName.Local == "CreditNote" {
			quantity = line.Credited
		}
		item := domain.BillLine{Description: clean(line.Item.Name), Quantity: r.number("a quantity", quantity.Value), UnitCode: clean(quantity.Unit),
			UnitPrice: r.number("a price", line.Price), Total: r.number("the amount of an item", line.Net),
			VATCategory: domain.VATCategory(clean(line.Item.Category.ID)), TaxRate: r.number("a VAT rate", line.Item.Category.Percent)}
		sum = sum.Add(item.Total)
		bill.Lines = append(bill.Lines, item)
	}
	r.problem(len(lines) > 0, "The document has no items.")
	stated := r.number("the sum of the items", doc.Totals.Lines)
	r.problem(sum.Equal(stated), "The items add up to %s but the document says %s.", sum, stated)
	for _, allowance := range doc.Allowances {
		amount := r.number("a discount or charge", allowance.Amount)
		if clean(allowance.Charge) != "true" {
			amount = amount.Neg()
		}
		stated = stated.Add(amount)
	}
	r.problem(stated.Equal(bill.Subtotal), "The net amount is %s but should be %s.", bill.Subtotal, stated)
}

// VATProblems checks that each VAT amount fits its rate and category. EN 16931 allows a
// difference of less than 1 for rounding.
func VATProblems(breakdown []domain.VATSubtotal) []string {
	r := &reader{}
	for _, vat := range breakdown {
		// Taxes of the Canary Islands and of Ceuta and Melilla, and Italian split payment
		local := vat.Category == "L" || vat.Category == "M" || vat.Category == "B"
		r.problem(vat.Category.IsValid() || local, "The VAT category %q is not known.", vat.Category)
		expected := vat.Taxable.Mul(vat.Rate).Div(decimal.NewFromInt(100)).Round(2)
		r.problem(vat.Tax.Sub(expected).Abs().LessThan(decimal.NewFromInt(1)), "VAT of %s%% on %s is %s but should be %s.", vat.Rate, vat.Taxable, vat.Tax, expected)
		if vat.Category.IsValid() {
			r.problem((vat.Category == domain.VATStandard) == vat.Rate.IsPositive(), "The VAT rate %s%% does not fit category %s.", vat.Rate, vat.Category)
		}
	}
	return r.problems
}
