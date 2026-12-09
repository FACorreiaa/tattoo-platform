// Package rlstest is the permanent proof that Postgres row-level security isolates
// every studio. It runs as app_runtime, the role the API and worker use.
//
// Every tenant table joins the suite by adding one entry to fixtures, in the same change
// that adds the table. TestEveryTenantTableHasForcedRLS fails if a table with a tenant_id
// column has no entry, so a table cannot quietly skip the isolation tests.
package rlstest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// fixture inserts one row into a tenant table for tenantID. insert runs inside
// WithTenant and must write tenantID into tenant_id exactly as given: the suite calls it
// with another tenant's id to prove the policy rejects the write.
type fixture struct {
	table  string
	insert func(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) error
}

// fixtures holds one entry per tenant table. Add yours here when you add a tenant table.
var fixtures = []fixture{
	{
		table: "clients",
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) error {
			_, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tenantID, Name: "Fixture"})
			return err
		},
	},
}

// globalTables lists the tables that have a tenant_id column but are global by design,
// so they have no RLS policy and no fixture. memberships links users to studios and is
// read before a tenant is known.
//
// Adding a tenant-owned table to this list is forbidden. It is not a way to make the
// meta-test pass: it would switch off the only check that the table is isolated. A new
// table with a tenant_id column gets FORCE ROW LEVEL SECURITY, a policy and a fixture.
var globalTables = []string{"memberships"}

// tenantPolicyExpr is the policy expression every tenant table must use for both USING
// and WITH CHECK, in the normalised form Postgres stores in pg_policies.qual and
// pg_policies.with_check. It was read back from the clients policy in
// db/migrations/00002_clients.sql, not typed by hand. The source form in a migration is
//
//	tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
//
// Pinning the text means a lax expression (USING (true), or a WITH CHECK that passes
// with no tenant set) fails the meta-test even before any behavioural test runs.
const tenantPolicyExpr = `(tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)`

// TestEveryTenantTableHasForcedRLS is the meta-test. For every table in public with a
// tenant_id column, other than globalTables, it checks that RLS is enabled and forced,
// that app_owner owns the table, that every policy is permissive, applies to all
// commands and all roles, and uses tenantPolicyExpr for both USING and WITH CHECK, and
// that the table has a fixture. It also fails on a fixture that names no such table.
func TestEveryTenantTableHasForcedRLS(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()

	tables := tenantTables(t, d.Runtime)
	if len(tables) == 0 {
		t.Fatal("found no tenant tables in public; the discovery query is broken (clients must be one)")
	}

	for _, table := range tables {
		t.Run(table, func(t *testing.T) {
			var enabled, forced bool
			var owner string
			err := d.Runtime.QueryRow(ctx, `
				SELECT c.relrowsecurity, c.relforcerowsecurity, pg_get_userbyid(c.relowner)
				FROM pg_catalog.pg_class c
				JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
				WHERE n.nspname = 'public' AND c.relname = $1`, table).Scan(&enabled, &forced, &owner)
			if err != nil {
				t.Fatalf("read pg_class: %v", err)
			}
			if !enabled {
				t.Errorf("table %s: ROW LEVEL SECURITY is not enabled", table)
			}
			if !forced {
				t.Errorf("table %s: ROW LEVEL SECURITY is not forced; the owner bypasses the policy", table)
			}
			if owner != "app_owner" {
				t.Errorf("table %s: owner = %q, want app_owner", table, owner)
			}

			policies := tablePolicies(t, d.Runtime, table)
			if len(policies) == 0 {
				t.Errorf("table %s: has no row-level security policy", table)
			}
			// Every policy, not just one: permissive policies are ORed, so one extra
			// policy that is narrower in command, scoped to one role, or looser in its
			// expression undoes the rest. A policy TO app_owner USING (true), for
			// example, gives the owner every row despite FORCE, and the behavioural
			// tests, which run as app_runtime, would never see it.
			for _, p := range policies {
				if p.cmd != "ALL" {
					t.Errorf("table %s: policy %s applies to %s, want ALL", table, p.name, p.cmd)
				}
				if p.roles != "{public}" {
					t.Errorf("table %s: policy %s applies to roles %s, want {public}", table, p.name, p.roles)
				}
				if p.permissive != "PERMISSIVE" {
					t.Errorf("table %s: policy %s is %s, want PERMISSIVE", table, p.name, p.permissive)
				}
				if p.using == nil || *p.using != tenantPolicyExpr {
					t.Errorf("table %s: policy %s USING = %s, want %s", table, p.name, show(p.using), tenantPolicyExpr)
				}
				if p.check == nil || *p.check != tenantPolicyExpr {
					t.Errorf("table %s: policy %s WITH CHECK = %s, want %s", table, p.name, show(p.check), tenantPolicyExpr)
				}
			}

			if !slices.ContainsFunc(fixtures, func(f fixture) bool { return f.table == table }) {
				t.Errorf("table %s has a tenant_id column but no fixture in internal/rlstest/isolation_test.go; "+
					"add one to fixtures (do not add it to globalTables)", table)
			}
		})
	}

	seen := map[string]bool{}
	for _, f := range fixtures {
		t.Run("fixture/"+f.table, func(t *testing.T) {
			if seen[f.table] {
				t.Errorf("fixture for %s is listed twice", f.table)
			}
			seen[f.table] = true
			if f.insert == nil {
				t.Errorf("fixture for %s has no insert function", f.table)
			}
			if slices.Contains(tables, f.table) {
				return
			}
			switch {
			case slices.Contains(globalTables, f.table):
				t.Errorf("fixture names %s, which is on the globalTables allowlist", f.table)
			case !tableExists(t, d.Runtime, f.table):
				t.Errorf("fixture names table %s, which does not exist in public", f.table)
			default:
				t.Errorf("fixture names table %s, which has no tenant_id column", f.table)
			}
		})
	}
}

// TestTenantCannotReadOtherTenant: a row written by A is invisible to B, as app_runtime
// and as app_owner (FORCE ROW LEVEL SECURITY gives the owner no bypass).
func TestTenantCannotReadOtherTenant(t *testing.T) {
	d := testdb.New(t)
	r := rls.New(d.Runtime)
	for _, f := range fixtures {
		t.Run(f.table, func(t *testing.T) {
			a, b := seedTenantPair(t, d)
			insertAs(t, r, f, a)

			for _, p := range rolePools(d) {
				if n := countAs(t, p.pool, a, f.table); n != 1 {
					t.Fatalf("%s: tenant A sees %d rows of %s after inserting one, want 1", p.role, n, f.table)
				}
				if n := countAs(t, p.pool, b, f.table); n != 0 {
					t.Fatalf("%s: tenant B sees %d rows of %s belonging to tenant A, want 0", p.role, n, f.table)
				}
			}
		})
	}
}

// TestUnsetTenantReadsNothing: a plain query with no tenant set sees no rows at all, on
// the runtime pool and on the owner pool. The policy fails closed.
func TestUnsetTenantReadsNothing(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	for _, f := range fixtures {
		t.Run(f.table, func(t *testing.T) {
			a, _ := seedTenantPair(t, d)
			insertAs(t, r, f, a)

			for _, p := range rolePools(d) {
				if n := countAs(t, p.pool, a, f.table); n != 1 {
					t.Fatalf("%s: tenant A sees %d rows of %s after inserting one, want 1", p.role, n, f.table)
				}
				var n int64
				if err := p.pool.QueryRow(ctx, "SELECT count(*) FROM "+ident(f.table)).Scan(&n); err != nil {
					t.Fatalf("%s: plain count of %s: %v", p.role, f.table, err)
				}
				if n != 0 {
					t.Fatalf("%s: a query with no tenant set sees %d rows of %s, want 0", p.role, n, f.table)
				}
			}
		})
	}
}

type rolePool struct {
	role string
	pool *pgxpool.Pool
}

// rolePools returns both pools. app_runtime is what the API uses; app_owner is checked
// too because FORCE ROW LEVEL SECURITY must give the table owner no way round the policy.
func rolePools(d testdb.DB) []rolePool {
	return []rolePool{{"app_runtime", d.Runtime}, {"app_owner", d.Owner}}
}

// TestTenantCannotWriteOtherTenant: inside WithTenant(B), inserting a row that carries
// A's id fails the policy's WITH CHECK.
func TestTenantCannotWriteOtherTenant(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	for _, f := range fixtures {
		t.Run(f.table, func(t *testing.T) {
			a, b := seedTenantPair(t, d)

			err := r.WithTenant(ctx, b, func(q *sqlc.Queries) error {
				return f.insert(ctx, q, a)
			})
			if !isRLSViolation(err) {
				t.Fatalf("tenant B inserting into %s with tenant A's id: err = %v, want a row-level security violation", f.table, err)
			}
			if n := countAs(t, d.Runtime, a, f.table); n != 0 {
				t.Fatalf("tenant A has %d rows of %s after B's rejected write, want 0", n, f.table)
			}
		})
	}
}

// TestTenantCannotModifyOtherTenant: B's UPDATE and DELETE reach none of A's rows, and A
// cannot move its own row to B.
func TestTenantCannotModifyOtherTenant(t *testing.T) {
	d := testdb.New(t)
	r := rls.New(d.Runtime)
	for _, f := range fixtures {
		t.Run(f.table, func(t *testing.T) {
			a, b := seedTenantPair(t, d)
			insertAs(t, r, f, a)

			if n := execAs(t, d.Runtime, b, "UPDATE "+ident(f.table)+" SET tenant_id = tenant_id"); n != 0 {
				t.Errorf("tenant B updated %d rows of %s belonging to tenant A, want 0", n, f.table)
			}
			if n := execAs(t, d.Runtime, b, "DELETE FROM "+ident(f.table)); n != 0 {
				t.Errorf("tenant B deleted %d rows of %s belonging to tenant A, want 0", n, f.table)
			}

			err := inTenantTx(t, d.Runtime, a, func(tx pgx.Tx) error {
				_, err := tx.Exec(context.Background(), "UPDATE "+ident(f.table)+" SET tenant_id = $1", b)
				return err
			})
			if !isRLSViolation(err) {
				t.Errorf("tenant A moving its %s row to tenant B: err = %v, want a row-level security violation", f.table, err)
			}

			if n := countAs(t, d.Runtime, a, f.table); n != 1 {
				t.Fatalf("tenant A has %d rows of %s afterwards, want its 1 row untouched", n, f.table)
			}
		})
	}
}

// TestNoTenantSettingSurvivesAnyExitPath: however fn leaves WithTenant (an error, a
// panic, or a cancelled context), the next query on the same pool runs with no tenant.
// The pool has one connection, so the next query reuses the connection WithTenant used,
// unless the cancel tore it down; then a new connection is fine as long as it is clean.
func TestNoTenantSettingSurvivesAnyExitPath(t *testing.T) {
	d := testdb.New(t)
	a := seedTenant(t, d, "studio-a")
	boom := errors.New("boom")
	type sentinel struct{ msg string }
	kaboom := &sentinel{"kaboom"}

	cases := []struct {
		name string
		// run calls WithTenant on r and fails the test unless the exit path happened.
		run func(t *testing.T, r *rls.Runner, pool *pgxpool.Pool)
		// samePID is false where the cancel may legitimately close the connection.
		samePID bool
	}{
		{
			name:    "error",
			samePID: true,
			run: func(t *testing.T, r *rls.Runner, _ *pgxpool.Pool) {
				ctx := context.Background()
				err := r.WithTenant(ctx, a, func(q *sqlc.Queries) error {
					if err := insertClient(ctx, q, a); err != nil {
						return err
					}
					return boom
				})
				if !errors.Is(err, boom) {
					t.Fatalf("err = %v, want %v", err, boom)
				}
			},
		},
		{
			name:    "panic",
			samePID: true,
			run: func(t *testing.T, r *rls.Runner, _ *pgxpool.Pool) {
				ctx := context.Background()
				got := func() (p any) {
					defer func() { p = recover() }()
					_ = r.WithTenant(ctx, a, func(q *sqlc.Queries) error {
						if err := insertClient(ctx, q, a); err != nil {
							t.Errorf("insert: %v", err)
							return err
						}
						panic(kaboom)
					})
					return nil
				}()
				if got != kaboom {
					t.Fatalf("recovered %v, want %v", got, kaboom)
				}
			},
		},
		{
			// The context is cancelled between two statements of the open transaction.
			// pgx refuses the second statement without touching the connection, so the
			// connection is reused and the check below has something to catch.
			name:    "cancel between statements",
			samePID: true,
			run: func(t *testing.T, r *rls.Runner, _ *pgxpool.Pool) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				err := r.WithTenant(ctx, a, func(q *sqlc.Queries) error {
					if err := insertClient(ctx, q, a); err != nil {
						return err
					}
					cancel()
					return insertClient(ctx, q, a)
				})
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("err = %v, want context.Canceled", err)
				}
			},
		},
		{
			// The context is cancelled while a statement is running: the insert waits
			// on a unique-key lock held by another transaction, and is cancelled there.
			name:    "cancel during statement",
			samePID: false,
			run: func(t *testing.T, r *rls.Runner, pool *pgxpool.Pool) {
				bg := context.Background()
				email := "held@example.com"

				blocker, err := d.Runtime.Begin(bg)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = blocker.Rollback(bg) }()
				if _, err := blocker.Exec(bg, "SELECT set_config('app.tenant_id', $1, true)", a.String()); err != nil {
					t.Fatal(err)
				}
				if _, err := sqlc.New(blocker).CreateClient(bg, sqlc.CreateClientParams{
					TenantID: a, Name: "Blocker", Email: &email,
				}); err != nil {
					t.Fatal(err)
				}

				var pid int32
				if err := pool.QueryRow(bg, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
					t.Fatal(err)
				}

				ctx, cancel := context.WithCancel(bg)
				defer cancel()
				waited := make(chan error, 1)
				go func() { waited <- cancelOnceWaiting(d.Runtime, pid, cancel) }()

				err = r.WithTenant(ctx, a, func(q *sqlc.Queries) error {
					if err := insertClient(ctx, q, a); err != nil {
						return err
					}
					_, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: a, Name: "Waiter", Email: &email})
					return err
				})
				if werr := <-waited; werr != nil {
					t.Fatalf("the insert was never seen waiting on the lock: %v", werr)
				}
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("err = %v, want context.Canceled", err)
				}
				if err := blocker.Rollback(bg); err != nil {
					t.Fatalf("roll back blocker: %v", err)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := singleConnPool(t, d)
			pidBefore := backendPID(t, pool)

			tc.run(t, rls.New(pool), pool)

			pidAfter, setting := backendPIDAndSetting(t, pool)
			t.Logf("backend pid %d -> %d", pidBefore, pidAfter)
			if tc.samePID && pidAfter != pidBefore {
				t.Fatalf("backend pid changed %d -> %d; the test did not reuse the connection", pidBefore, pidAfter)
			}
			if setting != nil && *setting != "" {
				t.Fatalf("app.tenant_id survived on the connection (pid %d -> %d): %q", pidBefore, pidAfter, *setting)
			}
			if n := countAs(t, d.Runtime, a, "clients"); n != 0 {
				t.Fatalf("tenant A has %d clients after a failed WithTenant, want 0", n)
			}
		})
	}
}

// TestGlobalAfterWithTenantSeesNoTenant: Global on the connection WithTenant just used
// sees no tenant rows. A pool of one connection, with the same backend pid before and
// after, proves both ran on the same physical connection.
func TestGlobalAfterWithTenantSeesNoTenant(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	a := seedTenant(t, d, "studio-a")
	pool := singleConnPool(t, d)
	r := rls.New(pool)
	pidBefore := backendPID(t, pool)

	if err := r.WithTenant(ctx, a, func(q *sqlc.Queries) error { return insertClient(ctx, q, a) }); err != nil {
		t.Fatalf("WithTenant: %v", err)
	}
	var clients []sqlc.Client
	if err := r.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		clients, err = q.ListClients(ctx)
		return err
	}); err != nil {
		t.Fatalf("Global: %v", err)
	}

	if pidAfter := backendPID(t, pool); pidAfter != pidBefore {
		t.Fatalf("backend pid changed %d -> %d; the test did not reuse the connection", pidBefore, pidAfter)
	}
	if n := countAs(t, d.Runtime, a, "clients"); n != 1 {
		t.Fatalf("tenant A has %d clients, want the 1 committed by WithTenant", n)
	}
	if len(clients) != 0 {
		t.Fatalf("Global after WithTenant sees %d clients, want 0: %+v", len(clients), clients)
	}
}

// tenantTables lists the tables in public with a tenant_id column, minus globalTables.
//
// It reads pg_catalog rather than information_schema.columns: information_schema only
// shows a role the columns it has privileges on, so a tenant table app_runtime has no
// grant on would be invisible here and silently skip the meta-test.
func tenantTables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT c.relname
		FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid
		WHERE n.nspname = 'public'
		  AND c.relkind IN ('r', 'p')
		  AND a.attname = 'tenant_id'
		  AND a.attnum > 0
		  AND NOT a.attisdropped
		ORDER BY c.relname`)
	if err != nil {
		t.Fatalf("list tenant tables: %v", err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("list tenant tables: %v", err)
	}
	return slices.DeleteFunc(all, func(name string) bool { return slices.Contains(globalTables, name) })
}

type policy struct {
	name, cmd, roles, permissive string
	using, check                 *string // nil when the policy has no such expression
}

func show(expr *string) string {
	if expr == nil {
		return "<none>"
	}
	return *expr
}

func tablePolicies(t *testing.T, pool *pgxpool.Pool, table string) []policy {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT policyname, cmd, roles::text, permissive, qual, with_check
		FROM pg_catalog.pg_policies
		WHERE schemaname = 'public' AND tablename = $1
		ORDER BY policyname`, table)
	if err != nil {
		t.Fatalf("list policies of %s: %v", table, err)
	}
	ps, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (policy, error) {
		var p policy
		err := row.Scan(&p.name, &p.cmd, &p.roles, &p.permissive, &p.using, &p.check)
		return p, err
	})
	if err != nil {
		t.Fatalf("list policies of %s: %v", table, err)
	}
	return ps
}

func tableExists(t *testing.T, pool *pgxpool.Pool, table string) bool {
	t.Helper()
	var ok bool
	err := pool.QueryRow(context.Background(), `
		SELECT EXISTS (
			SELECT 1 FROM pg_catalog.pg_class c
			JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public' AND c.relname = $1)`, table).Scan(&ok)
	if err != nil {
		t.Fatalf("look up table %s: %v", table, err)
	}
	return ok
}

// seedTenant creates a tenant through the owner pool. tenants is a global table.
func seedTenant(t *testing.T, d testdb.DB, slug string) uuid.UUID {
	t.Helper()
	tn, err := sqlc.New(d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{
		Slug: slug, Name: slug, DefaultLocale: "pt-PT",
	})
	if err != nil {
		t.Fatalf("create tenant %s: %v", slug, err)
	}
	return tn.ID
}

// seedTenantPair creates two fresh tenants, so each fixture subtest starts from zero rows.
func seedTenantPair(t *testing.T, d testdb.DB) (a, b uuid.UUID) {
	t.Helper()
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	return seedTenant(t, d, "a-"+suffix), seedTenant(t, d, "b-"+suffix)
}

// insertAs runs the fixture's insert for tenantID through the real Runner.
func insertAs(t *testing.T, r *rls.Runner, f fixture, tenantID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	if err := r.WithTenant(ctx, tenantID, func(q *sqlc.Queries) error { return f.insert(ctx, q, tenantID) }); err != nil {
		t.Fatalf("insert into %s as its own tenant: %v", f.table, err)
	}
}

func insertClient(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) error {
	_, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tenantID, Name: "Ana"})
	return err
}

// inTenantTx runs fn in a transaction scoped to tenantID and always rolls back.
//
// The suite needs raw SQL over any table name, which *sqlc.Queries cannot run, so this
// sets the tenant with the very statement rls.WithTenant uses. Inserts still go through
// the real Runner; this helper only reads, or attempts writes it then discards.
func inTenantTx(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, fn func(tx pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID.String()); err != nil {
		t.Fatalf("set tenant: %v", err)
	}
	return fn(tx)
}

// countAs counts the rows of table that tenantID can see.
func countAs(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, table string) int64 {
	t.Helper()
	var n int64
	if err := inTenantTx(t, pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT count(*) FROM "+ident(table)).Scan(&n)
	}); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

// execAs runs sql as tenantID, discards the result and returns the rows it affected.
func execAs(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, sql string) int64 {
	t.Helper()
	var n int64
	if err := inTenantTx(t, pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(context.Background(), sql)
		n = tag.RowsAffected()
		return err
	}); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func ident(table string) string { return pgx.Identifier{"public", table}.Sanitize() }

func isRLSViolation(err error) bool {
	var pgErr *pgconn.PgError
	// 42501 is also a missing GRANT ("permission denied for table"), so check the message.
	return errors.As(err, &pgErr) && pgErr.Code == "42501" &&
		strings.Contains(pgErr.Message, "row-level security")
}

// singleConnPool opens a runtime pool of one connection, so consecutive uses share it.
func singleConnPool(t *testing.T, d testdb.DB) *pgxpool.Pool {
	t.Helper()
	cfg := d.Runtime.Config().Copy()
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func backendPID(t *testing.T, pool *pgxpool.Pool) int32 {
	t.Helper()
	pid, _ := backendPIDAndSetting(t, pool)
	return pid
}

// backendPIDAndSetting reads the connection's pid and app.tenant_id on a fresh context.
// A transaction-local custom setting reads back as the empty string once its transaction
// has ended on a connection that has seen it, and NULL on one that never has. Both mean
// unset.
func backendPIDAndSetting(t *testing.T, pool *pgxpool.Pool) (int32, *string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var pid int32
	var setting *string
	if err := pool.QueryRow(ctx,
		"SELECT pg_backend_pid(), current_setting('app.tenant_id', true)").Scan(&pid, &setting); err != nil {
		t.Fatalf("read backend pid and setting: %v", err)
	}
	return pid, setting
}

// cancelOnceWaiting polls until backend pid is waiting on a lock, then calls cancel. It
// cancels anyway, and returns an error, if that has not happened within 10 seconds.
func cancelOnceWaiting(pool *pgxpool.Pool, pid int32, cancel context.CancelFunc) error {
	defer cancel()
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	for {
		var waiting bool
		err := pool.QueryRow(ctx,
			"SELECT coalesce(wait_event_type = 'Lock', false) FROM pg_stat_activity WHERE pid = $1", pid).Scan(&waiting)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("poll pg_stat_activity: %w", err)
		}
		if waiting {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("backend %d not waiting on a lock: %w", pid, ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
}
