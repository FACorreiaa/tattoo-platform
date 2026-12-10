// Command migrate applies the database migrations as app_owner.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/caarlos0/env/v11"

	"tt-platform-api/internal/platform/db"
)

type config struct {
	MigrateDatabaseURL string `env:"MIGRATE_DATABASE_URL,required"`
}

func main() {
	cfg, err := env.ParseAs[config]()
	if err != nil {
		slog.Error("load config", "err", err)
		os.Exit(1)
	}
	if err := db.Migrate(context.Background(), cfg.MigrateDatabaseURL); err != nil {
		slog.Error("migrate", "err", err)
		os.Exit(1)
	}
	slog.Info("migrations applied")
}
