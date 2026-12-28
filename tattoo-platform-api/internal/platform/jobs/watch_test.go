package jobs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/testdb"
)

// The alert rules in the infra repository (observability/alerts/platform_rules.py, tattoo-*)
// select on the messages and fields these tests name. Change both together.

type panicArgs struct{}

func (panicArgs) Kind() string { return "jobs_test_panic" }

type panicWorker struct {
	river.WorkerDefaults[panicArgs]
}

func (panicWorker) Work(context.Context, *river.Job[panicArgs]) error { panic("boom") }

type snoozeArgs struct{}

func (snoozeArgs) Kind() string { return "jobs_test_snooze" }

type snoozeWorker struct {
	river.WorkerDefaults[snoozeArgs]
}

func (snoozeWorker) Work(context.Context, *river.Job[snoozeArgs]) error {
	return river.JobSnooze(time.Hour)
}

// A job that fails says so at a level alerts can see, and says when it was the last try. One
// that snoozes, as every rate-limited mail does, has not failed.
func TestFailedJobsAreLogged(t *testing.T) {
	d := testdb.New(t)
	logs := captureLogs(t)
	w := workers()
	river.AddWorker(w, panicWorker{})
	river.AddWorker(w, snoozeWorker{})
	startJobs(t, d, w)

	ins, err := jobs.NewInserter(d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range []struct {
		args  river.JobArgs
		tries int
	}{{failArgs{}, 1}, {failArgs{}, 5}, {panicArgs{}, 1}, {snoozeArgs{}, 1}} {
		if _, err := ins.Insert(t.Context(), j.args, &river.InsertOpts{MaxAttempts: j.tries}); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "every job to be worked", func() bool {
		var open int
		if err := d.Runtime.QueryRow(t.Context(), `SELECT count(*) FROM river_job
			WHERE kind LIKE 'jobs_test_%' AND state IN ('available', 'running')`).Scan(&open); err != nil {
			t.Fatal(err)
		}
		return open == 0
	})

	gaveUp := logs.saying("job gave up")
	if len(gaveUp) != 2 {
		t.Fatalf("%d lines say a job gave up, want 2: %v", len(gaveUp), gaveUp)
	}
	kinds := map[any]map[string]any{}
	for _, l := range gaveUp {
		kinds[l["kind"]] = l
	}
	if l := kinds["jobs_test_fail"]; l == nil || l["level"] != "ERROR" || l["queue"] != "default" || l["attempt"] != 1.0 || l["err"] != "always fails" {
		t.Errorf("the job out of tries: %v", l)
	}
	if l := kinds["jobs_test_panic"]; l == nil || l["level"] != "ERROR" || l["err"] != "panic: boom" || l["trace"] == "" {
		t.Errorf("the job that panicked: %v", l)
	}
	again := logs.saying("job failed") // more than one when River is quick to try again
	if len(again) == 0 || again[0]["kind"] != "jobs_test_fail" || again[0]["level"] != "WARN" || again[0]["max_attempts"] != 5.0 {
		t.Errorf("the job to be tried again: %v", again)
	}
}

// The check is a job itself, so its line stops when River, its schedule or the database does.
func TestQueuesAreChecked(t *testing.T) {
	d := testdb.New(t)
	logs := captureLogs(t)
	if _, err := d.Owner.Exec(t.Context(), `INSERT INTO river_job (kind, queue, args, max_attempts, state, scheduled_at) VALUES
		('stuck', 'nobody_works_this', '{}', 1, 'available', now() - interval '40 minutes'),
		('stuck', 'nobody_works_this', '{}', 1, 'available', now() - interval '10 minutes'),
		('later', 'nobody_works_this', '{}', 1, 'scheduled', now() + interval '1 day')`); err != nil {
		t.Fatal(err)
	}
	startJobs(t, d, workers())
	waitFor(t, "the first check", func() bool { return len(logs.saying("job queues checked")) > 0 })

	l := logs.saying("job queues checked")[0]
	oldest, ok := l["oldest_waiting_seconds"].(float64)
	if !ok || oldest < 2400 || oldest > 2500 || l["queue"] != "nobody_works_this" || l["waiting"] != 2.0 || l["level"] != "INFO" {
		t.Errorf("check = %v, want 2 waiting, the oldest for 40 minutes", l)
	}
}

func TestQuietQueuesAreChecked(t *testing.T) {
	d := testdb.New(t)
	logs := captureLogs(t)
	startJobs(t, d, workers())
	waitFor(t, "the first check", func() bool { return len(logs.saying("job queues checked")) > 0 })
	if l := logs.saying("job queues checked")[0]; l["oldest_waiting_seconds"] != 0.0 || l["waiting"] != 0.0 {
		t.Errorf("check = %v, want nothing waiting", l)
	}
}

func startJobs(t *testing.T, d testdb.DB, w *river.Workers) {
	t.Helper()
	stop, err := jobs.Start(t.Context(), d.Runtime, w, nil)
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
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("waited 30 s for %s", what)
		}
		time.Sleep(20 * time.Millisecond) // polling a state another goroutine owns
	}
}

// logLines collects what the process logs, as cmd/server writes it.
type logLines struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logLines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// saying is every line whose message is msg.
func (l *logLines) saying(msg string) []map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []map[string]any
	for line := range strings.Lines(l.buf.String()) {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) == nil && m["msg"] == msg {
			out = append(out, m)
		}
	}
	return out
}

func captureLogs(t *testing.T) *logLines {
	t.Helper()
	l := &logLines{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(l, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return l
}
