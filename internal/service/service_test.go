package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ims-erp/system/internal/config"
)

func TestCheckSecret(t *testing.T) {
	for _, tt := range []struct {
		name, environment, secret string
		ok                        bool
	}{
		{"missing", "development", "", false},
		{"development", "development", devSecret, true},
		{"known value in production", "production", devSecret, false},
		{"short value in production", "production", "short", false},
		{"production", "production", "0123456789abcdef0123456789abcdef", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{App: config.AppConfig{Environment: tt.environment}, Auth: config.AuthConfig{JWT_SECRET: tt.secret}}
			assert.Equal(t, tt.ok, CheckSecret(cfg) == nil)
		})
	}
}

func TestNewStripe_LiveKeyOnlyInProduction(t *testing.T) {
	for _, tt := range []struct {
		environment, key string
		connected, ok    bool
	}{
		{"development", "", false, true}, {"development", "rk_test_1", true, true}, {"development", "rk_live_1", false, false},
		{"staging", "sk_live_1", false, false}, {"production", "rk_live_1", true, true},
	} {
		stripe, err := newStripe(&config.Config{App: config.AppConfig{Environment: tt.environment}, Payments: config.PaymentsConfig{StripeSecretKey: tt.key}})
		assert.Equal(t, tt.ok, err == nil, "%s %s", tt.environment, tt.key)
		assert.Equal(t, tt.connected, stripe != nil, "%s %s", tt.environment, tt.key)
	}
}
