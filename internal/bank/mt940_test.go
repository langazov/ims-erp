package bank

import (
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/charmap"
)

const account = "BG80BNBG96611020345678"

// The layout follows the examples in UBB's description of the format, v2.0 of 2024-10-10.
const sample = `:20:20261228-159
:25:BG80BNBG96611020345678
:28C:159/1
:60F:C261227EUR1000,00
:61:2612281228C120,50NMSCBS//3938233595113//BS.28-12-26
:86:244+00FT261111111111+10+20Invoice INV-2026-00007 call +32 475 1
2 34+21 thank you+22+23+24+25+26+27+30UBBSBGSF+31DE89370400440532013000
+32ACME +33GMBH+40+50+60
:61:2612281228D1,20NMSCNONREF//3938233595114
:86:942+00FT261111111111+10+20Fee+21+22+23+24+25+26+27+30+31+32+33+40+50+60
:62F:C261228EUR1119,30
:64:C261228EUR1119,30
:86:Not about an entry
-
`

func amount(text string) decimal.Decimal { return decimal.RequireFromString(text) }
func day(text string) time.Time          { d, _ := time.Parse(time.DateOnly, text); return d }

func one(t *testing.T, file string) Statement {
	t.Helper()
	list, err := ReadMT940([]byte(file))
	require.NoError(t, err)
	require.Len(t, list, 1)
	return list[0]
}

func TestReadMT940(t *testing.T) {
	s := one(t, sample)
	assert.Equal(t, []string{account, "EUR", "159/1"}, []string{s.IBAN, s.Currency, s.Number})
	assert.Equal(t, []time.Time{day("2026-12-27"), day("2026-12-28")}, []time.Time{s.From, s.To})
	require.Len(t, s.Entries, 2)
	in, fee := s.Entries[0], s.Entries[1]
	assert.True(t, in.Amount.Equal(amount("120.5")))
	assert.Equal(t, "Invoice INV-2026-00007 call +32 475 12 34 thank you", in.Text, "a phone number is not a subfield")
	assert.Equal(t, []string{"244", "FT261111111111", "ACME GMBH", "DE89370400440532013000", "UBBSBGSF"}, []string{in.Code, in.Reference, in.Name, in.IBAN, in.BIC})
	assert.True(t, fee.Amount.Equal(amount("-1.2")))
	assert.Equal(t, "Fee", fee.Text)
	assert.Equal(t, in.Reference, fee.Reference, "a reference is not unique")
}

func TestVariants(t *testing.T) {
	windows := strings.ReplaceAll(sample, "\n", "\r\n")
	assert.Len(t, one(t, "{1:F01UBBSBGSF}{2:I940}{4:\r\n"+windows+"-}").Entries, 2, "with an envelope")
	assert.Len(t, one(t, "\xef\xbb\xbf"+strings.Replace(sample, "60F", "60M", 1)).Entries, 2, "v1.0 of the format")

	cyrillic, err := charmap.Windows1251.NewEncoder().String(strings.Replace(sample, "ACME ", "АКМЕ ", 1))
	require.NoError(t, err)
	assert.Equal(t, "АКМЕ GMBH", one(t, cyrillic).Entries[0].Name)

	free := strings.Replace(sample, "942+00FT261111111111+10+20Fee+21+22+23+24+25+26+27+30+31+32+33+40+50+60", "942/Fee 1+20/DE89370400440532013000/ACME", 1)
	entry := one(t, free).Entries[1]
	assert.Equal(t, []string{"942", "Fee 1+20/DE89370400440532013000/ACME", "DE89370400440532013000", "3938233595114"}, []string{entry.Code, entry.Text, entry.IBAN, entry.Reference})

	short := strings.Replace(sample, "+10+20Fee+21+22+23+24+25+26+27+30+31+32+33+40+50+60", "+20Fee 2+2+32Bank", 1)
	entry = one(t, short).Entries[1]
	assert.Equal(t, []string{"Fee 2+2", "Bank"}, []string{entry.Text, entry.Name}, "empty subfields left out")

	list, err := ReadMT940([]byte(sample + sample))
	require.NoError(t, err)
	assert.Len(t, list, 2)
}

func TestMovements(t *testing.T) {
	for line, want := range map[string]struct{ booked, amount string }{
		"2612311231C5,NMSCx":     {"2026-12-31", "5"},
		"2612310102C5,5NMSCx":    {"2027-01-02", "5.5"}, // booked in the next year
		"2701021231D5,00NMSCx":   {"2026-12-31", "-5"},
		"261231RC5,00NMSCx":      {"2026-12-31", "-5"},
		"2612311231RDR5,00NMSCx": {"2026-12-31", "5"},
		"2802290229C5,00NMSCx":   {"2028-02-29", "5"},
	} {
		entry, err := readMovement([]string{line})
		require.NoError(t, err, line)
		assert.Equal(t, want.booked, entry.BookedOn.Format(time.DateOnly), line)
		assert.True(t, entry.Amount.Equal(amount(want.amount)), line)
	}
}

func TestDamagedFiles(t *testing.T) {
	for name, file := range map[string]string{
		"empty":       "",
		"a PDF":       "%PDF-1.7\n\x00",
		"a line lost": strings.Replace(sample, ":61:2612281228D1,20NMSCNONREF//3938233595114\n", "", 1),
		"cut off":     sample[:strings.Index(sample, ":62F:")],
		"no account":  strings.Replace(sample, ":25:"+account, ":25:123", 1),
		"bad amount":  strings.Replace(sample, "C120,50", "C12x,50", 1),
		"bad date":    strings.Replace(sample, "2612281228C", "2613281228C", 1),
		"bad balance": strings.Replace(sample, "C261227EUR", "C261327EUR", 1),
		"currency":    strings.Replace(sample, ":62F:C261228EUR", ":62F:C261228BGN", 1),
	} {
		_, err := ReadMT940([]byte(file))
		assert.Error(t, err, name)
	}
}

func FuzzReadMT940(f *testing.F) {
	f.Add([]byte(sample))
	f.Fuzz(func(_ *testing.T, data []byte) { _, _ = ReadMT940(data) })
}
