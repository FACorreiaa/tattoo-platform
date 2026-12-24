package main

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// now is a Wednesday. The studios are in São Paulo, three hours behind UTC, so their week starts
// at 03:00 UTC on Monday.
var now = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

type studio struct {
	id, owner, client uuid.UUID
}

// newStudio makes a studio with an owner, owner@<slug>.test, and one client.
func newStudio(t *testing.T, d testdb.DB, slug string) studio {
	t.Helper()
	ctx := context.Background()
	var s studio
	err := d.Owner.QueryRow(ctx, `INSERT INTO tenants (slug, name, time_zone) VALUES ($1, 'Casa '||$1, 'America/Sao_Paulo') RETURNING id`, slug).Scan(&s.id)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Owner.QueryRow(ctx, `INSERT INTO users (email) VALUES ($1) RETURNING id`, "owner@"+slug+".test").Scan(&s.owner); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, `INSERT INTO memberships (user_id, tenant_id, role) VALUES ($1, $2, 'owner')`, s.owner, s.id); err != nil {
		t.Fatal(err)
	}
	s.exec(t, d, `INSERT INTO clients (tenant_id, name, email) VALUES ($1, 'Segredo', 'segredo@x.test')`, s.id)
	s.query(t, d, &s.client, `SELECT id FROM clients`)
	return s
}

// tx runs fn as the system scope of the studio.
func (s studio) tx(t *testing.T, d testdb.DB, fn func(tx pgx.Tx) error) {
	t.Helper()
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, d.Owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, s.id.String()); err != nil {
			return err
		}
		return fn(tx)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (s studio) exec(t *testing.T, d testdb.DB, sql string, args ...any) {
	t.Helper()
	s.tx(t, d, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), sql, args...)
		return err
	})
}

func (s studio) query(t *testing.T, d testdb.DB, dst any, sql string, args ...any) {
	t.Helper()
	s.tx(t, d, func(tx pgx.Tx) error { return tx.QueryRow(context.Background(), sql, args...).Scan(dst) })
}

func (s studio) post(t *testing.T, d testdb.DB, state, at string) {
	t.Helper()
	s.exec(t, d, `INSERT INTO posts (tenant_id, artist_user_id, state, published_at) VALUES ($1, $2, $3, $4)`, s.id, s.owner, state, at)
}

func (s studio) request(t *testing.T, d testdb.DB, status, at string) {
	t.Helper()
	s.exec(t, d, `INSERT INTO intakes (tenant_id, status, name, phone_e164, locale, idea, view, zone, side, width_cm, budget_acknowledged, mode, created_at)
		VALUES ($1, $2, 'Segredo', '+351912345398', 'pt-PT', 'Uma rosa', 'front', 'forearm', 'left', 10, true, 'form', $3)`, s.id, status, at)
}

// session is an hour long; made is when it was put in the agenda, confirmed.
func (s studio) session(t *testing.T, d testdb.DB, status, made, starts string) {
	t.Helper()
	s.exec(t, d, `INSERT INTO appointments (tenant_id, artist_user_id, client_id, service_name, starts_at, ends_at, status, created_at, confirmed_at)
		VALUES ($1, $2, $3, 'Fineline', $5::timestamptz, $5::timestamptz + interval '1 hour', $4, $6, $6)`, s.id, s.owner, s.client, status, starts, made)
}

// asked is an hour-long session a visitor asked for on the booking page.
func (s studio) asked(t *testing.T, d testdb.DB, status, requested, starts string) {
	t.Helper()
	s.exec(t, d, `INSERT INTO appointments (tenant_id, artist_user_id, name, phone_e164, service_name, starts_at, ends_at, status, requested_at, expires_at)
		VALUES ($1, $2, 'Segredo', '+351912345398', 'Fineline', $5::timestamptz, $5::timestamptz + interval '1 hour', $3::text, $4::timestamptz,
		CASE WHEN $3::text = 'requested' THEN $4::timestamptz + interval '2 days' END)`, s.id, s.owner, status, requested, starts)
}

func (s studio) visits(t *testing.T, d testdb.DB, kind, day string, n int) {
	t.Helper()
	s.exec(t, d, `INSERT INTO studio_visit_daily (tenant_id, day, kind, visits) VALUES ($1, $2, $3, $4)`, s.id, day, kind, n)
}

func (s studio) used(t *testing.T, d testdb.DB, user uuid.UUID, days ...string) {
	t.Helper()
	for _, day := range days {
		s.exec(t, d, `INSERT INTO console_days (tenant_id, user_id, day) VALUES ($1, $2, $3)`, s.id, user, day)
	}
}

func (s studio) consent(t *testing.T, d testdb.DB, status, at string) {
	t.Helper()
	s.exec(t, d, `INSERT INTO consents (tenant_id, client_id, channel, status, proof, wording_version, created_at)
		VALUES ($1, $2, 'insights', $3, 'teste', 'insights-v1', $4)`, s.id, s.client, status, at)
}

func (s studio) link(t *testing.T, d testdb.DB, hash byte, revoked bool) {
	t.Helper()
	_, err := d.Owner.Exec(context.Background(), `INSERT INTO client_links (token_hash, studio_id, client_id, revoked_at)
		VALUES ($1, $2, $3, CASE WHEN $4 THEN now() END)`, bytes.Repeat([]byte{hash}, 32), s.id, s.client, revoked)
	if err != nil {
		t.Fatal(err)
	}
}

func signIn(t *testing.T, d testdb.DB, user uuid.UUID, hash byte, seen time.Time) {
	t.Helper()
	_, err := d.Owner.Exec(context.Background(), `INSERT INTO sessions (token_hash, user_id, expires_at, last_seen_at)
		VALUES ($1, $2, now() + interval '30 days', $3)`, bytes.Repeat([]byte{hash}, 32), user, seen)
	if err != nil {
		t.Fatal(err)
	}
}

// Everything here is read on the runtime pool: a production pod holds no other credentials.
func TestCollect(t *testing.T) {
	d := testdb.New(t)
	a, b := newStudio(t, d, "alpha"), newStudio(t, d, "bravo")

	a.post(t, d, "published", "2026-12-21T02:59:00Z") // still Sunday there: the week before
	a.post(t, d, "published", "2026-12-21T03:00:00Z")
	a.post(t, d, "unpublished", "2026-12-22T12:00:00Z")
	a.request(t, d, "new", "2026-12-22T12:00:00Z")
	a.request(t, d, "replied", "2026-12-22T12:00:00Z")
	a.request(t, d, "booked", "2026-12-16T12:00:00Z")
	a.request(t, d, "archived", "2026-12-16T12:00:00Z")
	a.request(t, d, "new", "2026-12-07T02:00:00Z") // the week before the two shown
	a.session(t, d, "completed", "2026-12-15T12:00:00Z", "2026-12-22T12:00:00Z")
	a.session(t, d, "no_show", "2026-12-15T12:00:00Z", "2026-12-22T15:00:00Z")
	a.session(t, d, "cancelled", "2026-12-15T12:00:00Z", "2026-12-22T18:00:00Z")
	a.session(t, d, "confirmed", "2026-12-22T12:00:00Z", "2027-01-10T12:00:00Z")
	a.session(t, d, "confirmed", "2026-12-01T12:00:00Z", "2026-12-22T10:00:00Z") // over, and nobody said how it went
	a.session(t, d, "confirmed", "2026-12-01T12:00:00Z", "2026-12-23T11:30:00Z") // still going on
	// Asked for online two weeks ago and called off before anybody confirmed it: never a session.
	a.session(t, d, "cancelled", "2026-12-08T12:00:00Z", "2026-12-23T18:00:00Z")
	a.exec(t, d, `UPDATE appointments SET confirmed_at = NULL WHERE starts_at = '2026-12-23T18:00:00Z'`)
	// Asked for two weeks ago and confirmed this week: made this week.
	a.session(t, d, "confirmed", "2026-12-08T12:00:00Z", "2027-01-11T12:00:00Z")
	a.exec(t, d, `UPDATE appointments SET confirmed_at = '2026-12-22T12:00:00Z' WHERE starts_at = '2027-01-11T12:00:00Z'`)
	// Booked, done and tidied away: still a booking. The same with a session called off is not.
	a.request(t, d, "archived", "2026-12-15T12:00:00Z")
	a.request(t, d, "archived", "2026-12-15T13:00:00Z")
	for at, status := range map[string]string{"2026-12-15T12:00:00Z": "completed", "2026-12-15T13:00:00Z": "cancelled"} {
		a.session(t, d, status, "2026-12-01T12:00:00Z", at)
		a.exec(t, d, `UPDATE appointments SET intake_id = (SELECT id FROM intakes WHERE created_at = $1::timestamptz) WHERE starts_at = $1::timestamptz`, at)
	}
	a.consent(t, d, "withdrawn", "2026-12-01T12:00:00Z")
	a.consent(t, d, "granted", "2026-12-02T12:00:00Z")
	a.link(t, d, 1, true)
	a.link(t, d, 2, false)
	a.link(t, d, 3, false) // the same client's second
	b.consent(t, d, "granted", "2026-12-01T12:00:00Z")
	b.consent(t, d, "withdrawn", "2026-12-02T12:00:00Z")
	b.link(t, d, 4, true)

	got, err := collect(context.Background(), rls.New(d.Runtime), options{Weeks: 2}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Slug != "alpha" || got[1].Slug != "bravo" {
		t.Fatalf("got %d studios, want alpha and bravo", len(got))
	}
	day := func(n int) time.Time { return time.Date(2026, 12, n, 0, 0, 0, 0, time.UTC) }
	want := []sqlc.PilotWeeksRow{
		{Monday: day(14), PostsPublished: 1, Received: 4, Booked: 2, Archived: 2, SessionsBooked: 2, Done: 1, Cancelled: 1},
		{Monday: day(21), PostsPublished: 1, Received: 2, Replied: 1, SessionsBooked: 2, Done: 1, Missed: 1, Cancelled: 1, NotClosed: 1},
	}
	if !slices.Equal(got[0].Weeks, want) {
		t.Errorf("alpha's weeks =\n%+v\nwant\n%+v", got[0].Weeks, want)
	}
	if !slices.Equal(got[1].Weeks, []sqlc.PilotWeeksRow{{Monday: day(14)}, {Monday: day(21)}}) {
		t.Errorf("bravo's weeks = %+v, want none of alpha's", got[1].Weeks)
	}
	if r := got[0]; r.Totals != (sqlc.PilotTotalsRow{Posts: 2, Clients: 1, InsightsGranted: 1}) || r.WithLink != 1 {
		t.Errorf("alpha today = %+v, %d with a link", r.Totals, r.WithLink)
	}
	if r := got[1]; r.Totals != (sqlc.PilotTotalsRow{Clients: 1}) || r.WithLink != 0 {
		t.Errorf("bravo today = %+v, %d with a link", r.Totals, r.WithLink)
	}
}

// The team's own studio and accounts are left out, and nobody else.
func TestCollectExceptions(t *testing.T) {
	d := testdb.New(t)
	a, b := newStudio(t, d, "alpha"), newStudio(t, d, "bravo")
	ctx := context.Background()
	if _, err := d.Owner.Exec(ctx, `INSERT INTO memberships (user_id, tenant_id, role) VALUES ($1, $2, 'artist')`, b.owner, a.id); err != nil {
		t.Fatal(err)
	}
	signIn(t, d, a.owner, 1, now.AddDate(0, 0, -9))
	signIn(t, d, a.owner, 2, now.AddDate(0, 0, -2)) // on another device
	signIn(t, d, b.owner, 3, now)
	r := rls.New(d.Runtime)

	got, err := collect(ctx, r, options{Weeks: 1}, now)
	if err != nil {
		t.Fatal(err)
	}
	if s := staff(got[0]); s != "artist 2026-12-23, owner 2026-12-21" {
		t.Errorf("staff = %q", s)
	}
	got, err = collect(ctx, r, options{Weeks: 1, ExceptStudios: []string{"bravo"}, ExceptUsers: []string{"Owner@Bravo.Test"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Slug != "alpha" || staff(got[0]) != "owner 2026-12-21" {
		t.Errorf("got %d studios, the first with %q, want alpha with its owner alone", len(got), staff(got[0]))
	}
}

// A typing mistake in an exception would count the team's own use, so it is an error.
func TestCollectRefuses(t *testing.T) {
	d := testdb.New(t)
	newStudio(t, d, "alpha")
	for name, tc := range map[string]struct {
		opt  options
		want error
	}{
		"no weeks":       {options{Weeks: 0}, errBadWeeks},
		"too many weeks": {options{Weeks: maxWeeks + 1}, errBadWeeks},
		"unknown studio": {options{Weeks: 1, ExceptStudios: []string{"alfa"}}, errUnknownStudio},
		"unknown user":   {options{Weeks: 1, ExceptUsers: []string{"owner@alfa.test"}}, errUnknownUser},
		"not an address": {options{Weeks: 1, ExceptUsers: []string{"owner"}}, errUnknownUser},
	} {
		if _, err := collect(context.Background(), rls.New(d.Runtime), tc.opt, now); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

// The report is read over the operator's shoulder: it never says who anybody is.
func TestWriteNamesNobody(t *testing.T) {
	d := testdb.New(t)
	a := newStudio(t, d, "alpha")
	a.request(t, d, "new", "2026-12-22T12:00:00Z")
	got, err := collect(context.Background(), rls.New(d.Runtime), options{Weeks: 1}, now)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := write(&out, got); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"Segredo", "@", "351912345398"} {
		if strings.Contains(out.String(), secret) {
			t.Errorf("the report shows %q:\n%s", secret, out.String())
		}
	}
	for _, want := range []string{"alpha (Casa alpha)", "owner no live sign-in", "2026-12-21"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the report lacks %q:\n%s", want, out.String())
		}
	}
}

func TestList(t *testing.T) {
	if got := list(" Alpha, ,bravo,"); !slices.Equal(got, []string{"alpha", "bravo"}) {
		t.Errorf("list = %q", got)
	}
	if got := list(""); got == nil || len(got) != 0 {
		t.Errorf("list of nothing = %#v, want empty and not nil: NULL would match no address at all", got)
	}
}

// What the pages and the console counted, by the studio's week: Sunday the 20th is the week before.
func TestCollectUse(t *testing.T) {
	d := testdb.New(t)
	a, b := newStudio(t, d, "alpha"), newStudio(t, d, "bravo")
	a.visits(t, d, "studio_page", "2026-12-20", 5)
	a.visits(t, d, "studio_page", "2026-12-21", 7)
	a.visits(t, d, "studio_page", "2026-12-23", 4)
	a.visits(t, d, "intake_open", "2026-12-22", 3)
	a.visits(t, d, "booking_open", "2026-12-22", 2)
	b.visits(t, d, "studio_page", "2026-12-22", 90)
	a.used(t, d, a.owner, "2026-12-20", "2026-12-21", "2026-12-22")
	a.used(t, d, b.owner, "2026-12-22", "2026-12-23") // the platform team, helping
	a.asked(t, d, "requested", "2026-12-22T12:00:00Z", "2027-01-05T12:00:00Z")
	a.asked(t, d, "declined", "2026-12-21T03:00:00Z", "2027-01-06T12:00:00Z")
	a.asked(t, d, "expired", "2026-12-21T02:59:00Z", "2027-01-07T12:00:00Z") // still Sunday there

	day := func(n int) time.Time { return time.Date(2026, 12, n, 0, 0, 0, 0, time.UTC) }
	for _, tc := range []struct {
		except []string
		days   int64
	}{{nil, 3}, {[]string{"owner@bravo.test"}, 2}} {
		got, err := collect(context.Background(), rls.New(d.Runtime), options{Weeks: 2, ExceptUsers: tc.except}, now)
		if err != nil {
			t.Fatal(err)
		}
		want := []sqlc.PilotWeeksRow{
			{Monday: day(14), PageVisits: 5, DaysUsed: 1, AskedOnline: 1},
			{Monday: day(21), PageVisits: 11, FormsOpened: 3, BookingOpened: 2, DaysUsed: tc.days, AskedOnline: 2},
		}
		if !slices.Equal(got[0].Weeks, want) {
			t.Errorf("without %v, alpha's weeks =\n%+v\nwant\n%+v", tc.except, got[0].Weeks, want)
		}
	}
}

// The goal of a week is two requests, however they came, and the console used once. The week that
// is still running can meet it already, but does not count as missed.
func TestGoal(t *testing.T) {
	week := func(received, asked, days int64) sqlc.PilotWeeksRow {
		return sqlc.PilotWeeksRow{Received: received, AskedOnline: asked, DaysUsed: days}
	}
	for name, tc := range map[string]struct {
		weeks []sqlc.PilotWeeksRow
		want  string
	}{
		"met by both kinds":      {[]sqlc.PilotWeeksRow{week(2, 0, 1), week(1, 1, 3), week(0, 0, 0)}, "met in 2 of the last 2 whole weeks, not yet this week"},
		"one request, or no use": {[]sqlc.PilotWeeksRow{week(1, 0, 5), week(4, 0, 0), week(0, 2, 1)}, "met in 0 of the last 2 whole weeks, and already this week"},
		"only this week":         {[]sqlc.PilotWeeksRow{week(0, 0, 0)}, "not yet this week"},
		"the last four only":     {[]sqlc.PilotWeeksRow{week(9, 0, 9), week(9, 0, 9), week(0, 0, 0), week(9, 0, 9), week(9, 0, 9), week(9, 0, 9)}, "met in 3 of the last 4 whole weeks, and already this week"},
	} {
		if got := goal(tc.weeks); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
