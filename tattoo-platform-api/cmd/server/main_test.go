package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tt-platform-api/internal/config"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/platform/storage"
)

func TestCampaignEmailsArePacedOutsideDev(t *testing.T) {
	cfg := config.Config{PublicBaseURL: "https://x.test", CampaignEmailInterval: time.Second}
	if got := campaignConfig(cfg, false); got.EmailInterval != time.Second || got.PublicBaseURL != "https://x.test" {
		t.Errorf("with a real mailer: %+v, want the configured interval", got)
	}
	if got := campaignConfig(cfg, true); got.EmailInterval != 0 {
		t.Errorf("with the dev outbox: interval %s, want none", got.EmailInterval)
	}
}

func TestRootHandler(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-From", "api") })
	get := func(h http.Handler, target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
		return rec
	}

	h, err := rootHandler(api, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if get(h, "/clients").Header().Get("X-From") != "api" {
		t.Error("without WEB_DIR, /clients did not reach the API")
	}

	dir := t.TempDir()
	if _, err := rootHandler(api, dir, ""); err == nil {
		t.Error("a WEB_DIR with no build was accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("shell"), 0o600); err != nil {
		t.Fatal(err)
	}
	if h, err = rootHandler(api, dir, ""); err != nil {
		t.Fatal(err)
	}
	if got := get(h, "/clients").Body.String(); got != "shell" {
		t.Errorf("with WEB_DIR, /clients = %q, want the page", got)
	}
	if get(h, "/api/clients").Header().Get("X-From") != "api" {
		t.Error("with WEB_DIR, /api/clients did not reach the API")
	}
}

func TestIntakeUploadError(t *testing.T) {
	other := errors.New("database down")
	for from, want := range map[error]error{
		portfolio.ErrInvalidKind:    intake.ErrInvalidKind,
		portfolio.ErrInvalidType:    intake.ErrInvalidType,
		portfolio.ErrInvalidSize:    intake.ErrInvalidSize,
		portfolio.ErrTooManyUploads: intake.ErrTooManyUploads,
		portfolio.ErrNotFound:       intake.ErrMediaNotFound,
		portfolio.ErrIncomplete:     intake.ErrIncomplete,
		storage.ErrUnavailable:      intake.ErrUnavailable,
		other:                       other,
	} {
		if got := intakeUploadError(fmt.Errorf("portfolio: x: %w", from)); !errors.Is(got, want) {
			t.Errorf("%v: got %v, want %v", from, got, want)
		}
	}
}
