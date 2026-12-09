// Package config reads process configuration from the environment.
package config

import (
	"github.com/caarlos0/env/v11"

	"tt-platform-api/internal/platform/mailer"
)

// Config is the process configuration.
type Config struct {
	Env                string `env:"ENV" envDefault:"dev"`
	HTTPAddr           string `env:"HTTP_ADDR" envDefault:":8080"`
	DatabaseURL        string `env:"DATABASE_URL,required"` // connects as app_runtime
	MigrateDatabaseURL string `env:"MIGRATE_DATABASE_URL"`  // connects as app_owner
	PublicBaseURL      string `env:"PUBLIC_BASE_URL" envDefault:"http://localhost:5173"`
	// Mailer reads RESEND_API_KEY, MAIL_FROM and MAIL_FROM_NAME (no prefix).
	Mailer mailer.Settings
}

// Load parses the environment into a Config. It fails when a required variable is missing.
func Load() (Config, error) {
	return env.ParseAs[Config]()
}
