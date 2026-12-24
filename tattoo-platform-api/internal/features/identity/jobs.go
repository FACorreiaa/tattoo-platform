package identity

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/requestid"
)

const (
	sendLoginLinkAttempts = 3               // a failed send deletes its link, so a retry costs nothing
	forgetLinkTimeout     = 5 * time.Second // bound on deleting the link of a failed send
)

// SendLoginLinkArgs is a sign-in link request, enqueued by RequestLink. It holds what the
// request knew and no token: the job mints the token, so no raw token is ever stored.
type SendLoginLinkArgs struct {
	Email          string // normalised
	Locale         string // the locale the request asked for, or ""
	AcceptLanguage string
	// Requester is clientip.Bucket of the caller. "" is unknown, stored NULL, and all
	// unknown callers share one per-requester allowance.
	Requester string
}

// Kind implements river.JobArgs.
func (SendLoginLinkArgs) Kind() string { return "send_login_link" }

// InsertOpts puts sign-in links on their own queue, behind no campaign.
func (SendLoginLinkArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueAuthEmail, MaxAttempts: sendLoginLinkAttempts}
}

// PurgeExpiredAuthArgs is the daily retention job for the sign-in tables and console_days.
type PurgeExpiredAuthArgs struct{}

// Kind implements river.JobArgs.
func (PurgeExpiredAuthArgs) Kind() string { return "purge_expired_auth" }

// AddWorkers registers the identity workers on w.
func (s *Service) AddWorkers(w *river.Workers) {
	river.AddWorker(w, &sendLoginLinkWorker{svc: s})
	river.AddWorker(w, &purgeExpiredAuthWorker{svc: s})
}

// PeriodicJobs are identity's scheduled jobs: the purge, daily at 04:00 UTC.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(jobs.DailyAt(4, time.UTC), func() (river.JobArgs, *river.InsertOpts) {
			return PurgeExpiredAuthArgs{}, nil
		}, nil),
	}
}

// jobMeta is what RequestLink puts in a job's metadata: the request id, so the job's
// logs join the request's.
type jobMeta struct {
	RequestID string `json:"request_id,omitempty"`
}

func requestMetadata(ctx context.Context) []byte {
	b, _ := json.Marshal(jobMeta{RequestID: requestid.From(ctx)}) // cannot fail: one string field
	return b
}

type sendLoginLinkWorker struct {
	river.WorkerDefaults[SendLoginLinkArgs]
	svc *Service
}

// Timeout bounds one attempt: lookup, limits, insert, render and send.
func (*sendLoginLinkWorker) Timeout(*river.Job[SendLoginLinkArgs]) time.Duration {
	return linkWorkTimeout
}

func (w *sendLoginLinkWorker) Work(ctx context.Context, job *river.Job[SendLoginLinkArgs]) error {
	var meta jobMeta
	_ = json.Unmarshal(job.Metadata, &meta) // a missing request id only weakens the logs
	return w.svc.sendLoginLink(requestid.With(ctx, meta.RequestID), job.Args)
}

// sendLoginLink mints, stores and sends one link. An unknown address or a request over
// a limit sends nothing and succeeds. If the send fails, or panics, the link is deleted
// before the error goes back to River, which retries: an outage therefore neither
// spends the hourly allowance nor leaves an unsent live token. A rate limit deletes the
// link the same way but snoozes the job for the mailer's Retry-After instead, which
// spends no attempt; the snoozed run mints and sends a fresh link.
func (s *Service) sendLoginLink(ctx context.Context, a SendLoginLinkArgs) error {
	rid := requestid.From(ctx)
	msg, hash, ok, err := s.prepareLink(ctx, a.Requester, a.Email, a.Locale, a.AcceptLanguage)
	if err != nil {
		if hash != nil {
			s.forgetLink(ctx, hash)
		}
		slog.ErrorContext(ctx, "magic link request failed", "request_id", rid,
			"recipient", mailer.RedactEmail(a.Email), "err", err)
		return err
	}
	if !ok {
		return nil
	}
	sent := false
	defer func() {
		if !sent {
			s.forgetLink(ctx, hash)
		}
	}()
	if err := s.mail.Send(ctx, msg); err != nil {
		if wait, limited := mailer.RetryAfter(err); limited {
			// The deferred forgetLink deletes this link; the snoozed run mints a new one.
			slog.WarnContext(ctx, "login link rate limited", "request_id", rid,
				"recipient", mailer.RedactEmail(a.Email), "retry_after", wait)
			return river.JobSnooze(wait)
		}
		slog.ErrorContext(ctx, "login link send failed", "request_id", rid,
			"recipient", mailer.RedactEmail(a.Email), "err", err)
		return fmt.Errorf("identity: send login link: %w", err)
	}
	sent = true
	return nil
}

// forgetLink deletes the link stored under hash, on a context detached from the job's,
// so a send that timed out still cleans up.
func (s *Service) forgetLink(ctx context.Context, hash []byte) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), forgetLinkTimeout)
	defer cancel()
	if err := s.db.Global(ctx, func(q *sqlc.Queries) error { return q.DeleteMagicLink(ctx, hash) }); err != nil {
		slog.ErrorContext(ctx, "unsent magic link not deleted", "request_id", requestid.From(ctx), "err", err)
	}
}

type purgeExpiredAuthWorker struct {
	river.WorkerDefaults[PurgeExpiredAuthArgs]
	svc *Service
}

func (w *purgeExpiredAuthWorker) Work(ctx context.Context, _ *river.Job[PurgeExpiredAuthArgs]) error {
	return w.svc.purgeExpiredAuth(ctx)
}

// purgeExpiredAuth applies the retention of the sign-in tables and of the days people used the
// console (ARCHITECTURE.md, Jobs).
func (s *Service) purgeExpiredAuth(ctx context.Context) error {
	var links, sessions int64
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		if links, err = q.PurgeMagicLinks(ctx); err != nil {
			return err
		}
		sessions, err = q.PurgeExpiredSessions(ctx)
		return err
	})
	if err != nil {
		return fmt.Errorf("identity: purge expired auth: %w", err)
	}
	days, err := s.purgeConsoleDays(ctx)
	if err != nil {
		return fmt.Errorf("identity: purge console days: %w", err)
	}
	slog.InfoContext(ctx, "expired sign-in rows purged", "magic_links", links, "sessions", sessions, "console_days", days)
	return nil
}
