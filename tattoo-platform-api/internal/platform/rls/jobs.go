package rls

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"tt-platform-api/internal/db/sqlc"
)

// ErrNoJobs is returned by Enqueue on a runner built without WithJobs.
var ErrNoJobs = errors.New("rls: runner has no job inserter")

// Inserter inserts a River job inside a transaction it is given. *river.Client[pgx.Tx]
// satisfies it; jobs.NewInserter returns one.
type Inserter interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer enqueues a job in the open transaction: the job exists only if that
// transaction commits, so it can never run for a write that was rolled back, nor be lost
// for one that committed.
type Enqueuer interface {
	Enqueue(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error
}

// WithJobs returns a copy of r whose WithTenantJobs and GlobalJobs enqueue through ins.
func (r *Runner) WithJobs(ins Inserter) *Runner {
	c := *r
	c.ins = ins
	return &c
}

// WithTenantJobs is WithTenant with an Enqueuer bound to the same transaction.
func (r *Runner) WithTenantJobs(ctx context.Context, s Scope, fn func(q *sqlc.Queries, enq Enqueuer) error) error {
	if err := s.validate(); err != nil {
		return err
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, setScopeSQL, s.TenantID.String(), s.userSetting(), string(s.Role)); err != nil {
			return fmt.Errorf("rls: set scope: %w", err)
		}
		return fn(sqlc.New(tx), txEnqueuer{ins: r.ins, tx: tx})
	})
}

// GlobalJobs is Global with an Enqueuer bound to the same transaction. River's tables
// are global, so a job for a global write (a sign-in link) is enqueued here.
func (r *Runner) GlobalJobs(ctx context.Context, fn func(q *sqlc.Queries, enq Enqueuer) error) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		return fn(sqlc.New(tx), txEnqueuer{ins: r.ins, tx: tx})
	})
}

type txEnqueuer struct {
	ins Inserter
	tx  pgx.Tx
}

func (e txEnqueuer) Enqueue(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	if e.ins == nil {
		return ErrNoJobs
	}
	if _, err := e.ins.InsertTx(ctx, e.tx, args, opts); err != nil {
		return fmt.Errorf("rls: enqueue %s: %w", args.Kind(), err)
	}
	return nil
}
