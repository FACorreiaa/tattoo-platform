package insights_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// public sends an open request: the slug names the studio, cookie is the tp_c value (none
// when empty) and body is JSON (none when nil).
func (s site) public(t *testing.T, method, path, cookie string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	r := httptest.NewRequestWithContext(context.Background(), method, path, rd)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		r.Header.Set("Cookie", "tp_c="+cookie)
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

// style creates an active style in tn and returns its id.
func (s site) style(t *testing.T, tn sqlc.Tenant, name string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := rls.New(s.d.Owner).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		st, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: tn.ID, Name: name, Position: 1})
		id = st.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// styleIn creates an active value in a new group of target ("post" or "photo") in tn, and
// returns the value and the group.
func (s site) styleIn(t *testing.T, tn sqlc.Tenant, target, name string) (style, group uuid.UUID) {
	t.Helper()
	s.owned(t, tn, func(ctx context.Context, q *sqlc.Queries) error {
		g, err := q.CreateStyleGroup(ctx, sqlc.CreateStyleGroupParams{TenantID: tn.ID, Name: name + " group", Target: target})
		if err != nil {
			return err
		}
		st, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: tn.ID, Name: name, Position: 1, GroupID: &g.ID})
		group, style = g.ID, st.ID
		return err
	})
	return style, group
}

func (s site) archive(t *testing.T, tn sqlc.Tenant, id uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	if err := rls.New(s.d.Owner).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		_, err := q.ArchiveStyle(ctx, sqlc.ArchiveStyleParams{ID: id, Archived: true})
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// count runs a "select count(*)" query as the system scope of tn.
func (s site) count(t *testing.T, tn sqlc.Tenant, query string, args ...any) int {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, tn.ID.String()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// row runs a query returning one text column as the system scope of tn.
func (s site) row(t *testing.T, tn sqlc.Tenant, query string) string {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, tn.ID.String()); err != nil {
		t.Fatal(err)
	}
	var out string
	if err := tx.QueryRow(ctx, query).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (s site) signalRows(t *testing.T, tn sqlc.Tenant, kind string) int {
	t.Helper()
	return s.count(t, tn, `SELECT count(*) FROM client_signals WHERE kind = $1`, kind)
}

// views is the anonymous counter total of tn.
func (s site) views(t *testing.T, tn sqlc.Tenant) int {
	t.Helper()
	return s.count(t, tn, `SELECT coalesce(sum(views), 0) FROM style_view_daily`)
}

func (s site) view(t *testing.T, slug, cookie string, style uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	return s.public(t, http.MethodPost, "/public/studios/"+slug+"/signals", cookie, map[string]any{"kind": "style_view", "styleId": style})
}

func (s site) consent(t *testing.T, slug, cookie string, granted bool) *httptest.ResponseRecorder {
	t.Helper()
	return s.public(t, http.MethodPost, "/public/studios/"+slug+"/visitor/consent", cookie, map[string]any{"granted": granted})
}

func want204(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusNoContent {
		t.Fatalf("got %d %s, want 204", rec.Code, rec.Body)
	}
}

func TestSignalWithoutConsentIsAnonymous(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	st := s.style(t, s.a, "Fine line")
	want204(t, s.view(t, "alpha", raw, st)) // known, never asked
	want204(t, s.view(t, "alpha", "", st))  // no cookie
	if n := s.signalRows(t, s.a, "style_view"); n != 0 {
		t.Errorf("client signals = %d, want 0 without consent", n)
	}
	if n := s.views(t, s.a); n != 2 {
		t.Errorf("anonymous views = %d, want 2", n)
	}
}

func TestSignalWithConsentDedupesPerDay(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	st := s.style(t, s.a, "Fine line")
	want204(t, s.consent(t, "alpha", raw, true))
	for i := 0; i < 3; i++ {
		want204(t, s.view(t, "alpha", raw, st))
	}
	if n := s.signalRows(t, s.a, "style_view"); n != 1 {
		t.Errorf("style_view rows = %d, want 1 for three views in a day", n)
	}
	if n := s.views(t, s.a); n != 0 {
		t.Errorf("anonymous views = %d, want 0 for an attributed visitor", n)
	}
}

func TestSignalDayInStudioTimeZone(t *testing.T) {
	// The clock is UTC, as in production. 03:59 and 04:01 UTC on 1 July are one UTC day but
	// two New York days (UTC-4): 30 June 23:59 and 1 July 00:01. The studio is not in
	// Lisbon, so the Lisbon fallback would give one day (04:59 and 05:01 on 1 July).
	clock := time.Date(2026, 7, 1, 3, 59, 0, 0, time.UTC)
	s := newSiteAt(t, func() time.Time { return clock })
	if _, err := s.d.Owner.Exec(context.Background(), `UPDATE tenants SET time_zone = 'America/New_York' WHERE id = $1`, s.a.ID); err != nil {
		t.Fatal(err)
	}
	raw := s.mint(t, s.clientA)
	st := s.style(t, s.a, "Fine line")
	want204(t, s.consent(t, "alpha", raw, true))
	want204(t, s.view(t, "alpha", raw, st))
	clock = time.Date(2026, 7, 1, 4, 1, 0, 0, time.UTC)
	want204(t, s.view(t, "alpha", raw, st))
	if n := s.signalRows(t, s.a, "style_view"); n != 2 {
		t.Errorf("style_view rows = %d, want 2 (two studio days)", n)
	}
	days := s.row(t, s.a, `SELECT string_agg(day::text, ',' ORDER BY day) FROM client_signals WHERE kind = 'style_view'`)
	if days != "2026-06-30,2026-07-01" {
		t.Errorf("style_view days = %q, want the two New York dates 2026-06-30,2026-07-01", days)
	}
}

func TestWithdrawStopsAttribution(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	st := s.style(t, s.a, "Fine line")
	want204(t, s.consent(t, "alpha", raw, true))
	want204(t, s.view(t, "alpha", raw, st))
	want204(t, s.consent(t, "alpha", raw, false))
	want204(t, s.view(t, "alpha", raw, st))
	if n := s.signalRows(t, s.a, "style_view"); n != 1 {
		t.Errorf("style_view rows = %d, want the one from before the withdrawal", n)
	}
	if n := s.views(t, s.a); n != 1 {
		t.Errorf("anonymous views = %d, want 1 after the withdrawal", n)
	}
	// Withdrawing again, and withdrawing when never asked, still writes a withdrawn row.
	want204(t, s.consent(t, "alpha", raw, false))
	if n := s.count(t, s.a, `SELECT count(*) FROM consents WHERE channel = 'insights' AND status = 'withdrawn'`); n != 2 {
		t.Errorf("withdrawn rows = %d, want 2", n)
	}
}

func TestSignalRateLimitDrops(t *testing.T) {
	s := newSite(t)
	st := s.style(t, s.a, "Fine line")
	for i := 0; i < 121; i++ {
		want204(t, s.view(t, "alpha", "", st))
	}
	if n := s.views(t, s.a); n != 120 {
		t.Errorf("anonymous views = %d, want 120 (the 121st is dropped)", n)
	}
}

func TestSignalDropped(t *testing.T) {
	s := newSite(t)
	st := s.style(t, s.a, "Fine line")
	other := s.style(t, s.b, "Blackwork")
	gone := s.style(t, s.a, "Old")
	s.archive(t, s.a, gone)
	want204(t, s.view(t, "alpha", "", uuid.New()))                                                                     // unknown style
	want204(t, s.view(t, "alpha", "", gone))                                                                           // archived
	want204(t, s.view(t, "alpha", "", other))                                                                          // another studio's style
	want204(t, s.view(t, "nowhere", "", st))                                                                           // unknown studio
	want204(t, s.public(t, http.MethodPost, "/public/studios/alpha/signals", "", map[string]any{"kind": "poll_vote"})) // unknown kind
	if n := s.views(t, s.a) + s.views(t, s.b); n != 0 {
		t.Errorf("views = %d, want every one dropped", n)
	}
}

// A Tipo value is not a style: a tap on one records nothing, and neither does a value of
// an archived group.
func TestTipoIsNotAStyle(t *testing.T) {
	s := newSite(t)
	tipo, _ := s.styleIn(t, s.a, "photo", "Cicatrizada")
	inGone, group := s.styleIn(t, s.a, "post", "Tinta")
	s.owned(t, s.a, func(ctx context.Context, q *sqlc.Queries) error {
		_, err := q.ArchiveStyleGroup(ctx, sqlc.ArchiveStyleGroupParams{ID: group, Archived: true})
		return err
	})
	live := s.style(t, s.a, "Fine line")
	want204(t, s.view(t, "alpha", "", tipo))
	want204(t, s.view(t, "alpha", "", inGone))
	if n := s.views(t, s.a); n != 0 {
		t.Errorf("views after a Tipo tap and an archived group's value = %d, want 0", n)
	}
	want204(t, s.view(t, "alpha", "", live))
	if n := s.views(t, s.a); n != 1 {
		t.Errorf("views after an ungrouped value's tap = %d, want 1", n)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM style_view_daily WHERE style_id IN ($1, $2)`, tipo, inGone); n != 0 {
		t.Errorf("style_view_daily rows for them = %d, want 0", n)
	}
}
