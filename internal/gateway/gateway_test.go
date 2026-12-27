package gateway

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/internal/domain"
	"github.com/ims-erp/system/pkg/logger"
)

func setUp(t *testing.T, limit int) (http.Handler, string) {
	t.Helper()
	log, err := logger.New(logger.Config{Level: "fatal", Format: "console", ServiceName: "test"})
	require.NoError(t, err)
	tokens := auth.NewJWTService(&config.AuthConfig{JWT_SECRET: "secret", JWT_ISSUER: "erp-system", AccessTokenExpiry: time.Hour}, log)
	addresses := map[string]string{}
	for _, service := range Services {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("X-Service", service.Name)
			w.Header().Set("X-Seen-For", r.Header.Get("X-Forwarded-For"))
		}))
		t.Cleanup(server.Close)
		addresses[service.EnvKey] = server.URL
	}
	handler, err := New(tokens, log, Options{Env: func(key string) string { return addresses[key] }, Origins: []string{"http://app.test"}, Requests: limit, Window: time.Minute})
	require.NoError(t, err)
	token, _, err := tokens.GenerateAccessToken(&domain.User{ID: uuid.New(), TenantID: uuid.New(), Email: "a@example.com", Role: "admin"})
	require.NoError(t, err)
	return handler, token
}

func call(handler http.Handler, method, path, token string, headers ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestRouting(t *testing.T) {
	handler, token := setUp(t, 0)
	for _, tt := range []struct{ method, path, service string }{
		{"GET", "clients", "clients"}, {"GET", "clients/1", "clients"}, {"POST", "clients", "client-commands"}, {"PATCH", "clients/1", "client-commands"},
		{"GET", "invoices", "invoices"}, {"GET", "payments", "payments"}, {"GET", "users/1", "users"}, {"GET", "roles", "users"},
		{"GET", "warehouses/1/locations", "warehouses"}, {"GET", "documents", "documents"}, {"GET", "analytics/dashboard", "analytics"},
		{"GET", "search", "analytics"}, {"GET", "inventory/stats", "inventory"}, {"GET", "products", "products"}, {"GET", "orders", "orders"},
	} {
		response := call(handler, tt.method, "/api/v1/"+tt.path, token)
		assert.Equal(t, 200, response.Code, tt.path)
		assert.Equal(t, tt.service, response.Header().Get("X-Service"), "%s %s", tt.method, tt.path)
	}
	assert.Equal(t, 404, call(handler, "GET", "/api/v1/unknown", token).Code)
}

func TestTokenIsRequired(t *testing.T) {
	handler, _ := setUp(t, 0)
	assert.Equal(t, 401, call(handler, "GET", "/api/v1/clients", "").Code)
	assert.Equal(t, 401, call(handler, "GET", "/api/v1/clients", "anything").Code)
	assert.Equal(t, 401, call(handler, "GET", "/api/v1/auth/me", "").Code)
	assert.Equal(t, 401, call(handler, "GET", "/api/v1/documents/1", "").Code)
	assert.Equal(t, 401, call(handler, "GET", "/api/v1/bills/incoming", "").Code)
	assert.Equal(t, 401, call(handler, "POST", "/api/v1/bills/import", "").Code)
	assert.Equal(t, 401, call(handler, "DELETE", "/api/v1/documents/1/content", "").Code)
	for _, path := range []string{"auth/login", "auth/refresh", "auth/forgot-password", "auth/reset-password", "payments/webhooks/stripe", "bills/incoming", "pay/token/checkout", "pay/token/refresh"} {
		assert.Equal(t, 200, call(handler, "POST", "/api/v1/"+path, "").Code, path)
	}
	assert.Equal(t, 200, call(handler, "GET", "/api/v1/documents/1/content", "").Code, "protected by its link")
	assert.Equal(t, 200, call(handler, "GET", "/api/v1/pay/token", "").Code)
	assert.Equal(t, 200, call(handler, "GET", "/api/v1/pay/token/pdf", "").Code)
	assert.Equal(t, 401, call(handler, "DELETE", "/api/v1/pay/token", "").Code)
	assert.Equal(t, 401, call(handler, "GET", "/api/v1/pay/token/other", "").Code)
	assert.Equal(t, 401, call(handler, "GET", "/api/v1/payments/stripe/status", "").Code)
}

func TestCORS(t *testing.T) {
	handler, token := setUp(t, 0)
	assert.Equal(t, 204, call(handler, "OPTIONS", "/api/v1/clients", "", "Origin", "http://app.test").Code)
	allowed := call(handler, "GET", "/api/v1/clients", token, "Origin", "http://app.test")
	assert.Equal(t, []string{"http://app.test"}, allowed.Header().Values("Access-Control-Allow-Origin"))
	assert.Equal(t, "http://app.test", call(handler, "GET", "/api/v1/clients", "", "Origin", "http://app.test").Header().Get("Access-Control-Allow-Origin"), "also on errors")
	assert.Empty(t, call(handler, "GET", "/api/v1/clients", token, "Origin", "http://evil.test").Header().Get("Access-Control-Allow-Origin"))
}

func TestRateLimitCannotBeAvoidedWithAHeader(t *testing.T) {
	handler, token := setUp(t, 2)
	for i, want := range []int{200, 200, 429} {
		response := call(handler, "GET", "/api/v1/clients", token, "X-Forwarded-For", uuid.NewString(), "X-Real-IP", "8.8.8."+string(rune('1'+i)))
		assert.Equal(t, want, response.Code)
	}
}

func TestHealthAndFailures(t *testing.T) {
	handler, token := setUp(t, 0)
	assert.Equal(t, 200, call(handler, "GET", "/health", "").Code)
	log, err := logger.New(logger.Config{Level: "fatal", Format: "console", ServiceName: "test"})
	require.NoError(t, err)
	tokens := auth.NewJWTService(&config.AuthConfig{JWT_SECRET: "secret", JWT_ISSUER: "erp-system", AccessTokenExpiry: time.Hour}, log)
	down, err := New(tokens, log, Options{Env: func(string) string { return "http://127.0.0.1:1" }})
	require.NoError(t, err)
	assert.Equal(t, 503, call(down, "GET", "/health", "").Code)
	assert.Equal(t, 503, call(down, "GET", "/api/v1/clients", token).Code)
	_, err = New(tokens, log, Options{Env: func(string) string { return "nonsense" }})
	assert.Error(t, err)
}
