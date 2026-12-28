// Package bank reads what a bank says about an account.
package bank

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ims-erp/system/internal/domain"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"golang.org/x/text/encoding/charmap"
)

// Statement is a part of an account's history, with the balances around it.
type Statement struct {
	IBAN     string
	Currency string
	Number   string
	From, To time.Time // days of the balances
	Opening  decimal.Decimal
	Closing  decimal.Decimal
	Entries  []Entry
}

// Entry is one movement of money.
type Entry struct {
	BookedOn, ValueOn time.Time
	Amount            decimal.Decimal // negative if money left the account
	Code              string          // the bank's own number for the kind of transaction
	Reference         string          // not unique: a fee and all of a bulk payment can share one
	Name, IBAN, BIC   string          // of the other party
	Text              string
	Raw               string // the fields as the bank wrote them
}

var (
	tagStart  = regexp.MustCompile(`^:(\d{2}[A-Z]?):`)
	balance   = regexp.MustCompile(`^([CD])(\d{6})([A-Z]{3})(\d{1,15},\d{0,3})$`)
	movement  = regexp.MustCompile(`^(\d{6})(\d{4})?(R?[CD])[A-Z]?(\d{1,15},\d{0,3})([NFS][A-Z0-9]{3})(.*)$`)
	leadCode  = regexp.MustCompile(`^\d{3}`)
	ibanShape = regexp.MustCompile(`\b[A-Z]{2}\d{2}[A-Z0-9]{11,30}\b`)

	// subfields of field 86, in the order in which UBB writes all of them, also empty ones
	subfields = []string{"00", "10", "20", "21", "22", "23", "24", "25", "26", "27", "30", "31", "32", "33", "40", "50", "60"}
)

// ReadMT940 reads a file with SWIFT MT940 statements, as UBB writes them. Every
// statement must add up, so a damaged or shortened file is refused as a whole.
func ReadMT940(data []byte) ([]Statement, error) {
	text, err := decode(data)
	if err != nil {
		return nil, err
	}
	var statements []Statement
	var current *reader
	finish := func() error {
		if current == nil {
			return nil
		}
		statement, err := current.finish()
		if err == nil {
			statements = append(statements, *statement)
		}
		current = nil
		return err
	}
	var tag string
	var value []string
	flush := func() error {
		defer func() { tag, value = "", nil }()
		if tag == "" {
			return nil
		}
		if tag == "20" {
			if err := finish(); err != nil {
				return err
			}
			current = &reader{}
		}
		if current == nil {
			return nil
		}
		return current.field(tag, value)
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if at := strings.Index(line, "{4:"); at >= 0 { // the SWIFT envelope around a message
			line = line[at+3:]
		}
		if match := tagStart.FindStringSubmatch(line); match != nil {
			if err := flush(); err != nil {
				return nil, err
			}
			tag, value = match[1], []string{line[len(match[0]):]}
		} else if line == "-" || strings.HasPrefix(line, "-}") {
			if err := flush(); err != nil {
				return nil, err
			}
		} else if tag != "" {
			value = append(value, line)
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	if err := finish(); err != nil {
		return nil, err
	}
	if len(statements) == 0 {
		return nil, apperr.InvalidArgument("this file is not a bank statement in MT940 format")
	}
	return statements, nil
}

// decode accepts UTF-8 and the Cyrillic code page of Windows.
func decode(data []byte) (string, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		decoded, err := charmap.Windows1251.NewDecoder().Bytes(data)
		if err != nil {
			return "", apperr.InvalidArgument("this file is not a bank statement in MT940 format")
		}
		data = decoded
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", apperr.InvalidArgument("this file is not a bank statement in MT940 format")
	}
	return string(data), nil
}

// reader collects the fields of one statement.
type reader struct {
	Statement
	opened, closed bool
	described      bool // the last entry has its field 86
}

func (r *reader) field(tag string, lines []string) error {
	first := strings.TrimSpace(lines[0])
	switch tag {
	case "25":
		account, _, _ := strings.Cut(first, "/")
		account, err := domain.NormalizeIBAN(account)
		if err != nil || account == "" {
			return apperr.InvalidArgument("the statement has no valid IBAN, but %s", first)
		}
		r.IBAN = account
	case "28", "28C":
		r.Number = first
	case "60F", "60M":
		amount, day, currency, err := readBalance(first)
		if err != nil {
			return err
		}
		r.Opening, r.From, r.Currency, r.opened = amount, day, currency, true
	case "62F", "62M":
		amount, day, currency, err := readBalance(first)
		if err != nil {
			return err
		}
		if currency != r.Currency {
			return apperr.InvalidArgument("statement %s changes its currency", r.Number)
		}
		r.Closing, r.To, r.closed = amount, day, true
	case "61":
		entry, err := readMovement(lines)
		if err != nil {
			return err
		}
		r.Entries, r.described = append(r.Entries, *entry), false
	case "86":
		// After the closing balance, field 86 is about the whole statement
		if len(r.Entries) > 0 && !r.closed && !r.described {
			r.Entries[len(r.Entries)-1].describe(lines)
			r.described = true
		}
	}
	return nil
}

func (r *reader) finish() (*Statement, error) {
	if r.IBAN == "" || !r.opened || !r.closed {
		return nil, apperr.InvalidArgument("statement %s is not complete", r.Number)
	}
	sum := r.Opening
	for _, entry := range r.Entries {
		sum = sum.Add(entry.Amount)
	}
	if !sum.Equal(r.Closing) {
		return nil, apperr.InvalidArgument("statement %s does not add up: its transactions lead to %s, but it ends with %s", r.Number, sum.StringFixed(2), r.Closing.StringFixed(2))
	}
	return &r.Statement, nil
}

func readBalance(text string) (decimal.Decimal, time.Time, string, error) {
	match := balance.FindStringSubmatch(text)
	if match == nil {
		return decimal.Zero, time.Time{}, "", apperr.InvalidArgument("the balance %s cannot be read", text)
	}
	day, err := time.Parse("060102", match[2])
	if err != nil {
		return decimal.Zero, time.Time{}, "", apperr.InvalidArgument("the balance %s cannot be read", text)
	}
	amount, err := readAmount(match[4], match[1] == "D")
	return amount, day, match[3], err
}

func readAmount(text string, negative bool) (decimal.Decimal, error) {
	amount, err := decimal.NewFromString(strings.TrimSuffix(strings.Replace(text, ",", ".", 1), "."))
	if err != nil {
		return amount, apperr.InvalidArgument("the amount %s cannot be read", text)
	}
	if negative {
		amount = amount.Neg()
	}
	return amount, nil
}

func readMovement(lines []string) (*Entry, error) {
	match := movement.FindStringSubmatch(lines[0])
	if match == nil {
		return nil, apperr.InvalidArgument("the transaction %s cannot be read", lines[0])
	}
	value, err := time.Parse("060102", match[1])
	if err != nil {
		return nil, apperr.InvalidArgument("the transaction %s cannot be read", lines[0])
	}
	booked := value
	if match[2] != "" { // has no year, so take the one closest to the value date
		found := false
		for _, year := range []int{value.Year(), value.Year() - 1, value.Year() + 1} {
			day, err := time.Parse("20060102", value.AddDate(year-value.Year(), 0, 0).Format("2006")+match[2])
			if err == nil && (!found || day.Sub(value).Abs() < booked.Sub(value).Abs()) {
				booked, found = day, true
			}
		}
		if !found {
			return nil, apperr.InvalidArgument("the transaction %s cannot be read", lines[0])
		}
	}
	// A reversed credit takes money away, a reversed debit returns it
	amount, err := readAmount(match[4], match[3] == "D" || match[3] == "RC")
	if err != nil {
		return nil, err
	}
	own, rest, _ := strings.Cut(match[6], "//")
	reference, _, _ := strings.Cut(rest, "//")
	if reference == "" && own != "NONREF" {
		reference = own
	}
	return &Entry{BookedOn: booked, ValueOn: value, Amount: amount, Reference: strings.TrimSpace(reference), Raw: strings.Join(lines, "\n")}, nil
}

// describe reads field 86. Lines are cut at a fixed length, also within words.
func (e *Entry) describe(lines []string) {
	text := strings.Join(lines, "")
	e.Raw += "\n" + text
	if e.Code = leadCode.FindString(text); e.Code != "" {
		text = text[3:]
	}
	parts := split(text)
	if parts == nil { // free text, with "/" between its parts
		e.Text = clean(strings.TrimPrefix(text, "/"))
		for _, candidate := range ibanShape.FindAllString(text, -1) {
			if account, err := domain.NormalizeIBAN(candidate); err == nil {
				e.IBAN = account
				break
			}
		}
		return
	}
	if parts["00"] != "" {
		e.Reference = clean(parts["00"])
	}
	for _, name := range subfields[2:10] {
		e.Text += parts[name]
	}
	e.Text = clean(e.Text)
	e.Name = clean(parts["32"] + parts["33"])
	e.BIC = clean(parts["30"])
	e.IBAN = strings.ReplaceAll(clean(parts["31"]), " ", "")
}

// split takes a structured field 86 apart, or returns nil if it is not one. A text may
// contain a plus with digits too, like +32 475 12 34 56. So each subfield is looked for
// only after the one that comes before it.
func split(text string) map[string]string {
	if !strings.HasPrefix(text, "+") {
		return nil
	}
	parts := map[string]string{}
	complete := true
	rest := text
	for i, name := range subfields {
		at := strings.Index(rest, "+"+name)
		if at < 0 || i == 0 && at != 0 {
			complete = false
			break
		}
		if i > 0 {
			parts[subfields[i-1]] = rest[:at]
		}
		rest = rest[at+3:]
	}
	if complete {
		parts[subfields[len(subfields)-1]] = rest
		return parts
	}
	// Some are left out: take those that are there, in rising order
	parts = map[string]string{}
	last, name := -1, ""
	for start := 0; start < len(text); {
		at := strings.IndexByte(text[start:], '+')
		if at < 0 {
			parts[name] += text[start:]
			break
		}
		at += start
		next := -1
		if at+3 <= len(text) {
			next = slices.Index(subfields, text[at+1:at+3])
		}
		if next <= last {
			parts[name] += text[start : at+1]
			start = at + 1
			continue
		}
		parts[name] += text[start:at]
		last, name, start = next, subfields[next], at+3
	}
	if last < 0 {
		return nil
	}
	return parts
}

func clean(text string) string { return strings.Join(strings.Fields(text), " ") }
