package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"tt-platform-api/db/migrations"
	"tt-platform-api/internal/platform/testdb"
)

// Taking 00025 back removes the blocks read from Google: their connections go, and a later Up
// would take the dead ids, because row-level security hides the rows from the check of the new
// foreign key too.
func TestCalendarDownRemovesGoogleBlocks(t *testing.T) {
	d, ctx := testdb.New(t), context.Background()
	conn := stdlib.OpenDBFromPool(d.Owner)
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	var tenant string
	err = d.Owner.QueryRow(ctx, `INSERT INTO tenants (slug, name) VALUES ('alpha', 'alpha') RETURNING id`).Scan(&tenant)
	if err != nil {
		t.Fatal(err)
	}
	// in runs fn in the studio, as the system.
	in := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		err := pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, tenant); err != nil {
				return err
			}
			return fn(tx)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	in(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			WITH u AS (INSERT INTO users (email) VALUES ('a@alpha.test') RETURNING id),
			     c AS (INSERT INTO calendar_connections (tenant_id, user_id) SELECT $1, id FROM u RETURNING id, user_id)
			INSERT INTO busy_blocks (tenant_id, artist_user_id, starts_at, ends_at, source, connection_id)
			SELECT $1::uuid, user_id, now(), now() + interval '1 hour', 'google', id FROM c
			UNION ALL SELECT $1::uuid, user_id, now(), now() + interval '1 hour', 'manual', NULL FROM c`, tenant)
		return err
	})
	check := func(when string) {
		t.Helper()
		var google, manual int
		in(func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE source = 'google'), count(*) FILTER (WHERE source = 'manual')
				FROM busy_blocks`).Scan(&google, &manual)
		})
		if google != 0 || manual != 1 {
			t.Errorf("%s: %d blocks from Google and %d by hand, want 0 and 1", when, google, manual)
		}
		var enabled, forced bool
		if err := d.Owner.QueryRow(ctx, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class
			WHERE oid = 'busy_blocks'::regclass`).Scan(&enabled, &forced); err != nil {
			t.Fatal(err)
		}
		if !enabled || !forced {
			t.Errorf("%s: row-level security enabled %t, forced %t; want both", when, enabled, forced)
		}
	}
	if _, err := provider.DownTo(ctx, 24); err != nil {
		t.Fatal(err)
	}
	check("down")
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	check("up again")
}

func TestMigrateCreatesTablesOwnedByAppOwner(t *testing.T) {
	d := testdb.New(t)
	rows, err := d.Owner.Query(context.Background(),
		`select tablename, tableowner from pg_tables
		 where schemaname = 'public' and tablename in ('tenants','users','memberships')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var name, owner string
		if err := rows.Scan(&name, &owner); err != nil {
			t.Fatal(err)
		}
		got[name] = owner
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tenants", "users", "memberships"} {
		if got[name] != "app_owner" {
			t.Errorf("table %s owner = %q, want app_owner", name, got[name])
		}
	}
}

func TestRuntimeRoleIsNotPrivileged(t *testing.T) {
	d := testdb.New(t)
	var super, bypass bool
	err := d.Runtime.QueryRow(context.Background(),
		`select rolsuper, rolbypassrls from pg_roles where rolname = current_user`).Scan(&super, &bypass)
	if err != nil {
		t.Fatal(err)
	}
	if super || bypass {
		t.Fatalf("app_runtime rolsuper=%v rolbypassrls=%v, want false false", super, bypass)
	}
}

// Several parallel testdb.New calls must not collide on cluster-wide role creation.
func TestNewIsSafeInParallel(t *testing.T) {
	for i := 0; i < 6; i++ {
		t.Run("p", func(t *testing.T) {
			t.Parallel()
			d := testdb.New(t)
			var n int
			if err := d.Runtime.QueryRow(context.Background(), `select count(*) from tenants`).Scan(&n); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Undoing the cards of expired requests deletes them, which the older rule would refuse, and
// leaves the reminders.
func TestExpiredCardsDownKeepsReminders(t *testing.T) {
	d, ctx := testdb.New(t), context.Background()
	conn := stdlib.OpenDBFromPool(d.Owner)
	defer conn.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	var tenant string
	if err := d.Owner.QueryRow(ctx, `INSERT INTO tenants (slug, name) VALUES ('alpha', 'alpha') RETURNING id`).Scan(&tenant); err != nil {
		t.Fatal(err)
	}
	// kinds are the studio's rows, after sql with its id when there is one.
	kinds := func(sql string) (out string) {
		t.Helper()
		if err := pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, tenant); err != nil {
				return err
			}
			if sql != "" {
				if _, err := tx.Exec(ctx, sql, tenant); err != nil {
					return err
				}
			}
			return tx.QueryRow(ctx, `SELECT coalesce(string_agg(kind, ' ' ORDER BY kind), '') FROM appointment_reminders`).Scan(&out)
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	both := kinds(`
		WITH u AS (INSERT INTO users (email) VALUES ('a@alpha.test') RETURNING id),
		     a AS (INSERT INTO appointments (tenant_id, artist_user_id, service_name, starts_at, ends_at, status, time_set_at, name, phone_e164)
		           SELECT $1::uuid, id, 'Flash', now(), now() + interval '1 hour', 'expired', now(), 'Bia', '+351911111111' FROM u
		           RETURNING id, starts_at)
		INSERT INTO appointment_reminders (tenant_id, appointment_id, kind, starts_at, state)
		SELECT $1::uuid, id, unnest(ARRAY['h24', 'expired']), starts_at, 'to_send' FROM a`)
	if both != "expired h24" {
		t.Fatalf("the rows are %q", both)
	}
	if _, err := provider.DownTo(ctx, 30); err != nil {
		t.Fatal(err)
	}
	if got := kinds(""); got != "h24" {
		t.Errorf("after the undo the rows are %q, want h24", got)
	}
	var forced bool
	if err := d.Owner.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE oid = 'appointment_reminders'::regclass`).Scan(&forced); err != nil || !forced {
		t.Errorf("row-level security forced %t (%v), want it", forced, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
}
