package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// BankAccount is an account of the company. An account that changed its currency, as
// all Bulgarian ones did on 2026-01-01, is stored once for each.
type BankAccount struct {
	ID        uuid.UUID `json:"id" bson:"_id"`
	TenantID  uuid.UUID `json:"-" bson:"tenantId"`
	IBAN      string    `json:"iban" bson:"iban"`
	Currency  string    `json:"currency" bson:"currency"`
	AutoMatch bool      `json:"autoMatch" bson:"autoMatch"` // book certain matches of new transactions
	CreatedAt time.Time `json:"createdAt" bson:"createdAt"`
}

// BankStatement keeps the balances of an imported statement, to check that no
// transactions are missing.
type BankStatement struct {
	ID        uuid.UUID       `json:"id" bson:"_id"`
	TenantID  uuid.UUID       `json:"-" bson:"tenantId"`
	AccountID uuid.UUID       `json:"accountId" bson:"accountId"`
	Number    string          `json:"number" bson:"number"`
	From      time.Time       `json:"from" bson:"from"`
	To        time.Time       `json:"to" bson:"to"`
	Opening   decimal.Decimal `json:"opening" bson:"opening"`
	Closing   decimal.Decimal `json:"closing" bson:"closing"`
	CreatedAt time.Time       `json:"createdAt" bson:"createdAt"`
}

// BankLine is a transaction on a bank account.
type BankLine struct {
	ID        uuid.UUID       `json:"id" bson:"_id"`
	TenantID  uuid.UUID       `json:"-" bson:"tenantId"`
	AccountID uuid.UUID       `json:"accountId" bson:"accountId"`
	Key       string          `json:"-" bson:"key"` // unique for the account, see BankLineKey
	BookedOn  time.Time       `json:"bookedOn" bson:"bookedOn"`
	ValueOn   time.Time       `json:"valueOn" bson:"valueOn"`
	Amount    decimal.Decimal `json:"amount" bson:"amount"` // negative if money left the account
	Currency  string          `json:"currency" bson:"currency"`
	Code      string          `json:"code" bson:"code"` // the bank's number for the kind of transaction
	Reference string          `json:"reference" bson:"reference"`
	Name      string          `json:"name" bson:"name"` // of the other party
	IBAN      string          `json:"iban" bson:"iban"`
	BIC       string          `json:"bic" bson:"bic"`
	Text      string          `json:"text" bson:"text"`
	Raw       string          `json:"-" bson:"raw"` // as the bank wrote it
	Matches   []BankMatch     `json:"matches" bson:"matches"`
	Done      bool            `json:"done" bson:"done"`   // the matches explain all of it
	AutoMatch bool            `json:"-" bson:"autoMatch"` // waits for automatic matching
	Version   int64           `json:"-" bson:"version"`   // counts changes of the matches
	CreatedAt time.Time       `json:"createdAt" bson:"createdAt"`
}

// BankLineKey identifies a transaction by all that the bank says about it. Its reference
// is not enough: a fee can have the one of its transfer. Equal transactions of a day are
// all real, so their position among each other counts as well.
func BankLineKey(booked time.Time, raw string, position int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\n%s\n%d", booked.Format(time.DateOnly), strings.TrimSpace(raw), position)))
	return hex.EncodeToString(sum[:])
}

// CheckBankBalance compares the balances of statements with the sum of all transactions of
// an account. It returns the last balance, its day, and how much is missing between the
// first and the last statement. Several statements of one day have no certain order, so it
// is enough if one of them fits.
func CheckBankBalance(statements []BankStatement, sum decimal.Decimal) (last decimal.Decimal, day time.Time, missing decimal.Decimal) {
	if len(statements) == 0 {
		return
	}
	from, to := statements[0].From, statements[0].To
	for _, s := range statements {
		if s.From.Before(from) {
			from = s.From
		}
		if s.To.After(to) {
			to = s.To
		}
	}
	found := false
	for _, first := range statements {
		if !first.From.Equal(from) {
			continue
		}
		for _, s := range statements {
			if !s.To.Equal(to) {
				continue
			}
			difference := s.Closing.Sub(first.Opening).Sub(sum)
			if !found || difference.IsZero() {
				last, missing, found = s.Closing, difference, true
			}
			if difference.IsZero() {
				return last, to, missing
			}
		}
	}
	return last, to, missing
}
