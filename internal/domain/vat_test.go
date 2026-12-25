package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeVATNumber(t *testing.T) {
	for input, want := range map[string]string{
		"": "", "bg 123456789": "BG123456789", "BG1234567890": "BG1234567890", "DE-123.456.789": "DE123456789", "GR123456789": "EL123456789",
		"NL123456789B01": "NL123456789B01", "ATU12345678": "ATU12345678", "XI123456789": "XI123456789", "CHE123456789MWST": "CHE123456789MWST",
		"123456789": "!", "BG12": "!", "DE12345678": "!", "FR1": "!", "X": "!",
	} {
		got, err := NormalizeVATNumber(input)
		if want == "!" {
			assert.Error(t, err, input)
			continue
		}
		assert.NoError(t, err, input)
		assert.Equal(t, want, got)
	}
}

func TestNormalizeCountry(t *testing.T) {
	for input, want := range map[string]string{"": "", "bg": "BG", " Bulgaria ": "BG", "Germany": "DE", "EL": "GR", "UK": "GB", "USA": "US", "Atlantis": "!", "ZZ": "!", "150": "!"} {
		got, err := NormalizeCountry(input)
		if want == "!" {
			assert.Error(t, err, input)
			continue
		}
		assert.NoError(t, err, input)
		assert.Equal(t, want, got, input)
	}
	for code := range euCountries {
		got, err := NormalizeCountry(code)
		assert.NoError(t, err)
		assert.Equal(t, code, got)
	}
	assert.Equal(t, "EUR", VATCurrency("BG"))
	assert.Equal(t, "PLN", VATCurrency("PL"))
	assert.Empty(t, VATCurrency("US"))
}

func TestBankDetails(t *testing.T) {
	account, err := NormalizeIBAN("de89 3704 0044 0532 0130 00")
	assert.NoError(t, err)
	assert.Equal(t, "DE89370400440532013000", account)
	for _, wrong := range []string{"DE89370400440532013001", "DE", "1234"} {
		_, err = NormalizeIBAN(wrong)
		assert.Error(t, err, wrong)
	}
	_, err = NormalizeBIC("deutdeff")
	assert.NoError(t, err)
	_, err = NormalizeBIC("DEUT")
	assert.Error(t, err)
	_, err = NormalizeElectronicAddress("9930:DE123456789")
	assert.NoError(t, err)
	_, err = NormalizeElectronicAddress("DE123456789")
	assert.Error(t, err)
}
