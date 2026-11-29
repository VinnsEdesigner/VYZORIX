// Package ssr manages the server-side rendering build for the console.
//
// It owns one job: making sure a renderable build exists before the proxy tries to load
// it. The render itself happens in-process in the Node proxy, because the TanStack Start
// build emits a fetch handler rather than a listening server; Go cannot host that
// handler, so Go owns the build and the proxy owns the render.
package ssr

import (
	"os"
	"strconv"
	"strings"
)

// Config is the SSR build configuration, read from the environment.
type Config struct {
	// WebDir is the console app directory (the pnpm package with the build script).
	WebDir string
	// BuildTimeoutSeconds bounds a build; a hung install must not pin the boot forever.
	BuildTimeoutSeconds int
	// Enabled is false when the operator wants a static-only proxy.
	Enabled bool
	// AutoBuild builds when no renderable output exists.
	AutoBuild bool
}

// DefaultConfig returns the defaults for a local checkout.
func DefaultConfig() Config {
	return Config{
		WebDir:              "apps/VyzoriX_web",
		BuildTimeoutSeconds: 600,
		Enabled:             true,
		AutoBuild:           true,
	}
}

// LoadConfig reads the configuration from the environment.
//
// SSR_WEB_DIR points at the console package; the build is run with pnpm in it.
// SSR_AUTO_BUILD controls whether a missing build is produced automatically, so a
// deployment that builds in its own pipeline can switch this off.
func LoadConfig() Config {
	cfg := DefaultConfig()

	if v := os.Getenv("SSR_WEB_DIR"); v != "" {
		cfg.WebDir = v
	}
	if v := os.Getenv("SSR_BUILD_TIMEOUT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.BuildTimeoutSeconds = n
		}
	}
	cfg.Enabled = boolEnv("SSR_ENABLED", cfg.Enabled)
	cfg.AutoBuild = boolEnv("SSR_AUTO_BUILD", cfg.AutoBuild)

	return cfg
}

// boolEnv reads a boolean environment variable, falling back when it is unset.
func boolEnv(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return fallback
	}

	return v == "true" || v == "1" || v == "yes"
}
