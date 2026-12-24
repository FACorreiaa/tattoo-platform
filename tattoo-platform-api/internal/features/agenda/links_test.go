package agenda

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
	"tt-platform-api/internal/platform/token"
)

// TestLinkResolve: a private link opens its session until 30 days after its end. Every
// other token is the same ErrAppointmentNotFound, so an answer says nothing about which.
func TestLinkResolve(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	runner, now := rls.New(d.Runtime), at(9)
	s := NewService(runner, func() time.Time { return now }, nil, nil, nil, nil, nil, Config{})
	tenant, other, artist := newTenant(t, d, "studio-a"), newTenant(t, d, "studio-b"), newUser(t, d, "artist")
	first := session{tenant: tenant, artist: artist, status: "requested", from: at(10), to: at(11)}.mustInsert(t, d)
	second := session{tenant: tenant, artist: artist, status: "cancelled", from: at(10), to: at(11)}.mustInsert(t, d)

	mint := func(id uuid.UUID) string {
		var raw string
		if err := runner.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
			var hash []byte
			var err error
			raw, hash, err = s.MintLinkIn(ctx, q, tenant, id)
			if err == nil && !bytes.Equal(hash, token.Hash(raw)) {
				t.Error("the hash returned is not the token's")
			}
			return err
		}); err != nil {
			t.Fatalf("mint: %v", err)
		}
		return raw
	}
	// resolve is the session raw opens at the studio tenantID.
	resolve := func(tenantID uuid.UUID, raw string) (uuid.UUID, error) {
		var id uuid.UUID
		err := runner.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
			row, err := s.resolveLinkIn(ctx, q, raw)
			id = row.ID
			return err
		})
		return id, err
	}

	raw, again, theirs := mint(first), mint(first), mint(second)
	for _, c := range []struct {
		raw  string
		want uuid.UUID
	}{{raw, first}, {again, first}, {theirs, second}} {
		if id, err := resolve(tenant, c.raw); err != nil || id != c.want {
			t.Errorf("resolve = %s, %v; want %s", id, err, c.want)
		}
	}
	if n := count(t, d, rls.System(tenant), `SELECT count(*) FROM appointment_links WHERE token_hash = $1`, token.Hash(raw)); n != 1 {
		t.Errorf("%d rows hold the token's hash, want 1", n)
	}

	unknown, _ := token.New()
	refused := func(name string, tenantID uuid.UUID, raw string) {
		t.Helper()
		if id, err := resolve(tenantID, raw); !errors.Is(err, ErrAppointmentNotFound) || id != uuid.Nil {
			t.Errorf("%s: %s, %v; want ErrAppointmentNotFound", name, id, err)
		}
	}
	refused("another studio's slug", other, raw)
	refused("unknown", tenant, unknown)
	for _, bad := range []string{"", "x", raw + "A", raw[:42] + "!", "%00", "\x00"} {
		refused("malformed", tenant, bad)
	}

	now = at(11).AddDate(0, 0, 30).Add(-time.Second)
	if id, err := resolve(tenant, raw); err != nil || id != first {
		t.Errorf("a second before 30 days after the end: %s, %v; want %s", id, err, first)
	}
	now = at(11).AddDate(0, 0, 30)
	refused("30 days after the end", tenant, raw)
	now = at(11).AddDate(0, 0, 31)
	refused("31 days after the end", tenant, raw)

	// The session is moved to a day later: the link lives 30 days from the new end.
	if _, err := exec(t, d, rls.System(tenant), `UPDATE appointments SET starts_at = $2, ends_at = $3 WHERE id = $1`,
		first, at(10).AddDate(0, 0, 1), at(11).AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	now = at(11).AddDate(0, 0, 31).Add(-time.Second)
	if id, err := resolve(tenant, raw); err != nil || id != first {
		t.Errorf("a second before 30 days after the new end: %s, %v; want %s", id, err, first)
	}
	now = at(11).AddDate(0, 0, 31)
	refused("30 days after the new end", tenant, raw)
}
