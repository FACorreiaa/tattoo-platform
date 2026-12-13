// Package config reads process configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"

	"github.com/caarlos0/env/v11"

	"tt-platform-api/internal/platform/mailer"
)

// Config is the process configuration.
type Config struct {
	// Env is required and has no default: dev mode serves sign-in links from an
	// unauthenticated outbox route, so it must never be what a deployment gets by
	// forgetting the variable.
	Env                string `env:"ENV,required"`
	HTTPAddr           string `env:"HTTP_ADDR" envDefault:":8080"`
	DatabaseURL        string `env:"DATABASE_URL,required"` // connects as app_runtime
	MigrateDatabaseURL string `env:"MIGRATE_DATABASE_URL"`  // connects as app_owner
	PublicBaseURL      string `env:"PUBLIC_BASE_URL" envDefault:"http://localhost:5173"`
	// RunJobs starts the River worker inside the server process. Every process enqueues
	// jobs; only those with RunJobs work them, so the worker can later move to its own
	// deployment by configuration.
	RunJobs bool `env:"RUN_JOBS" envDefault:"true"`
	// TrustedProxies are the CIDRs whose X-Forwarded-For the server believes: the
	// ingress, which overwrites the header (on the cluster, the pod network). The
	// sign-in limits count callers by address, so a deployment behind a proxy without
	// this would count everyone as the proxy. Required outside dev; dev is reached
	// directly and uses the connection's own address.
	// Comma-separated; read by Load, not the env library.
	TrustedProxies []netip.Prefix `env:"-"`
	// Mailer reads RESEND_API_KEY, MAIL_FROM and MAIL_FROM_NAME (no prefix).
	Mailer mailer.Settings
}

// Envs are the valid values of ENV.
var Envs = []string{"dev", "staging", "prod"}

// Load parses the environment into a Config. It fails when a required variable is
// missing, ENV is not one of Envs, or TRUSTED_PROXIES is missing outside dev.
func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, err
	}
	if cfg.TrustedProxies, err = parsePrefixes(os.Getenv("TRUSTED_PROXIES")); err != nil {
		return Config{}, err
	}
	switch cfg.Env {
	case "dev", "staging", "prod":
	default:
		return Config{}, fmt.Errorf("config: ENV=%q, want one of %v", cfg.Env, Envs)
	}
	if cfg.Env != "dev" && len(cfg.TrustedProxies) == 0 {
		return Config{}, errors.New("config: TRUSTED_PROXIES is required when ENV is not dev")
	}
	return cfg, nil
}

// parsePrefixes reads TRUSTED_PROXIES: CIDRs separated by commas, spaces allowed. An
// empty value is none; an empty entry is an error.
func parsePrefixes(v string) ([]netip.Prefix, error) {
	if strings.TrimSpace(v) == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for entry := range strings.SplitSeq(v, ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(entry))
		if err != nil {
			return nil, fmt.Errorf("config: TRUSTED_PROXIES: %w", err)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}
