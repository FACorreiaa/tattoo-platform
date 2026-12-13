// Package jobstest works enqueued jobs inline, for tests.
package jobstest

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/rls"
)

const (
	// workTimeout bounds one WorkAvailable call. Hitting it is a failure, not a wait.
	workTimeout = time.Minute
	// stopTimeout bounds stopping the client WorkAvailable started.
	stopTimeout = 30 * time.Second
	// startAttempts is how many clients WorkAvailable tries to start. River gives a
	// starting producer 10 s to read its queue settings, which a database busy creating
	// other tests' databases can miss; how fast a client starts is not under test.
	startAttempts = 3
	// pollInterval is how often WorkAvailable asks the database whether work is left.
	pollInterval = 10 * time.Millisecond
)

// Runner is rls.New(pool) with an insert-only client on pool, as the server builds it.
func Runner(t testing.TB, pool *pgxpool.Pool) *rls.Runner {
	t.Helper()
	ins, err := jobs.NewInserter(pool)
	if err != nil {
		t.Fatal(err)
	}
	return rls.New(pool).WithJobs(ins)
}

// WorkAvailable works every available job to an outcome with a real River client on
// pool (the runtime pool, so the grants are exercised) and workers, and returns how many
// it worked. Jobs that the work enqueues are worked too. A job that fails is retryable
// an hour later, so it is counted once and not worked again here. The client is stopped
// before it returns.
func WorkAvailable(t testing.TB, pool *pgxpool.Pool, workers *river.Workers) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), workTimeout)
	defer cancel()
	if pending(ctx, t, pool) == 0 {
		return 0
	}
	// Take the clock from the database: River stamps attempted_at with the database's
	// now(), so this cannot disagree with it the way the test process's clock might.
	var since time.Time
	if err := pool.QueryRow(ctx, `SELECT now()`).Scan(&since); err != nil {
		t.Fatalf("jobstest: read database clock: %v", err)
	}
	stop := start(ctx, t, pool, workers)
	defer stop()

	// The database says when the work is done, and it also says how much was done.
	// River's completer commits a job's final state first and only afterwards hands the
	// event to its subscribers, on another goroutine, so a count of events can fall one
	// short at the moment nothing is pending. Rows cannot: once nothing is pending, every
	// job this call took has a final state and an attempted_at at or after since.
	for {
		if pending(ctx, t, pool) == 0 {
			return attempted(ctx, t, pool, since)
		}
		select {
		case <-time.After(pollInterval):
		case <-ctx.Done():
			t.Fatalf("jobstest: jobs still pending after %v (%d worked)", workTimeout, attempted(context.Background(), t, pool, since))
		}
	}
}

// start starts a working client and returns a function that
// stops it. A client that fails to start is stopped before the next is tried, so it
// leaves no connection behind to block dropping the test database.
func start(ctx context.Context, t testing.TB, pool *pgxpool.Pool, workers *river.Workers) func() {
	t.Helper()
	var err error
	for range startAttempts {
		var c *river.Client[pgx.Tx]
		c, err = river.NewClient(riverpgxv5.New(pool), &river.Config{
			Queues:            jobs.Queues(),
			Workers:           workers,
			FetchCooldown:     time.Millisecond,
			FetchPollInterval: 10 * time.Millisecond,
			Logger:            slog.Default(),
			RetryPolicy:       retryLater{},
			TestOnly:          true,
		})
		if err != nil {
			t.Fatal(err)
		}
		stop := func() {
			stopCtx, stopCancel := context.WithTimeout(context.Background(), stopTimeout)
			defer stopCancel()
			if err := c.Stop(stopCtx); err != nil {
				t.Errorf("jobstest: stop: %v", err)
			}
		}
		if err = c.Start(ctx); err == nil {
			return stop
		}
		stop()
	}
	t.Fatalf("jobstest: start: %v", err)
	return nil
}

// retryLater puts a failed job's retry beyond any test, so WorkAvailable cannot work it
// twice.
type retryLater struct{}

func (retryLater) NextRetry(*rivertype.JobRow) time.Time { return time.Now().Add(time.Hour) }

// pending counts the jobs that are ready to run or running.
func pending(ctx context.Context, t testing.TB, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM river_job
		WHERE state IN ('available', 'running') OR (state = 'scheduled' AND scheduled_at <= now())`).Scan(&n)
	if err != nil {
		t.Fatalf("jobstest: count pending jobs: %v", err)
	}
	return n
}

// attempted counts the jobs attempted at or after since: each job once, because a
// failed job's retry is an hour away and River keeps finished rows for 24 hours.
func attempted(ctx context.Context, t testing.TB, pool *pgxpool.Pool, since time.Time) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE attempted_at >= $1`, since).Scan(&n); err != nil {
		t.Fatalf("jobstest: count attempted jobs: %v", err)
	}
	return n
}
