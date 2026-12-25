package social

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/vendorapi"
)

const (
	// publishAttempts is how many failures of our own a cross-post may meet: about an hour of
	// River's waits. Waiting for the platform spends none.
	publishAttempts = 7
	// publishTimeout is for a carousel of 20: 22 requests, a second or two each.
	publishTimeout = 5 * time.Minute

	// refreshAfter is how old a token gets before it is renewed. Instagram takes one that is a
	// day old; a week keeps the calls rare, and leaves over 50 days to get it right.
	refreshAfter    = 7 * 24 * time.Hour
	refreshAttempts = 5
	refreshHour     = 4
	refreshMinute   = 15

	// mailAttempts is as for the studio's other mails.
	mailAttempts = 5
	// reconnectTemplate names the i18n template of the mail about a connection that broke.
	reconnectTemplate = "social_reconnect"
)

// Kind implements river.JobArgs.
func (PublishArgs) Kind() string { return "publish_crosspost" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (PublishArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueIntegrations, MaxAttempts: publishAttempts}
}

// RefreshAllArgs is the daily renewal of tokens. It only fans out: one RefreshArgs per studio.
type RefreshAllArgs struct{}

// Kind implements river.JobArgs.
func (RefreshAllArgs) Kind() string { return "refresh_social_all" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (RefreshAllArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// RefreshArgs renews a studio's token when it is due.
type RefreshArgs struct {
	TenantID uuid.UUID `json:"tenant_id"`
}

// Kind implements river.JobArgs.
func (RefreshArgs) Kind() string { return "refresh_social_token" }

// InsertOpts implements river.JobArgsWithInsertOpts. One a studio at a time: a platform that is
// down for days must not add up a job for each.
func (RefreshArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueIntegrations, MaxAttempts: refreshAttempts, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled, rivertype.JobStateRetryable,
	}}}
}

// ReconnectMailArgs mails the owners of a studio whose connection broke.
type ReconnectMailArgs struct {
	TenantID     uuid.UUID `json:"tenant_id"`
	ConnectionID uuid.UUID `json:"connection_id"`
}

// Kind implements river.JobArgs.
func (ReconnectMailArgs) Kind() string { return "send_social_reconnect" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (ReconnectMailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueEmail, MaxAttempts: mailAttempts}
}

// AddWorkers registers the workers.
func (s *Service) AddWorkers(w *river.Workers) {
	river.AddWorker(w, &publishWorker{svc: s})
	river.AddWorker(w, &refreshAllWorker{svc: s})
	river.AddWorker(w, &refreshWorker{svc: s})
	river.AddWorker(w, &reconnectMailWorker{svc: s})
}

// PeriodicJobs are the scheduled jobs: the renewal of tokens, daily at 04:15 UTC. Without a key no
// studio can have a token.
func (s *Service) PeriodicJobs() []*river.PeriodicJob {
	if s.cfg.Box == nil {
		return nil
	}
	return []*river.PeriodicJob{
		river.NewPeriodicJob(jobs.DailyAtTime(refreshHour, refreshMinute, time.UTC), func() (river.JobArgs, *river.InsertOpts) {
			return RefreshAllArgs{}, nil
		}, nil),
	}
}

type publishWorker struct {
	river.WorkerDefaults[PublishArgs]
	svc *Service
}

func (*publishWorker) Timeout(*river.Job[PublishArgs]) time.Duration { return publishTimeout }

func (w *publishWorker) Work(ctx context.Context, job *river.Job[PublishArgs]) error {
	err := w.svc.publish(ctx, job.Args)
	var snooze *river.JobSnoozeError
	if err == nil || errors.As(err, &snooze) || job.Attempt < job.MaxAttempts {
		return err
	}
	return errors.Join(err, w.svc.giveUp(ctx, job.Args))
}

type refreshAllWorker struct {
	river.WorkerDefaults[RefreshAllArgs]
	svc *Service
}

func (w *refreshAllWorker) Work(ctx context.Context, _ *river.Job[RefreshAllArgs]) error {
	return wrap("refresh all", w.svc.db.GlobalJobs(ctx, func(q *sqlc.Queries, enq rls.Enqueuer) error {
		ids, err := q.ListTenantIDs(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := enq.Enqueue(ctx, RefreshArgs{TenantID: id}, nil); err != nil {
				return err
			}
		}
		return nil
	}))
}

type refreshWorker struct {
	river.WorkerDefaults[RefreshArgs]
	svc *Service
}

func (w *refreshWorker) Work(ctx context.Context, job *river.Job[RefreshArgs]) error {
	err := w.svc.refresh(ctx, job.Args.TenantID)
	var (
		permanent *vendorapi.PermanentError
		later     *vendorapi.RetryAfterError
	)
	switch {
	case errors.Is(err, ErrOff), errors.Is(err, ErrNotConnected), errors.Is(err, ErrNeedsReauth):
		return nil
	case errors.As(err, &later):
		return river.JobSnooze(later.After)
	case errors.As(err, &permanent):
		// The token goes on working until it expires; tomorrow's job asks again.
		logVendor(ctx, "instagram token not renewed", job.Args.TenantID, err)
		return river.JobCancel(permanent)
	}
	return wrap("refresh", err)
}

// refresh renews a studio's token when it is due, and stores it unless another was stored
// meanwhile. A token whose time is over is not sent any more (open).
func (s *Service) refresh(ctx context.Context, tenantID uuid.UUID) error {
	var (
		c   *sqlc.SocialConnection
		pub SocialPublisher
	)
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		var err error
		c, pub, err = s.stored(ctx, q, tenantID)
		return err
	})
	if err != nil {
		return err
	}
	on, err := s.open(ctx, c, pub)
	if err != nil {
		return err
	}
	if s.now().Before(on.account.Token.IssuedAt.Add(refreshAfter)) {
		return nil
	}
	fresh, err := pub.Refresh(ctx, on.account.Token)
	if errors.Is(err, vendorapi.ErrReconnect) {
		return s.over(ctx, on)
	}
	if err != nil {
		return err
	}
	sealed, err := s.sealToken(fresh, tenantID, on.id)
	if err != nil {
		return err
	}
	return s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		_, err := q.SaveSocialToken(ctx, sqlc.SaveSocialTokenParams{
			ID: on.id, Used: on.sealed, Fresh: sealed, IssuedAt: fresh.IssuedAt, ExpiresAt: fresh.ExpiresAt,
		})
		return err
	})
}

type reconnectMailWorker struct {
	river.WorkerDefaults[ReconnectMailArgs]
	svc *Service
}

func (w *reconnectMailWorker) Work(ctx context.Context, job *river.Job[ReconnectMailArgs]) error {
	return w.svc.sendReconnect(ctx, job.Args)
}

// sendReconnect mails every owner of the studio, in the studio's language. By the time it runs
// they may have connected again, or disconnected, and then there is no mail. When one mail fails
// all are sent again, as the mail about a new lead.
func (s *Service) sendReconnect(ctx context.Context, a ReconnectMailArgs) error {
	var mails []mailer.Message
	err := s.db.WithTenant(ctx, rls.System(a.TenantID), func(q *sqlc.Queries) error {
		c, pub, err := s.stored(ctx, q, a.TenantID)
		if err != nil || pub == nil || c == nil || c.ID != a.ConnectionID || c.Status != statusNeedsReauth {
			return err
		}
		studio, err := q.GetCampaignStudio(ctx, a.TenantID) // its name and language
		if err != nil {
			return err
		}
		members, err := q.ListStudioMembers(ctx, a.TenantID)
		if err != nil {
			return err
		}
		subject, text, html, err := i18n.Render(studio.DefaultLocale, reconnectTemplate,
			i18n.SocialReconnectData{StudioName: studio.Name, URL: s.cfg.PublicBaseURL + "/app/studio#instagram"})
		if err != nil {
			return err
		}
		for _, m := range members {
			if m.Role == "owner" {
				mails = append(mails, mailer.Message{To: m.Email, Subject: subject, Text: text, HTML: html, Purpose: reconnectTemplate})
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return wrap("prepare reconnect mail", err)
	}
	log := slog.With("tenant_id", a.TenantID, "connection_id", a.ConnectionID)
	for _, m := range mails {
		if err := s.mail.Send(ctx, m); err != nil {
			if wait, limited := mailer.RetryAfter(err); limited {
				log.WarnContext(ctx, "instagram reconnect email rate limited", "retry_after", wait)
				return river.JobSnooze(wait)
			}
			log.ErrorContext(ctx, "instagram reconnect email send failed", "err", err)
			return wrap("send reconnect mail", err)
		}
	}
	return nil
}
