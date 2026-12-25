// Package einvoice writes invoices and credit notes as UBL 2.1 documents that follow
// the European e-invoicing standard EN 16931.
package einvoice

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ims-erp/system/internal/domain"
	"github.com/shopspring/decimal"
)

const (
	coreProfile   = "urn:cen.eu:en16931:2017"
	peppolProfile = coreProfile + "#compliant#urn:fdc:peppol.eu:2017:poacc:billing:3.0"
	peppolProcess = "urn:fdc:peppol.eu:2017:poacc:billing:01:1.0"
)

// ErrNotIssued is returned for a draft, and for an invoice issued without a seller.
var ErrNotIssued = errors.New("the invoice was not issued with the details of seller and buyer")

type node struct {
	name       string
	text       string
	attributes []string // name, value, name, value
	children   []*node
}

func text(name, value string, attributes ...string) *node {
	if value == "" {
		return nil
	}
	return &node{name: "cbc:" + name, text: value, attributes: attributes}
}

// group returns nil if all children are missing, as UBL does not allow empty elements.
func group(name string, children ...*node) *node {
	result := &node{name: "cac:" + name}
	for _, child := range children {
		if child != nil {
			result.children = append(result.children, child)
		}
	}
	if len(result.children) == 0 {
		return nil
	}
	return result
}

func (n *node) write(out *bytes.Buffer, indent string) {
	out.WriteString(indent + "<" + n.name)
	for i := 0; i < len(n.attributes); i += 2 {
		out.WriteString(" " + n.attributes[i] + `="`)
		_ = xml.EscapeText(out, []byte(n.attributes[i+1]))
		out.WriteString(`"`)
	}
	out.WriteString(">")
	if len(n.children) == 0 {
		_ = xml.EscapeText(out, []byte(n.text))
	} else {
		out.WriteString("\n")
		for _, child := range n.children {
			child.write(out, indent+"  ")
		}
		out.WriteString(indent)
	}
	out.WriteString("</" + n.name + ">\n")
}

func day(value time.Time) string { return value.Format(time.DateOnly) }

// UBL returns the document as it was issued. Payments made later are not part of it.
func UBL(invoice *domain.Invoice) ([]byte, error) {
	if invoice.Seller == nil || invoice.Buyer == nil || invoice.Status == domain.InvoiceStatusDraft {
		return nil, ErrNotIssued
	}
	credit := invoice.Type == domain.InvoiceTypeCreditNote
	root, lineName, quantityName := "Invoice", "InvoiceLine", "InvoicedQuantity"
	if credit {
		root, lineName, quantityName = "CreditNote", "CreditNoteLine", "CreditedQuantity"
	}
	money := func(name string, value decimal.Decimal) *node {
		return text(name, value.StringFixed(2), "currencyID", invoice.Currency)
	}

	profile, process := coreProfile, ""
	if invoice.Seller.ElectronicAddress != "" && invoice.Buyer.ElectronicAddress != "" && cmp.Or(invoice.BuyerReference, invoice.PurchaseOrder) != "" {
		profile, process = peppolProfile, peppolProcess
	}
	document := &node{name: root, attributes: []string{
		"xmlns", "urn:oasis:names:specification:ubl:schema:xsd:" + root + "-2",
		"xmlns:cac", "urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2",
		"xmlns:cbc", "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2",
	}}
	add := func(nodes ...*node) {
		for _, n := range nodes {
			if n != nil {
				document.children = append(document.children, n)
			}
		}
	}

	note := invoice.Notes
	if credit {
		note = invoice.CreditReason
	}
	add(text("CustomizationID", profile), text("ProfileID", process), text("ID", invoice.InvoiceNumber), text("IssueDate", day(invoice.IssueDate)))
	if credit {
		add(text("CreditNoteTypeCode", "381"))
	} else {
		if invoice.DueDate != nil {
			add(text("DueDate", day(*invoice.DueDate)))
		}
		add(text("InvoiceTypeCode", "380"))
	}
	add(text("Note", strings.TrimSpace(note)), text("DocumentCurrencyCode", invoice.Currency), text("TaxCurrencyCode", invoice.TaxCurrency),
		text("BuyerReference", invoice.BuyerReference), group("OrderReference", text("ID", invoice.PurchaseOrder)))
	if invoice.CorrectsDate != nil {
		add(group("BillingReference", group("InvoiceDocumentReference", text("ID", invoice.CorrectsNumber), text("IssueDate", day(*invoice.CorrectsDate)))))
	}

	outOfScope, intraCommunity := false, false
	for _, vat := range invoice.VATBreakdown {
		outOfScope = outOfScope || vat.Category == domain.VATOutOfScope
		intraCommunity = intraCommunity || vat.Category == domain.VATIntraCommunity
	}
	add(party("AccountingSupplierParty", invoice.Seller, !outOfScope, true), party("AccountingCustomerParty", invoice.Buyer, !outOfScope, false))

	if invoice.SupplyDate != nil || intraCommunity {
		supplied := invoice.IssueDate
		if invoice.SupplyDate != nil {
			supplied = *invoice.SupplyDate
		}
		add(group("Delivery", text("ActualDeliveryDate", day(supplied)),
			group("DeliveryLocation", group("Address", group("Country", text("IdentificationCode", invoice.Buyer.Address.Country))))))
	}
	if invoice.Seller.IBAN != "" && !credit {
		add(group("PaymentMeans", text("PaymentMeansCode", "30"), text("PaymentID", invoice.InvoiceNumber),
			group("PayeeFinancialAccount", text("ID", invoice.Seller.IBAN), group("FinancialInstitutionBranch", text("ID", invoice.Seller.BIC)))))
	}
	terms := strings.TrimSpace(invoice.Terms)
	if credit {
		terms = "Credit for invoice " + invoice.CorrectsNumber
	}
	add(group("PaymentTerms", text("Note", terms)))

	totals := []*node{money("TaxAmount", invoice.TaxTotal)}
	for _, vat := range invoice.VATBreakdown {
		reason := ""
		if vat.Category != domain.VATStandard && vat.Category != domain.VATZeroRated {
			reason = vat.Reason
		}
		totals = append(totals, group("TaxSubtotal", money("TaxableAmount", vat.Taxable), money("TaxAmount", vat.Tax),
			taxCategory("TaxCategory", vat.Category, vat.Rate, text("TaxExemptionReasonCode", vat.Category.ReasonCode()), text("TaxExemptionReason", reason))))
	}
	add(group("TaxTotal", totals...))
	if invoice.TaxCurrency != "" {
		add(group("TaxTotal", text("TaxAmount", invoice.TaxTotalLocal.StringFixed(2), "currencyID", invoice.TaxCurrency)))
	}
	add(group("LegalMonetaryTotal", money("LineExtensionAmount", invoice.Subtotal), money("TaxExclusiveAmount", invoice.Subtotal),
		money("TaxInclusiveAmount", invoice.Total), money("PayableAmount", invoice.Total)))

	for n, line := range invoice.Lines {
		var allowance *node
		if line.Discount.IsPositive() {
			allowance = group("AllowanceCharge", text("ChargeIndicator", "false"), text("AllowanceChargeReason", "Discount"), money("Amount", line.Discount))
		}
		add(group(lineName, text("ID", fmt.Sprint(n+1)), text(quantityName, line.Quantity.String(), "unitCode", cmp.Or(line.UnitCode, "C62")),
			money("LineExtensionAmount", line.Total), allowance,
			group("Item", text("Name", line.Description), taxCategory("ClassifiedTaxCategory", line.VATCategory, line.TaxRate)),
			group("Price", text("PriceAmount", line.UnitPrice.String(), "currencyID", invoice.Currency))))
	}

	var out bytes.Buffer
	out.WriteString(xml.Header)
	document.write(&out, "")
	return out.Bytes(), nil
}

func taxCategory(name string, category domain.VATCategory, rate decimal.Decimal, reasons ...*node) *node {
	percent := rate.String()
	if category == domain.VATOutOfScope { // has no rate, not even 0%
		percent = ""
	}
	children := append([]*node{text("ID", string(category)), text("Percent", percent)}, reasons...)
	return group(name, append(children, group("TaxScheme", text("ID", "VAT")))...)
}

func party(name string, p *domain.InvoiceParty, withVAT, seller bool) *node {
	scheme, address, _ := strings.Cut(p.ElectronicAddress, ":")
	var tax *node
	switch {
	case !withVAT:
	case p.VATNumber != "":
		tax = group("PartyTaxScheme", text("CompanyID", p.VATNumber), group("TaxScheme", text("ID", "VAT")))
	case seller && p.RegistrationNumber != "":
		tax = group("PartyTaxScheme", text("CompanyID", p.RegistrationNumber), group("TaxScheme", text("ID", "TAX")))
	}
	return group(name, group("Party",
		text("EndpointID", address, "schemeID", scheme),
		group("PostalAddress", text("StreetName", p.Address.Street), text("CityName", p.Address.City), text("PostalZone", p.Address.PostalCode),
			text("CountrySubentity", p.Address.State), group("Country", text("IdentificationCode", p.Address.Country))),
		tax,
		group("PartyLegalEntity", text("RegistrationName", p.Name), text("CompanyID", p.RegistrationNumber)),
		group("Contact", text("Telephone", p.Phone), text("ElectronicMail", p.Email))))
}
