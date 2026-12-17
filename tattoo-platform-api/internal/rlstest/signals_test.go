package rlstest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// TestClientLinksPrivileges: client_links is global (no RLS) and holds ids only. app_runtime
// may read and insert links and stamp revoked_at, nothing else: a link never moves to
// another client or studio and is never deleted by the API (it goes with its client).
func TestClientLinksPrivileges(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	hash := make([]byte, 32)
	hash[0] = 1
	if _, err := w.d.Runtime.Exec(ctx,
		`INSERT INTO client_links (token_hash, studio_id, client_id) VALUES ($1, $2, $3)`,
		hash, w.tenant, w.client); err != nil {
		t.Fatalf("app_runtime inserting a link: %v", err)
	}
	if _, err := w.d.Runtime.Exec(ctx, `UPDATE client_links SET revoked_at = now() WHERE token_hash = $1`, hash); err != nil {
		t.Fatalf("app_runtime stamping revoked_at: %v", err)
	}
	other := seedTenant(t, w.d, "other-"+strings.ReplaceAll(uuid.NewString(), "-", "")[:8])
	for _, tc := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE client_links SET client_id = $1`, []any{uuid.New()}},
		{`UPDATE client_links SET studio_id = $1`, []any{other}},
		{`UPDATE client_links SET token_hash = $1`, []any{make([]byte, 32)}},
		{`UPDATE client_links SET created_at = now()`, nil},
		{`DELETE FROM client_links`, nil},
	} {
		if _, err := w.d.Runtime.Exec(ctx, tc.sql, tc.args...); !isPermissionDenied(err) {
			t.Errorf("%s: err = %v, want permission denied", tc.sql, err)
		}
	}
	// The link must name a client of its studio.
	_, err := w.d.Runtime.Exec(ctx,
		`INSERT INTO client_links (token_hash, studio_id, client_id) VALUES ($1, $2, $3)`,
		append(make([]byte, 31), 2), other, w.client)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Errorf("a link naming another studio's client: err = %v, want SQLSTATE 23503", err)
	}
	var n int
	if err := w.d.Runtime.QueryRow(ctx, `SELECT count(*) FROM client_links WHERE revoked_at IS NOT NULL`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d revoked links (err %v), want 1", n, err)
	}
}

// TestDeletingClientCascades: deleting a client takes its links, signals and engagement.
func TestDeletingClientCascades(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	hash := make([]byte, 32)
	hash[0] = 9
	if err := w.r.WithTenant(ctx, rls.System(w.tenant), func(q *sqlc.Queries) error {
		if err := q.InsertClientLink(ctx, sqlc.InsertClientLinkParams{TokenHash: hash, StudioID: w.tenant, ClientID: w.client}); err != nil {
			return err
		}
		if _, err := q.InsertSignal(ctx, sqlc.InsertSignalParams{TenantID: w.tenant, ClientID: w.client, Kind: "link_open", Day: time.Now()}); err != nil {
			return err
		}
		return q.UpsertEngagement(ctx, sqlc.UpsertEngagementParams{
			TenantID: w.tenant, ClientID: w.client, Score: 3, Status: "new", ComputedAt: time.Now(),
		})
	}); err != nil {
		t.Fatal(err)
	}
	// inScopeTx always rolls back, so the delete and the counts share one transaction.
	err := inScopeTx(t, w.d.Runtime, rls.System(w.tenant), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM clients WHERE id = $1`, w.client); err != nil {
			return err
		}
		for _, table := range []string{"client_signals", "client_engagement", "client_links"} {
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+ident(table)).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("%d rows left in %s after deleting the client, want 0", n, table)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestSignalDedupe: one signal per client, kind, subject and day. NULLS NOT DISTINCT makes
// that hold when style_id and subject_id are both null.
func TestSignalDedupe(t *testing.T) {
	w := newGuestWriteWorld(t)
	ctx := context.Background()
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var inserted []int64
	if err := w.r.WithTenant(ctx, rls.System(w.tenant), func(q *sqlc.Queries) error {
		for range 2 {
			n, err := q.InsertSignal(ctx, sqlc.InsertSignalParams{TenantID: w.tenant, ClientID: w.client, Kind: "link_open", Day: day})
			if err != nil {
				return err
			}
			inserted = append(inserted, n)
		}
		// Another day is another signal.
		n, err := q.InsertSignal(ctx, sqlc.InsertSignalParams{TenantID: w.tenant, ClientID: w.client, Kind: "link_open", Day: day.AddDate(0, 0, 1)})
		inserted = append(inserted, n)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if want := []int64{1, 0, 1}; inserted[0] != want[0] || inserted[1] != want[1] || inserted[2] != want[2] {
		t.Errorf("rows inserted = %v, want %v", inserted, want)
	}
	if n := countIn(t, w.d.Runtime, rls.System(w.tenant), "client_signals"); n != 2 {
		t.Errorf("%d signals, want 2", n)
	}
}
