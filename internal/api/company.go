package api

import (
	"cmp"
	"net/mail"
	"strings"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	apperr "github.com/ims-erp/system/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
)

type companyView struct {
	domain.Company
	Currency string `json:"currency"` // in which its country states VAT
	Provider bool   `json:"provider"` // e-invoices are exchanged automatically
	Online   bool   `json:"onlinePayments"`
}

func companyVersion(c *domain.Company) *int64 { return &c.Version }

func newCompanyView(company *domain.Company) companyView {
	return companyView{Company: *company, Currency: cmp.Or(domain.VATCurrency(company.Address.Country), domain.DefaultCurrency)}
}

// company returns the seller, which is empty until someone fills it in.
func (a *API) company(r *httpapi.Request) (*domain.Company, error) {
	company, err := a.companies.Get(r.Context(), r.TenantID(), r.TenantID())
	if apperr.Is(err, apperr.CodeNotFound) {
		return &domain.Company{ID: r.Tenant, TenantID: r.Tenant, Numbering: domain.NumberingYearly}, nil
	}
	return company, err
}

func (a *API) getCompany(r *httpapi.Request) (interface{}, error) {
	company, err := a.company(r)
	if err != nil {
		return nil, err
	}
	return a.companyDetail(company), nil
}

func (a *API) companyDetail(company *domain.Company) companyView {
	view := newCompanyView(company)
	view.Provider = a.provider != nil
	view.Online = a.stripeFor(company.TenantID.String()) != nil
	return view
}

// updateCompany replaces the details of the seller. Invoices that were issued before
// keep the old ones. It has its own permission because clients pay to this IBAN.
func (a *API) updateCompany(r *httpapi.Request) (interface{}, error) {
	var in domain.Company
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := normalizeCompany(&in); err != nil {
		return nil, err
	}
	if in.ElectronicAddress != "" { // incoming e-invoices are given to the company at the address
		others, err := a.companies.FindInAllTenants(r.Context(), merge(atAddress(in.ElectronicAddress), bson.M{"_id": bson.M{"$ne": r.TenantID()}}), 1)
		if err != nil {
			return nil, err
		}
		if len(others) > 0 {
			return nil, apperr.Conflict("another company already uses this Peppol address")
		}
	}
	fill := func(c *domain.Company) error {
		in.ID, in.TenantID, in.Version, in.UpdatedAt = r.Tenant, r.Tenant, c.Version, now()
		*c = in
		return nil
	}
	company, err := mutate(r.Context(), a.companies, r.TenantID(), r.TenantID(), companyVersion, fill)
	if apperr.Is(err, apperr.CodeNotFound) {
		company = &domain.Company{}
		_ = fill(company)
		err = a.companies.Insert(r.Context(), company)
	}
	if err != nil {
		return nil, err
	}
	a.record(r, "company", "updated", uuid.UUID(r.Tenant), company.Name)
	return a.companyDetail(company), nil
}

func normalizeCompany(c *domain.Company) error {
	for field, value := range map[string]*string{"name": &c.Name, "registration number": &c.RegistrationNumber, "email": &c.Email, "phone": &c.Phone,
		"street": &c.Address.Street, "city": &c.Address.City, "state": &c.Address.State, "postal code": &c.Address.PostalCode} {
		*value = strings.TrimSpace(*value)
		if err := checkText(field, *value, field == "name" || field == "street" || field == "city"); err != nil {
			return err
		}
	}
	if c.Email != "" {
		if _, err := mail.ParseAddress(c.Email); err != nil {
			return apperr.InvalidArgument("enter a valid email address")
		}
	}
	if strings.TrimSpace(c.Address.Country) == "" {
		return apperr.InvalidArgument("country is required")
	}
	c.Numbering = cmp.Or(c.Numbering, domain.NumberingYearly)
	if c.Numbering != domain.NumberingYearly && c.Numbering != domain.NumberingContinuous {
		return apperr.InvalidArgument("numbering is not valid")
	}
	return normalize(
		normalized{&c.Address.Country, domain.NormalizeCountry}, normalized{&c.VATNumber, domain.NormalizeVATNumber},
		normalized{&c.IBAN, domain.NormalizeIBAN}, normalized{&c.BIC, domain.NormalizeBIC},
		normalized{&c.ElectronicAddress, domain.NormalizeElectronicAddress})
}

type normalized struct {
	value  *string
	change func(string) (string, error)
}

func normalize(fields ...normalized) error {
	for _, field := range fields {
		value, err := field.change(*field.value)
		if err != nil {
			return apperr.InvalidArgument("%s", err)
		}
		*field.value = value
	}
	return nil
}
