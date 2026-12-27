package api

import (
	"context"
	"net/mail"
	"strings"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"go.mongodb.org/mongo-driver/bson"
)

// approvePurchases is the permission to approve and pay bills. Setting the bank account
// of a supplier needs it too, or whoever enters bills could send the money elsewhere.
const approvePurchases = auth.PurchaseApprove

type supplierInput struct {
	Name               *string         `json:"name"`
	VATNumber          *string         `json:"vatNumber"`
	RegistrationNumber *string         `json:"registrationNumber"`
	ElectronicAddress  *string         `json:"electronicAddress"`
	Email              *string         `json:"email"`
	Phone              *string         `json:"phone"`
	Address            *domain.Address `json:"address"`
	IBAN               *string         `json:"iban"`
	BIC                *string         `json:"bic"`
}

func supplierVersion(s *domain.Supplier) *int64 { return &s.Version }

// RegisterSuppliers adds the supplier endpoints.
func (a *API) RegisterSuppliers(rt *httpapi.Router) {
	suppliers := base + "/suppliers"
	rt.Handle("GET "+suppliers, "purchase:read", a.listSuppliers)
	rt.Handle("POST "+suppliers, "purchase:write", a.createSupplier)
	rt.Handle("GET "+suppliers+"/{id}", "purchase:read", a.getSupplier)
	rt.Handle("PATCH "+suppliers+"/{id}", "purchase:write", a.updateSupplier)
	rt.Handle("DELETE "+suppliers+"/{id}", "purchase:delete", a.deleteSupplier)
}

func (in *supplierInput) apply(s *domain.Supplier) error {
	set(&s.Name, in.Name)
	set(&s.VATNumber, in.VATNumber)
	set(&s.RegistrationNumber, in.RegistrationNumber)
	set(&s.ElectronicAddress, in.ElectronicAddress)
	set(&s.Email, in.Email)
	set(&s.Phone, in.Phone)
	set(&s.Address, in.Address)
	set(&s.IBAN, in.IBAN)
	set(&s.BIC, in.BIC)
	for field, value := range map[string]*string{"name": &s.Name, "registration number": &s.RegistrationNumber, "email": &s.Email, "phone": &s.Phone,
		"street": &s.Address.Street, "city": &s.Address.City, "state": &s.Address.State, "postal code": &s.Address.PostalCode} {
		*value = strings.TrimSpace(*value)
		if err := checkText(field, *value, field == "name"); err != nil {
			return err
		}
	}
	if s.Email != "" {
		if _, err := mail.ParseAddress(s.Email); err != nil {
			return apperr.InvalidArgument("enter a valid email address")
		}
	}
	if err := normalize(normalized{&s.Address.Country, domain.NormalizeCountry}, normalized{&s.VATNumber, domain.NormalizeVATNumber},
		normalized{&s.IBAN, domain.NormalizeIBAN}, normalized{&s.BIC, domain.NormalizeBIC}, normalized{&s.ElectronicAddress, domain.NormalizeElectronicAddress}); err != nil {
		return err
	}
	s.Key, s.UpdatedAt = domain.SupplierKey(s.VATNumber, s.RegistrationNumber, s.Address.Country, s.Name), now()
	return nil
}

func (a *API) listSuppliers(r *httpapi.Request) (interface{}, error) {
	return a.suppliers.List(r.Context(), r.TenantID(), repository.SearchFilter(r.Query("search"), "name", "vatNumber", "registrationNumber", "email"),
		r.ListOptions(map[string]string{"name": "name", "createdAt": "createdAt"}))
}

func (a *API) getSupplier(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	return a.suppliers.Get(r.Context(), r.TenantID(), id)
}

func supplierExists(err error) error {
	if apperr.Is(err, apperr.CodeAlreadyExists) {
		return apperr.AlreadyExists("a supplier with this VAT number, registration number or name already exists")
	}
	return err
}

func checkAccountChange(r *httpapi.Request, before, after *domain.Supplier) error {
	if (before.IBAN != after.IBAN || before.BIC != after.BIC) && !r.May(approvePurchases) {
		return apperr.Forbidden("only someone who may approve bills can set the bank account of a supplier")
	}
	return nil
}

func (a *API) createSupplier(r *httpapi.Request) (interface{}, error) {
	var in supplierInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	supplier := &domain.Supplier{ID: uuid.New(), TenantID: r.Tenant, CreatedAt: now()}
	if err := in.apply(supplier); err != nil {
		return nil, err
	}
	if err := checkAccountChange(r, &domain.Supplier{}, supplier); err != nil {
		return nil, err
	}
	if err := a.suppliers.Insert(r.Context(), supplier); err != nil {
		return nil, supplierExists(err)
	}
	a.record(r, "supplier", "created", supplier.ID, supplier.Name)
	return httpapi.Created(supplier), nil
}

func (a *API) updateSupplier(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in supplierInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	detail := ""
	supplier, err := mutate(r.Context(), a.suppliers, r.TenantID(), id, supplierVersion, func(s *domain.Supplier) error {
		before := *s
		if err := in.apply(s); err != nil {
			return err
		}
		detail = accountChange(before.IBAN, s.IBAN)
		return checkAccountChange(r, &before, s)
	})
	if err != nil {
		return nil, supplierExists(err)
	}
	a.record(r, "supplier", "updated", supplier.ID, supplier.Name, detail)
	return supplier, nil
}

func accountChange(before, after string) string {
	if before == after {
		return ""
	}
	return "IBAN changed from " + orNone(before) + " to " + orNone(after)
}

func orNone(text string) string {
	if text == "" {
		return "none"
	}
	return text
}

func (a *API) deleteSupplier(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	supplier, err := a.suppliers.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	bills, err := a.bills.Count(r.Context(), r.TenantID(), bson.M{"supplierId": id})
	if err != nil {
		return nil, err
	}
	if bills > 0 {
		return nil, apperr.Conflict("this supplier has bills and cannot be deleted")
	}
	if err := a.suppliers.Delete(r.Context(), r.TenantID(), id, nil); err != nil {
		return nil, err
	}
	a.record(r, "supplier", "deleted", supplier.ID, supplier.Name)
	return nil, nil
}

// supplierOf finds the sender of an e-invoice, or adds them. The bank account is left
// out on purpose: someone has to confirm it when they approve the first bill.
func (a *API) supplierOf(ctx context.Context, tenant uuid.UUID, party *domain.InvoiceParty) (*domain.Supplier, bool, error) {
	key := domain.SupplierKey(party.VATNumber, party.RegistrationNumber, party.Address.Country, party.Name)
	find := func() (*domain.Supplier, error) {
		return a.suppliers.FindOne(ctx, tenant.String(), bson.M{"key": key})
	}
	supplier, err := find()
	if err == nil || !apperr.Is(err, apperr.CodeNotFound) {
		return supplier, false, err
	}
	supplier = &domain.Supplier{ID: uuid.New(), TenantID: tenant, Key: key, Name: party.Name, VATNumber: party.VATNumber, RegistrationNumber: party.RegistrationNumber,
		ElectronicAddress: party.ElectronicAddress, Email: party.Email, Phone: party.Phone, Address: party.Address, CreatedAt: now(), UpdatedAt: now()}
	err = a.suppliers.Insert(ctx, supplier)
	if apperr.Is(err, apperr.CodeAlreadyExists) { // a simultaneous bill was faster
		supplier, err = find()
		return supplier, false, err
	}
	return supplier, true, err
}
