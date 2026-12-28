package domain

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMentions(t *testing.T) {
	for _, test := range []struct {
		text, number string
		want         Mention
	}{
		{"Payment INV-2026-00007 thanks", "INV-2026-00007", Mentioned},
		{"inv 2026/7", "INV-2026-00007", Mentioned},
		{"фактура INV202600007", "INV-2026-00007", NotMentioned}, // cannot be told apart
		{"INV-2026-00070", "INV-2026-00007", NotMentioned},
		{"INV-2026-000071", "INV-2026-00007", NotMentioned},
		{"CN-2026-00007", "INV-2026-00007", NotMentioned},
		{"2026 7", "INV-2026-00007", NotMentioned},
		{"ф-ра 0000000123/28.12.2026", "0000000123", Mentioned},
		{"ф-ра 123", "0000000123", MaybeMentioned},
		{"ф-ра 1234", "0000000123", NotMentioned},
		{"тел 0888123", "0000000123", NotMentioned},
		{"77", "77", MaybeMentioned},
		{"", "0000000123", NotMentioned},
		{"anything", "", NotMentioned},
		{"0", "000", NotMentioned},
	} {
		assert.Equal(t, test.want, Mentions(test.text, test.number), "%q in %q", test.number, test.text)
	}
}

func TestMatchesOfABankLine(t *testing.T) {
	match := func(amount int64) BankMatch { return BankMatch{ID: uuid.New(), Amount: decimal.NewFromInt(amount)} }
	line := BankLine{Amount: decimal.NewFromInt(-100)}
	first := match(-60)
	require.NoError(t, line.AddMatch(first))
	assert.False(t, line.Done)
	for _, wrong := range []int64{-41, 10, 0} {
		assert.ErrorIs(t, line.AddMatch(match(wrong)), ErrMatchAmount)
	}
	require.NoError(t, line.AddMatch(match(-40)))
	assert.True(t, line.Done)
	require.NoError(t, line.RemoveMatch(first.ID))
	assert.False(t, line.Done)
	assert.EqualValues(t, -60, line.Open().IntPart())
	assert.ErrorIs(t, line.RemoveMatch(first.ID), ErrNoMatch)
}

func TestCertainSuggestions(t *testing.T) {
	invoice := func(number Mention, same, known bool) BankSuggestion {
		return BankSuggestion{Kind: BankMatchInvoice, Number: number, SameAmount: same, KnownIBAN: known}
	}
	payout := BankSuggestion{Kind: BankMatchPayout, SameAmount: true}
	stripe := &BankLine{Name: "Stripe Payments"}
	for name, test := range map[string]struct {
		line    *BankLine
		list    []BankSuggestion
		certain bool
		kept    int
	}{
		"number and amount":           {&BankLine{}, []BankSuggestion{invoice(Mentioned, true, false)}, true, 1},
		"another amount":              {&BankLine{}, []BankSuggestion{invoice(Mentioned, false, true)}, false, 1},
		"two invoices named":          {&BankLine{}, []BankSuggestion{invoice(Mentioned, true, false), invoice(Mentioned, false, false)}, false, 2},
		"short number, unknown payer": {&BankLine{}, []BankSuggestion{invoice(MaybeMentioned, true, false)}, false, 1},
		"short number, known payer":   {&BankLine{}, []BankSuggestion{invoice(MaybeMentioned, true, true)}, true, 1},
		"amount and payer only":       {&BankLine{}, []BankSuggestion{invoice(NotMentioned, true, true)}, false, 1},
		"partly matched before":       {&BankLine{Matches: []BankMatch{{}}}, []BankSuggestion{invoice(Mentioned, true, true)}, false, 1},
		"nothing in common":           {&BankLine{}, []BankSuggestion{invoice(NotMentioned, false, false)}, false, 0},
		"a payout":                    {stripe, []BankSuggestion{payout}, true, 1},
		"two equal payouts":           {stripe, []BankSuggestion{payout, payout}, false, 2},
		"not from Stripe":             {&BankLine{}, []BankSuggestion{payout}, false, 1},
	} {
		list := RankSuggestions(test.line, test.list)
		require.Len(t, list, test.kept, name)
		if len(list) > 0 {
			assert.Equal(t, test.certain, list[0].Certain, name)
		}
	}
}
