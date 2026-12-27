package httpapi

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoggedPath_HidesPaymentTokens(t *testing.T) {
	for path, want := range map[string]string{
		"/api/v1/pay/secret": "/api/v1/pay/***/", "/api/v1/pay/secret/checkout": "/api/v1/pay/***/checkout",
		"/api/v1/payments/1": "/api/v1/payments/1", "/api/v1/invoices/1/pay": "/api/v1/invoices/1/pay",
	} {
		assert.Equal(t, want, loggedPath(httptest.NewRequest("GET", path, nil)))
	}
}
