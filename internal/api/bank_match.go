package api

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/internal/httpapi"
	"github.com/ims-erp/system/internal/repository"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"go.mongodb.org/mongo-driver/bson"
)

const (
	maxFound      = 20                  // records that a search offers
	enteredBefore = 14 * 24 * time.Hour // between the bank and what someone typed in
	payoutDelay   = 7 * 24 * time.Hour
	autoMatcher   = "automatic matching"
)

type bankLineView struct {
	domain.BankLine
	Open decimal.Decimal `json:"open"` // not explained yet
}

func newBankLineView(line domain.BankLine) bankLineView {
	line.Matches = append([]domain.BankMatch{}, line.Matches...) // never null
	return bankLineView{line, line.Open()}
}

// actor is who changes something, which can be the system itself.
type actor struct {
	tenant, user uuid.UUID
	email        string
	automatic    bool
}

func actorOf(r *httpapi.Request) actor {
	return actor{tenant: r.Tenant, user: r.User, email: r.Identity.Email}
}

type matchInput struct {
	Kind     domain.BankMatchKind `json:"kind"`
	TargetID uuid.UUID            `json:"targetId"`
	Amount   decimal.Decimal      `json:"amount"` // without a sign, all that is possible if left out
	Category string               `json:"category"`
	Note     string               `json:"note"`
}

// mayMatch checks the right to change the record that a match changes.
func mayMatch(r *httpapi.Request, kind domain.BankMatchKind) error {
	needed := map[domain.BankMatchKind]string{domain.BankMatchInvoice: "payment:write", domain.BankMatchPayment: "payment:write", domain.BankMatchBill: auth.PurchasePay}[kind]
	if needed != "" && !r.May(needed) {
		return apperr.Forbidden("you do not have permission to do this")
	}
	return nil
}

func (a *API) bankSuggestions(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	line, err := a.bankLines.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	search := strings.TrimSpace(r.Query("search"))
	list, err := a.bankCandidates(r.Context(), line, search)
	if err != nil {
		return nil, err
	}
	if search == "" {
		return domain.RankSuggestions(line, list), nil
	}
	slices.SortStableFunc(list, func(a, b domain.BankSuggestion) int { return b.Date.Compare(a.Date) })
	return list[:min(len(list), maxFound)], nil
}

// bankCandidates lists the records that a transaction could belong to. With a search it
// lists those that are found, whether they fit or not.
func (a *API) bankCandidates(ctx context.Context, line *domain.BankLine, search string) ([]domain.BankSuggestion, error) {
	list := []domain.BankSuggestion{}
	open := line.Open()
	if open.IsZero() {
		return list, nil
	}
	tenantID, text := line.TenantID.String(), line.Text+" "+line.Reference
	around := func(delay time.Duration) bson.M {
		return bson.M{"$gte": line.BookedOn.Add(-delay), "$lte": line.BookedOn.Add(delay)}
	}
	add := func(s domain.BankSuggestion, id uuid.UUID, number string) {
		s.TargetID, s.Number, s.SameAmount = &id, domain.Mentions(text, number), s.Due.Equal(line.Amount.Abs())
		if line.Amount.IsNegative() {
			s.Amount = s.Amount.Neg()
		}
		list = append(list, s)
	}
	if line.Amount.IsPositive() {
		payers, err := a.payersFrom(ctx, tenantID, line.IBAN)
		if err != nil {
			return nil, err
		}
		filter, err := a.clientSearch(ctx, tenantID, search, "invoiceNumber")
		if err != nil {
			return nil, err
		}
		invoices, err := a.invoices.Find(ctx, tenantID, merge(filter, bson.M{"status": domain.InvoiceStatusSent, "currency": line.Currency, "type": bson.M{"$ne": domain.InvoiceTypeCreditNote}}))
		if err != nil {
			return nil, err
		}
		if filter, err = a.clientSearch(ctx, tenantID, search, "paymentNumber"); err != nil {
			return nil, err
		}
		filter = merge(filter, bson.M{"status": domain.PaymentStatusCompleted, "currency": line.Currency, "bankLineId": nil, "amount": bson.M{"$lte": open},
			"method": bson.M{"$in": bson.A{domain.PaymentMethodBankTransfer, domain.PaymentMethodWire}}})
		if search == "" {
			filter["processedAt"] = around(enteredBefore)
		}
		entered, err := a.payments.Find(ctx, tenantID, filter)
		if err != nil {
			return nil, err
		}
		clients, err := a.clientNames(ctx, tenantID, slices.Concat(
			mapSlice(invoices, func(i domain.Invoice) uuid.UUID { return i.ClientID }), mapSlice(entered, func(p domain.Payment) uuid.UUID { return p.ClientID })))
		if err != nil {
			return nil, err
		}
		numbers, err := names(ctx, a.invoices, tenantID, mapSlice(entered, func(p domain.Payment) uuid.UUID { return p.InvoiceID }),
			func(i domain.Invoice) (uuid.UUID, string) { return i.ID, i.InvoiceNumber })
		if err != nil {
			return nil, err
		}
		for _, i := range invoices {
			if i.AmountDue.IsPositive() {
				add(domain.BankSuggestion{Kind: domain.BankMatchInvoice, Label: i.InvoiceNumber, Party: clients[i.ClientID], Date: i.IssueDate, Due: i.AmountDue,
					Amount: decimal.Min(i.AmountDue, open), ClientID: i.ClientID, KnownIBAN: payers[i.ClientID]}, i.ID, i.InvoiceNumber)
			}
		}
		for _, p := range entered {
			s := domain.BankSuggestion{Kind: domain.BankMatchPayment, Label: p.PaymentNumber + " / " + numbers[p.InvoiceID], Party: clients[p.ClientID], Date: p.CreatedAt,
				Due: p.Amount, Amount: p.Amount, ClientID: p.ClientID, KnownIBAN: payers[p.ClientID]}
			if p.ProcessedAt != nil {
				s.Date = *p.ProcessedAt
			}
			add(s, p.ID, numbers[p.InvoiceID])
		}
	}
	bills, err := a.bills.Find(ctx, tenantID, merge(repository.SearchFilter(search, "number", "seller.name"),
		bson.M{"status": bson.M{"$in": bson.A{domain.BillStatusApproved, domain.BillStatusPaid}}, "currency": line.Currency, "bankLineId": nil}))
	if err != nil {
		return nil, err
	}
	for _, b := range bills {
		if !billAmount(&b).IsZero() && billAmount(&b).Sign() == open.Sign() && !b.Payable.GreaterThan(open.Abs()) &&
			(b.PaidDate == nil || search != "" || b.PaidDate.Sub(line.BookedOn).Abs() <= enteredBefore) {
			party := ""
			if b.Seller != nil {
				party = b.Seller.Name
			}
			add(domain.BankSuggestion{Kind: domain.BankMatchBill, Label: b.Number, Party: party, Date: b.IssueDate, Due: b.Payable, Amount: b.Payable,
				KnownIBAN: line.IBAN != "" && b.IBAN == line.IBAN}, b.ID, b.Number)
		}
	}
	if search != "" {
		return list, nil
	}
	payouts, err := a.payouts.Find(ctx, tenantID, bson.M{"currency": line.Currency, "amount": open, "bankLineId": nil, "arrivesAt": around(payoutDelay),
		"status": bson.M{"$in": bson.A{"paid", "in_transit", "pending"}}})
	if err != nil {
		return nil, err
	}
	for _, p := range payouts {
		add(domain.BankSuggestion{Kind: domain.BankMatchPayout, Label: p.StripeID, Party: "Stripe", Date: p.ArrivesAt, Due: p.Amount.Abs(), Amount: p.Amount.Abs()}, p.ID, p.StripeID)
	}
	if strings.HasSuffix(line.Code, "CHG") && open.IsNegative() { // SWIFT's code for charges
		list = append(list, domain.BankSuggestion{Kind: domain.BankMatchOther, Category: "fee", Date: line.BookedOn, Amount: open, Due: open.Abs()})
	}
	if line.IBAN != "" {
		own, err := a.bankAccounts.Count(ctx, tenantID, bson.M{"iban": line.IBAN})
		if err != nil {
			return nil, err
		}
		if own > 0 {
			list = append(list, domain.BankSuggestion{Kind: domain.BankMatchOther, Category: "transfer", Date: line.BookedOn, Amount: open, Due: open.Abs(), KnownIBAN: true})
		}
	}
	return list, nil
}

// billAmount is what a bill moves on the account: money leaves it, or returns with a credit note.
func billAmount(b *domain.Bill) decimal.Decimal { return b.Payable.Mul(b.Sign()).Neg() }

// payersFrom returns the clients that paid from an account before, as confirmed by matches.
func (a *API) payersFrom(ctx context.Context, tenantID, iban string) (map[uuid.UUID]bool, error) {
	payers := map[uuid.UUID]bool{}
	if iban == "" {
		return payers, nil
	}
	lines, err := a.bankLines.Find(ctx, tenantID, bson.M{"iban": iban, "matches.0": bson.M{"$exists": true}})
	if err != nil {
		return nil, err
	}
	for _, line := range lines {
		for _, match := range line.Matches {
			if match.ClientID != nil {
				payers[*match.ClientID] = true
			}
		}
	}
	return payers, nil
}

func (a *API) createBankMatch(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	var in matchInput
	if err := r.Decode(&in); err != nil {
		return nil, err
	}
	if err := mayMatch(r, in.Kind); err != nil {
		return nil, err
	}
	line, err := a.matchBankLine(r.Context(), actorOf(r), id, in)
	if err != nil {
		return nil, err
	}
	return httpapi.Created(newBankLineView(*line)), nil
}

func (a *API) deleteBankMatch(r *httpapi.Request) (interface{}, error) {
	id, err := r.ID("id")
	if err != nil {
		return nil, err
	}
	matchID, err := r.ID("matchId")
	if err != nil {
		return nil, err
	}
	line, err := a.bankLines.Get(r.Context(), r.TenantID(), id)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(line.Matches, func(m domain.BankMatch) bool { return m.ID.String() == matchID })
	if i < 0 {
		return nil, apperr.NotFound("this match does not exist any more")
	}
	match := line.Matches[i]
	if err := mayMatch(r, match.Kind); err != nil {
		return nil, err
	}
	changed, err := a.unmatch(context.WithoutCancel(r.Context()), line, match)
	if err != nil {
		return nil, err
	}
	a.record(r, "bank", "unmatched", line.ID, cmp.Or(match.Label, match.Category))
	return newBankLineView(*changed), nil
}

// changeBankLine changes the matches of a transaction. Two changes at the same time
// cannot use the same money, as each is based on the version it has read.
func (a *API) changeBankLine(ctx context.Context, tenantID, id string, change func(*domain.BankLine) error) (*domain.BankLine, error) {
	var err error
	for range maxRetries {
		var line *domain.BankLine
		if line, err = a.bankLines.Get(ctx, tenantID, id); err != nil {
			return nil, err
		}
		if err := change(line); err != nil {
			return nil, apperr.Conflict("%s", err)
		}
		line, err = a.bankLines.UpdateWhere(ctx, tenantID, bson.M{"_id": id, "version": line.Version},
			bson.M{"$set": bson.M{"matches": line.Matches, "done": line.Done, "autoMatch": false}, "$inc": bson.M{"version": 1}})
		if err == nil || !apperr.Is(err, apperr.CodeConflict) {
			return line, err
		}
	}
	return nil, err
}

// matchBankLine explains a transaction by a record and brings the record up to date. The
// match is noted on the transaction first. If this stops halfway, it can be undone.
func (a *API) matchBankLine(ctx context.Context, by actor, id string, in matchInput) (*domain.BankLine, error) {
	tenantID := by.tenant.String()
	in.Note = strings.TrimSpace(in.Note)
	if err := cmp.Or(checkText("note", in.Note, in.Kind == domain.BankMatchOther && in.Category == "other"), checkAmount("amount", in.Amount)); err != nil {
		return nil, err
	}
	if !in.Amount.Equal(in.Amount.Round(2)) {
		return nil, apperr.InvalidArgument("enter a valid amount")
	}
	line, err := a.bankLines.Get(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	open := line.Open()
	if open.IsZero() {
		return nil, apperr.Conflict("this transaction is already matched")
	}
	match := domain.BankMatch{ID: uuid.New(), Kind: in.Kind, TargetID: &in.TargetID, Note: in.Note, Automatic: by.automatic, By: by.email, At: now()}
	amount := open.Abs()
	if in.Amount.IsPositive() {
		amount = in.Amount
	}

	// apply changes the record once the money is reserved for it
	var apply func(ctx context.Context) error
	discard := func() {}
	switch in.Kind {
	case domain.BankMatchOther:
		if !slices.Contains(domain.BankCategories, in.Category) {
			return nil, apperr.InvalidArgument("category is not valid")
		}
		match.TargetID, match.Category = nil, in.Category
		apply = func(context.Context) error { return nil }

	case domain.BankMatchInvoice:
		invoice, err := a.invoices.Get(ctx, tenantID, in.TargetID.String())
		if err != nil {
			return nil, err
		}
		if err := sameKind(line, line.Amount.IsPositive(), invoice.Currency); err != nil {
			return nil, err
		}
		if invoice.Status != domain.InvoiceStatusSent {
			return nil, apperr.Conflict("invoice %s is %s and cannot be paid", invoice.InvoiceNumber, invoice.Status)
		}
		if !in.Amount.IsPositive() {
			amount = decimal.Min(amount, invoice.AmountDue)
		}
		if amount.GreaterThan(invoice.AmountDue) {
			return nil, apperr.InvalidArgument("only %s %s is due on this invoice", invoice.AmountDue.StringFixed(2), invoice.Currency)
		}
		if amount.GreaterThan(open.Abs()) {
			return nil, apperr.Conflict("%s", domain.ErrMatchAmount)
		}
		payment, err := a.newPayment(ctx, invoice, amount, domain.PaymentMethodBankTransfer, in.Note, false, func(p *domain.Payment) { p.BankLineID = &line.ID })
		if err != nil {
			return nil, err
		}
		match.PaymentID, match.ClientID, match.Label = &payment.ID, &invoice.ClientID, invoice.InvoiceNumber
		discard = func() {
			a.undo(ctx, "cancel payment", func(ctx context.Context) error { return a.reverseBankPayment(ctx, line, match) })
		}
		apply = func(ctx context.Context) error {
			_, err := a.finishPayment(ctx, payment, line.BookedOn, line.Reference, false)
			if errors.Is(err, domain.ErrPaymentExceedsAmount) {
				return apperr.Conflict("invoice %s was paid in the meantime", invoice.InvoiceNumber)
			}
			if err != nil {
				return err
			}
			a.recordAs(ctx, by.tenant, by.user, by.email, "payment", "completed", payment.ID, payment.PaymentNumber)
			a.closeNeedlessCheckouts(ctx, tenantID, invoice.ID)
			return nil
		}

	case domain.BankMatchPayment:
		payment, err := a.payments.Get(ctx, tenantID, in.TargetID.String())
		if err != nil {
			return nil, err
		}
		if err := sameKind(line, line.Amount.IsPositive(), payment.Currency); err != nil {
			return nil, err
		}
		if payment.Method != domain.PaymentMethodBankTransfer && payment.Method != domain.PaymentMethodWire {
			return nil, apperr.Conflict("payment %s was not made by bank transfer", payment.PaymentNumber)
		}
		amount, match.ClientID, match.Label = payment.Amount, &payment.ClientID, payment.PaymentNumber
		apply = func(ctx context.Context) error {
			return claim(ctx, a.payments, tenantID, payment.ID, line.ID, bson.M{"status": domain.PaymentStatusCompleted})
		}

	case domain.BankMatchPayout:
		payout, err := a.payouts.Get(ctx, tenantID, in.TargetID.String())
		if err != nil {
			return nil, err
		}
		if err := sameKind(line, line.Amount.Sign() == payout.Amount.Sign(), payout.Currency); err != nil {
			return nil, err
		}
		amount, match.Label = payout.Amount.Abs(), payout.StripeID
		apply = func(ctx context.Context) error {
			return claim(ctx, a.payouts, tenantID, payout.ID, line.ID, bson.M{})
		}

	case domain.BankMatchBill:
		bill, err := a.bills.Get(ctx, tenantID, in.TargetID.String())
		if err != nil {
			return nil, err
		}
		if err := sameKind(line, billAmount(bill).Sign() == line.Amount.Sign(), bill.Currency); err != nil {
			return nil, err
		}
		if bill.Status != domain.BillStatusApproved && bill.Status != domain.BillStatusPaid {
			return nil, apperr.Conflict("this cannot be done with a bill that is %s", bill.Status)
		}
		amount, match.Label, match.Paid = bill.Payable, bill.Number, bill.Status == domain.BillStatusApproved
		apply = func(ctx context.Context) error {
			_, err := mutate(ctx, a.bills, tenantID, bill.ID.String(), billVersion, func(b *domain.Bill) error {
				if b.BankLineID != nil || b.Status != bill.Status || !b.Payable.Equal(bill.Payable) {
					return errTaken
				}
				b.BankLineID, b.UpdatedAt = &line.ID, now()
				if match.Paid {
					return b.Pay(line.BookedOn, "")
				}
				return nil
			})
			if err == nil && match.Paid {
				a.recordAs(ctx, by.tenant, by.user, by.email, "bill", "paid", bill.ID, bill.Number)
			}
			return err
		}

	default:
		return nil, apperr.InvalidArgument("kind is not valid")
	}

	match.Amount = amount
	if line.Amount.IsNegative() {
		match.Amount = amount.Neg()
	}
	changed, err := a.changeBankLine(ctx, tenantID, id, func(l *domain.BankLine) error {
		if match.TargetID != nil && slices.ContainsFunc(l.Matches, func(m domain.BankMatch) bool { return m.TargetID != nil && *m.TargetID == *match.TargetID }) {
			return errMatched
		}
		return l.AddMatch(match)
	})
	if err != nil {
		discard()
		return nil, err
	}
	ctx = context.WithoutCancel(ctx) // from here on it has to come to an end
	if err := apply(ctx); err != nil {
		a.undo(ctx, "remove the match", func(ctx context.Context) error {
			_, err := a.unmatch(ctx, changed, match)
			return err
		})
		return nil, err
	}
	a.recordAs(ctx, by.tenant, by.user, by.email, "bank", "matched", line.ID, cmp.Or(match.Label, match.Category))
	return changed, nil
}

var (
	errTaken   = apperr.Conflict("this record was changed or matched by someone else, reload and try again")
	errMatched = errors.New("this record is already matched with this transaction")
)

// sameKind checks that a record moves money the same way as the transaction.
func sameKind(line *domain.BankLine, sameDirection bool, currency string) error {
	if !sameDirection {
		return apperr.InvalidArgument("the money of this transaction went the other way")
	}
	if currency != line.Currency {
		return apperr.InvalidArgument("this transaction is in %s, but the record is in %s", line.Currency, currency)
	}
	return nil
}

// claim links a record to a transaction, unless it is linked to another one.
func claim[T any](ctx context.Context, store *repository.TenantStore[T], tenantID string, id, lineID uuid.UUID, state bson.M) error {
	_, err := store.UpdateWhere(ctx, tenantID, merge(state, bson.M{"_id": id, "bankLineId": nil}), bson.M{"$set": bson.M{"bankLineId": lineID}})
	if apperr.Is(err, apperr.CodeConflict) {
		return errTaken
	}
	return err
}

// unmatch brings the record back to how it was and then removes the match. It can be
// repeated, and also cleans up a match that was never finished.
func (a *API) unmatch(ctx context.Context, line *domain.BankLine, match domain.BankMatch) (*domain.BankLine, error) {
	tenantID := line.TenantID.String()
	release := bson.M{"$set": bson.M{"bankLineId": nil}}
	var err error
	switch match.Kind {
	case domain.BankMatchInvoice:
		err = a.reverseBankPayment(ctx, line, match)
	case domain.BankMatchPayment:
		_, err = a.payments.UpdateMany(ctx, tenantID, bson.M{"_id": match.TargetID, "bankLineId": line.ID}, release)
	case domain.BankMatchPayout:
		_, err = a.payouts.UpdateMany(ctx, tenantID, bson.M{"_id": match.TargetID, "bankLineId": line.ID}, release)
	case domain.BankMatchBill:
		_, err = mutate(ctx, a.bills, tenantID, match.TargetID.String(), billVersion, func(b *domain.Bill) error {
			if b.BankLineID == nil || *b.BankLineID != line.ID {
				return errBalanced // it was never linked
			}
			b.BankLineID, b.UpdatedAt = nil, now()
			if match.Paid && b.Status == domain.BillStatusPaid {
				return b.Reopen()
			}
			return nil
		})
		if errors.Is(err, errBalanced) || apperr.Is(err, apperr.CodeNotFound) {
			err = nil
		}
	}
	if err != nil {
		return nil, err
	}
	return a.changeBankLine(ctx, tenantID, line.ID.String(), func(l *domain.BankLine) error { return l.RemoveMatch(match.ID) })
}

// reverseBankPayment cancels the payment that a match has created, so that the invoice is due again.
func (a *API) reverseBankPayment(ctx context.Context, line *domain.BankLine, match domain.BankMatch) error {
	tenantID := line.TenantID.String()
	payment, err := a.payments.Get(ctx, tenantID, match.PaymentID.String())
	if apperr.Is(err, apperr.CodeNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(payment.Refunds) > 0 || payment.RefundedAmount.IsPositive() {
		return apperr.Conflict("payment %s was refunded, so its match cannot be undone", payment.PaymentNumber)
	}
	if payment.Status == domain.PaymentStatusPending || payment.Status == domain.PaymentStatusCompleted {
		_, err := a.payments.UpdateWhere(ctx, tenantID, bson.M{"_id": payment.ID, "status": payment.Status, "refundedAmount": decimal.Zero},
			bson.M{"$set": bson.M{"status": domain.PaymentStatusCancelled, "failureMessage": "The match with the bank transaction was undone", "updatedAt": now()}})
		if err != nil {
			return err
		}
	}
	return a.settleInvoice(ctx, tenantID, payment.InvoiceID, true)
}

// MatchBankLines books the certain matches of new transactions, on accounts where that is
// switched on. It runs in the background.
func (a *API) MatchBankLines(ctx context.Context) error {
	lines, err := a.bankLines.FindInAllTenants(ctx, bson.M{"autoMatch": true}, 50)
	if err != nil {
		return err
	}
	for _, line := range lines {
		tenantID := line.TenantID.String()
		// Take it, so that another copy of the service does not handle it as well. If this
		// stops halfway, the transaction stays open and a person decides.
		if _, err := a.bankLines.UpdateWhere(ctx, tenantID, bson.M{"_id": line.ID, "autoMatch": true}, bson.M{"$set": bson.M{"autoMatch": false}}); apperr.Is(err, apperr.CodeConflict) {
			continue
		} else if err != nil {
			return err
		}
		list, err := a.bankCandidates(ctx, &line, "")
		if err != nil {
			return err
		}
		for _, s := range domain.RankSuggestions(&line, list) {
			if !s.Certain {
				continue
			}
			by := actor{tenant: line.TenantID, email: autoMatcher, automatic: true}
			if _, err := a.matchBankLine(ctx, by, line.ID.String(), matchInput{Kind: s.Kind, TargetID: *s.TargetID, Amount: s.Amount.Abs()}); err != nil {
				a.log.New(ctx).Error("Failed to match a bank transaction", "line", line.ID, "error", err)
			}
			break
		}
	}
	return nil
}
