// Command server runs the Tattoo Platform HTTP API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"syscall"
	"time"
	// The guest access window counts days in each studio's time zone. Embedding the zone
	// database means time.LoadLocation works in any image, even one with no zoneinfo.
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/adapters/googlecalendar"
	"tt-platform-api/internal/adapters/instagram"
	"tt-platform-api/internal/config"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/features/campaigns"
	"tt-platform-api/internal/features/clients"
	"tt-platform-api/internal/features/consent"
	"tt-platform-api/internal/features/guests"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/features/polls"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/features/privacy"
	"tt-platform-api/internal/features/sharing"
	"tt-platform-api/internal/features/social"
	"tt-platform-api/internal/features/styles"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/db"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
	"tt-platform-api/internal/platform/webapp"
)

// jobsStopTimeout bounds the wait for running jobs at shutdown, after HTTP has drained.
const jobsStopTimeout = 15 * time.Second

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
	// An unconfigured store never stops the server: uploads answer that they are
	// unavailable. Only a half-set R2 configuration is an error.
	blobs, blobKind, err := storage.New(cfg.Storage, cfg.Env, cfg.PublicBaseURL)
	if err != nil {
		return err
	}
	if blobKind == "disabled" {
		slog.Warn("blob store disabled: uploads are unavailable", "blob_store", blobKind)
	} else {
		slog.Info("blob store", "blob_store", blobKind)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()
	// Every process enqueues, in the transaction of the write that causes the job.
	inserter, err := jobs.NewInserter(pool)
	if err != nil {
		return err
	}
	runner := rls.New(pool).WithJobs(inserter)
	idSvc := identity.NewService(runner, mail, identity.Config{PublicBaseURL: cfg.PublicBaseURL}, time.Now)

	vipSvc := vip.NewService(runner, time.Now)
	insightsSvc := insights.NewService(runner, time.Now, cfg.PublicBaseURL)
	campaignSvc := campaigns.NewService(runner, mail, campaignConfig(cfg, outbox != nil))
	tenSvc := tenancy.NewService(runner)
	portfolioSvc := portfolio.NewService(runner, blobs, tenSvc, time.Now)
	intakeSvc := intake.NewService(runner, intakeUploads{portfolioSvc}, insightsSvc, mail,
		intake.Config{PublicBaseURL: cfg.PublicBaseURL}, time.Now)
	socialSvc := social.NewService(runner, time.Now, mail, portfolioSvc, socialConfig(cfg))
	calendarsSvc := calendars.NewService(runner, time.Now, mail, calendarConfig(cfg))
	agendaSvc := agenda.NewService(runner, time.Now, vipSvc, intakeSvc, insightsSvc, calendarsSvc, mail, agenda.Config{PublicBaseURL: cfg.PublicBaseURL})

	if cfg.RunJobs {
		workers := river.NewWorkers()
		idSvc.AddWorkers(workers)
		vipSvc.AddWorkers(workers)
		campaignSvc.AddWorkers(workers)
		insightsSvc.AddWorkers(workers)
		portfolioSvc.AddWorkers(workers)
		intakeSvc.AddWorkers(workers)
		agendaSvc.AddWorkers(workers)
		calendarsSvc.AddWorkers(workers)
		socialSvc.AddWorkers(workers)
		vipPeriodic, err := vip.PeriodicJobs()
		if err != nil {
			return err
		}
		insightsPeriodic, err := insights.PeriodicJobs()
		if err != nil {
			return err
		}
		stopJobs, err := jobs.Start(ctx, pool, workers,
			slices.Concat(identity.PeriodicJobs(), vipPeriodic, insightsPeriodic, portfolio.PeriodicJobs(), intake.PeriodicJobs(), agenda.PeriodicJobs(), calendarsSvc.PeriodicJobs(), socialSvc.PeriodicJobs()))
		if err != nil {
			return err
		}
		// Deferred after pool.Close, so it runs first: once the HTTP server has drained,
		// running jobs get up to jobsStopTimeout to finish before the pool closes.
		defer func() {
			c, cancel := context.WithTimeout(context.Background(), jobsStopTimeout)
			defer cancel()
			if err := stopJobs(c); err != nil {
				slog.Error("jobs did not stop cleanly", "err", err)
			}
		}()
	}

	e := httpx.NewServer(httpx.Deps{
		Env:            cfg.Env,
		TrustedProxies: cfg.TrustedProxies,
		Tenancy:        tenSvc,
		Identity:       idSvc,
		Clients:        clients.NewHandler(clients.NewService(runner, time.Now)),
		Privacy:        privacy.NewHandler(privacy.NewService(runner, portfolioSvc, calendarsSvc)),
		Guests:         guests.NewHandler(guests.NewService(runner, mail, guests.Config{PublicBaseURL: cfg.PublicBaseURL}, time.Now)),
		VIP:            vip.NewHandler(vipSvc),
		Consent:        consent.NewHandler(consent.NewService(runner)),
		Campaigns:      campaigns.NewHandler(campaignSvc),
		Styles:         styles.NewHandler(styles.NewService(runner), tenSvc),
		Insights:       insights.NewHandler(insightsSvc, cfg.Env != "dev"),
		Polls:          polls.NewHandler(polls.NewService(runner, time.Now, insightsSvc)),
		Portfolio:      portfolio.NewHandler(portfolioSvc),
		Intake:         intake.NewHandler(intakeSvc, tenSvc),
		Agenda:         agenda.NewHandler(agendaSvc, tenSvc),
		Calendars:      calendars.NewHandler(calendarsSvc),
		Social:         social.NewHandler(socialSvc),
		Outbox:         outbox,
		Blobs:          blobs,
		DevBlobs:       storage.DevHandler(blobs),
		MetricsSecret:  cfg.MetricsSecret,
	})
	handler, err := rootHandler(e, cfg.WebDir, cfg.WebTheme, sharing.NewService(tenSvc, sharedPosts{portfolioSvc}, cfg.PublicBaseURL))
	if err != nil {
		return err
	}
	// gomaxprocs is what the runtime took from the container's CPU limit. The two
	// variables are logged because either can override it.
	procs := runtime.GOMAXPROCS(0) //nolint:forbidigo // 0 reads the value, it sets nothing
	slog.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env, "run_jobs", cfg.RunJobs, "db_max_conns", cfg.DBMaxConns, "web_dir", cfg.WebDir, "web_theme", cfg.WebTheme,
		"google_calendar", cfg.GoogleClientID != "",
		"instagram", cfg.InstagramAppID != "",
		"gomaxprocs", procs, "gomaxprocs_env", os.Getenv("GOMAXPROCS"), "godebug_env", os.Getenv("GODEBUG"))

	// Start returns nil after a clean graceful shutdown on ctx cancellation.
	sc := echo.StartConfig{
		Address:         cfg.HTTPAddr,
		GracefulTimeout: 10 * time.Second,
		HideBanner:      true,
		HidePort:        true,
	}
	return sc.Start(ctx, handler)
}

// rootHandler is api alone, or, with a web build in webDir, the web app with api under /api/
// and the public pages described by pages.
func rootHandler(api http.Handler, webDir, theme string, pages webapp.Pages) (http.Handler, error) {
	if webDir == "" {
		return api, nil
	}
	return webapp.New(api, os.DirFS(webDir), theme, pages)
}

// campaignConfig is the campaign settings of cfg. Emails are paced unless they go to the dev
// outbox, which has no rate limit.
func campaignConfig(cfg config.Config, toOutbox bool) campaigns.Config {
	c := campaigns.Config{PublicBaseURL: cfg.PublicBaseURL, EmailInterval: cfg.CampaignEmailInterval}
	if toOutbox {
		c.EmailInterval = 0
	}
	return c
}

// calendarConfig is the calendars artists connect: Google when it is configured, and the fake
// for every studio in dev.
func calendarConfig(cfg config.Config) calendars.Config {
	c := calendars.Config{
		PublicBaseURL: cfg.PublicBaseURL, Box: cfg.TokenBox,
		Fake: calendars.NewFake(time.Now), FakeAll: cfg.Env == "dev", FakeSlugs: cfg.IntegrationsFakeSlugs,
	}
	if cfg.GoogleClientID != "" { // else Vendor stays nil, and not a nil *Client in it
		c.Vendor = googlecalendar.New(googlecalendar.Config{ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret})
	}
	return c
}

// socialConfig is the Instagram studios connect: the real one when it is configured, and the fake
// for every studio in dev.
func socialConfig(cfg config.Config) social.Config {
	c := social.Config{
		PublicBaseURL: cfg.PublicBaseURL, Box: cfg.TokenBox,
		Fake: social.NewFake(time.Now), FakeAll: cfg.Env == "dev", FakeSlugs: cfg.IntegrationsFakeSlugs,
	}
	if cfg.InstagramAppID != "" { // else Vendor stays nil, and not a nil *Client in it
		c.Vendor = instagram.New(instagram.Config{AppID: cfg.InstagramAppID, AppSecret: cfg.InstagramAppSecret})
	}
	return c
}

// intakeUploads is the intake's Uploads over the media flow of portfolio: neither feature
// imports the other.
type intakeUploads struct{ portfolio *portfolio.Service }

// Create implements intake.Uploads.
func (u intakeUploads) Create(ctx context.Context, tenantID, sessionID uuid.UUID, kind, contentType string, size int64) (intake.Upload, error) {
	up, err := u.portfolio.CreateIntakeUpload(ctx, tenantID, sessionID, kind, contentType, size)
	if err != nil {
		return intake.Upload{}, intakeUploadError(err)
	}
	return intake.Upload{MediaID: up.MediaID, URL: up.URL, Headers: up.Headers, ExpiresAt: up.ExpiresAt}, nil
}

// Complete implements intake.Uploads.
func (u intakeUploads) Complete(ctx context.Context, tenantID, sessionID, mediaID uuid.UUID) (string, error) {
	m, err := u.portfolio.CompleteIntakeUpload(ctx, tenantID, sessionID, mediaID)
	if err != nil {
		return "", intakeUploadError(err)
	}
	return m.State, nil
}

// Erase implements intake.Uploads.
func (u intakeUploads) Erase(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID uuid.UUID, mediaIDs []uuid.UUID) error {
	return u.portfolio.EraseMedia(ctx, q, enq, tenantID, mediaIDs)
}

// intakeUploadError is err as the intake names it, so its handler can answer each code.
// Anything else stays as it is, a 500.
func intakeUploadError(err error) error {
	for _, m := range []struct{ from, to error }{
		{portfolio.ErrInvalidKind, intake.ErrInvalidKind},
		{portfolio.ErrInvalidType, intake.ErrInvalidType},
		{portfolio.ErrInvalidSize, intake.ErrInvalidSize},
		{portfolio.ErrTooManyUploads, intake.ErrTooManyUploads},
		{portfolio.ErrNotFound, intake.ErrMediaNotFound},
		{portfolio.ErrIncomplete, intake.ErrIncomplete},
		{storage.ErrUnavailable, intake.ErrUnavailable},
	} {
		if errors.Is(err, m.from) {
			return m.to
		}
	}
	return err
}
