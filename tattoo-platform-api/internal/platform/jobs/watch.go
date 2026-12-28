package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

// What an operator hears of the jobs. The cluster's alerts read the log (infra repository,
// observability/alerts/platform_rules.py, tattoo-*) and select on the messages and fields below,
// so change both together; watch_test.go pins them.

// failures logs every job that fails. River does so at Info, which no alert looks at. It is not
// asked about a job that snoozes, is cancelled, or is stopped by a shutdown.
type failures struct{}

// HandleError implements river.ErrorHandler.
func (failures) HandleError(ctx context.Context, job *rivertype.JobRow, err error) *river.ErrorHandlerResult {
	logFailure(ctx, job, "err", err)
	return nil
}

// HandlePanic implements river.ErrorHandler.
func (failures) HandlePanic(ctx context.Context, job *rivertype.JobRow, panicVal any, trace string) *river.ErrorHandlerResult {
	logFailure(ctx, job, "err", fmt.Sprintf("panic: %v", panicVal), "trace", trace)
	return nil
}

// logFailure never logs the job's arguments: they can hold an address.
func logFailure(ctx context.Context, job *rivertype.JobRow, more ...any) {
	log := slog.With("job_id", job.ID, "kind", job.Kind, "queue", job.Queue, "attempt", job.Attempt, "max_attempts", job.MaxAttempts)
	if job.Attempt >= job.MaxAttempts {
		log.ErrorContext(ctx, "job gave up", more...)
		return
	}
	log.WarnContext(ctx, "job failed", more...)
}

// checkEvery is how often the queues are checked. The alert waits for three missed checks.
const checkEvery = 5 * time.Minute

// checkQueuesArgs logs how long the oldest job that is due has waited. It is a job itself, on the
// default queue, so its line also says that River is elected, keeps its schedule, works and
// reaches the database: when any of that ends, the line stops, and that is an alert too.
type checkQueuesArgs struct{}

// Kind implements river.JobArgs.
func (checkQueuesArgs) Kind() string { return "check_queues" }

// InsertOpts keeps one check waiting or running, so that they do not pile up behind a queue that
// stands still. One that fails is not retried: the next does its work.
func (checkQueuesArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled,
	}}}
}

func checkQueues() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(checkEvery), func() (river.JobArgs, *river.InsertOpts) {
		return checkQueuesArgs{}, nil
	}, &river.PeriodicJobOpts{RunOnStart: true})
}

type checkQueuesWorker struct {
	river.WorkerDefaults[checkQueuesArgs]
	pool *pgxpool.Pool
}

func (w *checkQueuesWorker) Work(ctx context.Context, _ *river.Job[checkQueuesArgs]) error {
	var (
		queue   string
		waiting int
		oldest  float64
	)
	// A job whose time has come is available within seconds, unless nobody moves it there.
	err := w.pool.QueryRow(ctx, `
		SELECT coalesce((array_agg(queue ORDER BY scheduled_at))[1], ''), count(*),
		       coalesce(extract(epoch FROM now() - min(scheduled_at)), 0)::float8
		FROM river_job
		WHERE state IN ('available', 'scheduled', 'retryable') AND scheduled_at <= now()`).Scan(&queue, &waiting, &oldest)
	if err != nil {
		return fmt.Errorf("jobs: check queues: %w", err)
	}
	slog.InfoContext(ctx, "job queues checked", "oldest_waiting_seconds", int(oldest), "queue", queue, "waiting", waiting)
	return nil
}
