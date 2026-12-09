package config_test

import (
	"testing"

	"tt-platform-api/internal/config"
)

func TestLoadReadsMailerSettings(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("RESEND_API_KEY", "re_test")
	t.Setenv("MAIL_FROM", "no-reply@example.com")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mailer.APIKey != "re_test" || cfg.Mailer.FromEmail != "no-reply@example.com" {
		t.Fatalf("Mailer = %+v, want the env values", cfg.Mailer)
	}
	if cfg.Mailer.FromName != "Tattoo Platform" {
		t.Fatalf("FromName = %q, want the default Tattoo Platform", cfg.Mailer.FromName)
	}

	t.Setenv("MAIL_FROM_NAME", "Ink House")
	if cfg, _ = config.Load(); cfg.Mailer.FromName != "Ink House" {
		t.Fatalf("FromName = %q, want Ink House", cfg.Mailer.FromName)
	}
}
