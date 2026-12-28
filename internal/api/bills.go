package api

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/einvoice"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

const providerName = "e-invoice provider" // in the activity log, in place of a user

type billView struct {
	domain.Bill
	Overdue  bool     `json:"overdue"`
	HasFile  bool     `json:"hasFile"`
	Warnings []string `json:"warnings"` // only when one bill is loaded, like the name of the project
	Project  string   `json:"projectName"`
}

type billInput struct {
	SupplierID       *uuid.UUID          `json:"supplierId"`
	Type             *domain.InvoiceType `json:"type"`
	Number           *string             `json:"number"`
	IssueDate        *string             `json:"issueDate"`
	DueDate          *string             `json:"dueDate"`
	SupplyDate       *string             `json:"supplyDate"`
	Currency         *string             `json:"currency"`
	IBAN             *string             `json:"iban"`
	PaymentReference *string             `json:"paymentReference"`
	PurchaseOrder    *string             `json:"purchaseOrder"`
	Notes            *string             `json:"notes"`
	ProjectID        *uuid.UUID          `json:"projectId"` // when it is created; see setBillProject
	VAT              *[]struct {
		Category domain.VATCategory `json:"category"`
		Rate     decimal.Decimal    `json:"rate"`
		Taxable  decimal.Decimal    `json:"taxable"`
		Tax      decimal.Decimal    `json:"tax"`
	} `json:"vatBreakdown"`
}

func billVersion(b *domain.Bill) *int64 { return &b.Version }

// RegisterBills adds the endpoints for invoices from suppliers.
func (a *API) RegisterBills(rt *httpapi.Router) {
	bills := base + "/bills"
	rt.Handle("GET "+bills, "purchase:read", a.listBills)
	rt.Handle("POST "+bills, "purchase:write", a.createBill)
	rt.Handle("GET "+bills+"/stats", "purchase:read", a.billStats)
	rt.Handle("GET "+bills+"/vat-ledger", "purchase:read", a.vatLedger)
	rt.Handle("POST "+bills+"/import", "purchase:write", a.importBill)
	rt.Handle("POST "+bills+"/incoming", httpapi.Public, a.incomingBill)
	rt.Handle("GET "+bills+"/{id}", "purchase:read", a.getBill)
	rt.Handle("PATCH "+bills+"/{id}", "purchase:write", a.updateBill)
	rt.Handle("PUT "+bills+"/{id}/project", "purchase:write", a.setBillProject)
	rt.Handle("DELETE "+bills+"/{id}", "purchase:delete", a.deleteBill)
	rt.Handle("GET "+bills+"/{id}/xml", "purchase:read", a.billFile)
	rt.Handle("POST "+bills+"/{id}/approve", approvePurchases, a.approveBill)
	rt.Handle("POST "+bills+"/{id}/reject", approvePurchases, a.rejectBill)
	rt.Handle("POST "+bills+"/{id}/pay", auth.PurchasePay, a.payBill)
	rt.Handle("POST "+bills+"/{id}/reopen", "purchase:read", a.reopenBill)
}

func newBillView(b domain.Bill) billView {
	open := b.Status == domain.BillStatusReceived || b.Status == domain.BillStatusApproved
	return billView{Bill: b, Overdue: open && b.DueDate != nil && b.DueDate.Before(today()), HasFile: b.Source != domain.BillSourceManual, Warnings: []string{}}
}

// billDetail adds the warnings that whoever approves the bill must see.
func (a *API) billDetail(ctx context.Context, b *domain.Bill) (*billView, error) {
	supplier, err := a.suppliers.Get(ctx, b.TenantID.String(), b.SupplierID.String())
	if err != nil {
		return nil, err
	}
	view := newBillView(*b)
	if b.Status == domain.BillStatusReceived {
		view.Warnings = b.Warnings(supplier.IBAN)
	}
	if b.ProjectID != nil {
		projects, err := a.projectNames(ctx, b.TenantID.String(), []uuid.UUID{*b.ProjectID})
		if err != nil {
			return nil, err
		}
		view.Project = projects[*b.ProjectID]
	}
	return &view, nil
}

func (a *API) listBills(r *httpapi.Request) (interface{}, error) {
	filter := repository.SearchFilter(r.Query("search"), "number", "seller.name", "seller.vatNumber")
	if supplier := r.Query("supplierId"); supplier != "" {
		filter["supplierId"] = supplier
	}
	if project := r.Query("projectId"); project != "" {
		filter["projectId"] = project
	}
	switch status := r.Query("status"); status {
	case "":
	case "overdue":
		filter["status"], filter["dueDate"] = bson.M{"$in": bson.A{domain.BillStatusReceived, domain.BillStatusApproved}}, bson.M{"$lt": today()}
	default:
		filter["status"] = status
	}
	if err := dateRange(r, filter, "issueDate"); err != nil {
		return nil, err
	}
	page, err := a.bills.List(r.Context(), r.TenantID(), filter, r.ListOptions(map[string]string{
		"number": "number", "issueDate": "issueDate", "dueDate": "dueDate", "total": "total", "createdAt": "createdAt"}))
	if err != nil {
		return nil, err
	}
	return convertPage(page, newBillView), nil
}

func (a *API) loadBill(r *httpapi.Request) (*domain.Bill, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	return a.bills.Get(r.Context(), r.TenantID(), id)
}

func (a *API) getBill(r *httpapi.Request) (interface{}, error) {
	bill, err := a.loadBill(r)
	if err != nil {
		return nil, err
	}
	return a.billDetail(r.Context(), bill)
}

func (in *billInput) apply(b *domain.Bill) error {
	set(&b.Type, in.Type)
	set(&b.Number, in.Number)
	set(&b.Currency, in.Currency)
	set(&b.IBAN, in.IBAN)
	set(&b.Reference, in.PaymentReference)
	set(&b.PurchaseOrder, in.PurchaseOrder)
	set(&b.Notes, in.Notes)
	if b.Type != domain.InvoiceTypeStandard && b.Type != domain.InvoiceTypeCreditNote {
		return apperr.InvalidArgument("type is not valid")
	}
	b.Number, b.Currency = strings.TrimSpace(b.Number), strings.ToUpper(strings.TrimSpace(b.Currency))
	if err := cmp.Or(checkText("number", b.Number, true), checkText("payment reference", b.Reference, false), checkText("purchase order", b.PurchaseOrder, false),
		checkText("notes", b.Notes, false), normalize(normalized{&b.IBAN, domain.NormalizeIBAN})); err != nil {
		return err
	}
	if len(b.Number) > 200 {
		return apperr.InvalidArgument("number is too long")
	}
	if !currencyCode.MatchString(b.Currency) {
		return apperr.InvalidArgument("currency is not valid")
	}
	for field, change := range map[string]struct {
		target **time.Time
		value  *string
	}{"due date": {&b.DueDate, in.DueDate}, "supply date": {&b.SupplyDate, in.SupplyDate}} {
		if change.value == nil {
			continue
		}
		date, err := parseDate(field, *change.value)
		if err != nil {
			return err
		}
		*change.target = date
	}
	if in.IssueDate != nil {
		issued, err := parseDate("issue date", *in.IssueDate)
		if err != nil {
			return err
		}
		if issued != nil {
			b.IssueDate = *issued
		}
	}
	if b.IssueDate.IsZero() {
		return apperr.InvalidArgument("issue date is required")
	}
	if b.DueDate != nil && b.DueDate.Before(b.IssueDate) {
		return apperr.InvalidArgument("the due date cannot be before the issue date")
	}
	b.SetNumberKey()
	b.UpdatedAt = now()
	if in.VAT == nil {
		return nil
	}
	if len(*in.VAT) == 0 || len(*in.VAT) > 20 {
		return apperr.InvalidArgument("enter between 1 and 20 amounts")
	}
	b.VATBreakdown, b.Subtotal, b.TaxTotal = []domain.VATSubtotal{}, decimal.Zero, decimal.Zero
	for n, row := range *in.VAT {
		if err := cmp.Or(checkAmount("net amount", row.Taxable), checkAmount("VAT", row.Tax), checkAmount("VAT rate", row.Rate)); err != nil {
			return apperr.InvalidArgument("amount %d: %s", n+1, err)
		}
		if row.Rate.IsPositive() {
			row.Category = domain.VATStandard
		}
		if !row.Category.IsValid() || row.Rate.GreaterThan(decimal.NewFromInt(100)) || (row.Category == domain.VATStandard) != row.Rate.IsPositive() {
			return apperr.InvalidArgument("amount %d: choose a VAT rate, or the reason for no VAT", n+1)
		}
		vat := domain.VATSubtotal{Category: row.Category, Rate: row.Rate, Taxable: row.Taxable.Round(2), Tax: row.Tax.Round(2), Reason: row.Category.Reason()}
		b.VATBreakdown = append(b.VATBreakdown, vat)
		b.Subtotal, b.TaxTotal = b.Subtotal.Add(vat.Taxable), b.TaxTotal.Add(vat.Tax)
	}
	b.Total = b.Subtotal.Add(b.TaxTotal)
	b.Payable, b.Problems = b.Total, einvoice.VATProblems(b.VATBreakdown)
	return nil
}

func billExists(err error, b *domain.Bill) error {
	if apperr.Is(err, apperr.CodeAlreadyExists) {
		return apperr.AlreadyExists("bill %s of %s was already entered", b.Number, b.Seller.Name)
	}
	return err
}

func (a *API) createBill(r *httpapi.Request) (interface{}, error) {
	var in billInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if in.SupplierID == nil || in.VAT == nil {
		return nil, apperr.InvalidArgument("supplier and amounts are required")
	}
	supplier, err := a.suppliers.Get(r.Context(), r.TenantID(), in.SupplierID.String())
	if err != nil {
		return nil, err
	}
	if err := a.checkProject(r, in.ProjectID, nil); err != nil {
		return nil, err
	}
	bill := &domain.Bill{ProjectID: in.ProjectID, ID: uuid.New(), TenantID: r.Tenant, SupplierID: supplier.ID, Type: domain.InvoiceTypeStandard, Status: domain.BillStatusReceived,
		Source: domain.BillSourceManual, Lines: []domain.BillLine{}, Seller: supplier.Party(), IBAN: supplier.IBAN, BIC: supplier.BIC, CreatedAt: now()}
	if err := in.apply(bill); err != nil {
		return nil, err
	}
	if err := a.bills.Insert(r.Context(), bill); err != nil {
		return nil, billExists(err, bill)
	}
	a.record(r, "bill", "received", bill.ID, bill.Number, supplier.Name)
	view, err := a.billDetail(r.Context(), bill)
	return httpapi.Created(view), err
}

func (a *API) updateBill(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in billInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	var supplier *domain.Supplier
	if in.SupplierID != nil {
		if supplier, err = a.suppliers.Get(r.Context(), r.TenantID(), in.SupplierID.String()); err != nil {
			return nil, err
		}
	}
	var edited *domain.Bill
	bill, err := mutate(r.Context(), a.bills, r.TenantID(), id, billVersion, func(b *domain.Bill) error {
		edited = b
		if b.Source != domain.BillSourceManual {
			return apperr.Conflict("an e-invoice cannot be edited, reject it and ask the supplier for a corrected one")
		}
		if b.Status != domain.BillStatusReceived {
			return apperr.Conflict("a bill that is %s cannot be edited", b.Status)
		}
		if supplier != nil {
			b.SupplierID, b.Seller = supplier.ID, supplier.Party()
		}
		return in.apply(b)
	})
	if err != nil {
		return nil, billExists(err, edited)
	}
	a.record(r, "bill", "updated", bill.ID, bill.Number, bill.Seller.Name)
	return a.billDetail(r.Context(), bill)
}

// deleteBill removes a bill that was typed in by mistake. E-invoices must be kept.
func (a *API) deleteBill(r *httpapi.Request) (interface{}, error) {
	bill, err := a.loadBill(r)
	if err != nil {
		return nil, err
	}
	if bill.Source != domain.BillSourceManual {
		return nil, apperr.Conflict("an e-invoice must be kept, reject it instead")
	}
	if bill.Status != domain.BillStatusReceived && bill.Status != domain.BillStatusRejected {
		return nil, apperr.Conflict("a bill that is %s cannot be deleted", bill.Status)
	}
	if err := a.bills.Delete(r.Context(), r.TenantID(), bill.ID.String(), bson.M{"status": bill.Status, "version": bill.Version}); err != nil {
		return nil, err
	}
	a.record(r, "bill", "deleted", bill.ID, bill.Number, bill.Seller.Name)
	return nil, nil
}

func billFileKey(tenant, id uuid.UUID) string { return tenant.String() + "/bills/" + id.String() }

func (a *API) billFile(r *httpapi.Request) (interface{}, error) {
	bill, err := a.loadBill(r)
	if err != nil {
		return nil, err
	}
	if bill.Source == domain.BillSourceManual {
		return nil, apperr.NotFound("this bill has no e-invoice")
	}
	data, err := a.files.Download(r.Context(), DocumentBucket, billFileKey(bill.TenantID, bill.ID))
	if err != nil {
		return nil, err
	}
	return &httpapi.File{Name: unsafeInName.ReplaceAllString(bill.Number, "-") + ".xml", ContentType: "application/xml", Data: data}, nil
}

var unsafeInName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// receiveBill stores an e-invoice. It returns false if the same file came in before.
func (a *API) receiveBill(ctx context.Context, tenant uuid.UUID, company *domain.Company, received *einvoice.Received, data []byte, source domain.BillSource) (*domain.Bill, bool, error) {
	sum := sha256.Sum256(data)
	bill := &received.Bill
	bill.ID, bill.TenantID, bill.Status, bill.Source, bill.Checksum = uuid.New(), tenant, domain.BillStatusReceived, source, hex.EncodeToString(sum[:])
	bill.CreatedAt, bill.UpdatedAt = now(), now()
	bill.SetNumberKey()
	if buyer := received.Buyer.VATNumber; company.VATNumber != "" && buyer != "" && buyer != company.VATNumber {
		bill.Problems = append(bill.Problems, "It is addressed to "+received.Buyer.Name+", VAT number "+buyer+", and not to your company.")
	}
	supplier, added, err := a.supplierOf(ctx, tenant, bill.Seller)
	if err != nil {
		return nil, false, err
	}
	bill.SupplierID = supplier.ID
	same := func() (*domain.Bill, bool, error) {
		existing, err := a.bills.FindOne(ctx, tenant.String(), bson.M{"supplierId": supplier.ID, "numberKey": bill.NumberKey})
		if err != nil {
			return nil, false, err
		}
		if existing.Checksum != bill.Checksum {
			return nil, false, apperr.AlreadyExists("there already is another bill %s of %s", bill.Number, bill.Seller.Name)
		}
		return existing, false, nil
	}
	if existing, _, err := same(); !apperr.Is(err, apperr.CodeNotFound) {
		return existing, false, err
	}
	key := billFileKey(tenant, bill.ID)
	if err := a.files.Upload(ctx, DocumentBucket, key, data, "application/xml"); err != nil {
		return nil, false, err
	}
	if err := a.bills.Insert(ctx, bill); err != nil {
		a.undo(ctx, "delete file", func(ctx context.Context) error { return a.files.Delete(ctx, DocumentBucket, key) })
		if apperr.Is(err, apperr.CodeAlreadyExists) {
			return same()
		}
		return nil, false, err
	}
	if added {
		a.recordAs(ctx, tenant, uuid.Nil, providerName, "supplier", "created", supplier.ID, supplier.Name, "from bill", bill.Number)
	}
	return bill, true, nil
}

func readBill(data []byte) (*einvoice.Received, error) {
	received, err := einvoice.Read(data)
	if errors.Is(err, einvoice.ErrNotUBL) {
		return nil, apperr.InvalidArgument("this file is not an e-invoice in UBL 2.1 format")
	}
	if err != nil {
		return nil, apperr.InvalidArgument("the e-invoice cannot be read: %s", err)
	}
	return received, nil
}

// readUpload returns the content of the uploaded file.
func readUpload(r *httpapi.Request) ([]byte, error) {
	r.Body = io.NopCloser(io.LimitReader(r.Body, maxFileSize+1<<20))
	file, _, err := r.FormFile("file")
	if err != nil {
		return nil, apperr.InvalidArgument("choose a file of at most %d MB", maxFileSize>>20)
	}
	defer file.Close()
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read upload: %w", err)
	}
	if len(data) == 0 || len(data) > maxFileSize {
		return nil, apperr.InvalidArgument("choose a file of at most %d MB", maxFileSize>>20)
	}
	return data, nil
}

// importBill reads an e-invoice that a user uploads.
func (a *API) importBill(r *httpapi.Request) (interface{}, error) {
	data, err := readUpload(r)
	if err != nil {
		return nil, err
	}
	received, err := readBill(data)
	if err != nil {
		return nil, err
	}
	company, err := a.company(r)
	if err != nil {
		return nil, err
	}
	bill, isNew, err := a.receiveBill(r.Context(), r.Tenant, company, received, data, domain.BillSourceUpload)
	if err != nil {
		return nil, err
	}
	if !isNew {
		return nil, billExists(apperr.AlreadyExists("bill"), bill)
	}
	a.record(r, "bill", "received", bill.ID, bill.Number, bill.Seller.Name)
	view, err := a.billDetail(r.Context(), bill)
	return httpapi.Created(view), err
}

// incomingBill is called by the e-invoice provider with an e-invoice for one of the
// tenants. The provider repeats messages, so receiving one twice changes nothing.
func (a *API) incomingBill(r *httpapi.Request) (interface{}, error) {
	if a.provider == nil {
		return nil, apperr.ServiceUnavailable("no e-invoice provider is set up")
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxFileSize+1))
	if err != nil || len(data) > maxFileSize {
		return nil, apperr.InvalidArgument("invalid request")
	}
	if !a.provider.Verify(r.Header.Get("X-Signature"), data, time.Now()) {
		return nil, apperr.Unauthorized("invalid signature")
	}
	received, err := readBill(data)
	if err != nil {
		return nil, err
	}
	company, err := a.companyAt(r.Context(), received.Buyer.ElectronicAddress)
	if err != nil {
		return nil, err
	}
	bill, isNew, err := a.receiveBill(r.Context(), company.TenantID, company, received, data, domain.BillSourceNetwork)
	if err != nil {
		return nil, err
	}
	if isNew {
		a.recordAs(r.Context(), company.TenantID, uuid.Nil, providerName, "bill", "received", bill.ID, bill.Number, bill.Seller.Name)
	}
	return map[string]interface{}{"id": bill.ID, "received": true}, nil
}

func atAddress(address string) bson.M {
	return bson.M{"electronicAddress": bson.M{"$regex": "^" + regexp.QuoteMeta(address) + "$", "$options": "i"}}
}

// companyAt finds the tenant that an electronic address belongs to. No user asks for
// this, the message was signed by the provider.
func (a *API) companyAt(ctx context.Context, address string) (*domain.Company, error) {
	if address == "" {
		return nil, apperr.InvalidArgument("the e-invoice has no electronic address of the buyer")
	}
	found, err := a.companies.FindInAllTenants(ctx, atAddress(address), 2)
	if err != nil {
		return nil, err
	}
	if len(found) != 1 {
		return nil, apperr.NotFound("no company receives e-invoices at %s", address)
	}
	return &found[0], nil
}

// changeBill runs one step of a bill and notes it in the activity log.
func (a *API) changeBill(r *httpapi.Request, action, detail string, change func(*domain.Bill) error) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	bill, err := mutate(r.Context(), a.bills, r.TenantID(), id, billVersion, func(b *domain.Bill) error {
		err := change(b)
		b.UpdatedAt = now()
		if errors.Is(err, domain.ErrBillStatus) {
			return apperr.Conflict("this cannot be done with a bill that is %s", b.Status)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	a.record(r, "bill", action, bill.ID, bill.Number, detail)
	return a.billDetail(r.Context(), bill)
}

func (a *API) approveBill(r *httpapi.Request) (interface{}, error) {
	var in struct {
		VATPeriod    string           `json:"vatPeriod"` // this month if left out
		VATCredit    domain.VATCredit `json:"vatCredit"`
		ExchangeRate decimal.Decimal  `json:"exchangeRate"`
		Confirm      bool             `json:"confirm"` // the warnings were checked
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := checkAmount("exchange rate", in.ExchangeRate); err != nil {
		return nil, err
	}
	loaded, err := a.loadBill(r)
	if err != nil {
		return nil, err
	}
	supplier, err := a.suppliers.Get(r.Context(), r.TenantID(), loaded.SupplierID.String())
	if err != nil {
		return nil, err
	}
	company, err := a.company(r)
	if err != nil {
		return nil, err
	}
	approval := domain.Approval{VATPeriod: cmp.Or(in.VATPeriod, today().Format("2006-01")), VATCredit: cmp.Or(in.VATCredit, domain.VATCreditFull),
		ExchangeRate: in.ExchangeRate, LocalCurrency: newCompanyView(company).Currency, By: r.Identity.Email, At: now()}
	account := ""
	view, err := a.changeBill(r, "approved", "", func(b *domain.Bill) error {
		if b.SupplierID != supplier.ID {
			return apperr.Conflict("the bill was changed by someone else, reload and try again")
		}
		if warnings := b.Warnings(supplier.IBAN); b.Status == domain.BillStatusReceived && len(warnings) > 0 && !in.Confirm {
			return apperr.Conflict("check and confirm the warnings first: %s", strings.Join(warnings, "\n"))
		}
		account = b.IBAN
		if err := b.Approve(approval); err != nil && !errors.Is(err, domain.ErrBillStatus) {
			return apperr.InvalidArgument("%s", err)
		} else if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// The account was confirmed, so the next bill with it raises no warning
	if normal, err := domain.NormalizeIBAN(account); err == nil && normal != "" && normal != supplier.IBAN {
		detail := accountChange(supplier.IBAN, normal)
		_, err := mutate(r.Context(), a.suppliers, r.TenantID(), supplier.ID.String(), supplierVersion, func(s *domain.Supplier) error {
			s.IBAN, s.BIC, s.UpdatedAt = normal, loaded.BIC, now()
			return nil
		})
		if err != nil {
			return nil, err
		}
		a.record(r, "supplier", "updated", supplier.ID, supplier.Name, detail)
	}
	return view, nil
}

func (a *API) rejectBill(r *httpapi.Request) (interface{}, error) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if err := checkText("reason", in.Reason, true); err != nil {
		return nil, err
	}
	return a.changeBill(r, "rejected", in.Reason, func(b *domain.Bill) error { return b.Reject(in.Reason) })
}

func (a *API) payBill(r *httpapi.Request) (interface{}, error) {
	var in struct {
		PaidAt string `json:"paidAt"`
		Note   string `json:"note"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := checkText("note", in.Note, false); err != nil {
		return nil, err
	}
	date, err := parseDate("payment date", in.PaidAt)
	if err != nil {
		return nil, err
	}
	if date == nil {
		day := today()
		date = &day
	}
	if date.After(now().AddDate(0, 0, 1)) {
		return nil, apperr.InvalidArgument("the payment date cannot be in the future")
	}
	return a.changeBill(r, "paid", in.Note, func(b *domain.Bill) error { return b.Pay(*date, strings.TrimSpace(in.Note)) })
}

func (a *API) reopenBill(r *httpapi.Request) (interface{}, error) {
	return a.changeBill(r, "reopened", "", func(b *domain.Bill) error {
		if needed := map[bool]string{true: auth.PurchasePay, false: approvePurchases}[b.Status == domain.BillStatusPaid]; !r.May(needed) {
			return apperr.Forbidden("you do not have permission to do this")
		}
		if b.BankLineID != nil {
			return apperr.Conflict("this bill is matched with a bank transaction, undo the match first")
		}
		return b.Reopen()
	})
}

func (a *API) billStats(r *httpapi.Request) (interface{}, error) {
	var rows []struct {
		ID struct {
			Status   domain.BillStatus  `bson:"status"`
			Type     domain.InvoiceType `bson:"type"`
			Currency string             `bson:"currency"`
		} `bson:"_id"`
		Count   int             `bson:"count"`
		Overdue int             `bson:"overdue"`
		Payable decimal.Decimal `bson:"payable"`
	}
	late := bson.M{"$and": bson.A{bson.M{"$ne": bson.A{"$dueDate", nil}}, bson.M{"$lt": bson.A{"$dueDate", today()}}}}
	err := a.bills.Aggregate(r.Context(), r.TenantID(), []bson.M{{"$group": bson.M{
		"_id": bson.M{"status": "$status", "type": "$type", "currency": "$currency"}, "count": bson.M{"$sum": 1},
		"overdue": bson.M{"$sum": bson.M{"$cond": bson.A{late, 1, 0}}}, "payable": bson.M{"$sum": "$payable"}}}}, &rows)
	if err != nil {
		return nil, err
	}
	counts, overdue := map[domain.BillStatus]int{}, 0
	toPay := map[string]decimal.Decimal{}
	for _, row := range rows {
		counts[row.ID.Status] += row.Count
		if row.ID.Status == domain.BillStatusReceived || row.ID.Status == domain.BillStatusApproved {
			overdue += row.Overdue
		}
		if row.ID.Status == domain.BillStatusApproved {
			toPay[row.ID.Currency] = toPay[row.ID.Currency].Add(row.Payable.Mul((&domain.Bill{Type: row.ID.Type}).Sign()))
		}
	}
	return map[string]interface{}{"received": counts[domain.BillStatusReceived], "approved": counts[domain.BillStatusApproved],
		"rejected": counts[domain.BillStatusRejected], "paid": counts[domain.BillStatusPaid], "overdue": overdue, "toPay": toPay}, nil
}

type ledgerEntry struct {
	ID        uuid.UUID          `json:"id"`
	Number    string             `json:"number"`
	Type      domain.InvoiceType `json:"type"`
	IssueDate time.Time          `json:"issueDate"`
	Supplier  string             `json:"supplier"`
	VATNumber string             `json:"vatNumber"`
	domain.LedgerRow
}

// vatLedger lists the approved bills of a month with the VAT that can be deducted.
func (a *API) vatLedger(r *httpapi.Request) (interface{}, error) {
	period := cmp.Or(r.Query("period"), today().Format("2006-01"))
	if _, err := time.Parse("2006-01", period); err != nil {
		return nil, apperr.InvalidArgument("period is not valid, write it like 2026-12")
	}
	bills, err := a.bills.Find(r.Context(), r.TenantID(), bson.M{"vatPeriod": period, "status": bson.M{"$in": bson.A{domain.BillStatusApproved, domain.BillStatusPaid}}})
	if err != nil {
		return nil, err
	}
	company, err := a.company(r)
	if err != nil {
		return nil, err
	}
	total := domain.LedgerRow{}
	entries := mapSlice(bills, func(b domain.Bill) ledgerEntry {
		row := b.Ledger()
		total = total.Add(row)
		return ledgerEntry{b.ID, b.Number, b.Type, b.IssueDate, b.Seller.Name, b.Seller.VATNumber, row}
	})
	return map[string]interface{}{"period": period, "currency": newCompanyView(company).Currency, "entries": entries, "total": total}, nil
}
