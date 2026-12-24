package guests_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/guests"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/guestwindow"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

const baseURL = "http://app.test"

// testNow is the clock every service test runs at unless it says otherwise: inside the
// window of the default spot below, at defaults 14/7 in Europe/Lisbon.
var testNow = time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)

// on is a date in 2026, the year every test spot is in.
func on(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }

// svcFixture is a migrated database with a guests service sending to an Outbox.
type svcFixture struct {
	d      testdb.DB
	svc    *guests.Service
	outbox *mailer.Outbox
	now    *time.Time
}

func newSvcFixture(t *testing.T) svcFixture {
	t.Helper()
	return newSvcFixtureWith(t, testdb.New(t), nil)
}

// newSvcFixtureWith uses mail instead of the Outbox when it is not nil.
func newSvcFixtureWith(t *testing.T, d testdb.DB, mail mailer.Mailer) svcFixture {
	t.Helper()
	o := mailer.NewOutbox()
	if mail == nil {
		mail = o
	}
	now := testNow
	f := svcFixture{d: d, outbox: o, now: &now}
	f.svc = guests.NewService(rls.New(d.Runtime), mail, guests.Config{PublicBaseURL: baseURL + "/"}, func() time.Time { return *f.now })
	return f
}

func (f svcFixture) tenant(t *testing.T, slug, name, locale string) sqlc.Tenant {
	t.Helper()
	tn, err := sqlc.New(f.d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{Slug: slug, Name: name, DefaultLocale: locale})
	if err != nil {
		t.Fatal(err)
	}
	return tn
}

// member creates a user with role in tn (no membership for role "") and returns them as a
// principal. A guest principal is inactive: Task 4 computes GuestActive.
func (f svcFixture) member(t *testing.T, email string, tn sqlc.Tenant, role string) tenancy.Principal {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(f.d.Owner)
	u, err := q.CreateUser(ctx, sqlc.CreateUserParams{Email: email})
	if err != nil {
		t.Fatal(err)
	}
	if role != "" {
		if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: u.ID, TenantID: tn.ID, Role: role}); err != nil {
			t.Fatal(err)
		}
	}
	return tenancy.Principal{UserID: u.ID, TenantID: tn.ID, Role: role}
}

// count runs sql on the owner pool with no scope set. Use it for the global tables
// (users, memberships) only: a tenant table would read zero rows. spotCount is for spots.
func (f svcFixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.d.Owner.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// spotCount counts tn's guest spots as the system scope.
func (f svcFixture) spotCount(t *testing.T, tn uuid.UUID) int {
	t.Helper()
	var n int64
	err := rls.New(f.d.Owner).WithTenant(context.Background(), rls.System(tn), func(q *sqlc.Queries) error {
		spots, err := q.ListGuestSpots(context.Background())
		n = int64(len(spots))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return int(n)
}

// accessActive runs GuestAccessActive at now as the guest's guest_inactive scope, as
// authentication will (Task 4).
func (f svcFixture) accessActive(t *testing.T, guest tenancy.Principal, now time.Time) bool {
	t.Helper()
	var active bool
	s := rls.Scope{TenantID: guest.TenantID, UserID: guest.UserID, Role: rls.RoleGuestInactive}
	err := rls.New(f.d.Runtime).WithTenant(context.Background(), s, func(q *sqlc.Queries) error {
		var err error
		active, err = q.GuestAccessActive(context.Background(), now)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return active
}

func (f svcFixture) invite(t *testing.T, owner tenancy.Principal, email string, starts, ends time.Time) guests.Spot {
	t.Helper()
	spot, _, err := f.svc.Invite(context.Background(), owner, guests.InviteInput{
		Email: email, GuestName: "Guest", StartsOn: starts, EndsOn: ends,
	})
	if err != nil {
		t.Fatalf("invite %s: %v", email, err)
	}
	return spot
}

// guestOf is the principal of the user a spot was made for.
func guestOf(owner tenancy.Principal, s guests.Spot) tenancy.Principal {
	return tenancy.Principal{UserID: s.UserID, TenantID: owner.TenantID, Role: "guest"}
}

// windowCase is one vector of the access window. The SQL query and the Go rule must both
// give want: active means GuestAccessActive is true and Spot.access is "active".
type windowCase struct {
	name             string
	zone             string
	before, after    int
	startsOn, endsOn time.Time
	accept, cancel   bool
	at               time.Time
	want             bool
	wantAccess       guestwindow.Access
}

func windowCases() []windowCase {
	oct12, oct20 := on(10, 12), on(10, 20)
	// Review Focus 2: opens 2026-09-28T00:00+01:00, closes 2026-10-28T00:00+00:00, after
	// the 25 Oct change.
	opens := time.Date(2026, 9, 27, 23, 0, 0, 0, time.UTC)
	closes := time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)
	// 0/0 days: open from starts_on 00:00 to ends_on+1 00:00, both at +01:00.
	open00 := time.Date(2026, 10, 11, 23, 0, 0, 0, time.UTC)
	close00 := time.Date(2026, 10, 20, 23, 0, 0, 0, time.UTC)
	// Atlantic/Azores, 2026-10-25: clocks go from 01:00 back to 00:00, so midnight
	// happens twice (00:00Z and 01:00Z). Postgres takes the later one.
	azores := time.Date(2026, 10, 25, 1, 0, 0, 0, time.UTC)
	// America/Havana, 2026-03-08: clocks jump from 00:00 to 01:00, so midnight does not
	// exist. Postgres reads it with the offset before the jump (-05:00).
	havana := time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC)
	sec := time.Second
	return []windowCase{
		{"lisbon opens -1s", "Europe/Lisbon", 14, 7, oct12, oct20, true, false, opens.Add(-sec), false, guestwindow.Upcoming},
		{"lisbon opens +0s", "Europe/Lisbon", 14, 7, oct12, oct20, true, false, opens, true, guestwindow.Active},
		{"lisbon closes -1s", "Europe/Lisbon", 14, 7, oct12, oct20, true, false, closes.Add(-sec), true, guestwindow.Active},
		{"lisbon closes +0s", "Europe/Lisbon", 14, 7, oct12, oct20, true, false, closes, false, guestwindow.Ended},
		{"cancelled", "Europe/Lisbon", 14, 7, oct12, oct20, true, true, on(10, 15), false, guestwindow.Cancelled},
		{"invited, not accepted", "Europe/Lisbon", 14, 7, oct12, oct20, false, false, on(10, 15), false, guestwindow.Upcoming},
		{"0/0 opens -1s", "Europe/Lisbon", 0, 0, oct12, oct20, true, false, open00.Add(-sec), false, guestwindow.Upcoming},
		{"0/0 opens +0s", "Europe/Lisbon", 0, 0, oct12, oct20, true, false, open00, true, guestwindow.Active},
		{"0/0 closes -1s", "Europe/Lisbon", 0, 0, oct12, oct20, true, false, close00.Add(-sec), true, guestwindow.Active},
		{"0/0 closes +0s", "Europe/Lisbon", 0, 0, oct12, oct20, true, false, close00, false, guestwindow.Ended},
		{"azores ambiguous midnight -1s", "Atlantic/Azores", 0, 0, on(10, 25), on(10, 25), true, false, azores.Add(-sec), false, guestwindow.Upcoming},
		{"azores ambiguous midnight +0s", "Atlantic/Azores", 0, 0, on(10, 25), on(10, 25), true, false, azores, true, guestwindow.Active},
		{"havana missing midnight -1s", "America/Havana", 0, 0, on(3, 8), on(3, 8), true, false, havana.Add(-sec), false, guestwindow.Upcoming},
		{"havana missing midnight +0s", "America/Havana", 0, 0, on(3, 8), on(3, 8), true, false, havana, true, guestwindow.Active},
	}
}

// TestGuestAccessWindow checks every vector against the SQL query, which authentication
// trusts, and against the Go rule behind Spot.access, so the two cannot drift.
func TestGuestAccessWindow(t *testing.T) {
	f := newSvcFixture(t)
	ctx := context.Background()
	for i, c := range windowCases() {
		t.Run(c.name, func(t *testing.T) {
			tn := f.tenant(t, "w"+uuid.NewString()[:8], "Window", "pt-PT")
			owner := f.member(t, "owner-"+uuid.NewString()+"@example.test", tn, "owner")
			if _, err := f.svc.UpdateSettings(ctx, owner, guests.Settings{DaysBefore: c.before, DaysAfter: c.after, TimeZone: c.zone}); err != nil {
				t.Fatal(err)
			}
			// Invite checks starts_on against "now", so invite at a time before the spot.
			*f.now = c.startsOn.AddDate(0, 0, -30)
			spot := f.invite(t, owner, "guest-"+uuid.NewString()+"@example.test", c.startsOn, c.endsOn)
			guest := guestOf(owner, spot)
			if c.accept {
				if _, err := f.svc.Accept(ctx, guest, spot.ID); err != nil {
					t.Fatal(err)
				}
			}
			if c.cancel {
				if _, err := f.svc.Cancel(ctx, owner, spot.ID); err != nil {
					t.Fatal(err)
				}
			}

			if got := f.accessActive(t, guest, c.at); got != c.want {
				t.Errorf("case %d: GuestAccessActive at %s = %v, want %v", i, c.at.Format(time.RFC3339), got, c.want)
			}
			*f.now = c.at
			spots, err := f.svc.ListSpots(ctx, guest)
			if err != nil {
				t.Fatal(err)
			}
			if len(spots) != 1 || spots[0].Access != c.wantAccess {
				t.Fatalf("ListSpots at %s = %+v, want one spot with access %s", c.at.Format(time.RFC3339), spots, c.wantAccess)
			}
			if (spots[0].Access == guestwindow.Active) != c.want {
				t.Errorf("Spot.access %s disagrees with GuestAccessActive %v", spots[0].Access, c.want)
			}
		})
	}
}

// TestAccessAtMatchesWindowCases runs the same vectors through the pure Go rule.
func TestAccessAtMatchesWindowCases(t *testing.T) {
	for _, c := range windowCases() {
		loc, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		status := "invited"
		switch {
		case c.cancel:
			status = "cancelled"
		case c.accept:
			status = "confirmed"
		}
		w := guestwindow.Window{DaysBefore: c.before, DaysAfter: c.after, Location: loc}
		if got := w.AccessAt(status, c.startsOn, c.endsOn, c.at); got != c.wantAccess {
			t.Errorf("%s: AccessAt = %s, want %s", c.name, got, c.wantAccess)
		}
	}
}

func TestInviteGuest(t *testing.T) {
	f := newSvcFixture(t)
	ctx := context.Background()
	tn := f.tenant(t, "ink-house", "Ink House", "pt-PT")
	owner := f.member(t, "owner@ink.test", tn, "owner")

	spot, sent, err := f.svc.Invite(ctx, owner, guests.InviteInput{
		Email: " Rui@Example.COM ", GuestName: "  Rui Costa ", StartsOn: on(10, 12), EndsOn: on(10, 20), Announce: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !sent {
		t.Error("emailSent = false, want true")
	}
	if spot.Status != "invited" || spot.Email != "rui@example.com" || spot.GuestName != "Rui Costa" || !spot.Announce ||
		!spot.StartsOn.Equal(on(10, 12)) || !spot.EndsOn.Equal(on(10, 20)) {
		t.Errorf("spot = %+v", spot)
	}
	if n := f.count(t, `SELECT count(*) FROM users WHERE email = 'rui@example.com' AND id = $1`, spot.UserID); n != 1 {
		t.Fatalf("users with the normalised email and the spot's user id: %d, want 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM memberships WHERE user_id = $1 AND tenant_id = $2 AND role = 'guest'`, spot.UserID, tn.ID); n != 1 {
		t.Fatalf("guest memberships: %d, want 1", n)
	}

	all := f.outbox.All()
	if len(all) != 1 || all[0].To != "rui@example.com" {
		t.Fatalf("outbox = %+v, want one message to rui@example.com", all)
	}
	m := all[0]
	for _, want := range []string{"Ink House", baseURL + "/login", "Rui Costa", "12 de outubro de 2026", "20 de outubro de 2026"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text has no %q:\n%s", want, m.Text)
		}
	}
	if !strings.Contains(m.HTML, "Ink House") || !strings.Contains(m.HTML, baseURL+"/login") {
		t.Errorf("html has no studio name or link:\n%s", m.HTML)
	}
	if strings.Contains(m.Text, "//login") {
		t.Errorf("link has a doubled slash:\n%s", m.Text)
	}

	t.Run("a second spot for the same guest keeps one membership", func(t *testing.T) {
		second := f.invite(t, owner, "rui@example.com", on(12, 1), on(12, 5))
		if second.UserID != spot.UserID || second.ID == spot.ID {
			t.Fatalf("second spot %+v, first %+v", second, spot)
		}
		if n := f.spotCount(t, tn.ID); n != 2 {
			t.Fatalf("spots = %d, want 2", n)
		}
		if n := f.count(t, `SELECT count(*) FROM memberships WHERE user_id = $1 AND tenant_id = $2`, spot.UserID, tn.ID); n != 1 {
			t.Fatalf("memberships = %d, want 1", n)
		}
	})

	t.Run("the owner's own email is already a member", func(t *testing.T) {
		other := f.tenant(t, "solo", "Solo", "pt-PT")
		soloOwner := f.member(t, "solo@ink.test", other, "owner")
		_, _, err := f.svc.Invite(ctx, soloOwner, guests.InviteInput{
			Email: "SOLO@ink.test", GuestName: "Me", StartsOn: on(10, 12), EndsOn: on(10, 20),
		})
		if !errors.Is(err, guests.ErrAlreadyMember) {
			t.Fatalf("err = %v, want ErrAlreadyMember", err)
		}
		if n := f.spotCount(t, other.ID); n != 0 {
			t.Fatalf("spots = %d, want 0", n)
		}
		if n := f.count(t, `SELECT count(*) FROM memberships WHERE tenant_id = $1 AND role <> 'owner'`, other.ID); n != 0 {
			t.Fatalf("non-owner memberships = %d, want 0", n)
		}
	})

	t.Run("an existing user keeps their locale", func(t *testing.T) {
		en := "en"
		if _, err := sqlc.New(f.d.Owner).CreateUser(ctx, sqlc.CreateUserParams{Email: "ana@example.com", Locale: &en}); err != nil {
			t.Fatal(err)
		}
		f.invite(t, owner, "ana@example.com", on(10, 12), on(10, 20))
		if n := f.count(t, `SELECT count(*) FROM users WHERE email = 'ana@example.com' AND locale = 'en'`); n != 1 {
			t.Fatal("inviting an existing user changed their locale")
		}
	})
}

func TestInviteEmailUsesStudioLocale(t *testing.T) {
	f := newSvcFixture(t)
	tn := f.tenant(t, "tinta", "Tinta", "es")
	owner := f.member(t, "owner@tinta.test", tn, "owner")
	f.invite(t, owner, "rui@x.test", on(10, 12), on(10, 20))
	m, ok := f.outbox.Latest("rui@x.test")
	if !ok || !strings.Contains(m.Text, "12 de octubre de 2026") || !strings.Contains(m.Text, "Tinta te ha invitado") {
		t.Fatalf("message %+v, want the Spanish invitation", m)
	}
}

func TestInviteGuestRejectsBadInput(t *testing.T) {
	f := newSvcFixture(t)
	tn := f.tenant(t, "ink-house", "Ink House", "pt-PT")
	owner := f.member(t, "owner@ink.test", tn, "owner")
	today := on(10, 15) // testNow, in Lisbon
	cases := []struct {
		name string
		in   guests.InviteInput
		want error
	}{
		{"ends before it starts", guests.InviteInput{Email: "g@x.test", GuestName: "G", StartsOn: on(10, 20), EndsOn: on(10, 19)}, guests.ErrBadDates},
		{"starts over 365 days ahead", guests.InviteInput{Email: "g@x.test", GuestName: "G", StartsOn: today.AddDate(0, 0, 366), EndsOn: today.AddDate(0, 0, 370)}, guests.ErrBadDates},
		{"bad email", guests.InviteInput{Email: "nope", GuestName: "G", StartsOn: today, EndsOn: today}, guests.ErrBadEmail},
		{"blank name", guests.InviteInput{Email: "g@x.test", GuestName: "   ", StartsOn: today, EndsOn: today}, guests.ErrBadName},
		{"long name", guests.InviteInput{Email: "g@x.test", GuestName: strings.Repeat("é", 81), StartsOn: today, EndsOn: today}, guests.ErrBadName},
		{"NUL in the name", guests.InviteInput{Email: "g@x.test", GuestName: "Rui\x00", StartsOn: today, EndsOn: today}, guests.ErrBadName},
		{"newline in the name", guests.InviteInput{Email: "g@x.test", GuestName: "Rui\nSilva", StartsOn: today, EndsOn: today}, guests.ErrBadName},
		{"NUL in the email", guests.InviteInput{Email: "g\x00@x.test", GuestName: "G", StartsOn: today, EndsOn: today}, guests.ErrBadEmail},
		{"no start", guests.InviteInput{Email: "g@x.test", GuestName: "G", EndsOn: today}, guests.ErrBadDates},
		{"no end", guests.InviteInput{Email: "g@x.test", GuestName: "G", StartsOn: today}, guests.ErrBadDates},
		{"no dates", guests.InviteInput{Email: "g@x.test", GuestName: "G"}, guests.ErrBadDates},
		{"ended yesterday", guests.InviteInput{Email: "g@x.test", GuestName: "G", StartsOn: on(10, 10), EndsOn: on(10, 14)}, guests.ErrBadDates},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := f.svc.Invite(context.Background(), owner, c.in); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
	if n := f.spotCount(t, tn.ID); n != 0 {
		t.Fatalf("spots = %d, want 0", n)
	}
	if n := f.count(t, `SELECT count(*) FROM users`); n != 1 {
		t.Fatalf("users = %d, want only the owner", n)
	}

	// "Today" is the studio's: at 23:30 UTC on 15 October it is already the 16th in Lisbon,
	// so a spot ending on the 15th has ended there.
	*f.now = time.Date(2026, 10, 15, 23, 30, 0, 0, time.UTC)
	if _, _, err := f.svc.Invite(context.Background(), owner, guests.InviteInput{
		Email: "g@x.test", GuestName: "G", StartsOn: on(10, 12), EndsOn: on(10, 15),
	}); !errors.Is(err, guests.ErrBadDates) {
		t.Fatalf("ended in Lisbon's today: err = %v, want ErrBadDates", err)
	}
	*f.now = testNow
	if n := f.spotCount(t, tn.ID); n != 0 {
		t.Fatalf("spots = %d after the Lisbon case, want 0", n)
	}

	// A spot that ends today, started in the past, is fine: the guest still has access.
	if _, _, err := f.svc.Invite(context.Background(), owner, guests.InviteInput{
		Email: "today@x.test", GuestName: "G", StartsOn: on(10, 12), EndsOn: today,
	}); err != nil {
		t.Fatalf("ends today: %v", err)
	}

	// Exactly 365 days ahead, a single day, is fine.
	if _, _, err := f.svc.Invite(context.Background(), owner, guests.InviteInput{
		Email: "g@x.test", GuestName: strings.Repeat("é", 80), StartsOn: today.AddDate(0, 0, 365), EndsOn: today.AddDate(0, 0, 365),
	}); err != nil {
		t.Fatalf("365 days ahead: %v", err)
	}
}

// failingMailer refuses every message.
type failingMailer struct{}

func (failingMailer) Send(context.Context, mailer.Message) error { return errors.New("smtp down") }

func TestInviteGuestEmailFailureStillCreatesTheSpot(t *testing.T) {
	f := newSvcFixtureWith(t, testdb.New(t), failingMailer{})
	tn := f.tenant(t, "ink-house", "Ink House", "pt-PT")
	owner := f.member(t, "owner@ink.test", tn, "owner")
	spot, sent, err := f.svc.Invite(context.Background(), owner, guests.InviteInput{
		Email: "g@x.test", GuestName: "G", StartsOn: on(10, 12), EndsOn: on(10, 20),
	})
	if err != nil || sent {
		t.Fatalf("err = %v, sent = %v; want nil and false", err, sent)
	}
	if spot.ID == uuid.Nil || f.spotCount(t, tn.ID) != 1 {
		t.Fatal("no spot written")
	}
}

func TestOwnerOnlyServiceMethods(t *testing.T) {
	f := newSvcFixture(t)
	ctx := context.Background()
	tn := f.tenant(t, "ink-house", "Ink House", "pt-PT")
	owner := f.member(t, "owner@ink.test", tn, "owner")
	artist := f.member(t, "artist@ink.test", tn, "artist")
	spot := f.invite(t, owner, "g@x.test", on(10, 12), on(10, 20))

	if _, _, err := f.svc.Invite(ctx, artist, guests.InviteInput{Email: "h@x.test", GuestName: "H", StartsOn: on(10, 12), EndsOn: on(10, 20)}); !errors.Is(err, guests.ErrNotOwner) {
		t.Errorf("Invite as artist: %v", err)
	}
	if _, err := f.svc.Cancel(ctx, artist, spot.ID); !errors.Is(err, guests.ErrNotOwner) {
		t.Errorf("Cancel as artist: %v", err)
	}
	if _, err := f.svc.Settings(ctx, artist); !errors.Is(err, guests.ErrNotOwner) {
		t.Errorf("Settings as artist: %v", err)
	}
	if _, err := f.svc.UpdateSettings(ctx, artist, guests.Settings{DaysBefore: 1, DaysAfter: 1, TimeZone: "UTC"}); !errors.Is(err, guests.ErrNotOwner) {
		t.Errorf("UpdateSettings as artist: %v", err)
	}
	if _, err := f.svc.Accept(ctx, owner, spot.ID); !errors.Is(err, guests.ErrNotGuest) {
		t.Errorf("Accept as owner: %v", err)
	}
}

func TestAcceptGuestSpot(t *testing.T) {
	f := newSvcFixture(t)
	ctx := context.Background()
	tn := f.tenant(t, "ink-house", "Ink House", "pt-PT")
	owner := f.member(t, "owner@ink.test", tn, "owner")
	mine := f.invite(t, owner, "rui@x.test", on(10, 12), on(10, 20))
	theirs := f.invite(t, owner, "eva@x.test", on(10, 12), on(10, 20))
	rui := guestOf(owner, mine)

	got, err := f.svc.Accept(ctx, rui, mine.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != mine.ID || got.Status != "confirmed" || got.Access != guestwindow.Active || got.Email != "rui@x.test" {
		t.Fatalf("accepted spot = %+v", got)
	}
	if _, err := f.svc.Accept(ctx, rui, theirs.ID); !errors.Is(err, guests.ErrSpotNotFound) {
		t.Errorf("accepting another guest's spot: err = %v, want ErrSpotNotFound", err)
	}
	if _, err := f.svc.Accept(ctx, rui, uuid.New()); !errors.Is(err, guests.ErrSpotNotFound) {
		t.Errorf("accepting an unknown spot: err = %v, want ErrSpotNotFound", err)
	}
	if _, err := f.svc.Accept(ctx, rui, mine.ID); !errors.Is(err, guests.ErrNotInvited) {
		t.Errorf("accepting a confirmed spot: err = %v, want ErrNotInvited", err)
	}
	// An active guest accepts through the guest scope too.
	active := rui
	active.GuestActive = true
	if _, err := f.svc.Accept(ctx, active, mine.ID); !errors.Is(err, guests.ErrNotInvited) {
		t.Errorf("active guest accepting a confirmed spot: err = %v, want ErrNotInvited", err)
	}
}

func TestCancelGuestSpot(t *testing.T) {
	f := newSvcFixture(t)
	ctx := context.Background()
	tn := f.tenant(t, "ink-house", "Ink House", "pt-PT")
	owner := f.member(t, "owner@ink.test", tn, "owner")
	spot := f.invite(t, owner, "rui@x.test", on(10, 12), on(10, 20))
	guest := guestOf(owner, spot)
	if _, err := f.svc.Accept(ctx, guest, spot.ID); err != nil {
		t.Fatal(err)
	}
	if !f.accessActive(t, guest, testNow) {
		t.Fatal("GuestAccessActive = false for a confirmed spot in its window")
	}

	got, err := f.svc.Cancel(ctx, owner, spot.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "cancelled" || got.Access != guestwindow.Cancelled {
		t.Fatalf("cancelled spot = %+v", got)
	}
	var cancelledAt *time.Time
	if err := rls.New(f.d.Owner).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		s, err := q.GetGuestSpot(ctx, spot.ID)
		cancelledAt = s.CancelledAt
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if cancelledAt == nil {
		t.Fatal("cancelled_at is not set")
	}
	if f.accessActive(t, guest, testNow) {
		t.Fatal("GuestAccessActive = true after the spot was cancelled")
	}

	// Cancelling again changes nothing; an unknown spot is not found.
	again, err := f.svc.Cancel(ctx, owner, spot.ID)
	if err != nil || again.Status != "cancelled" {
		t.Fatalf("cancel again: %+v, %v", again, err)
	}
	if _, err := f.svc.Cancel(ctx, owner, uuid.New()); !errors.Is(err, guests.ErrSpotNotFound) {
		t.Fatalf("cancel unknown: err = %v, want ErrSpotNotFound", err)
	}
	// Another studio's spot is not found either.
	other := f.tenant(t, "other", "Other", "pt-PT")
	otherOwner := f.member(t, "owner@other.test", other, "owner")
	if _, err := f.svc.Cancel(ctx, otherOwner, spot.ID); !errors.Is(err, guests.ErrSpotNotFound) {
		t.Fatalf("cancel another studio's spot: err = %v, want ErrSpotNotFound", err)
	}
}

func TestListSpots(t *testing.T) {
	f := newSvcFixture(t)
	ctx := context.Background()
	tn := f.tenant(t, "ink-house", "Ink House", "pt-PT")
	owner := f.member(t, "owner@ink.test", tn, "owner")
	later := f.invite(t, owner, "rui@x.test", on(12, 1), on(12, 5))
	sooner := f.invite(t, owner, "eva@x.test", on(10, 12), on(10, 20))

	all, err := f.svc.ListSpots(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].ID != sooner.ID || all[1].ID != later.ID {
		t.Fatalf("owner sees %+v, want both spots ordered by start", all)
	}
	mine, err := f.svc.ListSpots(ctx, guestOf(owner, later))
	if err != nil {
		t.Fatal(err)
	}
	if len(mine) != 1 || mine[0].ID != later.ID {
		t.Fatalf("guest sees %+v, want only their own spot", mine)
	}
}

func TestUpdateStudioSettings(t *testing.T) {
	f := newSvcFixture(t)
	ctx := context.Background()
	tn := f.tenant(t, "ink-house", "Ink House", "pt-PT")
	owner := f.member(t, "owner@ink.test", tn, "owner")

	got, err := f.svc.Settings(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if got != (guests.Settings{DaysBefore: 14, DaysAfter: 7, TimeZone: "Europe/Lisbon"}) {
		t.Fatalf("defaults = %+v", got)
	}

	for _, bad := range []guests.Settings{
		{DaysBefore: 61, DaysAfter: 7, TimeZone: "Europe/Lisbon"},
		{DaysBefore: 14, DaysAfter: 61, TimeZone: "Europe/Lisbon"},
		{DaysBefore: -1, DaysAfter: 7, TimeZone: "Europe/Lisbon"},
		{DaysBefore: 14, DaysAfter: 7, TimeZone: "Mars/Base"},
		{DaysBefore: 14, DaysAfter: 7, TimeZone: ""},
		{DaysBefore: 14, DaysAfter: 7, TimeZone: "Local"},
	} {
		if _, err := f.svc.UpdateSettings(ctx, owner, bad); !errors.Is(err, guests.ErrBadSettings) {
			t.Errorf("UpdateSettings(%+v): err = %v, want ErrBadSettings", bad, err)
		}
	}

	want := guests.Settings{DaysBefore: 30, DaysAfter: 10, TimeZone: "Europe/Madrid"}
	saved, err := f.svc.UpdateSettings(ctx, owner, want)
	if err != nil || saved != want {
		t.Fatalf("UpdateSettings = %+v, %v; want %+v", saved, err, want)
	}
	if got, err := f.svc.Settings(ctx, owner); err != nil || got != want {
		t.Fatalf("Settings after update = %+v, %v; want %+v", got, err, want)
	}
	// 0 and 60 are the bounds, both allowed.
	if _, err := f.svc.UpdateSettings(ctx, owner, guests.Settings{DaysBefore: 0, DaysAfter: 60, TimeZone: "UTC"}); err != nil {
		t.Fatalf("0/60: %v", err)
	}
}

// TestTimeZoneInUse: the studio's zone stays while a request or a confirmed session is not
// over. The other settings, and the same zone, can always be saved.
func TestTimeZoneInUse(t *testing.T) {
	const hour = time.Hour
	cases := []struct {
		name    string
		status  string
		start   time.Duration // from now; the session lasts an hour
		expires time.Duration // from now, of a request
		refused bool
	}{
		{"a confirmed session to come", "confirmed", 24 * hour, 0, true},
		{"a request to come", "requested", 24 * hour, time.Second, true},
		{"a request past its expiry, not marked yet", "requested", 24 * hour, 0, false},
		{"a session running now", "confirmed", -hour / 2, 0, true},
		{"a session just over", "confirmed", -hour, 0, false},
		{"a past session", "completed", -24 * hour, 0, false},
		{"a cancelled session to come", "cancelled", 24 * hour, 0, false},
		{"a declined request", "declined", 24 * hour, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSvcFixture(t)
			ctx := context.Background()
			tn := f.tenant(t, "ink-house", "Ink House", "pt-PT")
			owner := f.member(t, "owner@ink.test", tn, "owner")
			err := rls.New(f.d.Owner).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
				start := testNow.Add(c.start)
				name, email := "Ana", "ana@x.test"
				in := sqlc.CreateAppointmentParams{
					TenantID: tn.ID, ArtistUserID: owner.UserID, ServiceName: "Flash", StartsAt: start, EndsAt: start.Add(hour),
					Status: c.status, TimeSetAt: testNow, Name: &name, Email: &email,
				}
				if c.status == "requested" {
					expires := testNow.Add(c.expires)
					in.ExpiresAt = &expires
				}
				if c.status == "confirmed" || c.status == "completed" {
					client, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tn.ID, Name: name})
					if err != nil {
						return err
					}
					in.ClientID = &client.ID
				}
				_, err := q.CreateAppointment(ctx, in)
				return err
			})
			if err != nil {
				t.Fatalf("create appointment: %v", err)
			}

			same := guests.Settings{DaysBefore: 30, DaysAfter: 10, TimeZone: "Europe/Lisbon"}
			if _, err := f.svc.UpdateSettings(ctx, owner, same); err != nil {
				t.Fatalf("the same zone: %v", err)
			}
			moved := guests.Settings{DaysBefore: 1, DaysAfter: 1, TimeZone: "Europe/Madrid"}
			_, err = f.svc.UpdateSettings(ctx, owner, moved)
			got, readErr := f.svc.Settings(ctx, owner)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if c.refused {
				if !errors.Is(err, guests.ErrTimeZoneInUse) || got != same {
					t.Fatalf("err = %v, settings %+v; want ErrTimeZoneInUse and %+v", err, got, same)
				}
				return
			}
			if err != nil || got != moved {
				t.Fatalf("err = %v, settings %+v; want %+v", err, got, moved)
			}
		})
	}
}
