package domain

import (
	"time"

	"github.com/google/uuid"
)

// InvoiceNumbering is how a company numbers its invoices.
type InvoiceNumbering string

const (
	// NumberingYearly gives INV-2026-00001 and CN-2026-00001, starting again each year.
	NumberingYearly InvoiceNumbering = "yearly"
	// NumberingContinuous gives 0000000001 to invoices and credit notes in one series,
	// as for example Bulgaria requires.
	NumberingContinuous InvoiceNumbering = "continuous"
)

// Company holds the details of the seller that appear on its invoices. A tenant has
// one, stored under the tenant's ID.
type Company struct {
	ID                 uuid.UUID        `json:"-" bson:"_id"`
	TenantID           uuid.UUID        `json:"-" bson:"tenantId"`
	Name               string           `json:"name" bson:"name"`
	VATNumber          string           `json:"vatNumber" bson:"vatNumber"`
	RegistrationNumber string           `json:"registrationNumber" bson:"registrationNumber"`
	Address            Address          `json:"address" bson:"address"`
	Email              string           `json:"email" bson:"email"`
	Phone              string           `json:"phone" bson:"phone"`
	IBAN               string           `json:"iban" bson:"iban"`
	BIC                string           `json:"bic" bson:"bic"`
	ElectronicAddress  string           `json:"electronicAddress" bson:"electronicAddress"`
	Numbering          InvoiceNumbering `json:"numbering" bson:"numbering"`
	PaymentLinksOff    bool             `json:"paymentLinksOff" bson:"paymentLinksOff"` // do not add one to every sent invoice
	UpdatedAt          time.Time        `json:"updatedAt" bson:"updatedAt"`
	Version            int64            `json:"-" bson:"version"`
}

// Party returns the company as the seller of an invoice.
func (c *Company) Party() *InvoiceParty {
	return &InvoiceParty{Name: c.Name, VATNumber: c.VATNumber, RegistrationNumber: c.RegistrationNumber, Address: c.Address,
		Email: c.Email, Phone: c.Phone, IBAN: c.IBAN, BIC: c.BIC, ElectronicAddress: c.ElectronicAddress}
}
