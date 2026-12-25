package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tt-platform-api/internal/config"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
	"tt-platform-api/internal/platform/testdb"
	"tt-platform-api/internal/platform/token"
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

// Google unset must be no calendar at all, not a nil client that looks like one.
func TestCalendarConfig(t *testing.T) {
	if c := calendarConfig(config.Config{Env: "prod", IntegrationsFakeSlugs: []string{"demo"}}); c.Vendor != nil || c.FakeAll || c.Fake == nil || len(c.FakeSlugs) != 1 {
		t.Errorf("prod without Google: %+v", c)
	}
	if c := calendarConfig(config.Config{Env: "prod", GoogleClientID: "id", GoogleClientSecret: "s"}); c.Vendor == nil || c.FakeAll {
		t.Error("prod with Google: want it, and no fake for everyone")
	}
	if c := calendarConfig(config.Config{Env: "dev", GoogleClientID: "id", GoogleClientSecret: "s"}); !c.FakeAll {
		t.Error("dev: want the fake for everyone")
	}
}

func TestSocialConfig(t *testing.T) {
	if c := socialConfig(config.Config{Env: "prod", IntegrationsFakeSlugs: []string{"demo"}}); c.Vendor != nil || c.FakeAll || c.Fake == nil || len(c.FakeSlugs) != 1 {
		t.Errorf("prod without Instagram: %+v", c)
	}
	if c := socialConfig(config.Config{Env: "prod", InstagramAppID: "id", InstagramAppSecret: "s"}); c.Vendor == nil || c.FakeAll {
		t.Error("prod with Instagram: want it, and no fake for everyone")
	}
	if c := socialConfig(config.Config{Env: "dev", InstagramAppID: "id", InstagramAppSecret: "s"}); !c.FakeAll {
		t.Error("dev: want the fake for everyone")
	}
}

func TestRootHandler(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-From", "api") })
	get := func(h http.Handler, target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
		return rec
	}

	h, err := rootHandler(api, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if get(h, "/clients").Header().Get("X-From") != "api" {
		t.Error("without WEB_DIR, /clients did not reach the API")
	}

	dir := t.TempDir()
	if _, err := rootHandler(api, dir, "", nil); err == nil {
		t.Error("a WEB_DIR with no build was accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("shell"), 0o600); err != nil {
		t.Fatal(err)
	}
	if h, err = rootHandler(api, dir, "", nil); err != nil {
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

// The adapter over a real portfolio.Service: what it hands the intake is what the media
// flow answered.
func TestIntakeUploads(t *testing.T) {
	ctx := t.Context()
	const base = "http://app.test"
	d := testdb.New(t)
	runner := jobstest.Runner(t, d.Runtime)
	store, _, err := storage.New(storage.Settings{Dir: t.TempDir()}, "dev", base)
	if err != nil {
		t.Fatal(err)
	}
	studio, err := sqlc.New(d.Owner).CreateTenant(ctx, sqlc.CreateTenantParams{Slug: "alpha", Name: "Alpha Ink", DefaultLocale: "en"})
	if err != nil {
		t.Fatal(err)
	}
	var session sqlc.IntakeSession
	_, hash := token.New()
	if err := runner.WithTenant(ctx, rls.System(studio.ID), func(q *sqlc.Queries) error {
		var err error
		session, err = q.CreateIntakeSession(ctx, sqlc.CreateIntakeSessionParams{
			TenantID: studio.ID, TokenHash: hash, ExpiresAt: time.Now().Add(time.Hour),
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var uploads intake.Uploads = intakeUploads{portfolio.NewService(runner, store, tenancy.NewService(runner), time.Now)}

	var file bytes.Buffer
	if err := png.Encode(&file, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	up, err := uploads.Create(ctx, studio.ID, session.ID, "croqui", "image/png", int64(file.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if up.Headers["Content-Type"] != "image/png" || !up.ExpiresAt.After(time.Now()) {
		t.Fatalf("upload %+v, want the PNG's headers and a future expiry", up)
	}
	put := httptest.NewRequestWithContext(ctx, http.MethodPut, strings.TrimPrefix(up.URL, base+"/api"), bytes.NewReader(file.Bytes()))
	for k, v := range up.Headers {
		put.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	storage.DevHandler(store).ServeHTTP(rec, put)
	if rec.Code/100 != 2 {
		t.Fatalf("put %s: %d %s", up.URL, rec.Code, rec.Body)
	}
	state, err := uploads.Complete(ctx, studio.ID, session.ID, up.MediaID)
	if err != nil || state != "processing" {
		t.Fatalf("complete: %q, %v; want processing", state, err)
	}
}
