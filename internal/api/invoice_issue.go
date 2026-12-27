package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/einvoice"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

// maxNumberRetries is how often a number may be taken by someone else before giving up.
const maxNumberRetries = 100

// numberInvoice gives an invoice the number after the last one of its series and calls
// save. The number only counts once it is saved, and the unique index refuses a number
// that someone else just took, so a series has neither gaps nor duplicates.
func (a *API) numberInvoice(ctx context.Context, tenantID string, numbering domain.InvoiceNumbering, i *domain.Invoice) error {
	series, format, legacy := "continuous", "%010d", int64(0)
	if numbering != domain.NumberingContinuous {
		prefix := "INV"
		if i.Type == domain.InvoiceTypeCreditNote {
			prefix = "CN"
		}
		series = fmt.Sprintf("%s-%d", prefix, i.IssueDate.Year())
		format = series + "-%05d"
		if prefix == "INV" { // numbers given out before series existed
			var err error
			if legacy, err = a.counter.Current(ctx, tenantID, fmt.Sprintf("invoice-%d", i.IssueDate.Year())); err != nil {
				return err
			}
		}
	}
	last, err := a.invoices.List(ctx, tenantID, bson.M{"numberSeries": series}, repository.ListOptions{PageSize: 1, SortBy: "sequence"})
	if err != nil {
		return err
	}
	i.NumberSeries, i.Sequence = series, legacy+1
	if len(last.Data) > 0 {
		i.Sequence = max(i.Sequence, last.Data[0].Sequence+1)
	}
	i.SetInvoiceNumber(fmt.Sprintf(format, i.Sequence))
	return nil
}

func isDraftNumber(number string) bool { return strings.HasPrefix(number, "DRAFT-") }

// issueInvoice makes a draft final after checking that it has all an invoice needs.
func (a *API) issueInvoice(r *httpapi.Request, i *domain.Invoice) error {
	company, err := a.company(r)
	if err != nil {
		return err
	}
	client, err := a.clients.Get(r.Context(), r.TenantID(), i.ClientID.String())
	if err != nil {
		return err
	}
	i.Refresh()
	seller, buyer := company.Party(), client.Party()
	problems := i.IssueProblems(seller, buyer)
	if a.provider != nil && seller.ElectronicAddress != "" && buyer.ElectronicAddress != "" && i.BuyerReference == "" && i.PurchaseOrder == "" {
		problems = append(problems, "enter a buyer reference or purchase order, the e-invoice network needs one")
	}
	if len(problems) > 0 {
		return apperr.Conflict("before this invoice can be sent: %s", strings.Join(problems, "; "))
	}
	i.Issue(seller, buyer)
	a.linkPayments(i, company)
	a.queueDelivery(i)
	if isDraftNumber(i.InvoiceNumber) { // older drafts already have their number
		return a.numberInvoice(r.Context(), r.TenantID(), company.Numbering, i)
	}
	return nil
}

// retryNumber repeats save while its number is taken by a simultaneous request.
func retryNumber[T any](save func() (T, error)) (T, error) {
	var result T
	var err error
	for range maxNumberRetries {
		if result, err = save(); !apperr.Is(err, apperr.CodeAlreadyExists) {
			break
		}
	}
	return result, err
}

// balanceInvoice works out what is paid on an invoice from its payments.
func (a *API) balanceInvoice(ctx context.Context, tenantID string, i *domain.Invoice, allowOverpaid bool) error {
	list, err := a.payments.Find(ctx, tenantID, bson.M{"invoiceId": i.ID, "status": bson.M{"$in": bson.A{domain.PaymentStatusCompleted, domain.PaymentStatusRefunded}}})
	if err != nil {
		return err
	}
	paid, refunded := decimal.Zero, decimal.Zero
	var last *time.Time
	for _, payment := range list {
		paid = paid.Add(payment.Kept())
		refunded = refunded.Add(payment.RefundedAmount)
		if payment.ProcessedAt != nil && (last == nil || payment.ProcessedAt.After(*last)) {
			last = payment.ProcessedAt
		}
	}
	if paid.GreaterThan(i.Total.Sub(i.CreditedTotal)) && !allowOverpaid {
		return domain.ErrPaymentExceedsAmount
	}
	i.UpdateBalance(paid, refunded, last)
	return nil
}

// createCreditNote corrects an issued invoice, which may not be changed or deleted
// itself. Without items it credits all that is left.
func (a *API) createCreditNote(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		Reason string `json:"reason"`
		Items  []struct {
			LineID   uuid.UUID       `json:"lineId"`
			Quantity decimal.Decimal `json:"quantity"`
		} `json:"items"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if err := checkText("reason", in.Reason, true); err != nil {
		return nil, err
	}
	var quantities map[uuid.UUID]decimal.Decimal
	if in.Items != nil {
		quantities = map[uuid.UUID]decimal.Decimal{}
		for _, item := range in.Items {
			if _, repeated := quantities[item.LineID]; repeated || !item.Quantity.IsPositive() {
				return nil, apperr.InvalidArgument("enter one quantity above 0 for each item")
			}
			quantities[item.LineID] = item.Quantity
		}
	}
	company, err := a.company(r)
	if err != nil {
		return nil, err
	}
	ctx, tenantID := r.Context(), r.TenantID()
	if a.stripeFor(tenantID) != nil { // a page that a client opened and left should not be in the way
		if _, err := a.closeCheckouts(ctx, tenantID, id, func(p domain.Payment) bool { return !p.ByLink }); err != nil {
			return nil, err
		}
	}
	open, err := a.payments.Count(ctx, tenantID, bson.M{"invoiceId": id, "status": domain.PaymentStatusProcessing})
	if err != nil {
		return nil, err
	}
	if open > 0 {
		return nil, apperr.Conflict("cancel the open payment of this invoice first")
	}

	var note *domain.Invoice
	invoice, err := mutate(ctx, a.invoices, tenantID, id, invoiceVersion, func(i *domain.Invoice) error {
		if i.Type == domain.InvoiceTypeCreditNote || i.SentDate == nil || i.Status == domain.InvoiceStatusDraft || i.Status == domain.InvoiceStatusCancelled {
			return apperr.Conflict("only an invoice that was sent can be credited")
		}
		if err := a.fillParties(r, i, company); err != nil {
			return err
		}
		for line := range quantities {
			if !hasLine(i, line) {
				return apperr.InvalidArgument("an item does not belong to this invoice")
			}
		}
		if note, err = i.Credit(quantities, in.Reason, today(), r.User); err != nil {
			if errors.Is(err, domain.ErrCreditQuantity) || errors.Is(err, domain.ErrNothingCredit) {
				return apperr.Conflict("%s", err)
			}
			return err
		}
		return a.balanceInvoice(ctx, tenantID, i, true)
	})
	if err != nil {
		return nil, err
	}
	a.queueDelivery(note)
	_, err = retryNumber(func() (struct{}, error) {
		if err := a.numberInvoice(ctx, tenantID, company.Numbering, note); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, a.invoices.Insert(ctx, note)
	})
	if err != nil {
		a.undo(ctx, "revert credit", func(ctx context.Context) error {
			_, err := mutate(ctx, a.invoices, tenantID, id, invoiceVersion, func(i *domain.Invoice) error {
				i.UndoCredit(note)
				return a.balanceInvoice(ctx, tenantID, i, true)
			})
			return err
		})
		return nil, err
	}
	a.closeNeedlessCheckouts(ctx, tenantID, invoice.ID) // one may have been opened meanwhile
	a.record(r, "invoice", "credited", invoice.ID, invoice.InvoiceNumber, note.InvoiceNumber+":", in.Reason)
	view, err := a.invoiceView(ctx, note)
	return httpapi.Created(view), err
}

func hasLine(i *domain.Invoice, id uuid.UUID) bool {
	for _, line := range i.Lines {
		if line.ID == id {
			return true
		}
	}
	return false
}

// fillParties adds seller and buyer to an invoice that does not have its own copy: a
// draft, or one that was sent before copies were kept.
func (a *API) fillParties(r *httpapi.Request, i *domain.Invoice, company *domain.Company) error {
	if i.Seller == nil {
		i.Seller = company.Party()
	}
	if i.Buyer == nil {
		client, err := a.clients.Get(r.Context(), r.TenantID(), i.ClientID.String())
		if err != nil {
			return err
		}
		i.Buyer = client.Party()
	}
	return nil
}

// invoiceXML returns the invoice as an EN 16931 e-invoice.
func (a *API) invoiceXML(r *httpapi.Request) (interface{}, error) {
	invoice, err := a.loadInvoice(r)
	if err != nil {
		return nil, err
	}
	if invoice.Status == domain.InvoiceStatusDraft || invoice.Status == domain.InvoiceStatusCancelled {
		return nil, apperr.Conflict("send the invoice first, a draft has no e-invoice")
	}
	if invoice.Seller != nil && !domain.IsEUCountry(invoice.Seller.Address.Country) {
		return nil, apperr.Conflict("e-invoices are available to companies in the EU")
	}
	data, err := einvoice.UBL(invoice)
	if errors.Is(err, einvoice.ErrNotIssued) {
		return nil, apperr.Conflict("this invoice was sent before e-invoices were available")
	}
	if err != nil {
		return nil, err
	}
	return &httpapi.File{Name: invoice.InvoiceNumber + ".xml", ContentType: "application/xml", Data: data}, nil
}
