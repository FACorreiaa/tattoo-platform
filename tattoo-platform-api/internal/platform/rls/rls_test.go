package rls_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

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

// seedClient inserts a client through WithTenant on the runtime pool.
func seedClient(t *testing.T, r *rls.Runner, tenantID uuid.UUID, name string) sqlc.Client {
	t.Helper()
	var c sqlc.Client
	err := r.WithTenant(context.Background(), tenantID, func(q *sqlc.Queries) error {
		var err error
		c, err = q.CreateClient(context.Background(), sqlc.CreateClientParams{TenantID: tenantID, Name: name})
		return err
	})
	if err != nil {
		t.Fatalf("seed client %s: %v", name, err)
	}
	return c
}

func countClients(t *testing.T, r *rls.Runner, tenantID uuid.UUID) int64 {
	t.Helper()
	var n int64
	err := r.WithTenant(context.Background(), tenantID, func(q *sqlc.Queries) error {
		var err error
		n, err = q.CountClients(context.Background())
		return err
	})
	if err != nil {
		t.Fatalf("count clients: %v", err)
	}
	return n
}

func isRLSViolation(err error) bool {
	var pgErr *pgconn.PgError
	// 42501 is also a missing GRANT ("permission denied for table"), so check the message.
	return errors.As(err, &pgErr) && pgErr.Code == "42501" &&
		strings.Contains(pgErr.Message, "row-level security")
}

func TestWithTenantScopesReads(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	a := seedTenant(t, d, "studio-a")
	b := seedTenant(t, d, "studio-b")
	ca := seedClient(t, r, a, "Ana")
	cb := seedClient(t, r, b, "Bruno")

	for _, tc := range []struct {
		tenant uuid.UUID
		want   sqlc.Client
	}{{a, ca}, {b, cb}} {
		var got []sqlc.Client
		err := r.WithTenant(ctx, tc.tenant, func(q *sqlc.Queries) error {
			var err error
			got, err = q.ListClients(ctx)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].ID != tc.want.ID || got[0].TenantID != tc.tenant {
			t.Fatalf("tenant %s sees %+v, want only %+v", tc.tenant, got, tc.want)
		}
	}
}

func TestWithTenantDoesNotLeakToNextUse(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	a := seedTenant(t, d, "studio-a")

	// One connection, so the query after WithTenant must run on the very connection
	// WithTenant used.
	cfg := d.Runtime.Config().Copy()
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	var pidBefore, pidAfter int32
	if err := pool.QueryRow(ctx, "select pg_backend_pid()").Scan(&pidBefore); err != nil {
		t.Fatal(err)
	}

	// The insert passes WITH CHECK only if the setting is live inside the transaction,
	// so this proves there was something to leak.
	err = rls.New(pool).WithTenant(ctx, a, func(q *sqlc.Queries) error {
		_, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: a, Name: "Ana"})
		return err
	})
	if err != nil {
		t.Fatalf("WithTenant: %v", err)
	}

	var setting *string
	if err := pool.QueryRow(ctx,
		"select pg_backend_pid(), current_setting('app.tenant_id', true)").Scan(&pidAfter, &setting); err != nil {
		t.Fatal(err)
	}
	if pidAfter != pidBefore {
		t.Fatalf("backend pid changed %d -> %d; the test did not reuse the connection", pidBefore, pidAfter)
	}
	// A transaction-local custom setting reads back as '' after the transaction ends
	// on a connection that has seen it, and NULL on one that never has. Both are unset.
	if setting != nil && *setting != "" {
		t.Fatalf("app.tenant_id leaked to the next use of the connection: %q", *setting)
	}
}

func TestWithTenantRollsBackOnError(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	a := seedTenant(t, d, "studio-a")

	boom := errors.New("boom")
	err := r.WithTenant(ctx, a, func(q *sqlc.Queries) error {
		if _, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: a, Name: "Ana"}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if n := countClients(t, r, a); n != 0 {
		t.Fatalf("count = %d after rollback, want 0", n)
	}
}

func TestWithTenantRollsBackAndRepanicsOnPanic(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	a := seedTenant(t, d, "studio-a")

	type sentinel struct{ msg string }
	want := &sentinel{"kaboom"}
	got := func() (p any) {
		defer func() { p = recover() }()
		_ = r.WithTenant(ctx, a, func(q *sqlc.Queries) error {
			if _, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: a, Name: "Ana"}); err != nil {
				return err
			}
			panic(want)
		})
		return nil
	}()
	if got != want {
		t.Fatalf("recovered %v, want the original panic value %v", got, want)
	}
	// Still usable, and the insert was rolled back.
	if n := countClients(t, r, a); n != 0 {
		t.Fatalf("count = %d after panic, want 0", n)
	}
}

func TestWithTenantReturnsCommitError(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	a := seedTenant(t, d, "studio-a")
	email := "ana@example.com"

	// fn swallows a failed statement and returns nil. The transaction is aborted, so
	// COMMIT turns into ROLLBACK, and WithTenant must say so.
	err := r.WithTenant(ctx, a, func(q *sqlc.Queries) error {
		if _, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: a, Name: "Ana", Email: &email}); err != nil {
			return err
		}
		_, _ = q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: a, Name: "Ana 2", Email: &email})
		return nil
	})
	if !errors.Is(err, pgx.ErrTxCommitRollback) {
		t.Fatalf("err = %v, want %v", err, pgx.ErrTxCommitRollback)
	}
	if n := countClients(t, r, a); n != 0 {
		t.Fatalf("count = %d after failed commit, want 0", n)
	}
}

func TestWithTenantNilTenant(t *testing.T) {
	// A nil pool proves the database is never reached: touching it would panic.
	called := false
	err := rls.New(nil).WithTenant(context.Background(), uuid.Nil, func(*sqlc.Queries) error {
		called = true
		return nil
	})
	if !errors.Is(err, rls.ErrNoTenant) {
		t.Fatalf("err = %v, want rls.ErrNoTenant", err)
	}
	if called {
		t.Fatal("fn was called for uuid.Nil")
	}
}

func TestWithTenantRejectsWriteForAnotherTenant(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	a := seedTenant(t, d, "studio-a")
	b := seedTenant(t, d, "studio-b")

	err := r.WithTenant(ctx, a, func(q *sqlc.Queries) error {
		_, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: b, Name: "Intruder"})
		return err
	})
	if !isRLSViolation(err) {
		t.Fatalf("err = %v, want a row-level security violation", err)
	}
	if n := countClients(t, r, b); n != 0 {
		t.Fatalf("tenant B has %d clients, want 0", n)
	}
}

func TestClientsPolicyFailsClosedWithoutSetting(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	a := seedTenant(t, d, "studio-a")
	seedClient(t, r, a, "Ana") // so that zero rows below means filtered, not empty

	// The owner pool too: FORCE ROW LEVEL SECURITY means the table owner gets no bypass.
	for _, p := range []struct {
		role string
		pool *pgxpool.Pool
	}{{"app_runtime", d.Runtime}, {"app_owner", d.Owner}} {
		_, err := p.pool.Exec(ctx, "insert into clients (tenant_id, name) values ($1, 'Plain')", a)
		if !isRLSViolation(err) {
			t.Fatalf("%s: plain insert err = %v, want a row-level security violation", p.role, err)
		}

		var n int64
		if err := p.pool.QueryRow(ctx, "select count(*) from clients").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("%s: plain select sees %d clients, want 0", p.role, n)
		}
	}
}

func TestGlobalReadsGlobalTablesAndNoTenantRows(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	a := seedTenant(t, d, "studio-a")
	seedClient(t, r, a, "Ana")

	var clients int64
	var tenant sqlc.Tenant
	err := r.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		if tenant, err = q.CreateTenant(ctx, sqlc.CreateTenantParams{
			Slug: "studio-c", Name: "C", DefaultLocale: "en",
		}); err != nil {
			return err
		}
		clients, err = q.CountClients(ctx)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if tenant.ID == uuid.Nil {
		t.Fatal("CreateTenant returned no id")
	}
	// Read back outside the transaction: RETURNING alone does not prove a commit.
	var committed int
	if err := d.Owner.QueryRow(ctx, "select count(*) from tenants where id = $1", tenant.ID).Scan(&committed); err != nil {
		t.Fatal(err)
	}
	if committed != 1 {
		t.Fatalf("Global did not commit the tenant insert (found %d rows)", committed)
	}
	if clients != 0 {
		t.Fatalf("Global sees %d clients, want 0: it must not carry a tenant", clients)
	}
}
