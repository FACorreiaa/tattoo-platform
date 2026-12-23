package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/testdb"
)

type noopArgs struct{}

func (noopArgs) Kind() string { return "jobs_test_noop" }

type noopWorker struct {
	river.WorkerDefaults[noopArgs]
}

func (noopWorker) Work(context.Context, *river.Job[noopArgs]) error { return nil }

type failArgs struct{}

func (failArgs) Kind() string { return "jobs_test_fail" }

type failWorker struct {
	river.WorkerDefaults[failArgs]
}

func (failWorker) Work(context.Context, *river.Job[failArgs]) error {
	return errors.New("always fails")
}

func workers() *river.Workers {
	w := river.NewWorkers()
	river.AddWorker(w, noopWorker{})
	river.AddWorker(w, failWorker{})
	return w
}

// The production client, started on the runtime pool, works a job inserted by the
// insert-only client to completed: app_runtime can read and write River's tables and
// use its sequence, which is what migration 00009 and rivermigrate running as app_owner
// must leave in place.
func TestRuntimeRunsJobs(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	stop, err := jobs.Start(ctx, d.Runtime, workers(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := stop(c); err != nil {
			t.Errorf("stop: %v", err)
		}
	})

	ins, err := jobs.NewInserter(d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ins.Insert(ctx, noopArgs{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(15 * time.Second)
	for {
		var state string
		if err := d.Runtime.QueryRow(ctx, `SELECT state::text FROM river_job WHERE id = $1`, res.Job.ID).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state == "completed" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("job state %q after 15 s, want completed", state)
		}
		time.Sleep(20 * time.Millisecond) // polling a state another goroutine owns
	}
}

// WorkAvailable works every available job, a failing one included, and returns how
// many it worked. A failed job waits for its retry and is not worked again.
func TestWorkAvailable(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	ins, err := jobs.NewInserter(d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range []river.JobArgs{noopArgs{}, noopArgs{}, failArgs{}} {
		if _, err := ins.Insert(ctx, args, nil); err != nil {
			t.Fatal(err)
		}
	}
	if n := jobstest.WorkAvailable(t, d.Runtime, workers()); n != 3 {
		t.Fatalf("worked %d jobs, want 3", n)
	}
	var completed, retryable int
	if err := d.Owner.QueryRow(ctx, `SELECT count(*) FILTER (WHERE state = 'completed'),
		count(*) FILTER (WHERE state = 'retryable') FROM river_job`).Scan(&completed, &retryable); err != nil {
		t.Fatal(err)
	}
	if completed != 2 || retryable != 1 {
		t.Fatalf("%d completed and %d retryable, want 2 and 1", completed, retryable)
	}
	if n := jobstest.WorkAvailable(t, d.Runtime, workers()); n != 0 {
		t.Fatalf("second call worked %d jobs, want 0", n)
	}
}

// The count is exact however the completions batch: rounds of many jobs, where a count
// of River's events (sent after the commit, from another goroutine) used to fall short.
func TestWorkAvailableCountIsExact(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	ins, err := jobs.NewInserter(d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	const rounds, perRound = 8, 12
	for round := range rounds {
		for range perRound {
			if _, err := ins.Insert(ctx, noopArgs{}, nil); err != nil {
				t.Fatal(err)
			}
		}
		if n := jobstest.WorkAvailable(t, d.Runtime, workers()); n != perRound {
			t.Fatalf("round %d: worked %d jobs, want %d", round, n, perRound)
		}
	}
}

// DailyAt fires at the hour on the wall clock of its zone, so across a DST change the
// gap is 23 or 25 hours, not 24.
func TestDailyAt(t *testing.T) {
	lisbon, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	utc := jobs.DailyAt(4, time.UTC)
	for _, tc := range []struct {
		name     string
		s        river.PeriodicSchedule
		from     time.Time
		wantNext time.Time
	}{
		{"before the hour", utc, time.Date(2026, 12, 12, 3, 59, 0, 0, time.UTC), time.Date(2026, 12, 12, 4, 0, 0, 0, time.UTC)},
		{"at the hour", utc, time.Date(2026, 12, 12, 4, 0, 0, 0, time.UTC), time.Date(2026, 12, 13, 4, 0, 0, 0, time.UTC)},
		{"after the hour", utc, time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 13, 4, 0, 0, 0, time.UTC)},
		{"month end", utc, time.Date(2026, 12, 31, 5, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 4, 0, 0, 0, time.UTC)},
		// Lisbon leaves summer time at 02:00 UTC on 2026-10-25: 03:00 WEST is 02:00 UTC
		// the day before, 03:00 WET is 03:00 UTC on the day, 25 hours later.
		{"across the October change", jobs.DailyAt(3, lisbon), time.Date(2026, 10, 24, 2, 0, 0, 0, time.UTC), time.Date(2026, 10, 25, 3, 0, 0, 0, time.UTC)},
		// A time given in another zone is read in the schedule's zone.
		{"input in another zone", jobs.DailyAt(3, lisbon), time.Date(2026, 7, 1, 23, 30, 0, 0, time.UTC), time.Date(2026, 7, 2, 2, 0, 0, 0, time.UTC)},
		{"before the minute", jobs.DailyAtTime(3, 30, time.UTC), time.Date(2026, 12, 12, 3, 29, 0, 0, time.UTC), time.Date(2026, 12, 12, 3, 30, 0, 0, time.UTC)},
		{"at the minute", jobs.DailyAtTime(3, 30, time.UTC), time.Date(2026, 12, 12, 3, 30, 0, 0, time.UTC), time.Date(2026, 12, 13, 3, 30, 0, 0, time.UTC)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.s.Next(tc.from); !got.Equal(tc.wantNext) {
				t.Fatalf("Next(%v) = %v, want %v", tc.from, got.UTC(), tc.wantNext)
			}
		})
	}
}
