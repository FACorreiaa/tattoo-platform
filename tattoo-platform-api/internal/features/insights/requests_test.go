package insights_test

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
)

type requestCounts struct{ Received, Answered, Booked int }

type requestsBody struct {
	Months []struct {
		Month string
		requestCounts
	}
	Sources []struct {
		Source string
		requestCounts
	}
	Styles []struct {
		StyleID *uuid.UUID
		Name    string
		requestCounts
	}
	Zones []struct {
		Zone string
		requestCounts
	}
	MedianReplyMinutes *int
	Replies, Waiting   int
}

// request is a stored lead. at is when it arrived and changed when its status last did (at when
// zero); reply, when not zero, is how long the studio took to answer.
type request struct {
	at, changed time.Time
	status      string
	source      string
	style       *uuid.UUID
	zone        string
	reply       time.Duration
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

// tenantExec runs one statement as the system scope of tn on the owner pool.
func (s site) tenantExec(t *testing.T, tn sqlc.Tenant, query string, args ...any) {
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
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func (s site) request(t *testing.T, tn sqlc.Tenant, r request) uuid.UUID {
	t.Helper()
	id := uuid.New()
	var replied *time.Time
	if r.reply != 0 {
		v := r.at.Add(r.reply)
		replied = &v
	}
	if r.changed.IsZero() {
		r.changed = r.at
	}
	s.tenantExec(t, tn, `
		INSERT INTO intakes (tenant_id, id, status, name, phone_e164, locale, source, style_id, idea, view, zone, side,
		                     width_cm, budget_acknowledged, mode, created_at, status_changed_at, replied_at)
		VALUES ($1, $2, $3, 'Rita', '+351910000000', 'pt-PT', nullif($4, ''), $5, 'Uma rosa', 'front', $6, 'left',
		        10, true, 'form', $7, $8, $9)`,
		tn.ID, id, r.status, r.source, r.style, r.zone, r.at, r.changed, replied)
	return id
}

// session gives a lead a session in status, for a client of the studio.
func (s site) session(t *testing.T, tn sqlc.Tenant, lead, client uuid.UUID, status string, starts time.Time) {
	t.Helper()
	var artist uuid.UUID
	if err := s.d.Owner.QueryRow(context.Background(),
		`SELECT user_id FROM memberships WHERE tenant_id = $1 AND role = 'owner'`, tn.ID).Scan(&artist); err != nil {
		t.Fatal(err)
	}
	s.tenantExec(t, tn, `
		INSERT INTO appointments (tenant_id, artist_user_id, client_id, service_name, starts_at, ends_at, status, intake_id)
		VALUES ($1, $2, $3, 'Sessão', $4, $5, $6, $7)`,
		tn.ID, artist, client, starts, starts.Add(time.Hour), status, lead)
}

func (s site) requests(t *testing.T, session string) requestsBody {
	t.Helper()
	return decode[requestsBody](t, s.call(t, http.MethodGet, "/insights/requests", session))
}

// The studio's requests by month, source, style and zone, each counted once where it stands now.
func TestRequestNumbers(t *testing.T) {
	s := newSiteAt(t, func() time.Time { return readNow }) // 2026-12-17 10:00 in Lisbon
	fine, black := s.style(t, s.a, "Fine line"), s.style(t, s.a, "Blackwork")

	// July in UTC, but 00:30 on 1 August in Lisbon.
	s.request(t, s.a, request{at: at("2026-07-31T23:30:00Z"), status: "replied", source: "instagram", style: &fine, zone: "ribs", reply: 30 * time.Minute})
	// Booked before replied_at existed: answered, and in no median.
	s.request(t, s.a, request{at: at("2026-11-03T12:00:00Z"), status: "booked", source: "instagram", style: &fine, zone: "forearm"})
	// Archived with a session: booked if it went on, even when the client then missed it; not when it was called off.
	missed := s.request(t, s.a, request{at: at("2026-11-04T12:00:00Z"), status: "archived", source: "referral", style: &black, zone: "forearm", reply: 2 * time.Hour})
	s.session(t, s.a, missed, s.clientA, "no_show", at("2026-11-20T10:00:00Z"))
	off := s.request(t, s.a, request{at: at("2026-11-05T12:00:00Z"), status: "archived", zone: "thigh", reply: 10 * time.Hour})
	s.session(t, s.a, off, s.clientA, "cancelled", at("2026-11-21T10:00:00Z"))
	// Archived and never answered.
	s.request(t, s.a, request{at: at("2026-11-06T12:00:00Z"), status: "archived", source: "instagram", zone: "forearm"})
	// New: waiting for more than two days, for exactly two, and back from the archive since yesterday.
	s.request(t, s.a, request{at: at("2026-12-15T09:59:59Z"), status: "new", source: "instagram", style: &fine, zone: "forearm"})
	s.request(t, s.a, request{at: at("2026-12-15T10:00:00Z"), status: "new", source: "instagram", style: &fine, zone: "forearm"})
	s.request(t, s.a, request{at: at("2026-12-01T10:00:00Z"), changed: at("2026-12-16T10:00:00Z"), status: "new", source: "event", zone: "ribs"})
	// Before the 12 months: in no month, but still waiting.
	s.request(t, s.a, request{at: at("2025-12-31T23:59:59Z"), status: "new", source: "website", zone: "hand"})
	// Another studio's.
	s.request(t, s.b, request{at: at("2026-12-10T10:00:00Z"), status: "new", source: "website", zone: "hand"})

	got := s.requests(t, s.owner)

	months := map[string]requestCounts{}
	for _, m := range got.Months {
		if m.Received > 0 {
			months[m.Month] = m.requestCounts
		}
	}
	if want := map[string]requestCounts{"2026-08": {1, 1, 0}, "2026-11": {4, 3, 2}, "2026-12": {3, 0, 0}}; !reflect.DeepEqual(months, want) {
		t.Errorf("months = %v, want %v", months, want)
	}
	if n := len(got.Months); n != 12 || got.Months[0].Month != "2026-01" || got.Months[11].Month != "2026-12" {
		t.Errorf("%d months, %v", n, got.Months)
	}

	type row struct {
		name string
		requestCounts
	}
	var sources, styles, zones []row
	for _, r := range got.Sources {
		sources = append(sources, row{r.Source, r.requestCounts})
	}
	for _, r := range got.Styles {
		if (r.StyleID == nil) != (r.Name == "") {
			t.Errorf("style %v is named %q", r.StyleID, r.Name)
		}
		styles = append(styles, row{r.Name, r.requestCounts})
	}
	for _, r := range got.Zones {
		zones = append(zones, row{r.Zone, r.requestCounts})
	}
	for _, tc := range []struct {
		what      string
		got, want []row
	}{
		{"sources", sources, []row{{"instagram", requestCounts{5, 2, 1}}, {"", requestCounts{1, 1, 0}}, {"event", requestCounts{1, 0, 0}}, {"referral", requestCounts{1, 1, 1}}}},
		{"styles", styles, []row{{"Fine line", requestCounts{4, 2, 1}}, {"", requestCounts{3, 1, 0}}, {"Blackwork", requestCounts{1, 1, 1}}}},
		{"zones", zones, []row{{"forearm", requestCounts{5, 2, 2}}, {"ribs", requestCounts{2, 1, 0}}, {"thigh", requestCounts{1, 1, 0}}}},
	} {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s = %v, want %v", tc.what, tc.got, tc.want)
		}
	}

	// 30 minutes, 2 hours and 10 hours.
	if got.Replies != 3 || got.MedianReplyMinutes == nil || *got.MedianReplyMinutes != 120 {
		t.Errorf("median = %v of %d, want 120 of 3", got.MedianReplyMinutes, got.Replies)
	}
	if got.Waiting != 2 {
		t.Errorf("waiting = %d, want 2", got.Waiting)
	}
}

// With an even number of answers the median is between the two in the middle.
func TestRequestMedianOfTwo(t *testing.T) {
	s := newSiteAt(t, func() time.Time { return readNow })
	for _, reply := range []time.Duration{10 * time.Minute, time.Hour} {
		s.request(t, s.a, request{at: at("2026-12-01T10:00:00Z"), status: "replied", zone: "ribs", reply: reply})
	}
	if got := s.requests(t, s.owner); got.MedianReplyMinutes == nil || *got.MedianReplyMinutes != 35 {
		t.Errorf("median = %v, want 35", got.MedianReplyMinutes)
	}
}

// What both pilot studios see first: 12 empty months and empty lists, never null.
func TestRequestNumbersOfAnEmptyStudio(t *testing.T) {
	s := newSiteAt(t, func() time.Time { return readNow })
	rec := s.call(t, http.MethodGet, "/insights/requests", s.owner)
	got := decode[requestsBody](t, rec)
	if len(got.Months) != 12 || got.MedianReplyMinutes != nil || got.Replies != 0 || got.Waiting != 0 {
		t.Errorf("got %+v", got)
	}
	for _, want := range []string{`"sources":[]`, `"styles":[]`, `"zones":[]`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("no %s in %s", want, rec.Body)
		}
	}
}

func TestRequestNumbersAreForStaff(t *testing.T) {
	s := newSite(t)
	const path = "/insights/requests"
	wantError(t, s.call(t, http.MethodGet, path, s.guest), http.StatusForbidden, "forbidden_for_guest")
	wantError(t, s.call(t, http.MethodGet, path, ""), http.StatusUnauthorized, "unauthenticated")
	if rec := s.call(t, http.MethodGet, path, s.artist); rec.Code != http.StatusOK {
		t.Errorf("artist: %d %s", rec.Code, rec.Body)
	}
}
