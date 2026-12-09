// Package config reads process configuration from the environment.
package config

import "github.com/caarlos0/env/v11"

// Config is the process configuration. Task 8 adds the mailer settings.
type Config struct {
	Env                string `env:"ENV" envDefault:"dev"`
	HTTPAddr           string `env:"HTTP_ADDR" envDefault:":8080"`
	DatabaseURL        string `env:"DATABASE_URL,required"` // connects as app_runtime
	MigrateDatabaseURL string `env:"MIGRATE_DATABASE_URL"`  // connects as app_owner
	PublicBaseURL      string `env:"PUBLIC_BASE_URL" envDefault:"http://localhost:5173"`
}

// Load parses the environment into a Config. It fails when a required variable is missing.
func Load() (Config, error) {
	return env.ParseAs[Config]()
}
