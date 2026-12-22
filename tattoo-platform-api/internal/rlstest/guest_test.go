package rlstest

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// TestGuestStance proves each fixture's stance against the database, as app_runtime. A
// guest is a member of the studio with role guest, so tenant isolation alone would show
// them every row; only the restrictive <table>_guest policy stands in the way.
//
// Every "sees 0" below follows a staff scope that sees the same rows, so zero means
// filtered, not empty.
func TestGuestStance(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)

	for _, f := range fixtures {
		t.Run(f.table, func(t *testing.T) {
			a, _ := seedTenantPair(t, d)
			g := seedGuest(t, d, a)
			guest := rls.Scope{TenantID: a, UserID: g, Role: rls.RoleGuest}
			inactive := rls.Scope{TenantID: a, UserID: g, Role: rls.RoleGuestInactive}

			// A onePerTenant table has one row however often it is written: the second
			// insert updates the first.
			want := int64(2)
			if f.onePerTenant {
				want = 1
			}
			unassigned := insertIn(t, r, rls.System(a), f, uuid.Nil)
			assigned := insertIn(t, r, rls.System(a), f, g)
			if n := countIn(t, d.Runtime, rls.System(a), f.table); n != want {
				t.Fatalf("system sees %d rows of %s after inserting two, want %d", n, f.table, want)
			}

			// (a) An unassigned row is invisible to a guest (except in a read table, where
			// they see every row), and a guest cannot write one.
			if ids := idsIn(t, d, guest, f); f.stance != read && slices.Contains(ids, unassigned) {
				t.Errorf("guest sees the unassigned row of %s", f.table)
			}
			err := r.WithTenant(ctx, guest, func(q *sqlc.Queries) error {
				_, err := f.insert(ctx, q, a, uuid.Nil)
				return err
			})
			if !isRLSViolation(err) {
				t.Errorf("guest inserting an unassigned row into %s: err = %v, want a row-level security violation", f.table, err)
			}

			switch f.stance {
			case scoped:
				// (b) The row assigned to the guest, and only that row.
				if ids := idsIn(t, d, guest, f); len(ids) != 1 || ids[0] != assigned {
					t.Errorf("guest sees %v of %s, want only the row assigned to them (%s)", ids, f.table, assigned)
				}
			case denied:
				// (c) Not even a row assigned to the guest.
				if n := countIn(t, d.Runtime, guest, f.table); n != 0 {
					t.Errorf("guest sees %d rows of denied table %s, want 0", n, f.table)
				}
			case read:
				// (c') Every row, and no write: the insert above was refused by WITH CHECK,
				// an update of a row they see is too, and DELETE is not granted at all.
				if ids := idsIn(t, d, guest, f); len(ids) != 2 || !slices.Contains(ids, unassigned) || !slices.Contains(ids, assigned) {
					t.Errorf("guest sees %v of read table %s, want both rows (%s, %s)", ids, f.table, unassigned, assigned)
				}
				err := inScopeTx(t, d.Runtime, guest, func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, "UPDATE "+ident(f.table)+" SET name = name")
					return err
				})
				if !isRLSViolation(err) {
					t.Errorf("guest updating read table %s: err = %v, want a row-level security violation", f.table, err)
				}
				err = inScopeTx(t, d.Runtime, guest, func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, "DELETE FROM "+ident(f.table))
					return err
				})
				if !isPermissionDenied(err) {
					t.Errorf("guest deleting from read table %s: err = %v, want permission denied", f.table, err)
				}
			default:
				t.Fatalf("fixture for %s has stance %q", f.table, f.stance)
			}

			// (d) A guest outside their access window sees nothing, except their own spots.
			if f.table == guestSpotsTable {
				if ids := idsIn(t, d, inactive, f); len(ids) != 1 || ids[0] != assigned {
					t.Errorf("inactive guest sees %v of %s, want only their own row (%s)", ids, f.table, assigned)
				}
			} else if n := countIn(t, d.Runtime, inactive, f.table); n != 0 {
				t.Errorf("inactive guest sees %d rows of %s, want 0", n, f.table)
			}

			// (e) A transaction that sets only the tenant has no role, and sees nothing.
			if n := countTenantOnly(t, d, a, f.table); n != 0 {
				t.Errorf("a transaction with only app.tenant_id set sees %d rows of %s, want 0", n, f.table)
			}

			// (f) Every staff role sees every row.
			for _, role := range []rls.Role{rls.RoleOwner, rls.RoleArtist, rls.RoleAssistant, rls.RoleSystem} {
				s := rls.Scope{TenantID: a, UserID: uuid.New(), Role: role}
				if role == rls.RoleSystem {
					s = rls.System(a)
				}
				if n := countIn(t, d.Runtime, s, f.table); n != want {
					t.Errorf("%s sees %d rows of %s, want %d", role, n, f.table, want)
				}
			}
		})
	}
}

// seedGuest creates a user with a guest membership of tenantID, through the owner pool:
// users and memberships are global tables.
func seedGuest(t *testing.T, d testdb.DB, tenantID uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(d.Owner)
	u, err := q.CreateUser(ctx, sqlc.CreateUserParams{Email: "guest-" + uuid.NewString() + "@example.test"})
	if err != nil {
		t.Fatalf("create guest user: %v", err)
	}
	if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: u.ID, TenantID: tenantID, Role: "guest"}); err != nil {
		t.Fatalf("create guest membership: %v", err)
	}
	return u.ID
}

// idsIn lists the ids (f.idCol) of the rows of f's table that scope s can see, on the
// runtime pool.
func idsIn(t *testing.T, d testdb.DB, s rls.Scope, f fixture) []uuid.UUID {
	t.Helper()
	table := f.table
	var ids []uuid.UUID
	if err := inScopeTx(t, d.Runtime, s, func(tx pgx.Tx) error {
		col := pgx.Identifier{f.idCol()}.Sanitize()
		rows, err := tx.Query(context.Background(), "SELECT "+col+" FROM "+ident(table)+" ORDER BY "+col)
		if err != nil {
			return err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	}); err != nil {
		t.Fatalf("list ids of %s as %s: %v", table, s.Role, err)
	}
	return ids
}

// countTenantOnly counts the rows of table in a raw transaction on the runtime pool that
// sets app.tenant_id and nothing else, as code that bypassed rls.WithTenant would.
func countTenantOnly(t *testing.T, d testdb.DB, tenantID uuid.UUID, table string) int64 {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Runtime.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID.String()); err != nil {
		t.Fatalf("set tenant: %v", err)
	}
	var n int64
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+ident(table)).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}
