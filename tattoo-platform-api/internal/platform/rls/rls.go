// Package rls is the only way application code reaches the database.
//
// Tenant isolation is enforced by Postgres row-level security, not by Go code. Every
// tenant table has ENABLE and FORCE ROW LEVEL SECURITY and one policy comparing
// tenant_id with the setting app.tenant_id. FORCE matters: without it the table owner
// bypasses the policy, so the seed and any owner-pool query would see every studio.
// With FORCE, a connection that has not set app.tenant_id sees zero rows and cannot
// write any: it fails closed.
//
// Feature code never touches *pgxpool.Pool. It holds a *Runner and does all of its
// work inside WithTenant (tenant tables) or Global (the global tables only), so there
// is no code path that queries a tenant table without the tenant being set by this
// package.
package rls

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tt-platform-api/internal/db/sqlc"
)

// ErrNoTenant is returned by WithTenant for uuid.Nil, before the database is reached.
var ErrNoTenant = errors.New("rls: no tenant id")

// rollbackTimeout bounds a rollback that runs on a context detached from the caller's.
const rollbackTimeout = 5 * time.Second

// Runner runs functions in a transaction on the pool it wraps.
type Runner struct {
	pool *pgxpool.Pool
}

// New wraps pool. The pool is the runtime pool (app_runtime) in the API and worker.
func New(pool *pgxpool.Pool) *Runner {
	return &Runner{pool: pool}
}

// WithTenant runs fn in a transaction scoped to tenantID and commits if fn returns nil.
//
// The tenant is set with set_config('app.tenant_id', $1, true). The third argument makes
// the setting transaction-local: it disappears at COMMIT or ROLLBACK. That is essential
// because the pool reuses connections. A session-level SET would survive on the
// connection and the next request to borrow it, possibly another studio's, would run as
// this tenant. Never replace this with SET or with set_config(..., false).
//
// It rolls back if fn returns an error or panics; a panic continues with its original
// value after the rollback. tenantID uuid.Nil returns ErrNoTenant without touching the
// database.
func (r *Runner) WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(q *sqlc.Queries) error) error {
	if tenantID == uuid.Nil {
		return ErrNoTenant
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "select set_config('app.tenant_id', $1, true)", tenantID.String()); err != nil {
			return fmt.Errorf("rls: set tenant: %w", err)
		}
		return fn(sqlc.New(tx))
	})
}

// Global runs fn in a transaction with no tenant set, and commits if fn returns nil.
//
// It is for the global tables only: users, tenants, memberships, magic_links and
// sessions. On a tenant table it sees zero rows and every write fails, because the
// policy fails closed; that is not a bug to work around. Rollback and panic behaviour
// are the same as WithTenant.
func (r *Runner) Global(ctx context.Context, fn func(q *sqlc.Queries) error) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		return fn(sqlc.New(tx))
	})
}

// inTx begins a transaction, runs body and commits.
//
// The deferred rollback runs on every exit: on error, on panic, on runtime.Goexit (for
// example t.Fatal inside fn) and after a successful commit, where pgx makes it a no-op
// returning ErrTxClosed. It deliberately does not recover, so a panic keeps unwinding
// with its original value and stack once the transaction is rolled back.
func (r *Runner) inTx(ctx context.Context, body func(tx pgx.Tx) error) (err error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("rls: begin: %w", err)
	}
	defer func() {
		rbErr := rollback(ctx, tx)
		if err != nil && rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("rls: rollback: %w", rbErr))
		}
	}()

	if err := body(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("rls: commit: %w", err)
	}
	return nil
}

// rollback uses a context detached from the caller's, so a cancelled request still
// rolls back cleanly and returns its connection to the pool. If the rollback itself
// fails, pgx closes the connection rather than return it in an unknown state.
func rollback(ctx context.Context, tx pgx.Tx) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
	defer cancel()
	return tx.Rollback(ctx)
}
