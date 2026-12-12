package rls_test

import (
	"context"
	"errors"
	"testing"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

type markerArgs struct{ Name string }

func (markerArgs) Kind() string { return "rls_test_marker" }

func jobRunner(t *testing.T, d testdb.DB) *rls.Runner {
	t.Helper()
	ins, err := jobs.NewInserter(d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	return rls.New(d.Runtime).WithJobs(ins)
}

func countMarkers(t *testing.T, d testdb.DB, name string) int {
	t.Helper()
	var n int
	err := d.Owner.QueryRow(context.Background(),
		`SELECT count(*) FROM river_job WHERE kind = 'rls_test_marker' AND args->>'Name' = $1`, name).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// A job enqueued inside the transaction exists only if the transaction commits.
func TestWithTenantJobsEnqueuesInTx(t *testing.T) {
	d := testdb.New(t)
	r := jobRunner(t, d)
	ctx := context.Background()
	tenant := seedTenant(t, d, "acme")
	boom := errors.New("boom")

	err := r.WithTenantJobs(ctx, rls.System(tenant), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		if _, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tenant, Name: "Ana"}); err != nil {
			return err
		}
		if err := enq.Enqueue(ctx, markerArgs{Name: "rolled-back"}, nil); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if n := countMarkers(t, d, "rolled-back"); n != 0 {
		t.Fatalf("%d jobs after a rolled-back transaction, want 0", n)
	}
	if n := countClients(t, r, tenant); n != 0 {
		t.Fatalf("%d clients after a rolled-back transaction, want 0", n)
	}

	err = r.WithTenantJobs(ctx, rls.System(tenant), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		if _, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tenant, Name: "Ana"}); err != nil {
			return err
		}
		return enq.Enqueue(ctx, markerArgs{Name: "committed"}, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := countMarkers(t, d, "committed"); n != 1 {
		t.Fatalf("%d jobs after a commit, want 1", n)
	}
	if n := countClients(t, r, tenant); n != 1 {
		t.Fatalf("%d clients after a commit, want 1", n)
	}
}

// WithTenantJobs checks the scope before the database is reached, as WithTenant does.
func TestWithTenantJobsRejectsBadScope(t *testing.T) {
	r := rls.New(nil)
	err := r.WithTenantJobs(context.Background(), rls.Scope{}, func(*sqlc.Queries, rls.Enqueuer) error {
		t.Fatal("fn ran for a nil tenant")
		return nil
	})
	if !errors.Is(err, rls.ErrNoTenant) {
		t.Fatalf("err = %v, want ErrNoTenant", err)
	}
}

func TestGlobalJobsEnqueuesInTx(t *testing.T) {
	d := testdb.New(t)
	r := jobRunner(t, d)
	ctx := context.Background()
	boom := errors.New("boom")

	err := r.GlobalJobs(ctx, func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		if err := enq.Enqueue(ctx, markerArgs{Name: "rolled-back"}, nil); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if n := countMarkers(t, d, "rolled-back"); n != 0 {
		t.Fatalf("%d jobs after a rolled-back transaction, want 0", n)
	}
	err = r.GlobalJobs(ctx, func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, markerArgs{Name: "committed"}, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := countMarkers(t, d, "committed"); n != 1 {
		t.Fatalf("%d jobs after a commit, want 1", n)
	}
}

// A runner without an inserter refuses to enqueue, and the transaction rolls back.
func TestEnqueueWithoutInserter(t *testing.T) {
	d := testdb.New(t)
	r := rls.New(d.Runtime)
	ctx := context.Background()
	tenant := seedTenant(t, d, "acme")

	err := r.WithTenantJobs(ctx, rls.System(tenant), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		if _, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tenant, Name: "Ana"}); err != nil {
			return err
		}
		return enq.Enqueue(ctx, markerArgs{Name: "x"}, nil)
	})
	if !errors.Is(err, rls.ErrNoJobs) {
		t.Fatalf("WithTenantJobs: err = %v, want ErrNoJobs", err)
	}
	if n := countClients(t, r, tenant); n != 0 {
		t.Fatalf("%d clients, want 0: the transaction must roll back", n)
	}
	err = r.GlobalJobs(ctx, func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, markerArgs{Name: "x"}, nil)
	})
	if !errors.Is(err, rls.ErrNoJobs) {
		t.Fatalf("GlobalJobs: err = %v, want ErrNoJobs", err)
	}
}

// WithJobs returns a copy: the runner it was called on still has no inserter.
func TestWithJobsReturnsACopy(t *testing.T) {
	d := testdb.New(t)
	plain := rls.New(d.Runtime)
	ins, err := jobs.NewInserter(d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	if plain.WithJobs(ins) == plain {
		t.Fatal("WithJobs returned the same runner")
	}
	err = plain.GlobalJobs(context.Background(), func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(context.Background(), markerArgs{Name: "x"}, nil)
	})
	if !errors.Is(err, rls.ErrNoJobs) {
		t.Fatalf("err = %v, want ErrNoJobs on the original runner", err)
	}
}
