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
	"tt-platform-api/internal/platform/httpx"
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

	e := httpx.NewServer(httpx.Deps{})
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
