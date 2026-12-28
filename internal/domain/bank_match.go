package domain

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// BankMatchKind is what a bank transaction is explained by.
type BankMatchKind string

const (
	BankMatchInvoice BankMatchKind = "invoice" // a new payment of an invoice
	BankMatchPayment BankMatchKind = "payment" // a payment that someone had already entered
	BankMatchBill    BankMatchKind = "bill"
	BankMatchPayout  BankMatchKind = "payout" // of Stripe
	BankMatchOther   BankMatchKind = "other"  // has a category instead of a record
)

// BankCategories explain transactions that belong to no record.
var BankCategories = []string{"fee", "tax", "salary", "transfer", "other"}

// BankMatch explains a transaction, or a part of it.
type BankMatch struct {
	ID        uuid.UUID       `json:"id" bson:"id"`
	Kind      BankMatchKind   `json:"kind" bson:"kind"`
	Amount    decimal.Decimal `json:"amount" bson:"amount"`       // has the sign of the transaction
	TargetID  *uuid.UUID      `json:"targetId" bson:"targetId"`   // the invoice, payment, bill or payout
	PaymentID *uuid.UUID      `json:"paymentId" bson:"paymentId"` // of an invoice
	ClientID  *uuid.UUID      `json:"-" bson:"clientId"`          // whose account the money came from
	Paid      bool            `json:"-" bson:"paid"`              // the match is what marked the bill as paid
	Label     string          `json:"label" bson:"label"`         // e.g. the number of the invoice
	Category  string          `json:"category" bson:"category"`
	Note      string          `json:"note" bson:"note"`
	Automatic bool            `json:"automatic" bson:"automatic"`
	By        string          `json:"by" bson:"by"`
	At        time.Time       `json:"at" bson:"at"`
}

// Problems with a match.
var (
	ErrMatchAmount = errors.New("the amount is more than what is still open on this transaction")
	ErrNoMatch     = errors.New("this match does not exist any more")
)

// Open is the part of a transaction that nothing explains yet. It has the sign of the amount.
func (l *BankLine) Open() decimal.Decimal {
	open := l.Amount
	for _, m := range l.Matches {
		open = open.Sub(m.Amount)
	}
	return open
}

// AddMatch explains a part of the transaction.
func (l *BankLine) AddMatch(m BankMatch) error {
	if m.Amount.Sign() != l.Amount.Sign() || m.Amount.Abs().GreaterThan(l.Open().Abs()) {
		return ErrMatchAmount
	}
	l.Matches = append(slices.Clone(l.Matches), m)
	l.Done = l.Open().IsZero()
	return nil
}

// RemoveMatch takes an explanation back.
func (l *BankLine) RemoveMatch(id uuid.UUID) error {
	i := slices.IndexFunc(l.Matches, func(m BankMatch) bool { return m.ID == id })
	if i < 0 {
		return ErrNoMatch
	}
	l.Matches = slices.Delete(slices.Clone(l.Matches), i, i+1)
	l.Done = l.Open().IsZero()
	return nil
}

// Mention tells how surely a text names a document.
type Mention int

const (
	NotMentioned Mention = iota
	// MaybeMentioned is a plain number without its leading zeros, which can be anything
	MaybeMentioned
	Mentioned
)

// Mentions looks for the number of a document in the text of a transfer. People write
// INV-2026-00007 also as "inv 2026/7", so only its letters and numbers are compared.
func Mentions(text, number string) Mention {
	words, wanted := words(text), words(number)
	if len(wanted) == 0 {
		return NotMentioned
	}
	result := NotMentioned
	for start := 0; start+len(wanted) <= len(words); start++ {
		same, exact := true, true
		for i, want := range wanted {
			have := words[start+i]
			exact = exact && have == want
			same = same && strings.TrimLeft(have, "0") == strings.TrimLeft(want, "0")
		}
		switch {
		case same && len(wanted) > 1, exact && len(wanted[0]) >= 6:
			return Mentioned
		case same && strings.TrimLeft(wanted[0], "0") != "":
			result = MaybeMentioned
		}
	}
	return result
}

// words splits a text into runs of letters and runs of digits, in capitals.
func words(text string) []string {
	var result []string
	last := 0 // 1 for letters, 2 for digits
	for _, r := range strings.ToUpper(text) {
		kind := 0
		if unicode.IsLetter(r) {
			kind = 1
		} else if r >= '0' && r <= '9' {
			kind = 2
		}
		if kind != 0 && kind == last {
			result[len(result)-1] += string(r)
		} else if kind != 0 {
			result = append(result, string(r))
		}
		last = kind
	}
	return result
}

// BankSuggestion is a record that may explain a transaction.
type BankSuggestion struct {
	Kind     BankMatchKind   `json:"kind"`
	TargetID *uuid.UUID      `json:"targetId"`
	Label    string          `json:"label"`
	Party    string          `json:"party"`
	Date     time.Time       `json:"date"`
	Amount   decimal.Decimal `json:"amount"` // that would be matched, with the sign of the transaction
	Due      decimal.Decimal `json:"due"`
	Category string          `json:"category"`
	Number   Mention         `json:"-"`
	// Why it is suggested
	NumberFound bool `json:"numberFound"`
	SameAmount  bool `json:"sameAmount"`
	KnownIBAN   bool `json:"knownIban"`
	// Certain is so clear that it can be booked without asking
	Certain  bool      `json:"certain"`
	ClientID uuid.UUID `json:"-"`
}

func (s *BankSuggestion) score() int {
	score := 0
	switch s.Number {
	case Mentioned:
		score += 100
	case MaybeMentioned:
		score += 30
	}
	if s.SameAmount {
		score += 40
	}
	if s.KnownIBAN {
		score += 40
	}
	return score
}

const maxSuggestions = 10

// RankSuggestions keeps the likely ones, best first, and marks the one that is certain:
// it is for the whole transaction, and no other could be meant.
func RankSuggestions(line *BankLine, list []BankSuggestion) []BankSuggestion {
	mentioned := 0
	for i := range list {
		s := &list[i]
		s.NumberFound = s.Number != NotMentioned
		if s.Number == Mentioned || s.Number == MaybeMentioned && s.KnownIBAN {
			mentioned++
		}
	}
	for i := range list {
		s := &list[i]
		sure := s.Number == Mentioned || s.Number == MaybeMentioned && s.KnownIBAN
		s.Certain = s.Kind == BankMatchInvoice && sure && mentioned == 1 && s.SameAmount && len(line.Matches) == 0
	}
	payouts := 0
	for _, s := range list {
		if s.Kind == BankMatchPayout && s.SameAmount {
			payouts++
		}
	}
	for i := range list {
		if s := &list[i]; s.Kind == BankMatchPayout {
			s.Certain = s.SameAmount && payouts == 1 && mentioned == 0 && len(line.Matches) == 0 && strings.Contains(strings.ToUpper(line.Name+" "+line.Text), "STRIPE")
		}
	}
	list = slices.DeleteFunc(list, func(s BankSuggestion) bool { return s.score() < 40 && s.Kind != BankMatchOther })
	slices.SortStableFunc(list, func(a, b BankSuggestion) int { return b.score() - a.score() })
	return list[:min(len(list), maxSuggestions)]
}
