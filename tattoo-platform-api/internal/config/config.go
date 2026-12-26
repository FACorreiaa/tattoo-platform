// Package config reads process configuration from the environment.
package config

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"

	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/secretbox"
	"tt-platform-api/internal/platform/storage"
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
	// DBMaxConns is the size of the pool HTTP requests and River's workers share. With
	// every queue busy the workers hold one connection each (jobs.Queues: 15), so the
	// default leaves five for requests. pgx's own default, the larger of 4 and the CPU
	// count, would let a busy queue starve them. River's listener takes one connection
	// more, outside the pool.
	DBMaxConns    int32  `env:"DB_MAX_CONNS" envDefault:"20"`
	PublicBaseURL string `env:"PUBLIC_BASE_URL" envDefault:"http://localhost:5173"`
	// WebDir holds the built web app. With it, this process serves the pages too and takes
	// the API's routes under /api/ (package webapp); the image sets it. Empty, as in
	// development, serves the API alone: Vite serves the pages and proxies /api.
	WebDir string `env:"WEB_DIR"`
	// WebTheme is the theme the pages render, a file of packages/ui-tokens/themes without
	// ".css" (cyberpunk). Empty keeps the build's own, Studio Ink. One image, many looks.
	WebTheme string `env:"WEB_THEME"`
	// RunJobs starts the River worker inside the server process. Every process enqueues
	// jobs; only those with RunJobs work them, so the worker can later move to its own
	// deployment by configuration.
	RunJobs bool `env:"RUN_JOBS" envDefault:"true"`
	// TrustedProxies are the CIDRs whose X-Forwarded-For the server believes: the
	// ingress, which overwrites the header (on the cluster, the pod network). The
	// sign-in limits count callers by address, so a deployment behind a proxy without
	// this would count everyone as the proxy. Required outside dev; dev is reached
	// directly and uses the connection's own address.
	// Comma-separated; read by Load, not the env library.
	TrustedProxies []netip.Prefix `env:"-"`
	// CampaignEmailInterval is the least time between two campaign emails of this process:
	// 500ms is two a second. Resend allows 10 requests a second per team (its default,
	// checked 2026-12-13), shared by every API key of the team, so sign-in links and
	// whatever else sends through that account need the rest. 0 does not pace.
	CampaignEmailInterval time.Duration `env:"CAMPAIGN_EMAIL_INTERVAL" envDefault:"500ms"`
	// MetricsSecret is the bearer token of GET /internal/metrics, which counts the accounts for
	// the owner's board of apps. Empty, as in development, turns the route off.
	MetricsSecret string `env:"METRICS_SECRET"`
	// GoogleClientID and GoogleClientSecret are the app's client at Google, for artists who
	// connect their calendar. Both empty: Google is off.
	GoogleClientID     string `env:"GOOGLE_CLIENT_ID"`
	GoogleClientSecret string `env:"GOOGLE_CLIENT_SECRET"`
	// InstagramAppID and InstagramAppSecret are the Instagram app's, from the Meta app's "API
	// setup with Instagram login", for studios that publish there. Both empty: it is off.
	InstagramAppID     string `env:"INSTAGRAM_APP_ID"`
	InstagramAppSecret string `env:"INSTAGRAM_APP_SECRET"`
	// TokenEncryptionKey encrypts the tokens of connected accounts: 32 bytes in base64
	// (openssl rand -base64 32). Another key, and everybody has to connect again. Google and
	// Instagram cannot do without it. In dev it is devTokenKey when none is set.
	TokenEncryptionKey string `env:"TOKEN_ENCRYPTION_KEY"`
	// TokenBox seals with TokenEncryptionKey; nil when there is none. Made by Load.
	TokenBox *secretbox.Box `env:"-"`
	// IntegrationsFakeSlugs are the studios that get the fake of every integration outside
	// dev too, when there is a TokenEncryptionKey. Comma-separated. In dev all studios do.
	IntegrationsFakeSlugs []string `env:"INTEGRATIONS_FAKE_SLUGS" envDefault:"demo"`
	// Mailer reads RESEND_API_KEY, MAIL_FROM and MAIL_FROM_NAME (no prefix).
	Mailer mailer.Settings
	// Storage reads R2_ENDPOINT, R2_BUCKET, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY and
	// BLOB_DIR (no prefix). Unset, a deployed server runs with uploads disabled.
	Storage storage.Settings
}

// maxCampaignEmailInterval keeps the wait for a turn from using up, by itself, the 15 s that
// cmd/server gives running jobs at shutdown. A job that outlives them stays "running" until
// River rescues it, an hour later by default, and its email with it. A slow send can still
// outlive them.
const maxCampaignEmailInterval = 10 * time.Second

// devTokenKey is a development key and protects nothing: it is what tokens are encrypted with
// in dev when TOKEN_ENCRYPTION_KEY is empty. Everywhere else Load refuses it.
const devTokenKey = "development-key-not-for-secrets!"

// themeName is the shape of WEB_THEME: a slug, because it is written into an HTML attribute.
var themeName = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,38}[a-z0-9])$`)

// Envs are the valid values of ENV.
var Envs = []string{"dev", "staging", "prod"}

// Load parses the environment into a Config. It fails when a required variable is
// missing, ENV is not one of Envs, TRUSTED_PROXIES is missing outside dev, or a number is
// out of range, or WEB_THEME is not a theme name, or Google, Instagram or
// TOKEN_ENCRYPTION_KEY is only half set.
func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, err
	}
	if cfg.TrustedProxies, err = parsePrefixes(os.Getenv("TRUSTED_PROXIES")); err != nil {
		return Config{}, err
	}
	switch cfg.Env {
	case "dev", "staging", "prod":
	default:
		return Config{}, fmt.Errorf("config: ENV=%q, want one of %v", cfg.Env, Envs)
	}
	if cfg.Env != "dev" && len(cfg.TrustedProxies) == 0 {
		return Config{}, errors.New("config: TRUSTED_PROXIES is required when ENV is not dev")
	}
	if cfg.DBMaxConns < 1 {
		return Config{}, fmt.Errorf("config: DB_MAX_CONNS=%d, want 1 or more", cfg.DBMaxConns)
	}
	if cfg.CampaignEmailInterval < 0 || cfg.CampaignEmailInterval > maxCampaignEmailInterval {
		return Config{}, fmt.Errorf("config: CAMPAIGN_EMAIL_INTERVAL=%s, want 0 to %s", cfg.CampaignEmailInterval, maxCampaignEmailInterval)
	}
	if cfg.WebTheme != "" && !themeName.MatchString(cfg.WebTheme) {
		return Config{}, fmt.Errorf("config: WEB_THEME=%q, want a theme name such as cyberpunk", cfg.WebTheme)
	}
	cfg.IntegrationsFakeSlugs = slugs(cfg.IntegrationsFakeSlugs)
	if cfg.TokenBox, err = tokenBox(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// tokenBox checks the settings of the connected accounts and returns the box their tokens are
// sealed in, nil without a key. No error holds a value.
func tokenBox(cfg Config) (*secretbox.Box, error) {
	needs := "" // the name of a vendor's id that is set
	for _, v := range []struct{ idName, id, secretName, secret string }{
		{"INSTAGRAM_APP_ID", cfg.InstagramAppID, "INSTAGRAM_APP_SECRET", cfg.InstagramAppSecret},
		{"GOOGLE_CLIENT_ID", cfg.GoogleClientID, "GOOGLE_CLIENT_SECRET", cfg.GoogleClientSecret},
	} {
		switch {
		case v.id != "" && v.secret == "":
			return nil, fmt.Errorf("config: %s is set and %s is not", v.idName, v.secretName)
		case v.secret != "" && v.id == "":
			return nil, fmt.Errorf("config: %s is set and %s is not", v.secretName, v.idName)
		case v.id != "":
			needs = v.idName
		}
	}
	switch {
	case cfg.TokenEncryptionKey != "":
		// Below.
	case cfg.Env == "dev":
		return secretbox.New([]byte(devTokenKey))
	case needs != "":
		return nil, fmt.Errorf("config: TOKEN_ENCRYPTION_KEY is required with %s", needs)
	default:
		return nil, nil
	}
	// The bytes are compared, not the text: base64 writes the same ones in several ways.
	key, err := base64.StdEncoding.DecodeString(cfg.TokenEncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("config: TOKEN_ENCRYPTION_KEY: %w", err)
	}
	if cfg.Env != "dev" && bytes.Equal(key, []byte(devTokenKey)) {
		return nil, errors.New("config: TOKEN_ENCRYPTION_KEY is the development key, which protects nothing")
	}
	box, err := secretbox.New(key)
	if err != nil {
		return nil, fmt.Errorf("config: TOKEN_ENCRYPTION_KEY: %w", err)
	}
	return box, nil
}

// slugs is a list of studio slugs as people type it: spaces, capitals and empty entries are
// forgiven.
func slugs(in []string) []string {
	var out []string
	for _, s := range in {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// parsePrefixes reads TRUSTED_PROXIES: CIDRs separated by commas, spaces allowed. An
// empty value is none; an empty entry is an error.
func parsePrefixes(v string) ([]netip.Prefix, error) {
	if strings.TrimSpace(v) == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for entry := range strings.SplitSeq(v, ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(entry))
		if err != nil {
			return nil, fmt.Errorf("config: TRUSTED_PROXIES: %w", err)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}
