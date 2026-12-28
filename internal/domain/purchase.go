package domain

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Supplier is a company that sends invoices to the tenant.
type Supplier struct {
	ID                 uuid.UUID `json:"id" bson:"_id"`
	TenantID           uuid.UUID `json:"tenantId" bson:"tenantId"`
	Key                string    `json:"-" bson:"key"` // unique, see SupplierKey
	Name               string    `json:"name" bson:"name"`
	VATNumber          string    `json:"vatNumber" bson:"vatNumber"`
	RegistrationNumber string    `json:"registrationNumber" bson:"registrationNumber"`
	ElectronicAddress  string    `json:"electronicAddress" bson:"electronicAddress"`
	Email              string    `json:"email" bson:"email"`
	Phone              string    `json:"phone" bson:"phone"`
	Address            Address   `json:"address" bson:"address"`
	IBAN               string    `json:"iban" bson:"iban"` // confirmed by someone who may approve bills
	BIC                string    `json:"bic" bson:"bic"`
	CreatedAt          time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt" bson:"updatedAt"`
	Version            int64     `json:"-" bson:"version"`
}

// SupplierKey tells suppliers apart: by VAT number, else by registration number, else by name.
func SupplierKey(vatNumber, registrationNumber, country, name string) string {
	switch {
	case vatNumber != "":
		return "vat:" + vatNumber
	case registrationNumber != "":
		return "registration:" + country + ":" + strings.ToUpper(registrationNumber)
	}
	return "name:" + strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// BillStatus is the state of an invoice from a supplier.
type BillStatus string

// A bill is received, then approved or rejected, then paid.
const (
	BillStatusReceived BillStatus = "received"
	BillStatusApproved BillStatus = "approved"
	BillStatusRejected BillStatus = "rejected"
	BillStatusPaid     BillStatus = "paid"
)

// BillSource is how a bill came in.
type BillSource string

const (
	BillSourceManual  BillSource = "manual"
	BillSourceUpload  BillSource = "upload"  // an e-invoice file
	BillSourceNetwork BillSource = "network" // from the e-invoice provider
)

// VATCredit says how much of the VAT on a bill can be deducted.
type VATCredit string

const (
	VATCreditFull    VATCredit = "full"
	VATCreditPartial VATCredit = "partial"
	VATCreditNone    VATCredit = "none"
)

// BillLine is an item of a bill, as the supplier wrote it.
type BillLine struct {
	Description string          `json:"description" bson:"description"`
	Quantity    decimal.Decimal `json:"quantity" bson:"quantity"`
	UnitCode    string          `json:"unitCode" bson:"unitCode"`
	UnitPrice   decimal.Decimal `json:"unitPrice" bson:"unitPrice"`
	Total       decimal.Decimal `json:"total" bson:"total"`
	VATCategory VATCategory     `json:"vatCategory" bson:"vatCategory"`
	TaxRate     decimal.Decimal `json:"taxRate" bson:"taxRate"`
}

// Bill is an invoice or credit note from a supplier. The amounts of a credit note are
// positive, like in the document; Sign turns them around for sums.
type Bill struct {
	ID             uuid.UUID       `json:"id" bson:"_id"`
	TenantID       uuid.UUID       `json:"tenantId" bson:"tenantId"`
	SupplierID     uuid.UUID       `json:"supplierId" bson:"supplierId"`
	Type           InvoiceType     `json:"type" bson:"type"`
	Number         string          `json:"number" bson:"number"`
	NumberKey      string          `json:"-" bson:"numberKey"` // unique for a supplier, so a bill cannot be entered twice
	Status         BillStatus      `json:"status" bson:"status"`
	Source         BillSource      `json:"source" bson:"source"`
	Checksum       string          `json:"-" bson:"checksum"` // of the e-invoice file
	IssueDate      time.Time       `json:"issueDate" bson:"issueDate"`
	DueDate        *time.Time      `json:"dueDate" bson:"dueDate"`
	SupplyDate     *time.Time      `json:"supplyDate" bson:"supplyDate"`
	Currency       string          `json:"currency" bson:"currency"`
	Lines          []BillLine      `json:"items" bson:"lines"`
	VATBreakdown   []VATSubtotal   `json:"vatBreakdown" bson:"vatBreakdown"`
	Subtotal       decimal.Decimal `json:"subtotal" bson:"subtotal"`
	TaxTotal       decimal.Decimal `json:"tax" bson:"taxTotal"`
	Total          decimal.Decimal `json:"total" bson:"total"`
	Payable        decimal.Decimal `json:"payable" bson:"payable"`         // less than Total after a prepayment
	TaxCurrency    string          `json:"taxCurrency" bson:"taxCurrency"` // in which the supplier also stated the VAT
	TaxTotalLocal  decimal.Decimal `json:"taxTotalLocal" bson:"taxTotalLocal"`
	Seller         *InvoiceParty   `json:"seller" bson:"seller"` // as written in the e-invoice
	Payee          string          `json:"payee" bson:"payee"`   // if someone else than the supplier is paid
	IBAN           string          `json:"iban" bson:"iban"`
	BIC            string          `json:"bic" bson:"bic"`
	Reference      string          `json:"paymentReference" bson:"paymentReference"`
	PurchaseOrder  string          `json:"purchaseOrder" bson:"purchaseOrder"`
	CorrectsNumber string          `json:"correctsNumber" bson:"correctsNumber"`
	Notes          string          `json:"notes" bson:"notes"`
	ProjectID      *uuid.UUID      `json:"projectId" bson:"projectId"` // that the cost is for
	Problems       []string        `json:"-" bson:"problems"`          // found when the bill came in

	// Set on approval.
	VATPeriod     string          `json:"vatPeriod" bson:"vatPeriod"` // e.g. "2026-12"
	VATCredit     VATCredit       `json:"vatCredit" bson:"vatCredit"`
	ExchangeRate  decimal.Decimal `json:"exchangeRate" bson:"exchangeRate"` // LocalCurrency for one unit of Currency
	LocalCurrency string          `json:"localCurrency" bson:"localCurrency"`
	ApprovedBy    string          `json:"approvedBy" bson:"approvedBy"`
	ApprovedAt    *time.Time      `json:"approvedAt" bson:"approvedAt"`

	RejectReason string     `json:"rejectReason" bson:"rejectReason"`
	PaidDate     *time.Time `json:"paidDate" bson:"paidDate"`
	PaidNote     string     `json:"paidNote" bson:"paidNote"`
	BankLineID   *uuid.UUID `json:"bankLineId" bson:"bankLineId"` // the transaction on the bank account

	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" bson:"updatedAt"`
	Version   int64     `json:"-" bson:"version"`
}

// ErrBillStatus is returned when a bill is not in the right state for a step.
var ErrBillStatus = errors.New("this is not possible in the current state of the bill")

// SetNumberKey works out NumberKey. Suppliers may start again at 1 each year.
func (b *Bill) SetNumberKey() {
	b.NumberKey = fmt.Sprintf("%s:%s:%d", b.Type, strings.ToUpper(strings.Join(strings.Fields(b.Number), "")), b.IssueDate.Year())
}

// Sign is -1 for a credit note and 1 for an invoice.
func (b *Bill) Sign() decimal.Decimal {
	if b.Type == InvoiceTypeCreditNote {
		return decimal.NewFromInt(-1)
	}
	return decimal.NewFromInt(1)
}

// Approval is what is decided when a bill is accepted.
type Approval struct {
	VATPeriod     string
	VATCredit     VATCredit
	ExchangeRate  decimal.Decimal
	LocalCurrency string
	By            string
	At            time.Time
}

// VAT can be deducted in the month it became due or in the twelve after it.
const maxVATDelay = 12

// Approve accepts a bill for payment and puts it in the purchase ledger of a month.
func (b *Bill) Approve(in Approval) error {
	if b.Status != BillStatusReceived {
		return ErrBillStatus
	}
	period, err := time.Parse("2006-01", in.VATPeriod)
	if err != nil {
		return errors.New("VAT period is not valid, write it like 2026-12")
	}
	first := time.Date(b.IssueDate.Year(), b.IssueDate.Month(), 1, 0, 0, 0, 0, time.UTC)
	if period.Before(first) || period.After(first.AddDate(0, maxVATDelay, 0)) {
		return fmt.Errorf("the VAT period must be the month of the invoice or one of the %d months after it", maxVATDelay)
	}
	if in.VATCredit != VATCreditFull && in.VATCredit != VATCreditPartial && in.VATCredit != VATCreditNone {
		return errors.New("choose how much of the VAT can be deducted")
	}
	if b.Currency == in.LocalCurrency {
		in.ExchangeRate = decimal.NewFromInt(1)
	} else if !in.ExchangeRate.IsPositive() {
		return fmt.Errorf("enter the exchange rate, the purchase ledger is in %s", in.LocalCurrency)
	}
	b.Status, b.VATPeriod, b.VATCredit, b.ExchangeRate, b.LocalCurrency = BillStatusApproved, in.VATPeriod, in.VATCredit, in.ExchangeRate, in.LocalCurrency
	b.ApprovedBy, b.ApprovedAt, b.UpdatedAt = in.By, &in.At, in.At
	return nil
}

// Reject refuses a bill that was not paid. It leaves the purchase ledger.
func (b *Bill) Reject(reason string) error {
	if b.Status != BillStatusReceived && b.Status != BillStatusApproved {
		return ErrBillStatus
	}
	b.clearApproval()
	b.Status, b.RejectReason = BillStatusRejected, reason
	return nil
}

// Pay notes that an approved bill was paid or, for a credit note, settled.
func (b *Bill) Pay(date time.Time, note string) error {
	if b.Status != BillStatusApproved {
		return ErrBillStatus
	}
	b.Status, b.PaidDate, b.PaidNote = BillStatusPaid, &date, note
	return nil
}

// Reopen takes back the last step.
func (b *Bill) Reopen() error {
	switch b.Status {
	case BillStatusPaid:
		b.Status, b.PaidDate, b.PaidNote = BillStatusApproved, nil, ""
	case BillStatusApproved, BillStatusRejected:
		b.clearApproval()
		b.Status, b.RejectReason = BillStatusReceived, ""
	default:
		return ErrBillStatus
	}
	return nil
}

func (b *Bill) clearApproval() {
	b.VATPeriod, b.VATCredit, b.ExchangeRate, b.LocalCurrency, b.ApprovedBy, b.ApprovedAt = "", "", decimal.Zero, "", "", nil
}

// LedgerRow is one bill in the purchase ledger, in the currency of the tenant's VAT.
type LedgerRow struct {
	FullBase     decimal.Decimal `json:"fullBase"` // VAT that can be deducted in full
	FullVAT      decimal.Decimal `json:"fullVat"`
	PartialBase  decimal.Decimal `json:"partialBase"`
	PartialVAT   decimal.Decimal `json:"partialVat"`
	NoCreditBase decimal.Decimal `json:"noCreditBase"` // no VAT charged, or none that can be deducted
	NoCreditVAT  decimal.Decimal `json:"noCreditVat"`
	SelfAssessed decimal.Decimal `json:"selfAssessedBase"` // the tenant must charge itself the VAT
}

// Add returns the sum of two rows.
func (l LedgerRow) Add(o LedgerRow) LedgerRow {
	return LedgerRow{l.FullBase.Add(o.FullBase), l.FullVAT.Add(o.FullVAT), l.PartialBase.Add(o.PartialBase), l.PartialVAT.Add(o.PartialVAT),
		l.NoCreditBase.Add(o.NoCreditBase), l.NoCreditVAT.Add(o.NoCreditVAT), l.SelfAssessed.Add(o.SelfAssessed)}
}

// Ledger returns the amounts of an approved bill for the purchase ledger.
func (b *Bill) Ledger() LedgerRow {
	local := func(amount decimal.Decimal) decimal.Decimal { return amount.Mul(b.ExchangeRate).Mul(b.Sign()).Round(2) }
	taxed, untaxed, selfAssessed := decimal.Zero, decimal.Zero, decimal.Zero
	for _, vat := range b.VATBreakdown {
		switch {
		case vat.Category == VATReverseCharge || vat.Category == VATIntraCommunity:
			selfAssessed = selfAssessed.Add(vat.Taxable)
		case vat.Rate.IsPositive():
			taxed = taxed.Add(vat.Taxable)
		default:
			untaxed = untaxed.Add(vat.Taxable)
		}
	}
	tax := local(b.TaxTotal)
	if b.TaxCurrency != "" && b.TaxCurrency == b.LocalCurrency {
		tax = b.TaxTotalLocal.Mul(b.Sign()) // as the supplier declared it
	}
	row := LedgerRow{NoCreditBase: local(untaxed), SelfAssessed: local(selfAssessed)}
	switch b.VATCredit {
	case VATCreditFull:
		row.FullBase, row.FullVAT = local(taxed), tax
	case VATCreditPartial:
		row.PartialBase, row.PartialVAT = local(taxed), tax
	default:
		row.NoCreditBase, row.NoCreditVAT = row.NoCreditBase.Add(local(taxed)), tax
	}
	return row
}

// Warnings lists why someone should look at a bill twice before approving it.
func (b *Bill) Warnings(supplierIBAN string) []string {
	warnings := append([]string{}, b.Problems...)
	switch {
	case b.IBAN == "" || b.IBAN == supplierIBAN:
	case supplierIBAN == "":
		warnings = append(warnings, "This is the first bill with a bank account of this supplier. Confirm IBAN "+b.IBAN+" with them.")
	default:
		warnings = append(warnings, "The bank account changed from "+supplierIBAN+" to "+b.IBAN+". Call the supplier on a number you already know before you pay.")
	}
	if b.Payee != "" {
		warnings = append(warnings, "The money goes to "+b.Payee+" and not to the supplier.")
	}
	return warnings
}

// DeliveryStatus is how far the e-invoice of an issued invoice got.
type DeliveryStatus string

const (
	DeliveryQueued DeliveryStatus = "queued"
	DeliverySent   DeliveryStatus = "sent" // accepted by the provider
	DeliveryFailed DeliveryStatus = "failed"
)

// Delivery tracks the sending of an invoice through the e-invoice provider.
type Delivery struct {
	Status      DeliveryStatus `json:"status" bson:"status"`
	Attempts    int            `json:"attempts" bson:"attempts"`
	NextAttempt time.Time      `json:"-" bson:"nextAttempt"`
	ProviderID  string         `json:"providerId" bson:"providerId"`
	Error       string         `json:"error" bson:"error"`
	SentAt      *time.Time     `json:"sentAt" bson:"sentAt"`
}

// CanDeliver reports whether an issued invoice has all that the e-invoice network needs.
func (i *Invoice) CanDeliver() bool {
	return i.Seller != nil && i.Buyer != nil && IsEUCountry(i.Seller.Address.Country) && i.Seller.ElectronicAddress != "" && i.Buyer.ElectronicAddress != "" &&
		cmp.Or(i.BuyerReference, i.PurchaseOrder) != "" && i.Status != InvoiceStatusDraft && i.Status != InvoiceStatusCancelled
}

// Party returns the supplier as the seller of a bill.
func (s *Supplier) Party() *InvoiceParty {
	return &InvoiceParty{Name: s.Name, VATNumber: s.VATNumber, RegistrationNumber: s.RegistrationNumber, Address: s.Address,
		Email: s.Email, Phone: s.Phone, IBAN: s.IBAN, BIC: s.BIC, ElectronicAddress: s.ElectronicAddress}
}
