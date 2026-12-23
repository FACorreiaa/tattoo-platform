package config_test

import (
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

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
	t.Setenv("TRUSTED_PROXIES", "10.42.0.0/16")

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

// Behind the ingress every request arrives from a proxy, so without TRUSTED_PROXIES the
// per-address limits would count all callers as one. Only dev, which is reached
// directly, may leave it unset.
func TestLoadTrustedProxies(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")

	t.Setenv("ENV", "dev")
	t.Setenv("TRUSTED_PROXIES", "")
	cfg, err := config.Load()
	if err != nil || len(cfg.TrustedProxies) != 0 {
		t.Fatalf("dev without TRUSTED_PROXIES: %v, %v", cfg.TrustedProxies, err)
	}

	for _, env := range []string{"staging", "prod"} {
		t.Setenv("ENV", env)
		t.Setenv("TRUSTED_PROXIES", "")
		if _, err := config.Load(); err == nil {
			t.Errorf("ENV=%s without TRUSTED_PROXIES: err = nil, want an error", env)
		}
	}

	t.Setenv("ENV", "prod")
	t.Setenv("TRUSTED_PROXIES", "10.42.0.0/16, fd00::/8")
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{netip.MustParsePrefix("10.42.0.0/16"), netip.MustParsePrefix("fd00::/8")}
	if !slices.Equal(cfg.TrustedProxies, want) {
		t.Fatalf("TrustedProxies = %v, want %v", cfg.TrustedProxies, want)
	}

	for _, bad := range []string{"10.42.0.0", "10.42.0.0/33", "proxy", "10.42.0.0/16,"} {
		t.Setenv("TRUSTED_PROXIES", bad)
		if _, err := config.Load(); err == nil {
			t.Errorf("TRUSTED_PROXIES=%q: err = nil, want an error", bad)
		}
	}
}

// The server works jobs unless told not to: a deployment that forgets RUN_JOBS still
// sends sign-in links.
func TestLoadRunJobs(t *testing.T) {
	t.Setenv("ENV", "dev")
	t.Setenv("DATABASE_URL", "postgres://x")

	t.Setenv("RUN_JOBS", "")
	os.Unsetenv("RUN_JOBS") // t.Setenv restores the original value afterwards
	if cfg, err := config.Load(); err != nil || !cfg.RunJobs {
		t.Fatalf("RunJobs = %v (%v) with RUN_JOBS unset, want true", cfg.RunJobs, err)
	}
	t.Setenv("RUN_JOBS", "false")
	if cfg, err := config.Load(); err != nil || cfg.RunJobs {
		t.Fatalf("RunJobs = %v (%v) with RUN_JOBS=false, want false", cfg.RunJobs, err)
	}
}

func TestLoadReadsPoolSizeAndCampaignPace(t *testing.T) {
	t.Setenv("ENV", "dev")
	t.Setenv("DATABASE_URL", "postgres://x")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBMaxConns != 20 || cfg.CampaignEmailInterval != 500*time.Millisecond {
		t.Fatalf("defaults: %d connections, %s; want 20 and 500ms", cfg.DBMaxConns, cfg.CampaignEmailInterval)
	}

	t.Setenv("DB_MAX_CONNS", "35")
	t.Setenv("CAMPAIGN_EMAIL_INTERVAL", "2s")
	if cfg, err = config.Load(); err != nil || cfg.DBMaxConns != 35 || cfg.CampaignEmailInterval != 2*time.Second {
		t.Fatalf("got %d, %s, %v; want 35 and 2s", cfg.DBMaxConns, cfg.CampaignEmailInterval, err)
	}
}

func TestLoadRejectsBadPoolSizeAndCampaignPace(t *testing.T) {
	t.Setenv("ENV", "dev")
	t.Setenv("DATABASE_URL", "postgres://x")
	for _, c := range []struct{ name, value string }{
		{"DB_MAX_CONNS", "0"},
		{"DB_MAX_CONNS", "-1"},
		{"DB_MAX_CONNS", "many"},
		{"CAMPAIGN_EMAIL_INTERVAL", "-1s"},
		{"CAMPAIGN_EMAIL_INTERVAL", "11s"}, // longer than a shutdown can wait for
		{"CAMPAIGN_EMAIL_INTERVAL", "2"},   // no unit
	} {
		t.Run(c.name+"="+c.value, func(t *testing.T) {
			t.Setenv(c.name, c.value)
			if _, err := config.Load(); err == nil {
				t.Error("err = nil, want an error")
			}
		})
	}
}

// WEB_THEME names a file in packages/ui-tokens/themes; unset keeps the build's own theme.
func TestLoadWebTheme(t *testing.T) {
	t.Setenv("ENV", "dev")
	t.Setenv("DATABASE_URL", "postgres://x")

	t.Setenv("WEB_THEME", "")
	os.Unsetenv("WEB_THEME") // t.Setenv restores the original value afterwards
	if cfg, err := config.Load(); err != nil || cfg.WebTheme != "" {
		t.Fatalf("WebTheme = %q (%v) with WEB_THEME unset, want empty", cfg.WebTheme, err)
	}
	t.Setenv("WEB_THEME", "cyberpunk")
	if cfg, err := config.Load(); err != nil || cfg.WebTheme != "cyberpunk" {
		t.Fatalf("WebTheme = %q (%v), want cyberpunk", cfg.WebTheme, err)
	}
	// It goes into an HTML attribute: only a slug.
	for _, bad := range []string{`ink" onload="x`, "Studio Ink", "-ink", "ink-", "a", strings.Repeat("a", 41)} {
		t.Setenv("WEB_THEME", bad)
		if _, err := config.Load(); err == nil {
			t.Errorf("WEB_THEME=%q: err = nil, want an error", bad)
		}
	}
}

func TestLoadReadsMetricsSecret(t *testing.T) {
	t.Setenv("ENV", "dev")
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("METRICS_SECRET", "")
	cfg, err := config.Load()
	if err != nil || cfg.MetricsSecret != "" {
		t.Fatalf("unset: %q, %v, want no secret and no error", cfg.MetricsSecret, err)
	}
	t.Setenv("METRICS_SECRET", "s3cret")
	if cfg, err = config.Load(); err != nil || cfg.MetricsSecret != "s3cret" {
		t.Fatalf("set: %q, %v", cfg.MetricsSecret, err)
	}
}
