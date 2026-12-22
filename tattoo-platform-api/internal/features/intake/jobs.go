package intake

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
)

// notifyAttempts is how many times River tries the new-lead mail.
const notifyAttempts = 5

// newIntakeTemplate names the i18n template and labels the mail in logs.
const newIntakeTemplate = "new_intake"

// The daily session sweep runs at 03:30 UTC, after portfolio's media sweep.
const (
	sweepHour   = 3
	sweepMinute = 30
)

// SweepSessionsArgs deletes one studio's expired intake sessions. Their uploads are
// media, which portfolio's sweep collects.
type SweepSessionsArgs struct {
	TenantID uuid.UUID `json:"tenant_id"`
}

// Kind implements river.JobArgs.
func (SweepSessionsArgs) Kind() string { return "sweep_intake_sessions" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (SweepSessionsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// SweepAllTenantsArgs is the daily sweep. It only fans out: one SweepSessions per studio.
type SweepAllTenantsArgs struct{}

// Kind implements river.JobArgs.
func (SweepAllTenantsArgs) Kind() string { return "sweep_intake_sessions_all_tenants" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (SweepAllTenantsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// NotifyNewIntakeArgs mails the studio's owners about a new lead. It holds ids only.
type NotifyNewIntakeArgs struct {
	TenantID uuid.UUID `json:"tenant_id"`
	IntakeID uuid.UUID `json:"intake_id"`
}

// Kind implements river.JobArgs.
func (NotifyNewIntakeArgs) Kind() string { return "notify_new_intake" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (NotifyNewIntakeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueEmail, MaxAttempts: notifyAttempts}
}

// AddWorkers registers the intake's workers.
func (s *Service) AddWorkers(w *river.Workers) {
	river.AddWorker(w, &sweepSessionsWorker{svc: s})
	river.AddWorker(w, &sweepAllTenantsWorker{svc: s})
	river.AddWorker(w, &notifyNewIntakeWorker{svc: s})
}

// PeriodicJobs are the intake's scheduled jobs: the session sweep, daily at 03:30 UTC.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(jobs.DailyAtTime(sweepHour, sweepMinute, time.UTC), func() (river.JobArgs, *river.InsertOpts) {
			return SweepAllTenantsArgs{}, nil
		}, nil),
	}
}

type sweepSessionsWorker struct {
	river.WorkerDefaults[SweepSessionsArgs]
	svc *Service
}

func (w *sweepSessionsWorker) Work(ctx context.Context, job *river.Job[SweepSessionsArgs]) error {
	return w.svc.sweepSessions(ctx, job.Args.TenantID)
}

type sweepAllTenantsWorker struct {
	river.WorkerDefaults[SweepAllTenantsArgs]
	svc *Service
}

func (w *sweepAllTenantsWorker) Work(ctx context.Context, _ *river.Job[SweepAllTenantsArgs]) error {
	n := 0
	err := w.svc.db.GlobalJobs(ctx, func(q *sqlc.Queries, enq rls.Enqueuer) error {
		ids, err := q.ListTenantIDs(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := enq.Enqueue(ctx, SweepSessionsArgs{TenantID: id}, nil); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	if err != nil {
		return fmt.Errorf("intake: sweep all tenants: %w", err)
	}
	slog.InfoContext(ctx, "intake session sweep enqueued", "tenants", n)
	return nil
}

type notifyNewIntakeWorker struct {
	river.WorkerDefaults[NotifyNewIntakeArgs]
	svc *Service
}

func (w *notifyNewIntakeWorker) Work(ctx context.Context, job *river.Job[NotifyNewIntakeArgs]) error {
	return w.svc.notifyNewIntake(ctx, job.Args)
}

// notifyNewIntake mails every owner of the studio about a lead, in the studio's language: a
// first name, the style, zone and size and a link to the lead, never contact details or
// the idea. A lead that is gone sends nothing. A rate limit snoozes the job, spending no
// attempt, and any other failed send is retried by River; either way the owners already
// reached are mailed again, which is accepted for the one or two a studio has.
func (s *Service) notifyNewIntake(ctx context.Context, a NotifyNewIntakeArgs) error {
	msgs, err := s.newIntakeMails(ctx, a)
	if err != nil {
		return fmt.Errorf("intake: notify new intake: %w", err)
	}
	for _, msg := range msgs {
		if err := s.mail.Send(ctx, msg); err != nil {
			if wait, limited := mailer.RetryAfter(err); limited {
				slog.WarnContext(ctx, "new intake mail rate limited",
					"tenant_id", a.TenantID, "intake_id", a.IntakeID, "retry_after", wait)
				return river.JobSnooze(wait)
			}
			slog.ErrorContext(ctx, "new intake mail send failed", "tenant_id", a.TenantID, "intake_id", a.IntakeID, "err", err)
			return fmt.Errorf("intake: notify new intake: %w", err)
		}
	}
	return nil
}

// newIntakeMails renders the lead's mail for each owner, in one transaction; none when the
// lead is gone.
func (s *Service) newIntakeMails(ctx context.Context, a NotifyNewIntakeArgs) ([]mailer.Message, error) {
	var out []mailer.Message
	err := s.db.WithTenant(ctx, rls.System(a.TenantID), func(q *sqlc.Queries) error {
		row, err := q.GetIntake(ctx, a.IntakeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // erased with its client
		}
		if err != nil {
			return err
		}
		st, err := q.GetCampaignStudio(ctx, a.TenantID) // the studio's name and locale
		if err != nil {
			return err
		}
		members, err := q.ListStudioMembers(ctx, a.TenantID)
		if err != nil {
			return err
		}
		// A known client's lead has no name of its own.
		name := row.Intake.Name
		if name == nil {
			name = row.ClientName
		}
		data := i18n.NewIntakeData{
			Zone: row.Intake.Zone,
			URL:  strings.TrimSuffix(s.cfg.PublicBaseURL, "/") + "/app/intakes/" + a.IntakeID.String(),
		}
		if name != nil {
			data.FirstName = firstName(*name)
		}
		if data.FirstName == "" {
			if data.FirstName, err = i18n.Message(st.DefaultLocale, "new_intake.someone"); err != nil {
				return err
			}
		}
		if row.StyleName != nil {
			data.Style = *row.StyleName
		}
		separator, err := i18n.Message(st.DefaultLocale, "number.decimal")
		if err != nil {
			return err
		}
		size := cmString(row.Intake.WidthCm)
		if height := cmString(row.Intake.HeightCm); height != "" {
			size += " × " + height
		}
		data.Size = strings.ReplaceAll(size, ".", separator) + " cm"
		subject, text, html, err := i18n.Render(st.DefaultLocale, newIntakeTemplate, data)
		if err != nil {
			return err
		}
		for _, m := range members {
			if m.Role == "owner" {
				out = append(out, mailer.Message{To: m.Email, Subject: subject, Text: text, HTML: html, Purpose: newIntakeTemplate})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
