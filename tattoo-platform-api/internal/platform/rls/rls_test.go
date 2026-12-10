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
	err := r.WithTenant(context.Background(), rls.System(tenantID), func(q *sqlc.Queries) error {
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
	err := r.WithTenant(context.Background(), rls.System(tenantID), func(q *sqlc.Queries) error {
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
		err := r.WithTenant(ctx, rls.System(tc.tenant), func(q *sqlc.Queries) error {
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

// currentScope reads the three settings WithTenant sets, inside whatever transaction q
// is bound to. An unset setting reads as "".
func currentScope(t *testing.T, q *sqlc.Queries) sqlc.CurrentScopeRow {
	t.Helper()
	s, err := q.CurrentScope(context.Background())
	if err != nil {
		t.Fatalf("read scope: %v", err)
	}
	return s
}

func TestWithTenantSetsScope(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	a := seedTenant(t, d, "studio-a")
	u := uuid.New()

	for _, tc := range []struct {
		name  string
		scope rls.Scope
		want  sqlc.CurrentScopeRow
	}{
		{
			name:  "artist",
			scope: rls.Scope{TenantID: a, UserID: u, Role: rls.RoleArtist},
			want:  sqlc.CurrentScopeRow{TenantID: a.String(), UserID: u.String(), Role: "artist"},
		},
		{
			name:  "system",
			scope: rls.System(a),
			want:  sqlc.CurrentScopeRow{TenantID: a.String(), UserID: "", Role: "system"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got sqlc.CurrentScopeRow
			if err := r.WithTenant(ctx, tc.scope, func(q *sqlc.Queries) error {
				got = currentScope(t, q)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("settings inside WithTenant = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestWithTenantRejectsBadScope(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	tenant, user := uuid.New(), uuid.New()

	for _, tc := range []struct {
		name  string
		scope rls.Scope
		want  error
	}{
		{"nil tenant", rls.Scope{TenantID: uuid.Nil, UserID: user, Role: rls.RoleOwner}, rls.ErrNoTenant},
		{"empty role", rls.Scope{TenantID: tenant, UserID: user, Role: ""}, rls.ErrBadRole},
		{"unknown role", rls.Scope{TenantID: tenant, UserID: user, Role: "admin"}, rls.ErrBadRole},
		{"guest without user", rls.Scope{TenantID: tenant, UserID: uuid.Nil, Role: rls.RoleGuest}, rls.ErrNoUser},
		{"inactive guest without user", rls.Scope{TenantID: tenant, UserID: uuid.Nil, Role: rls.RoleGuestInactive}, rls.ErrNoUser},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := d.Runtime.Config().Copy()
			cfg.MaxConns = 1
			pool, err := pgxpool.NewWithConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(pool.Close)

			called := false
			err = rls.New(pool).WithTenant(ctx, tc.scope, func(*sqlc.Queries) error {
				called = true
				return nil
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if called {
				t.Fatal("fn was called for a bad scope")
			}
			if n := pool.Stat().AcquireCount(); n != 0 {
				t.Fatalf("pool acquired %d connections, want 0: a bad scope must not reach the database", n)
			}
		})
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
	r := rls.New(pool)

	var pidBefore, pidAfter int32
	if err := pool.QueryRow(ctx, "select pg_backend_pid()").Scan(&pidBefore); err != nil {
		t.Fatal(err)
	}

	// The insert passes WITH CHECK only if the settings are live inside the transaction,
	// and the read proves all three were set, so there was something to leak.
	scope := rls.Scope{TenantID: a, UserID: uuid.New(), Role: rls.RoleArtist}
	err = r.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		if s := currentScope(t, q); s.TenantID == "" || s.UserID == "" || s.Role == "" {
			t.Errorf("settings inside WithTenant = %+v, want all three set", s)
		}
		_, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: a, Name: "Ana"})
		return err
	})
	if err != nil {
		t.Fatalf("WithTenant: %v", err)
	}

	var after sqlc.CurrentScopeRow
	if err := r.Global(ctx, func(q *sqlc.Queries) error {
		after = currentScope(t, q)
		return nil
	}); err != nil {
		t.Fatalf("Global: %v", err)
	}
	if err := pool.QueryRow(ctx, "select pg_backend_pid()").Scan(&pidAfter); err != nil {
		t.Fatal(err)
	}
	if pidAfter != pidBefore {
		t.Fatalf("backend pid changed %d -> %d; the test did not reuse the connection", pidBefore, pidAfter)
	}
	// A transaction-local custom setting reads back as '' after the transaction ends
	// on a connection that has seen it, and NULL on one that never has; the query maps
	// both to "".
	if after != (sqlc.CurrentScopeRow{}) {
		t.Fatalf("settings leaked to the next use of the connection: %+v", after)
	}
}

func TestWithTenantRollsBackOnError(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	a := seedTenant(t, d, "studio-a")

	boom := errors.New("boom")
	err := r.WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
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
		_ = r.WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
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
	err := r.WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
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

func TestWithTenantRejectsWriteForAnotherTenant(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	a := seedTenant(t, d, "studio-a")
	b := seedTenant(t, d, "studio-b")

	err := r.WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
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
