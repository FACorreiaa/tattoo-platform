// Command server runs the Tattoo Platform HTTP API.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
	// The guest access window counts days in each studio's time zone. Embedding the zone
	// database means time.LoadLocation works in any image, even one with no zoneinfo.
	_ "time/tzdata"

	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/config"
	"tt-platform-api/internal/features/clients"
	"tt-platform-api/internal/features/guests"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/db"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// Outside dev an unconfigured mailer stops the server here: sign-in links must not
	// vanish into an in-memory outbox in production.
	mail, err := mailer.New(cfg.Mailer, cfg.Env)
	if err != nil {
		return err
	}
	outbox, _ := mail.(*mailer.Outbox)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	runner := rls.New(pool)

	e := httpx.NewServer(httpx.Deps{
		Env:            cfg.Env,
		TrustedProxies: cfg.TrustedProxies,
		Tenancy:        tenancy.NewService(runner),
		Identity:       identity.NewService(runner, mail, identity.Config{PublicBaseURL: cfg.PublicBaseURL}, time.Now),
		Clients:        clients.NewHandler(clients.NewService(runner, time.Now)),
		Guests:         guests.NewHandler(guests.NewService(runner, mail, guests.Config{PublicBaseURL: cfg.PublicBaseURL}, time.Now)),
		Outbox:         outbox,
	})
	slog.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env)

	// Start returns nil after a clean graceful shutdown on ctx cancellation.
	sc := echo.StartConfig{
		Address:         cfg.HTTPAddr,
		GracefulTimeout: 10 * time.Second,
		HideBanner:      true,
		HidePort:        true,
	}
	return sc.Start(ctx, e)
}
