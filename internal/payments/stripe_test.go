package payments

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToMinor(t *testing.T) {
	tests := []struct {
		amount, currency string
		want             int64 // 0 if it is refused
	}{
		{"12.34", "EUR", 1234}, {"12.345", "EUR", 0}, {"0", "EUR", 0}, {"-1", "EUR", 0},
		{"500", "jpy", 500}, {"500.5", "JPY", 0},
		{"500", "UGX", 50000}, {"500.5", "UGX", 0}, {"500", "ISK", 50000}, {"1.01", "ISK", 0},
		{"99.99", "HUF", 9999}, {"5", "KWD", 0}, {"1e30", "EUR", 0},
	}
	for _, tt := range tests {
		got, err := toMinor(decimal.RequireFromString(tt.amount), tt.currency)
		assert.Equal(t, tt.want, got, "%s %s", tt.amount, tt.currency)
		assert.Equal(t, tt.want == 0, err != nil, "%s %s", tt.amount, tt.currency)
	}
	assert.Equal(t, "12.34", fromMinor(1234, "EUR").String())
	assert.Equal(t, "500", fromMinor(500, "JPY").String())
	assert.Equal(t, "1.5", fromMinor(1500, "KWD").String())
	assert.False(t, Supported("KWD"))
}

func TestStripeKey(t *testing.T) {
	assert.Nil(t, NewStripe(" ", "whsec"))
	test, live := NewStripe("rk_test_1", ""), NewStripe("rk_live_1", "a,b")
	assert.False(t, test.Live())
	assert.False(t, test.HasWebhook())
	assert.True(t, live.Live())
	assert.Equal(t, "https://dashboard.stripe.com/payments/pi_1", live.DashboardURL("pi_1"))
	_, err := test.ParseEvent([]byte("{}"), "", time.Now())
	assert.True(t, apperr.Is(err, apperr.CodeServiceUnavailable))
	_, err = live.ParseEvent([]byte("{}"), Sign("b", []byte("{}"), time.Now()), time.Now())
	assert.ErrorContains(t, err, "invalid event")
}

func TestStripeErrors(t *testing.T) {
	status := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":{"message":"No such refund","type":"invalid_request_error"}}`))
	}))
	s := NewStripe("rk_test_1", "").WithBaseURL(server.URL)
	for _, tt := range []struct {
		status  int
		message string
		refused bool
	}{
		{400, "Stripe: No such refund", true}, {404, "Stripe: No such refund", true}, {401, "Stripe does not accept the key", true}, {403, "Stripe does not accept the key", true},
		{409, "Stripe is not available", false}, {429, "Stripe is not available", false}, {500, "Stripe is not available", false},
	} {
		status = tt.status
		_, err := s.GetRefund(context.Background(), "re_1")
		require.ErrorContains(t, err, tt.message, tt.status)
		assert.Equal(t, tt.refused, Refused(err), tt.status)
		assert.NotContains(t, err.Error(), "rk_test_1")
	}
	server.Close()
	_, err := s.CreateRefund(context.Background(), "pi_1", "1", decimal.NewFromInt(1), "EUR")
	require.ErrorContains(t, err, "Stripe cannot be reached")
	assert.False(t, Refused(err), "it may have been done")
	_, err = s.CreateRefund(context.Background(), "pi_1", "1", decimal.NewFromInt(1), "KWD")
	assert.True(t, Refused(err), "it was not even sent")
}
