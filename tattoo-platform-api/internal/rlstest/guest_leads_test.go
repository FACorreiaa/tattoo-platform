package rlstest

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// TestGuestLeadWrites: a guest moves the lead that is theirs between statuses, and that is all they
// write of it. Its images they see and leave as they are, and they can add none: the row would open
// any image of the studio to them.
func TestGuestLeadWrites(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	a, _ := seedTenantPair(t, d)
	g := seedGuest(t, d, a)
	guest := rls.Scope{TenantID: a, UserID: g, Role: rls.RoleGuest}

	var lead, image, theirLead, theirImage, staffImage, ownImage uuid.UUID
	err := rls.New(d.Runtime).WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
		withImage := func(artist uuid.UUID) (lead, image uuid.UUID, err error) {
			if lead, err = fixtureIntake(ctx, q, a, artist); err != nil {
				return lead, image, err
			}
			m, err := q.CreateIntakeMedia(ctx, sqlc.CreateIntakeMediaParams{
				TenantID: a, Kind: "reference", ContentType: "image/jpeg", Bytes: 1, IntakeSessionID: uuid.New(),
			})
			if err != nil {
				return lead, image, err
			}
			return lead, m.ID, q.AddIntakeAsset(ctx, sqlc.AddIntakeAssetParams{TenantID: a, IntakeID: lead, MediaID: m.ID, Kind: "reference"})
		}
		var err error
		if lead, image, err = withImage(g); err != nil {
			return err
		}
		if theirLead, theirImage, err = withImage(uuid.Nil); err != nil {
			return err
		}
		staff, err := userOrStranger(ctx, q, uuid.Nil)
		if err != nil {
			return err
		}
		if staffImage, err = fixtureMedia(ctx, q, a, staff); err != nil {
			return err
		}
		ownImage, err = fixtureMedia(ctx, q, a, g)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, sql string
		args      []any
		allowed   bool
	}{
		{"answering it", `UPDATE intakes SET status = 'replied', status_changed_at = now(), updated_at = now(), replied_at = now() WHERE id = $1`, []any{lead}, true},
		{"rewriting it", `UPDATE intakes SET idea = 'x' WHERE id = $1`, []any{lead}, false},
		{"giving it a client", `UPDATE intakes SET client_id = gen_random_uuid() WHERE id = $1`, []any{lead}, false},
		{"giving it to nobody", `UPDATE intakes SET artist_user_id = NULL WHERE id = $1`, []any{lead}, false},
		{"erasing it", `DELETE FROM intakes WHERE id = $1`, []any{lead}, false},
		{"a lead of their own", `INSERT INTO intakes (tenant_id, artist_user_id, name, instagram_handle, locale, idea, view, zone, side, width_cm, budget_acknowledged, mode)
			VALUES ($1, $2, 'x', 'x', 'en', 'x', 'front', 'forearm', 'left', 10, false, 'form')`, []any{a, g}, false},
		{"adding a staff image to it", `INSERT INTO intake_assets (tenant_id, intake_id, media_id, kind, position) VALUES ($1, $2, $3, 'reference', 1)`, []any{a, lead, staffImage}, false},
		{"changing its image", `UPDATE media SET updated_at = now() WHERE id = $1`, []any{image}, false},
		{"deleting its image", `DELETE FROM media WHERE id = $1`, []any{image}, false},
		{"taking its image", `UPDATE media SET created_by = $2, kind = 'post', intake_session_id = NULL WHERE id = $1`, []any{image, g}, false},
		{"changing their own upload", `UPDATE media SET updated_at = now() WHERE id = $1`, []any{ownImage}, true},
		{"deleting their own upload", `DELETE FROM media WHERE id = $1`, []any{ownImage}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var rows int64
			err := inScopeTx(t, d.Runtime, guest, func(tx pgx.Tx) error {
				tag, err := tx.Exec(ctx, c.sql, c.args...)
				rows = tag.RowsAffected()
				return err
			})
			if c.allowed && (err != nil || rows != 1) {
				t.Errorf("err = %v, %d rows, want one row written", err, rows)
			}
			var pgErr *pgconn.PgError
			if !c.allowed && (!errors.As(err, &pgErr) || pgErr.Code != "42501") {
				t.Errorf("err = %v, %d rows, want 42501", err, rows)
			}
		})
	}

	sees := func(s rls.Scope, table string, id uuid.UUID) bool {
		var n int
		err := inScopeTx(t, d.Runtime, s, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT count(*) FROM "+ident(table)+" WHERE id = $1", id).Scan(&n)
		})
		if err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	inactive := rls.Scope{TenantID: a, UserID: g, Role: rls.RoleGuestInactive}
	for _, c := range []struct {
		name, table string
		id          uuid.UUID
		guest       bool
	}{
		{"their lead", "intakes", lead, true},
		{"its image", "media", image, true},
		{"their upload", "media", ownImage, true},
		{"the studio's lead", "intakes", theirLead, false},
		{"the image of the studio's lead", "media", theirImage, false},
		{"a staff image", "media", staffImage, false},
	} {
		if !sees(rls.System(a), c.table, c.id) {
			t.Fatalf("%s is not there", c.name)
		}
		if got := sees(guest, c.table, c.id); got != c.guest {
			t.Errorf("the guest sees %s: %v, want %v", c.name, got, c.guest)
		}
		if sees(inactive, c.table, c.id) {
			t.Errorf("an inactive guest sees %s", c.name)
		}
	}
}
