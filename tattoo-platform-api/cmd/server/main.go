// Command server runs the Tattoo Platform HTTP API.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/config"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/db"
	"tt-platform-api/internal/platform/httpx"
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
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	runner := rls.New(pool)

	e := httpx.NewServer(httpx.Deps{Tenancy: tenancy.NewService(runner)})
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
