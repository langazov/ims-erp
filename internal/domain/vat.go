package domain

import (
	"errors"
	"math/big"
	"regexp"
	"strings"

	"golang.org/x/text/language"
)

// VATCategory says how a line is taxed. The values are the UNCL5305 codes that the
// European e-invoicing standard EN 16931 uses.
type VATCategory string

const (
	VATStandard       VATCategory = "S"  // any rate above 0%, also reduced ones
	VATZeroRated      VATCategory = "Z"  // taxed at 0%
	VATExempt         VATCategory = "E"  // exempt, the reason must be stated
	VATReverseCharge  VATCategory = "AE" // the buyer pays the VAT
	VATIntraCommunity VATCategory = "K"  // goods sent to a business in another EU country
	VATExport         VATCategory = "G"  // goods sent out of the EU
	VATOutOfScope     VATCategory = "O"  // not subject to VAT
)

// IsValid reports whether the category is one of the supported codes.
func (c VATCategory) IsValid() bool {
	switch c {
	case VATStandard, VATZeroRated, VATExempt, VATReverseCharge, VATIntraCommunity, VATExport, VATOutOfScope:
		return true
	}
	return false
}

// Reason is the text an invoice must carry when no VAT is charged. It is empty when
// there is no standard text; for VATExempt the user has to give one.
func (c VATCategory) Reason() string {
	switch c {
	case VATReverseCharge:
		return "Reverse charge"
	case VATIntraCommunity:
		return "Intra-Community supply, exempt under Article 138 of Directive 2006/112/EC"
	case VATExport:
		return "Export outside the EU, exempt under Article 146 of Directive 2006/112/EC"
	case VATOutOfScope:
		return "Not subject to VAT"
	}
	return ""
}

// ReasonCode is the VATEX code for Reason.
func (c VATCategory) ReasonCode() string {
	switch c {
	case VATReverseCharge:
		return "VATEX-EU-AE"
	case VATIntraCommunity:
		return "VATEX-EU-IC"
	case VATExport:
		return "VATEX-EU-G"
	case VATOutOfScope:
		return "VATEX-EU-O"
	}
	return ""
}

// DefaultCurrency is used where nobody chose a currency.
const DefaultCurrency = "EUR"

type euCountry struct {
	name     string
	prefix   string // of its VAT numbers
	currency string // in which VAT is reported
	number   *regexp.Regexp
}

func vatPattern(pattern string) *regexp.Regexp { return regexp.MustCompile("^(?:" + pattern + ")$") }

var euCountries = map[string]euCountry{
	"AT": {"Austria", "AT", "EUR", vatPattern(`U\d{8}`)},
	"BE": {"Belgium", "BE", "EUR", vatPattern(`[01]\d{9}`)},
	"BG": {"Bulgaria", "BG", "EUR", vatPattern(`\d{9,10}`)},
	"CY": {"Cyprus", "CY", "EUR", vatPattern(`\d{8}[A-Z]`)},
	"CZ": {"Czechia", "CZ", "CZK", vatPattern(`\d{8,10}`)},
	"DE": {"Germany", "DE", "EUR", vatPattern(`\d{9}`)},
	"DK": {"Denmark", "DK", "DKK", vatPattern(`\d{8}`)},
	"EE": {"Estonia", "EE", "EUR", vatPattern(`\d{9}`)},
	"ES": {"Spain", "ES", "EUR", vatPattern(`[A-Z0-9]\d{7}[A-Z0-9]`)},
	"FI": {"Finland", "FI", "EUR", vatPattern(`\d{8}`)},
	"FR": {"France", "FR", "EUR", vatPattern(`[A-HJ-NP-Z0-9]{2}\d{9}`)},
	"GR": {"Greece", "EL", "EUR", vatPattern(`\d{9}`)},
	"HR": {"Croatia", "HR", "EUR", vatPattern(`\d{11}`)},
	"HU": {"Hungary", "HU", "HUF", vatPattern(`\d{8}`)},
	"IE": {"Ireland", "IE", "EUR", vatPattern(`\d{7}[A-W][A-I]?|\d[A-Z+*]\d{5}[A-W]`)},
	"IT": {"Italy", "IT", "EUR", vatPattern(`\d{11}`)},
	"LT": {"Lithuania", "LT", "EUR", vatPattern(`\d{9}|\d{12}`)},
	"LU": {"Luxembourg", "LU", "EUR", vatPattern(`\d{8}`)},
	"LV": {"Latvia", "LV", "EUR", vatPattern(`\d{11}`)},
	"MT": {"Malta", "MT", "EUR", vatPattern(`\d{8}`)},
	"NL": {"Netherlands", "NL", "EUR", vatPattern(`\d{9}B\d{2}`)},
	"PL": {"Poland", "PL", "PLN", vatPattern(`\d{10}`)},
	"PT": {"Portugal", "PT", "EUR", vatPattern(`\d{9}`)},
	"RO": {"Romania", "RO", "RON", vatPattern(`\d{2,10}`)},
	"SE": {"Sweden", "SE", "SEK", vatPattern(`\d{12}`)},
	"SI": {"Slovenia", "SI", "EUR", vatPattern(`\d{8}`)},
	"SK": {"Slovakia", "SK", "EUR", vatPattern(`\d{10}`)},
}

// northernIreland follows the EU rules for goods, with its own VAT prefix.
const northernIreland = "XI"

var (
	otherNames      = map[string]string{"czech republic": "CZ", "united kingdom": "GB", "great britain": "GB", "switzerland": "CH", "norway": "NO", "united states": "US", "usa": "US", "el": "GR"}
	vatByPrefix     = map[string]*regexp.Regexp{northernIreland: vatPattern(`\d{9}|\d{12}|GD\d{3}|HA\d{3}`)}
	foreignVAT      = regexp.MustCompile(`^[A-Z]{2}[A-Z0-9]{2,18}$`)
	bic             = regexp.MustCompile(`^[A-Z]{6}[A-Z0-9]{2}([A-Z0-9]{3})?$`)
	iban            = regexp.MustCompile(`^[A-Z]{2}\d{2}[A-Z0-9]{11,30}$`)
	electronic      = regexp.MustCompile(`^\d{4}:[A-Za-z0-9._:-]{1,50}$`)
	vatSeparators   = strings.NewReplacer(" ", "", ".", "", "-", "", "/", "")
	errVATNumber    = errors.New("VAT number is not valid, write it with its country code, e.g. BG123456789")
	errIBAN         = errors.New("IBAN is not valid")
	errBIC          = errors.New("BIC is not valid")
	errElectronic   = errors.New("electronic address is not valid, write it as scheme:number, e.g. 9926:BG123456789")
	errCountryValue = errors.New("country is not valid, use a two-letter code such as BG")
)

func init() {
	for code, country := range euCountries {
		vatByPrefix[country.prefix] = country.number
		otherNames[strings.ToLower(country.name)] = code
	}
}

// IsEUCountry reports whether a two-letter country code is a member of the EU.
func IsEUCountry(code string) bool {
	_, ok := euCountries[code]
	return ok
}

// VATCurrency is the currency in which a country's VAT must be stated, or empty for a
// country outside the EU.
func VATCurrency(country string) string { return euCountries[country].currency }

// NormalizeCountry returns the two-letter ISO code of a country code or common name.
func NormalizeCountry(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	if code, ok := otherNames[strings.ToLower(text)]; ok {
		return code, nil
	}
	region, err := language.ParseRegion(text)
	if err != nil {
		return "", errCountryValue
	}
	region = region.Canonicalize()
	if !region.IsCountry() || len(region.String()) != 2 {
		return "", errCountryValue
	}
	return region.String(), nil
}

// NormalizeVATNumber removes separators and checks the format. Whether the number is
// registered can only be checked with the VIES service of the EU.
func NormalizeVATNumber(text string) (string, error) {
	number := strings.ToUpper(vatSeparators.Replace(strings.TrimSpace(text)))
	if number == "" {
		return "", nil
	}
	if strings.HasPrefix(number, "GR") {
		number = "EL" + number[2:]
	}
	if len(number) < 4 {
		return "", errVATNumber
	}
	if pattern, ok := vatByPrefix[number[:2]]; ok {
		if !pattern.MatchString(number[2:]) {
			return "", errVATNumber
		}
		return number, nil
	}
	if !foreignVAT.MatchString(number) {
		return "", errVATNumber
	}
	return number, nil
}

// euVATPrefix returns the country part of a VAT number that is valid for trade within
// the EU, or an empty text.
func euVATPrefix(number string) string {
	if len(number) < 2 {
		return ""
	}
	if _, ok := vatByPrefix[number[:2]]; !ok {
		return ""
	}
	return number[:2]
}

// NormalizeIBAN removes spaces and checks the check digits.
func NormalizeIBAN(text string) (string, error) {
	account := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(text), " ", ""))
	if account == "" {
		return "", nil
	}
	if !iban.MatchString(account) {
		return "", errIBAN
	}
	var digits strings.Builder
	for _, r := range account[4:] + account[:4] {
		if r >= 'A' {
			digits.WriteString(big.NewInt(int64(r - 'A' + 10)).String())
		} else {
			digits.WriteRune(r)
		}
	}
	value, _ := new(big.Int).SetString(digits.String(), 10)
	if new(big.Int).Mod(value, big.NewInt(97)).Int64() != 1 {
		return "", errIBAN
	}
	return account, nil
}

// NormalizeBIC checks the format of a bank code.
func NormalizeBIC(text string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(text))
	if code != "" && !bic.MatchString(code) {
		return "", errBIC
	}
	return code, nil
}

// NormalizeElectronicAddress checks an address in the Peppol network, "scheme:number".
func NormalizeElectronicAddress(text string) (string, error) {
	address := strings.TrimSpace(text)
	if address != "" && !electronic.MatchString(address) {
		return "", errElectronic
	}
	return address, nil
}
