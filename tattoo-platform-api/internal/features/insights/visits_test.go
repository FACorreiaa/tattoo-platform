package insights_test

import (
	"net/http"
	"testing"
	"time"
)

var visitKinds = []string{"studio_page", "intake_open", "booking_open"}

// Opening a public page moves that page's counter for the studio's day, and nothing else: it is
// no client's signal, not even with a personal link and consent.
func TestVisitsAreCounted(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	s := newSiteAt(t, func() time.Time { return now })
	raw := s.mint(t, s.clientA)
	want204(t, s.consent(t, "alpha", raw, true))
	before := s.count(t, s.a, `SELECT count(*) FROM client_signals`) // the grant's own open

	visit := func(kind, cookie string) {
		t.Helper()
		want204(t, s.public(t, http.MethodPost, "/public/studios/alpha/signals", cookie, map[string]any{"kind": kind}))
	}
	for _, kind := range visitKinds {
		visit(kind, "")
	}
	visit("studio_page", "")
	visit("studio_page", raw)
	now = now.AddDate(0, 0, 1)
	visit("studio_page", "")

	for _, tc := range []struct {
		kind, day string
		want      int
	}{
		{"studio_page", "2026-12-23", 3}, {"intake_open", "2026-12-23", 1}, {"booking_open", "2026-12-23", 1}, {"studio_page", "2026-12-24", 1},
	} {
		if n := s.count(t, s.a, `SELECT coalesce(sum(visits), 0) FROM studio_visit_daily WHERE kind = $1 AND day = $2::date`, tc.kind, tc.day); n != tc.want {
			t.Errorf("%s on %s = %d, want %d", tc.kind, tc.day, n, tc.want)
		}
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM client_signals`); n != before {
		t.Errorf("client_signals = %d, want still %d", n, before)
	}
	if n := s.count(t, s.b, `SELECT count(*) FROM studio_visit_daily`); n != 0 {
		t.Errorf("bravo has %d counters, want none", n)
	}
}

// What is no visit is dropped without a word: an unknown studio, an unknown page, and somebody
// signed in to the console.
func TestVisitsDropped(t *testing.T) {
	s := newSite(t)
	const path = "/public/studios/alpha/signals"
	total := func() int { return s.count(t, s.a, `SELECT coalesce(sum(visits), 0) FROM studio_visit_daily`) }

	want204(t, s.public(t, http.MethodPost, "/public/studios/nowhere/signals", "", map[string]any{"kind": "studio_page"}))
	want204(t, s.public(t, http.MethodPost, path, "", map[string]any{"kind": "studio_pages"}))
	for _, session := range []string{s.owner, s.artist, s.guest} {
		for _, kind := range visitKinds {
			want204(t, s.signedIn(t, http.MethodPost, path, session, "", map[string]any{"kind": kind}))
		}
	}
	if n := total(); n != 0 {
		t.Fatalf("%d visits counted, want none", n)
	}
}

// A visit spends the same allowance as the other signals: the 121st of a minute is dropped.
func TestVisitRateLimitDrops(t *testing.T) {
	now := time.Now()
	s := newSiteAt(t, func() time.Time { return now })
	for range 121 {
		want204(t, s.public(t, http.MethodPost, "/public/studios/alpha/signals", "", map[string]any{"kind": "studio_page"}))
	}
	if n := s.count(t, s.a, `SELECT coalesce(sum(visits), 0) FROM studio_visit_daily`); n != 120 {
		t.Errorf("%d visits counted, want 120", n)
	}
}
