package config_test

import (
	"os"
	"testing"

	"tt-platform-api/internal/config"
)

func TestLoadReadsMailerSettings(t *testing.T) {
	t.Setenv("ENV", "dev")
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

// ENV has no default: a deployment that forgets it must not start in dev mode, where
// the outbox mailer and the unauthenticated /dev/outbox route would hand out sign-in
// links for any address.
func TestLoadRequiresValidEnv(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")

	t.Setenv("ENV", "")
	os.Unsetenv("ENV") // t.Setenv restores the original value afterwards
	if _, err := config.Load(); err == nil {
		t.Fatal("Load with no ENV: err = nil, want an error")
	}
	for _, bad := range []string{"", "production", "Dev", "test"} {
		t.Setenv("ENV", bad)
		if _, err := config.Load(); err == nil {
			t.Errorf("Load with ENV=%q: err = nil, want an error", bad)
		}
	}
	for _, good := range []string{"dev", "staging", "prod"} {
		t.Setenv("ENV", good)
		cfg, err := config.Load()
		if err != nil || cfg.Env != good {
			t.Errorf("Load with ENV=%q: %q, %v", good, cfg.Env, err)
		}
	}
}
