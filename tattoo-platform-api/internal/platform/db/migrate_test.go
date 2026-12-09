package db_test

import (
	"context"
	"testing"

	"tt-platform-api/internal/platform/testdb"
)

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
