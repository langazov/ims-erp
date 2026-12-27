package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/lang"
	erpmail "github.com/ims-erp/system/internal/mail"
	"github.com/ims-erp/system/internal/payments"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

const (
	stripeName    = "Stripe" // stands for the user in the activity log
	checkoutLease = 2 * time.Minute
	payTokenSize  = 32
)

// registerPayPages adds the endpoints of the public payment page. The token in the
// address is the only key, so an unknown and a revoked one get the same answer.
func (a *API) registerPayPages(rt *httpapi.Router) {
	path := base + "/pay/{token}"
	rt.Handle("GET "+path, httpapi.Public, a.payPage)
	rt.Handle("GET "+path+"/pdf", httpapi.Public, a.payPagePDF)
	rt.Handle("POST "+path+"/checkout", httpapi.Public, a.payPageCheckout)
	rt.Handle("POST "+path+"/refresh", httpapi.Public, a.payPageRefresh)
}

// stripeFor returns Stripe for the one company that its account belongs to, and nil for others.
func (a *API) stripeFor(tenantID string) *payments.Stripe {
	if a.stripe == nil || tenantID != a.stripeTenant {
		return nil
	}
	return a.stripe
}

func (a *API) needStripe(tenantID string) (*payments.Stripe, error) {
	if stripe := a.stripeFor(tenantID); stripe != nil {
		return stripe, nil
	}
	return nil, apperr.ServiceUnavailable("Stripe is not set up, add its secret key to the payment service")
}

func newPayToken() string {
	raw := make([]byte, payTokenSize)
	_, _ = rand.Read(raw) // never fails
	return base64.RawURLEncoding.EncodeToString(raw)
}

// payURL is the address of the payment page of an invoice, or empty if it has none.
func (a *API) payURL(i *domain.Invoice) string {
	if i.PayToken == "" || i.Status != domain.InvoiceStatusSent || a.stripeFor(i.TenantID.String()) == nil {
		return ""
	}
	return a.publicURL + "/pay/" + i.PayToken
}

func canHaveLink(i *domain.Invoice) bool {
	return i.Type != domain.InvoiceTypeCreditNote && i.Status == domain.InvoiceStatusSent && i.AmountDue.IsPositive() && payments.Supported(i.Currency)
}

// linkPayments gives an invoice that is being sent its payment page, unless the company
// does not want that.
func (a *API) linkPayments(i *domain.Invoice, company *domain.Company) {
	if a.stripeFor(i.TenantID.String()) != nil && !company.PaymentLinksOff && canHaveLink(i) {
		i.PayToken = newPayToken()
	}
}

func (a *API) ensurePayToken(ctx context.Context, tenantID, invoiceID string) (*domain.Invoice, error) {
	return mutate(ctx, a.invoices, tenantID, invoiceID, invoiceVersion, func(i *domain.Invoice) error {
		if !canHaveLink(i) {
			return apperr.Conflict("invoice %s cannot be paid online", i.InvoiceNumber)
		}
		i.PayToken = cmp.Or(i.PayToken, newPayToken())
		return nil
	})
}

func (a *API) createPayLink(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	if _, err := a.needStripe(r.TenantID()); err != nil {
		return nil, err
	}
	invoice, err := a.ensurePayToken(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	a.record(r, "invoice", "payment_link_created", invoice.ID, invoice.InvoiceNumber)
	return a.invoiceView(r.Context(), invoice)
}

// deletePayLink makes the payment link useless and closes the page if a client has it open.
func (a *API) deletePayLink(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	invoice, err := mutate(r.Context(), a.invoices, r.TenantID(), id, invoiceVersion, func(i *domain.Invoice) error {
		i.PayToken = ""
		return nil
	})
	if err != nil {
		return nil, err
	}
	if a.stripeFor(r.TenantID()) != nil {
		if _, err := a.closeCheckouts(r.Context(), r.TenantID(), id, func(p domain.Payment) bool { return !p.ByLink }); err != nil {
			return nil, err
		}
	}
	a.record(r, "invoice", "payment_link_removed", invoice.ID, invoice.InvoiceNumber)
	return a.invoiceView(r.Context(), invoice)
}

// invoiceMail is the text of the mail with an invoice in each language.
var invoiceMail = map[lang.Language]struct{ subject, greeting, amount, due, pay string }{
	lang.English:   {"Invoice %s from %s", "Attached is invoice %s from %s.", "Amount due: %s %s", "Due: %s", "Pay online:"},
	lang.Bulgarian: {"Фактура %s от %s", "Прилагаме фактура %s от %s.", "Сума за плащане: %s %s", "Краен срок: %s", "Платете онлайн:"},
}

// emailInvoice sends the PDF and the payment link to the client.
func (a *API) emailInvoice(r *httpapi.Request) (interface{}, error) {
	var in struct {
		To      string `json:"to"`
		Message string `json:"message"`
	}
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := checkText("message", in.Message, false); err != nil {
		return nil, err
	}
	invoice, err := a.loadInvoice(r)
	if err != nil {
		return nil, err
	}
	if invoice.SentDate == nil {
		return nil, apperr.Conflict("only an invoice that was sent can be emailed")
	}
	if a.mailer == nil {
		return nil, apperr.ServiceUnavailable("no mail server is set up")
	}
	file, err := a.invoicePDF(r, invoice)
	if err != nil {
		return nil, err
	}
	to, err := mail.ParseAddress(cmp.Or(strings.TrimSpace(in.To), invoice.Buyer.Email))
	if err != nil {
		return nil, apperr.InvalidArgument("enter a valid email address")
	}
	words, wording := invoiceMail[lang.From(r.Context())], wording{lang.From(r.Context())}
	text := []string{}
	if message := strings.TrimSpace(in.Message); message != "" {
		text = append(text, message, "")
	}
	text = append(text, fmt.Sprintf(words.greeting, invoice.InvoiceNumber, invoice.Seller.Name))
	if invoice.Status == domain.InvoiceStatusSent {
		text = append(text, fmt.Sprintf(words.amount, wording.amount(invoice.AmountDue), invoice.Currency))
		if invoice.DueDate != nil {
			text = append(text, fmt.Sprintf(words.due, wording.date(*invoice.DueDate)))
		}
	}
	if url := a.payURL(invoice); url != "" {
		text = append(text, "", words.pay, url)
	}
	err = a.mailer.Send(r.Context(), erpmail.Message{To: to.Address, ReplyTo: invoice.Seller.Email, Subject: fmt.Sprintf(words.subject, invoice.InvoiceNumber, invoice.Seller.Name),
		Text: strings.Join(text, "\n"), Attachment: &erpmail.Attachment{Name: file.Name, ContentType: file.ContentType, Data: file.Data}})
	if err != nil {
		return nil, apperr.Wrap(err, apperr.CodeServiceUnavailable, "the mail server did not accept the email")
	}
	a.record(r, "invoice", "emailed", invoice.ID, invoice.InvoiceNumber, "to", to.Address)
	return map[string]string{"to": to.Address}, nil
}

// lockCheckout lets only one request at a time open a payment page for an invoice, so
// that two visitors cannot both pay it.
func (a *API) lockCheckout(ctx context.Context, tenantID, invoiceID string) (func(), error) {
	until := now().Add(checkoutLease)
	free := bson.M{"_id": invoiceID, "$or": []bson.M{{"checkoutLock": nil}, {"checkoutLock": bson.M{"$lt": now()}}}}
	if _, err := a.invoices.UpdateWhere(ctx, tenantID, free, bson.M{"$set": bson.M{"checkoutLock": until}, "$inc": bson.M{"version": 1}}); err != nil {
		if apperr.Is(err, apperr.CodeConflict) {
			return nil, apperr.Conflict("a payment page is being opened for this invoice, try again in a moment")
		}
		return nil, err
	}
	return func() {
		a.undo(ctx, "unlock the payment page", func(ctx context.Context) error {
			_, err := a.invoices.UpdateWhere(ctx, tenantID, bson.M{"_id": invoiceID, "checkoutLock": until}, bson.M{"$unset": bson.M{"checkoutLock": ""}, "$inc": bson.M{"version": 1}})
			return err
		})
	}, nil
}

// collectOnline opens a payment page for a part of an invoice. An open page for the same
// amount is used again, and any other is closed.
func (a *API) collectOnline(ctx context.Context, invoice *domain.Invoice, amount decimal.Decimal, notes string, byLink bool) (*domain.Payment, error) {
	tenantID, invoiceID := invoice.TenantID.String(), invoice.ID.String()
	if _, err := a.needStripe(tenantID); err != nil {
		return nil, err
	}
	unlock, err := a.lockCheckout(ctx, tenantID, invoiceID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var open *domain.Payment
	submitted, err := a.closeCheckouts(ctx, tenantID, invoiceID, func(p domain.Payment) bool {
		// A page that staff opened shows the client's address, which a visitor should not learn
		if open == nil && p.Amount.Equal(amount) && (p.ByLink || !byLink) {
			open = &p
			return true
		}
		return false
	})
	if err != nil {
		return nil, err
	}
	if submitted {
		return nil, apperr.Conflict("a payment of this invoice is being processed, wait until it is finished")
	}
	// A payment whose invoice could not be updated must not be asked for again
	if err := a.settleInvoice(ctx, tenantID, invoice.ID, true); err != nil {
		return nil, err
	}
	if invoice, err = a.ensurePayToken(ctx, tenantID, invoiceID); err != nil { // a page may just have been paid
		return nil, err
	}
	if amount.GreaterThan(invoice.AmountDue) {
		return nil, apperr.Conflict("only %s %s is due on this invoice", invoice.AmountDue.StringFixed(2), invoice.Currency)
	}
	if open != nil {
		return open, nil
	}
	payment, err := a.newPayment(ctx, invoice, amount, domain.PaymentMethodStripe, notes, byLink)
	if err != nil {
		return nil, err
	}
	return a.openCheckout(ctx, payment, invoice)
}

// openCheckout creates the payment page of a pending payment.
func (a *API) openCheckout(ctx context.Context, payment *domain.Payment, invoice *domain.Invoice) (*domain.Payment, error) {
	tenantID := payment.TenantID.String()
	stripe, err := a.needStripe(tenantID)
	if err != nil {
		return nil, err
	}
	page := a.publicURL + "/pay/" + invoice.PayToken
	checkout := payments.Checkout{Owner: payments.Owner{PaymentID: payment.ID.String(), TenantID: tenantID}, Description: "Invoice " + invoice.InvoiceNumber,
		Amount: payment.Amount, Currency: payment.Currency, SuccessURL: page + "?done=1", CancelURL: page}
	if lang.From(ctx) == lang.Bulgarian {
		checkout.Bulgarian, checkout.Description = true, "Фактура "+invoice.InvoiceNumber
	}
	if !payment.ByLink { // the link may be opened by someone who should not learn the address
		client, err := a.clients.Get(ctx, tenantID, payment.ClientID.String())
		if err != nil {
			return nil, err
		}
		if _, err := mail.ParseAddress(client.Email); err == nil {
			checkout.Email = client.Email
		}
	}
	// Stripe refuses a repeated key with other values, so the key depends on them
	values := sha256.Sum256(fmt.Appendf(nil, "%+v", checkout))
	checkout.Key = checkout.PaymentID + "-" + hex.EncodeToString(values[:6])
	session, err := stripe.CreateSession(ctx, checkout)
	if err != nil {
		message := "the payment page could not be created"
		var known *apperr.Error
		if errors.As(err, &known) {
			message = known.Message
		}
		change := bson.M{"failureMessage": message, "updatedAt": now()}
		if payment.ByLink { // the client starts again with a new payment
			change["status"] = domain.PaymentStatusFailed
		}
		a.undo(ctx, "note failed payment", func(ctx context.Context) error {
			_, err := a.payments.UpdateWhere(ctx, tenantID, bson.M{"_id": payment.ID, "status": domain.PaymentStatusPending}, bson.M{"$set": change})
			return err
		})
		return nil, err
	}
	opened, err := a.payments.UpdateWhere(ctx, tenantID, bson.M{"_id": payment.ID, "status": domain.PaymentStatusPending},
		bson.M{"$set": bson.M{"status": domain.PaymentStatusProcessing, "provider": "stripe", "providerId": session.ID, "failureMessage": "",
			"metadata": bson.M{"checkoutUrl": session.URL}, "updatedAt": now()}})
	if err != nil {
		return nil, err
	}
	// The invoice may have been credited or paid meanwhile. Whoever did that looks for open
	// pages afterwards, so one of the two always sees the other.
	if invoice, err = a.invoices.Get(ctx, tenantID, invoice.ID.String()); err != nil {
		return nil, err
	}
	if invoice.Status != domain.InvoiceStatusSent || opened.Amount.GreaterThan(invoice.AmountDue) {
		if _, err := a.closeCheckout(ctx, opened); err != nil {
			return nil, err
		}
		return nil, apperr.Conflict("this amount is no longer due on invoice %s", invoice.InvoiceNumber)
	}
	return opened, nil
}

// closeCheckouts closes the open payment pages of an invoice that keep does not want. A
// page that was paid in the meantime counts as paid. It reports whether money is on its way,
// which can no longer be stopped.
func (a *API) closeCheckouts(ctx context.Context, tenantID, invoiceID string, keep func(domain.Payment) bool) (submitted bool, err error) {
	list, err := a.payments.Find(ctx, tenantID, bson.M{"invoiceId": invoiceID, "status": domain.PaymentStatusProcessing})
	if err != nil {
		return false, err
	}
	for _, payment := range list {
		state, err := a.refreshPayment(ctx, &payment)
		if err != nil {
			return false, err
		}
		if state == payments.SessionOpen && !keep(payment) {
			if state, err = a.closeCheckout(ctx, &payment); err != nil {
				return false, err
			}
		}
		submitted = submitted || state == payments.SessionSubmitted
	}
	return submitted, nil
}

// closeCheckout closes a payment page and cancels its payment. It returns the state of the
// page, as the client may have been faster.
func (a *API) closeCheckout(ctx context.Context, payment *domain.Payment) (payments.SessionState, error) {
	stripe, err := a.needStripe(payment.TenantID.String())
	if err != nil {
		return "", err
	}
	if err := stripe.ExpireSession(ctx, payment.ProviderID); err != nil {
		// It may just have been paid, or closed by someone else
		state, again := a.refreshPayment(ctx, payment)
		if again != nil || state == payments.SessionOpen {
			return "", err
		}
		return state, nil
	}
	_, err = a.payments.UpdateWhere(ctx, payment.TenantID.String(), bson.M{"_id": payment.ID, "status": domain.PaymentStatusProcessing},
		bson.M{"$set": bson.M{"status": domain.PaymentStatusCancelled, "updatedAt": now()}})
	if apperr.Is(err, apperr.CodeConflict) {
		err = nil
	}
	return payments.SessionExpired, err
}

// closeNeedlessCheckouts closes pages that ask for more than is still due, after an invoice
// was paid in another way. If that fails, the hourly comparison does it.
func (a *API) closeNeedlessCheckouts(ctx context.Context, tenantID string, invoiceID uuid.UUID) {
	if a.stripeFor(tenantID) == nil {
		return
	}
	a.undo(ctx, "close the payment page", func(ctx context.Context) error {
		invoice, err := a.invoices.Get(ctx, tenantID, invoiceID.String())
		if err != nil {
			return err
		}
		_, err = a.closeCheckouts(ctx, tenantID, invoiceID.String(), func(p domain.Payment) bool {
			return invoice.Status == domain.InvoiceStatusSent && !p.Amount.GreaterThan(invoice.AmountDue)
		})
		return err
	})
}

// refreshPayment asks Stripe how far a payment is and notes it.
func (a *API) refreshPayment(ctx context.Context, payment *domain.Payment) (payments.SessionState, error) {
	stripe, err := a.needStripe(payment.TenantID.String())
	if err != nil {
		return "", err
	}
	session, err := stripe.GetSession(ctx, payment.ProviderID)
	if err != nil {
		return "", err
	}
	return session.State, a.applySession(ctx, payment, session)
}

// applySession notes the state of a payment page. Repeating it changes nothing.
func (a *API) applySession(ctx context.Context, payment *domain.Payment, session *payments.Session) error {
	tenantID := payment.TenantID.String()
	change := bson.M{"updatedAt": now()}
	switch session.State {
	case payments.SessionPaid:
		if payment.Status == domain.PaymentStatusCompleted || payment.Status == domain.PaymentStatusRefunded {
			return a.settleInvoice(ctx, tenantID, payment.InvoiceID, true) // in case that failed before
		}
		if payment.ProviderID != session.ID {
			if _, err := a.payments.UpdateWhere(ctx, tenantID, bson.M{"_id": payment.ID}, bson.M{"$set": bson.M{"provider": "stripe", "providerId": session.ID}}); err != nil {
				return err
			}
		}
		done, err := a.finishPayment(ctx, payment, now(), session.PaymentIntent, true)
		if apperr.Is(err, apperr.CodeConflict) { // someone else was faster
			return a.settleInvoice(ctx, tenantID, payment.InvoiceID, true)
		}
		if err != nil {
			return err
		}
		a.recordAs(ctx, payment.TenantID, uuid.Nil, stripeName, "payment", "completed", done.ID, done.PaymentNumber)
		return nil
	case payments.SessionSubmitted:
		change["submitted"] = true
	case payments.SessionFailed:
		change["status"], change["submitted"], change["failureMessage"] = domain.PaymentStatusFailed, false, cmp.Or(session.Problem, "The payment was refused")
	case payments.SessionExpired:
		change["status"], change["failureMessage"] = domain.PaymentStatusFailed, "The client did not complete the payment"
	default:
		return nil
	}
	_, err := a.payments.UpdateWhere(ctx, tenantID, bson.M{"_id": payment.ID, "status": domain.PaymentStatusProcessing}, bson.M{"$set": change})
	if apperr.Is(err, apperr.CodeConflict) {
		return nil
	}
	return err
}

// payPageView is all that a visitor of the payment page learns.
type payPageView struct {
	Seller        string          `json:"seller"`
	InvoiceNumber string          `json:"invoiceNumber"`
	Currency      string          `json:"currency"`
	Total         decimal.Decimal `json:"total"`
	AmountDue     decimal.Decimal `json:"amountDue"`
	DueDate       *time.Time      `json:"dueDate"`
	State         string          `json:"state"` // open, processing, paid or closed
}

// asTenant lets a visitor of the payment page act for the company of the invoice.
func asTenant(r *httpapi.Request, invoice *domain.Invoice) *httpapi.Request {
	return &httpapi.Request{Request: r.Request, Tenant: invoice.TenantID}
}

func (a *API) invoiceByToken(r *httpapi.Request) (*domain.Invoice, error) {
	unknown := apperr.NotFound("this payment link is not valid")
	token := r.PathValue("token")
	if len(token) != base64.RawURLEncoding.EncodedLen(payTokenSize) {
		return nil, unknown
	}
	found, err := a.invoices.FindInAllTenants(r.Context(), bson.M{"payToken": token}, 1)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, unknown
	}
	return &found[0], nil
}

func (a *API) payPageOf(r *httpapi.Request, invoice *domain.Invoice) (interface{}, error) {
	acting := asTenant(r, invoice)
	company, err := a.company(acting)
	if err != nil {
		return nil, err
	}
	if err := a.fillParties(acting, invoice, company); err != nil {
		return nil, err
	}
	view := payPageView{Seller: invoice.Seller.Name, InvoiceNumber: invoice.InvoiceNumber, Currency: invoice.Currency, Total: invoice.Total,
		AmountDue: decimal.Max(invoice.AmountDue, decimal.Zero), DueDate: invoice.DueDate, State: "closed"}
	waiting, err := a.payments.Count(r.Context(), acting.TenantID(), bson.M{"invoiceId": invoice.ID, "status": domain.PaymentStatusProcessing, "submitted": true})
	if err != nil {
		return nil, err
	}
	switch {
	case invoice.Status == domain.InvoiceStatusPaid:
		view.State = "paid"
	case waiting > 0:
		view.State = "processing"
	case canHaveLink(invoice) && a.stripeFor(acting.TenantID()) != nil:
		view.State = "open"
	}
	return view, nil
}

func (a *API) payPage(r *httpapi.Request) (interface{}, error) {
	invoice, err := a.invoiceByToken(r)
	if err != nil {
		return nil, err
	}
	return a.payPageOf(r, invoice)
}

func (a *API) payPagePDF(r *httpapi.Request) (interface{}, error) {
	invoice, err := a.invoiceByToken(r)
	if err != nil {
		return nil, err
	}
	return a.invoicePDF(asTenant(r, invoice), invoice)
}

// payPageCheckout sends the visitor to a page where the amount due can be paid.
func (a *API) payPageCheckout(r *httpapi.Request) (interface{}, error) {
	invoice, err := a.invoiceByToken(r)
	if err != nil {
		return nil, err
	}
	if !canHaveLink(invoice) {
		return nil, apperr.Conflict("this invoice can no longer be paid here")
	}
	payment, err := a.collectOnline(r.Context(), invoice, invoice.AmountDue, "", true)
	if err != nil {
		return nil, err
	}
	return map[string]string{"url": payment.Metadata["checkoutUrl"]}, nil
}

// payPageRefresh is called when the visitor returns from Stripe, so that they need not
// wait for Stripe's message to arrive.
func (a *API) payPageRefresh(r *httpapi.Request) (interface{}, error) {
	invoice, err := a.invoiceByToken(r)
	if err != nil {
		return nil, err
	}
	tenantID := invoice.TenantID.String()
	open, err := a.payments.Find(r.Context(), tenantID, bson.M{"invoiceId": invoice.ID, "status": domain.PaymentStatusProcessing})
	if err != nil {
		return nil, err
	}
	for _, payment := range open {
		if _, err := a.refreshPayment(r.Context(), &payment); err != nil && r.Context().Err() == nil {
			a.log.New(r.Context()).Error("Failed to ask Stripe about a payment", "payment", payment.ID.String(), "error", err)
		}
	}
	if invoice, err = a.invoices.Get(r.Context(), tenantID, invoice.ID.String()); err != nil {
		return nil, err
	}
	return a.payPageOf(r, invoice)
}
