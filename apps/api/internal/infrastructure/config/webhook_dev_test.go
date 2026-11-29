package config_test

import (
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/config"
)

// The private-webhook escape exists only so a developer can point a notification at a
// receiver on their own machine. These two tests pin the two halves of that promise: it
// works when asked for in development, and it is impossible in production.

func load(t *testing.T, env string) config.Config {
	t.Helper()

	// Minimal environment that satisfies validation, so the test exercises the flag and
	// not the required-secret checks.
	t.Setenv("NODE_ENV", env)
	t.Setenv("ALLOW_PRIVATE_WEBHOOKS", "true")
	t.Setenv("API_KEY_primary", "test-key")
	t.Setenv("JWT_SECRET", "test-jwt-secret-that-is-long-enough")
	t.Setenv("SESSION_SECRET", "test-session-secret-that-is-long-enough")
	t.Setenv("SERVER_API_TOKEN", "0123456789abcdef0123456789abcdef")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	return cfg
}

func TestAllowPrivateWebhooksParsesInDevelopment(t *testing.T) {
	cfg := load(t, "development")

	if !cfg.AllowPrivateWebhooks {
		t.Fatal("flag did not parse in development")
	}
}

func TestAllowPrivateWebhooksIsRefusedInProduction(t *testing.T) {
	cfg := load(t, "production")

	if cfg.AllowPrivateWebhooks {
		t.Fatal("the private-webhook escape must never be on in production, even when the env var is set")
	}
}
