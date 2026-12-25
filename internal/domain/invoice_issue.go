package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// InvoiceParty is the seller or buyer as printed on an invoice. It is copied when the
// invoice is issued, so later changes to the client or company do not alter it.
type InvoiceParty struct {
	Name               string  `json:"name" bson:"name"`
	VATNumber          string  `json:"vatNumber" bson:"vatNumber"`
	RegistrationNumber string  `json:"registrationNumber" bson:"registrationNumber"`
	Address            Address `json:"address" bson:"address"`
	Email              string  `json:"email" bson:"email"`
	Phone              string  `json:"phone" bson:"phone"`
	IBAN               string  `json:"iban,omitempty" bson:"iban"`
	BIC                string  `json:"bic,omitempty" bson:"bic"`
	ElectronicAddress  string  `json:"electronicAddress" bson:"electronicAddress"`
}

// VATSubtotal is the VAT of all lines with the same category and rate.
type VATSubtotal struct {
	Category VATCategory     `json:"category" bson:"category"`
	Rate     decimal.Decimal `json:"rate" bson:"rate"`
	Taxable  decimal.Decimal `json:"taxable" bson:"taxable"`
	Tax      decimal.Decimal `json:"tax" bson:"tax"`
	Reason   string          `json:"reason" bson:"reason"` // why no VAT is charged
}

// Party returns the client as the buyer of an invoice.
func (c *Client) Party() *InvoiceParty {
	return &InvoiceParty{Name: c.Name, VATNumber: c.VATNumber, RegistrationNumber: c.RegistrationNumber,
		Address: c.BillingAddress, Email: c.Email, Phone: c.Phone, ElectronicAddress: c.ElectronicAddress}
}

// vatBreakdown adds up the lines per category and rate. VAT is rounded once per group
// and not per line, as EN 16931 requires.
func (i *Invoice) vatBreakdown() []VATSubtotal {
	groups := []VATSubtotal{}
	for _, line := range i.Lines {
		reason := line.VATReason
		if reason == "" {
			reason = line.VATCategory.Reason()
		}
		n := slices.IndexFunc(groups, func(g VATSubtotal) bool { return g.Category == line.VATCategory && g.Rate.Equal(line.TaxRate) })
		if n < 0 {
			groups = append(groups, VATSubtotal{Category: line.VATCategory, Rate: line.TaxRate, Taxable: line.Total, Reason: reason})
			continue
		}
		groups[n].Taxable = groups[n].Taxable.Add(line.Total)
		if reason != "" && !slices.Contains(strings.Split(groups[n].Reason, "; "), reason) {
			groups[n].Reason = strings.TrimPrefix(groups[n].Reason+"; "+reason, "; ")
		}
	}
	for n := range groups {
		groups[n].Tax = groups[n].Taxable.Mul(groups[n].Rate).Div(decimal.NewFromInt(100)).Round(2)
	}
	return groups
}

// IssueProblems lists what an invoice still needs before it may be issued. For a
// seller in the EU these are the rules of Article 226 of the VAT Directive.
func (i *Invoice) IssueProblems(seller, buyer *InvoiceParty) []string {
	if seller == nil || seller.Name == "" {
		return []string{"add your company details in Settings"}
	}
	var problems []string
	need := func(ok bool, format string, args ...interface{}) {
		if !ok {
			problems = append(problems, fmt.Sprintf(format, args...))
		}
	}
	need(len(i.Lines) > 0, "add an item")
	need(buyer.Name != "", "add the name of the client")
	if !IsEUCountry(seller.Address.Country) {
		return problems
	}
	need(buyer.Address.Street != "" && buyer.Address.City != "", "add the billing address of the client")
	country, err := NormalizeCountry(buyer.Address.Country)
	need(err == nil && country != "", "set the country of the client, e.g. BG")
	has := map[VATCategory]bool{}
	for n, line := range i.Lines {
		has[line.VATCategory] = true
		need(line.VATCategory.IsValid(), "item %d has no VAT, choose the reason", n+1)
		need(line.VATCategory != VATExempt || line.VATReason != "", "item %d is exempt from VAT, state the legal reason", n+1)
	}
	if has[VATOutOfScope] {
		need(len(has) == 1, "items that are not subject to VAT need an invoice of their own")
		need(seller.RegistrationNumber != "", "add the registration number of your company in Settings")
	}
	if has[VATExempt] {
		need(seller.VATNumber != "" || seller.RegistrationNumber != "", "add the VAT or registration number of your company in Settings")
	}
	if has[VATStandard] || has[VATZeroRated] || has[VATReverseCharge] || has[VATIntraCommunity] || has[VATExport] {
		need(seller.VATNumber != "", "add the VAT number of your company in Settings")
	}
	if has[VATReverseCharge] {
		need(buyer.VATNumber != "", "add the VAT number of the client, reverse charge needs it")
	}
	if has[VATIntraCommunity] {
		prefix := euVATPrefix(buyer.VATNumber)
		need(prefix != "" && prefix != euVATPrefix(seller.VATNumber), "an intra-Community supply needs a client with a VAT number of another EU country")
	}
	if has[VATExport] {
		need(!IsEUCountry(country), "an export needs a client outside the EU")
	}
	if i.vatNeedsConversion(seller) {
		need(i.ExchangeRate.IsPositive(), "enter the exchange rate, VAT must also be stated in %s", VATCurrency(seller.Address.Country))
	}
	return problems
}

func (i *Invoice) vatNeedsConversion(seller *InvoiceParty) bool {
	currency := VATCurrency(seller.Address.Country)
	return currency != "" && currency != i.Currency && i.TaxTotal.IsPositive()
}

// Refresh works out the VAT again, for drafts saved before VAT categories existed.
func (i *Invoice) Refresh() {
	for n := range i.Lines {
		if i.Lines[n].VATCategory == "" && i.Lines[n].TaxRate.IsPositive() {
			i.Lines[n].VATCategory = VATStandard
		}
	}
	i.recalculate()
}

// Issue makes a draft final: it copies the parties and sets the VAT in the currency of
// the seller's country. Check IssueProblems first; the number is set by the caller.
func (i *Invoice) Issue(seller, buyer *InvoiceParty) {
	i.Seller, i.Buyer = seller, buyer
	if country, err := NormalizeCountry(buyer.Address.Country); err == nil {
		i.Buyer.Address.Country = country
	}
	i.TaxCurrency, i.TaxTotalLocal = "", decimal.Zero
	if i.vatNeedsConversion(seller) {
		i.TaxCurrency = VATCurrency(seller.Address.Country)
		i.TaxTotalLocal = i.TaxTotal.Mul(i.ExchangeRate).Round(2)
	}
	i.Send()
}

// Errors of Credit.
var (
	ErrCreditQuantity = errors.New("more than is left to credit on this invoice")
	ErrNothingCredit  = errors.New("there is nothing left to credit on this invoice")
)

// Credit takes quantities, by line ID, off an issued invoice and returns the credit
// note for them. Without quantities it credits all that is left. The caller updates the
// balance and gives the credit note its number.
func (i *Invoice) Credit(quantities map[uuid.UUID]decimal.Decimal, reason string, date time.Time, user uuid.UUID) (*Invoice, error) {
	note, err := NewInvoice(i.TenantID, i.ClientID, user, InvoiceTypeCreditNote, i.Currency, i.PaymentTerm, date)
	if err != nil {
		return nil, err
	}
	note.Seller, note.Buyer = i.Seller, i.Buyer
	note.CorrectsID, note.CorrectsNumber, note.CorrectsDate = &i.ID, i.InvoiceNumber, &i.IssueDate
	note.CreditReason, note.BuyerReference, note.PurchaseOrder = reason, i.BuyerReference, i.PurchaseOrder
	note.SupplyDate, note.ExchangeRate, note.TaxCurrency = i.SupplyDate, i.ExchangeRate, i.TaxCurrency
	open := false
	for n := range i.Lines {
		line := &i.Lines[n]
		left := line.Quantity.Sub(line.CreditedQuantity)
		quantity := left
		if quantities != nil {
			quantity = quantities[line.ID]
		}
		if quantity.IsNegative() || quantity.GreaterThan(left) {
			return nil, ErrCreditQuantity
		}
		if quantity.IsZero() {
			open = open || left.IsPositive()
			continue
		}
		discount := line.Discount.Sub(line.CreditedDiscount)
		if quantity.LessThan(left) {
			open = true
			discount = decimal.Min(discount, line.Discount.Mul(quantity).Div(line.Quantity).Round(2))
		}
		line.CreditedQuantity = line.CreditedQuantity.Add(quantity)
		line.CreditedDiscount = line.CreditedDiscount.Add(discount)
		credited := *line
		credited.Quantity, credited.Discount = quantity, discount
		credited.CreditedQuantity, credited.CreditedDiscount = decimal.Zero, decimal.Zero
		id := line.ID
		credited.CreditsLineID = &id
		note.AddLine(credited)
	}
	if len(note.Lines) == 0 {
		return nil, ErrNothingCredit
	}
	i.CreditedTotal = decimal.Min(i.Total, i.CreditedTotal.Add(note.Total))
	if !open { // cents lost by rounding partial credits
		i.CreditedTotal = i.Total
	}
	if note.TaxCurrency != "" {
		note.TaxTotalLocal = note.TaxTotal.Mul(note.ExchangeRate).Round(2)
	}
	now := time.Now().UTC()
	note.Status, note.SentDate, note.AmountDue = InvoiceStatusIssued, &now, decimal.Zero
	return note, nil
}

// UndoCredit reverses Credit when the credit note could not be saved.
func (i *Invoice) UndoCredit(note *Invoice) {
	for _, credited := range note.Lines {
		for n := range i.Lines {
			if line := &i.Lines[n]; credited.CreditsLineID != nil && line.ID == *credited.CreditsLineID {
				line.CreditedQuantity = line.CreditedQuantity.Sub(credited.Quantity)
				line.CreditedDiscount = line.CreditedDiscount.Sub(credited.Discount)
			}
		}
	}
	i.CreditedTotal = decimal.Max(decimal.Zero, i.CreditedTotal.Sub(note.Total))
}

// UpdateBalance sets what is paid and due, and the status that follows from it.
func (i *Invoice) UpdateBalance(paid, refunded decimal.Decimal, lastPaid *time.Time) {
	i.AmountPaid, i.PaidDate, i.UpdatedAt = paid, nil, time.Now().UTC()
	i.AmountDue = i.Total.Sub(i.CreditedTotal).Sub(paid)
	switch {
	case i.CreditedTotal.IsPositive() && i.CreditedTotal.Equal(i.Total) && !paid.IsPositive():
		i.Status = InvoiceStatusCredited
	case !i.AmountDue.IsPositive():
		i.Status, i.PaidDate = InvoiceStatusPaid, lastPaid
	case refunded.IsPositive() && !paid.IsPositive():
		i.Status = InvoiceStatusRefunded
	case i.Status == InvoiceStatusPaid || i.Status == InvoiceStatusRefunded || i.Status == InvoiceStatusCredited:
		i.Status = InvoiceStatusSent
	}
}
