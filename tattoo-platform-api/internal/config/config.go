// Package config reads process configuration from the environment.
package config

import (
	"fmt"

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
	// Mailer reads RESEND_API_KEY, MAIL_FROM and MAIL_FROM_NAME (no prefix).
	Mailer mailer.Settings
}

// Envs are the valid values of ENV.
var Envs = []string{"dev", "staging", "prod"}

// Load parses the environment into a Config. It fails when a required variable is
// missing or ENV is not one of Envs.
func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, err
	}
	switch cfg.Env {
	case "dev", "staging", "prod":
		return cfg, nil
	default:
		return Config{}, fmt.Errorf("config: ENV=%q, want one of %v", cfg.Env, Envs)
	}
}
