package config_test

import (
	"encoding/base64"
	"os"
	"slices"
	"strings"
	"testing"

	"tt-platform-api/internal/config"
)

// Google is on with its id, its secret and the key, off with neither id nor secret, and
// anything between stops the start (planning ruling 17).
func TestLoadGoogle(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	devKey := base64.StdEncoding.EncodeToString([]byte("development-key-not-for-secrets!"))
	for _, c := range []struct {
		name, env, id, secret, key string
		wantErr                    string // in the error; "" means it starts
		wantBox                    bool
	}{
		{name: "prod, nothing set", env: "prod"},
		{name: "prod, a key alone", env: "prod", key: key, wantBox: true},
		{name: "prod, all three", env: "prod", id: "id", secret: "s", key: key, wantBox: true},
		{name: "prod, no secret", env: "prod", id: "id", key: key, wantErr: "GOOGLE_CLIENT_SECRET"},
		{name: "prod, no id", env: "prod", secret: "s", key: key, wantErr: "GOOGLE_CLIENT_ID"},
		{name: "prod, no key", env: "prod", id: "id", secret: "s", wantErr: "TOKEN_ENCRYPTION_KEY"},
		{name: "prod, a key that is not base64", env: "prod", key: "not base64!", wantErr: "TOKEN_ENCRYPTION_KEY"},
		{name: "prod, a short key", env: "prod", key: base64.StdEncoding.EncodeToString([]byte("short")), wantErr: "TOKEN_ENCRYPTION_KEY"},
		{name: "prod, the development key", env: "prod", key: devKey, wantErr: "development"},
		// The same 32 bytes, written another way.
		{name: "prod, the development key with a line break", env: "prod", key: devKey + "\n", wantErr: "development"},
		{name: "staging, the development key", env: "staging", key: devKey, wantErr: "development"},
		{name: "dev, nothing set", env: "dev", wantBox: true},
		{name: "dev, the development key", env: "dev", key: devKey, wantBox: true},
		{name: "dev, a bad key", env: "dev", key: "x", wantErr: "TOKEN_ENCRYPTION_KEY"},
		{name: "dev, no secret", env: "dev", id: "id", wantErr: "GOOGLE_CLIENT_SECRET"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://x")
			t.Setenv("TRUSTED_PROXIES", "10.42.0.0/16")
			t.Setenv("ENV", c.env)
			t.Setenv("GOOGLE_CLIENT_ID", c.id)
			t.Setenv("GOOGLE_CLIENT_SECRET", c.secret)
			t.Setenv("TOKEN_ENCRYPTION_KEY", c.key)
			cfg, err := config.Load()
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want one naming %s", err, c.wantErr)
				}
				if c.key != "" && len(c.key) > 1 && strings.Contains(err.Error(), strings.TrimSpace(c.key)) {
					t.Fatal("the error holds the key")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if (cfg.TokenBox != nil) != c.wantBox || cfg.GoogleClientID != c.id || cfg.GoogleClientSecret != c.secret {
				t.Errorf("box %t, id %q; want box %t, id %q", cfg.TokenBox != nil, cfg.GoogleClientID, c.wantBox, c.id)
			}
		})
	}
}

// Both development keys open what the other sealed, so that one written in .env by hand is the
// one in the code.
func TestDevelopmentKeyIsFixed(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("ENV", "dev")
	t.Setenv("TOKEN_ENCRYPTION_KEY", "")
	unset, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TOKEN_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString([]byte("development-key-not-for-secrets!")))
	set, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	got, err := set.TokenBox.Open(unset.TokenBox.Seal([]byte("token"), nil), nil)
	if err != nil || string(got) != "token" {
		t.Fatalf("Open = %q, %v", got, err)
	}
}

func TestLoadFakeSlugs(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("ENV", "dev")
	for _, c := range []struct {
		value string
		want  []string
	}{
		{"unset", []string{"demo"}},
		{"", []string{"demo"}}, // set to nothing
		{",", nil},             // how to have none
		{"alpha", []string{"alpha"}},
		{" Demo, alpha ,", []string{"demo", "alpha"}},
	} {
		t.Setenv("INTEGRATIONS_FAKE_SLUGS", c.value)
		if c.value == "unset" {
			os.Unsetenv("INTEGRATIONS_FAKE_SLUGS") // t.Setenv restores the original value afterwards
		}
		cfg, err := config.Load()
		if err != nil || !slices.Equal(cfg.IntegrationsFakeSlugs, c.want) {
			t.Errorf("INTEGRATIONS_FAKE_SLUGS=%q: %q, %v; want %q", c.value, cfg.IntegrationsFakeSlugs, err, c.want)
		}
	}
}
