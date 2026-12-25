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
