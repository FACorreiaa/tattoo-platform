package calendars_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/vendorapi"
)

func TestTokenSealed(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.owner)
	s.connect(t, s.artist)
	tok, c := s.token(t, s.artist), s.row(t, s.artist)
	for _, secret := range []string{tok.Access, tok.Refresh, "fake-"} {
		if bytes.Contains(c.TokenSealed, []byte(secret)) {
			t.Error("the sealed token holds its text")
		}
		if n := s.count(t, s.artist, `SELECT count(*) FROM calendar_connections c WHERE strpos(c::text, $1) > 0`, secret); n != 0 {
			t.Error("a column holds the token's text")
		}
	}
	// Moved to a colleague's row, it opens nobody's calendar.
	s.exec(t, s.artist, `UPDATE calendar_connections SET token_sealed = $1 WHERE user_id = $2`, c.TokenSealed, s.owner.id)
	calls := s.fake.Calls()
	wantError(t, s.call(t, s.owner, http.MethodGet, "/agenda/calendar/calendars", nil), http.StatusConflict, "calendar_needs_reauth")
	if s.fake.Calls() != calls {
		t.Error("a moved token reached the vendor")
	}
	if got := s.status(t, s.artist); got.Status != "active" {
		t.Errorf("the token's own connection is %q, want active", got.Status)
	}
}

func TestRefreshIsSaved(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	before := s.token(t, s.artist)
	calls := s.fake.Calls()
	s.fake.FailNext(calendars.ErrTokenExpired)
	if list := s.list(t, s.artist); len(list) != 3 {
		t.Fatalf("calendars = %+v", list)
	}
	if n := s.fake.Calls() - calls; n != 3 {
		t.Errorf("%d calls, want 3: the refused list, the refresh and the list", n)
	}
	after := s.token(t, s.artist)
	if after.Access == before.Access || after.Refresh != before.Refresh {
		t.Error("the refreshed token was not stored")
	}
	if got := s.status(t, s.artist); got.Status != "active" || !got.CanWrite || !got.CanReadBusy {
		t.Errorf("status = %+v", got)
	}
	calls = s.fake.Calls()
	s.list(t, s.artist)
	if n := s.fake.Calls() - calls; n != 1 {
		t.Errorf("%d calls after that, want 1", n)
	}
	// It refreshes once: a new token that is refused as well is the vendor's trouble.
	calls = s.fake.Calls()
	s.fake.FailNext(calendars.ErrTokenExpired, nil, calendars.ErrTokenExpired)
	wantError(t, s.call(t, s.artist, http.MethodGet, "/agenda/calendar/calendars", nil), http.StatusServiceUnavailable, "calendar_unavailable")
	if n := s.fake.Calls() - calls; n != 3 {
		t.Errorf("%d calls, want 3", n)
	}
	if got := s.status(t, s.artist); got.Status != "active" {
		t.Errorf("status = %q, want active", got.Status)
	}
}

// While a token is refreshed the artist connects again, with another account. The refreshed
// one belongs to the old account: it is dropped, and the call goes on with the new one.
func TestRefreshDoesNotOverwriteNewerToken(t *testing.T) {
	for name, refresh := range map[string]error{"refreshed": nil, "refused": vendorapi.ErrReconnect} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			s.connect(t, s.artist)
			var newer []byte
			s.fake.FailNext(calendars.ErrTokenExpired)
			s.fake.during("refresh", func() {
				s.fake.UseAccount(otherID)
				s.connect(t, s.artist)
				newer = s.row(t, s.artist).TokenSealed
				s.fake.FailNext(refresh)
			})
			if list := s.list(t, s.artist); len(list) != 3 || list[0] != (choice{otherID, "Principal", true}) {
				t.Errorf("calendars = %+v, want the new account's", list)
			}
			if c := s.row(t, s.artist); newer == nil || !bytes.Equal(c.TokenSealed, newer) || c.Status != "active" {
				t.Errorf("status %q, the newer token kept: %t", c.Status, bytes.Equal(c.TokenSealed, newer))
			}
		})
	}
}

// Two pods, or a job and a request, refresh at once: whoever comes second goes on with the
// token the first one stored.
func TestTwoRefreshesAtOnce(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	var first calendars.Token
	s.fake.FailNext(calendars.ErrTokenExpired)
	s.fake.during("refresh", func() {
		s.fake.FailNext(calendars.ErrTokenExpired)
		if list := s.list(t, s.artist); len(list) != 3 {
			t.Errorf("the first: %+v", list)
		}
		first = s.token(t, s.artist)
	})
	if list := s.list(t, s.artist); len(list) != 3 {
		t.Errorf("the second: %+v", list)
	}
	if got := s.token(t, s.artist); got.Access != first.Access {
		t.Error("the second overwrote the first")
	}
	if got := s.status(t, s.artist); got.Status != "active" {
		t.Errorf("status = %q, want active", got.Status)
	}
}

func TestDisconnectDuringRefresh(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	s.fake.FailNext(calendars.ErrTokenExpired)
	s.fake.during("refresh", func() {
		if rec := s.call(t, s.artist, http.MethodDelete, "/agenda/calendar", nil); rec.Code != http.StatusNoContent {
			t.Errorf("disconnect: %d %s", rec.Code, rec.Body)
		}
	})
	wantError(t, s.call(t, s.artist, http.MethodGet, "/agenda/calendar/calendars", nil), http.StatusConflict, "calendar_not_connected")
	if s.row(t, s.artist) != nil {
		t.Error("a connection came back")
	}
}

func TestRevokedNeedsReauth(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	s.fake.RevokeAccess()
	list := func() { // of a connection whose access is over
		t.Helper()
		wantError(t, s.call(t, s.artist, http.MethodGet, "/agenda/calendar/calendars", nil), http.StatusConflict, "calendar_needs_reauth")
	}
	list()
	if got := s.status(t, s.artist); got.Status != "needs_reauth" || got.AccountLabel == nil {
		t.Errorf("status = %+v", got)
	}
	calls := s.fake.Calls()
	list()
	wantError(t, s.choose(t, s.artist, pessoalID), http.StatusConflict, "calendar_needs_reauth")
	wantError(t, s.choose(t, s.artist), http.StatusConflict, "calendar_needs_reauth")
	if s.fake.Calls() != calls {
		t.Error("a broken connection reached the vendor")
	}
	s.connect(t, s.artist)
	if got := s.status(t, s.artist); got.Status != "active" || len(s.list(t, s.artist)) != 3 {
		t.Errorf("connected again: %+v", got)
	}
	// Refused by the call itself, without an expired token first.
	s.fake.FailNext(vendorapi.ErrReconnect)
	list()
	if got := s.status(t, s.artist); got.Status != "needs_reauth" {
		t.Errorf("status = %q, want needs_reauth", got.Status)
	}
}

// The vendor ends the access while the connection changes under the call. What the row says by
// then is the answer: only a token that has not had its turn is worth another try.
func TestRefusedWhileConnectionChanges(t *testing.T) {
	for name, c := range map[string]struct {
		change       func(*testing.T, *site)
		status       int
		code, stored string // the answer, and the connection's status afterwards
	}{
		"replaced": {func(t *testing.T, s *site) { s.connect(t, s.artist) }, http.StatusServiceUnavailable, "calendar_unavailable", "active"},
		"deleted": {func(t *testing.T, s *site) {
			if rec := s.call(t, s.artist, http.MethodDelete, "/agenda/calendar", nil); rec.Code != http.StatusNoContent {
				t.Errorf("disconnect: %d %s", rec.Code, rec.Body)
			}
		}, http.StatusConflict, "calendar_not_connected", "none"},
		"already broken": {func(t *testing.T, s *site) {
			s.exec(t, s.artist, `UPDATE calendar_connections SET status = 'needs_reauth'`)
		}, http.StatusConflict, "calendar_needs_reauth", "needs_reauth"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			s.connect(t, s.artist)
			s.fake.FailNext(vendorapi.ErrReconnect)
			s.fake.during("list", func() { c.change(t, s) })
			wantError(t, s.call(t, s.artist, http.MethodGet, "/agenda/calendar/calendars", nil), c.status, c.code)
			if got := s.status(t, s.artist); got.Status != c.stored {
				t.Errorf("status = %q, want %q", got.Status, c.stored)
			}
		})
	}
}

func TestLostKeyNeedsReauth(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	calls := s.fake.Calls()
	cfg := s.config()
	cfg.Box = newBox(t, "x")
	s.server = s.serve(cfg)
	wantError(t, s.call(t, s.artist, http.MethodGet, "/agenda/calendar/calendars", nil), http.StatusConflict, "calendar_needs_reauth")
	if got := s.status(t, s.artist); got.Status != "needs_reauth" {
		t.Errorf("status = %q, want needs_reauth", got.Status)
	}
	// It can still be let go: there is nothing to revoke with.
	if rec := s.call(t, s.artist, http.MethodDelete, "/agenda/calendar", nil); rec.Code != http.StatusNoContent || s.row(t, s.artist) != nil {
		t.Errorf("disconnect: %d %s", rec.Code, rec.Body)
	}
	if n := s.fake.Calls() - calls; n != 0 {
		t.Errorf("%d calls to the vendor, want none", n)
	}
	s.connect(t, s.artist)
}

// Which calendar a studio gets: the fake in dev and for the slugs that ask for it, Google for
// the others when it is configured, and none without a key.
func TestOffWithoutConfig(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	calls := s.fake.Calls()
	google := calendars.NewFake(func() time.Time { return fakeNow })
	for name, c := range map[string]struct {
		cfg         calendars.Config
		alpha, beta string // the status of an owner who has not connected
	}{
		"nothing":                   {calendars.Config{Fake: s.fake, FakeSlugs: []string{"alpha"}}, "off", "off"},
		"a key alone":               {calendars.Config{Fake: s.fake, FakeSlugs: []string{"alpha"}, Box: s.box}, "none", "off"},
		"google":                    {calendars.Config{Fake: s.fake, FakeSlugs: []string{"alpha"}, Box: s.box, Vendor: google}, "none", "none"},
		"google without a key":      {calendars.Config{Fake: s.fake, Vendor: google}, "off", "off"},
		"dev":                       {calendars.Config{Fake: s.fake, FakeAll: true, Box: s.box}, "none", "none"},
		"a key and no fake studios": {calendars.Config{Fake: s.fake, Box: s.box}, "off", "off"},
	} {
		t.Run(name, func(t *testing.T) {
			s.server = s.serve(c.cfg)
			s.switchTo(t, &s.owner, s.a)
			if got := s.status(t, s.owner); got.Status != c.alpha {
				t.Errorf("alpha: %q, want %q", got.Status, c.alpha)
			}
			s.switchTo(t, &s.owner, s.b)
			if got := s.status(t, s.owner); got.Status != c.beta {
				t.Errorf("beta: %q, want %q", got.Status, c.beta)
			}
		})
	}

	// alpha connected while it could; now it cannot.
	s.server = s.serve(calendars.Config{Fake: s.fake, PublicBaseURL: "http://app.test"})
	if got := s.status(t, s.artist); got.Status != "off" || got.CanWrite || got.CanReadBusy || got.AccountLabel != nil {
		t.Errorf("status = %+v, want off and nothing else", got)
	}
	wantError(t, s.call(t, s.artist, http.MethodPost, "/agenda/calendar/connect", nil), http.StatusConflict, "calendar_off")
	wantError(t, s.call(t, s.artist, http.MethodGet, "/agenda/calendar/calendars", nil), http.StatusConflict, "calendar_off")
	wantError(t, s.choose(t, s.artist), http.StatusConflict, "calendar_off")
	if got := s.back(t, s.artist.session, url.Values{"code": {"c"}, "state": {"s"}}); got != "failed" {
		t.Errorf("callback: %q, want failed", got)
	}
	if rec := s.call(t, s.artist, http.MethodDelete, "/agenda/calendar", nil); rec.Code != http.StatusNoContent || s.row(t, s.artist) != nil {
		t.Errorf("disconnect: %d %s", rec.Code, rec.Body)
	}
	if s.fake.Calls() != calls || google.Calls() != 0 {
		t.Error("a studio with no calendar reached a vendor")
	}
}

// The studio's own provider answers, not the other one.
func TestFakeSlugsUseTheFake(t *testing.T) {
	s := newSite(t)
	google := calendars.NewFake(func() time.Time { return fakeNow })
	cfg := s.config()
	cfg.FakeAll, cfg.FakeSlugs, cfg.Vendor = false, []string{"alpha"}, google
	s.server = s.serve(cfg)
	s.connect(t, s.owner)
	if s.fake.Calls() != 2 || google.Calls() != 0 {
		t.Fatalf("alpha: fake %d calls, google %d", s.fake.Calls(), google.Calls())
	}
	s.switchTo(t, &s.owner, s.b)
	s.connect(t, s.owner)
	if s.fake.Calls() != 2 || google.Calls() != 2 {
		t.Fatalf("beta: fake %d calls, google %d", s.fake.Calls(), google.Calls())
	}
}

func TestUpdateRefusesOwnAndUnknown(t *testing.T) {
	s := newSite(t)
	wantError(t, s.choose(t, s.artist, principalID), http.StatusConflict, "calendar_not_connected")
	wantError(t, s.call(t, s.artist, http.MethodGet, "/agenda/calendar/calendars", nil), http.StatusConflict, "calendar_not_connected")
	s.start(t, s.artist)
	wantError(t, s.choose(t, s.artist, principalID), http.StatusConflict, "calendar_not_connected")
	s.connect(t, s.artist)
	own, err := s.fake.CreateCalendar(context.Background(), s.token(t, s.artist), "alpha", "Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	s.exec(t, s.artist, `UPDATE calendar_connections SET app_calendar_id = $1`, own)
	for _, c := range s.list(t, s.artist) {
		if c.ID == own {
			t.Error("the list offers the app's own calendar")
		}
	}
	many := make([]string, 21)
	for i := range many {
		many[i] = principalID
	}
	for name, ids := range map[string][]string{
		"the app's own": {principalID, own}, "unknown": {"stranger@example.com"}, "over 20": many, "not a real id": {"primary"},
	} {
		if rec := s.choose(t, s.artist, ids...); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", name, rec.Code, rec.Body)
		}
	}
	wantError(t, s.call(t, s.artist, http.MethodPatch, "/agenda/calendar", map[string]any{}), http.StatusUnprocessableEntity, "invalid_calendars")
	if got := s.row(t, s.artist).BusyCalendarIds; !slices.Equal(got, []string{principalID}) {
		t.Fatalf("busy = %v after refusals, want it unchanged", got)
	}
	got := want[status](t, s.choose(t, s.artist, familiaID, pessoalID, familiaID), http.StatusOK)
	if got.Status != "active" || !got.CanReadBusy {
		t.Errorf("answer = %+v", got)
	}
	if got := s.row(t, s.artist).BusyCalendarIds; !slices.Equal(got, []string{familiaID, pessoalID}) {
		t.Errorf("busy = %v", got)
	}
	if rec := s.choose(t, s.artist); rec.Code != http.StatusOK || len(s.row(t, s.artist).BusyCalendarIds) != 0 {
		t.Errorf("choosing none: %d %s", rec.Code, rec.Body)
	}
}

// A calendar that is no longer chosen is not named as unreadable any more. With none chosen
// there is no reading either (ruling R77).
func TestUpdateForgetsUnreadable(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	if rec := s.choose(t, s.artist, familiaID, pessoalID); rec.Code != http.StatusOK {
		t.Fatalf("choose: %d %s", rec.Code, rec.Body)
	}
	s.exec(t, s.artist, `UPDATE calendar_connections SET unreadable_calendar_ids = busy_calendar_ids, last_read_at = now()`)
	for _, ids := range [][]string{{principalID, pessoalID}, {}} {
		got := want[status](t, s.choose(t, s.artist, ids...), http.StatusOK)
		still := slices.DeleteFunc([]string{pessoalID}, func(id string) bool { return !slices.Contains(ids, id) })
		if !slices.Equal(got.Unreadable, still) || (got.LastReadAt == nil) != (len(ids) == 0) {
			t.Errorf("choosing %v: unreadable %v, read %v; want %v, and a reading while any is chosen", ids, got.Unreadable, got.LastReadAt, still)
		}
	}
}

// The account changes between the list a choice is checked against and the choice's saving.
func TestUpdateWhileAccountChanges(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	s.fake.during("list", func() {
		s.fake.UseAccount(otherID)
		s.connect(t, s.artist)
	})
	wantError(t, s.choose(t, s.artist, principalID), http.StatusUnprocessableEntity, "invalid_calendars")
	if got := s.row(t, s.artist).BusyCalendarIds; !slices.Equal(got, []string{otherID}) {
		t.Errorf("busy = %v, want the new account's primary", got)
	}
}

// connectedWithBlocks gives m a connection with a block read through it and an event in it.
func (s *site) connectedWithBlocks(t *testing.T, m member) {
	t.Helper()
	s.connect(t, m)
	id, appointment := s.row(t, m).ID, uuid.New()
	s.exec(t, m, `INSERT INTO busy_blocks (tenant_id, artist_user_id, starts_at, ends_at, source, connection_id)
		VALUES ($1, $2, now(), now() + interval '1 hour', 'google', $3), ($1, $2, now(), now() + interval '1 hour', 'manual', NULL)`, m.studio, m.id, id)
	s.exec(t, m, `INSERT INTO appointments (tenant_id, id, artist_user_id, service_name, status, expires_at, starts_at, ends_at, time_set_at, name, phone_e164)
		VALUES ($1, $2, $3, 'x', 'requested', now() + interval '1 hour', now() + interval '1 day', now() + interval '25 hours', now(), 'x', '+351912345678')`, m.studio, appointment, m.id)
	s.exec(t, m, `INSERT INTO calendar_events (tenant_id, appointment_id, connection_id, synced_revision) VALUES ($1, $2, $3, 1)`, m.studio, appointment, id)
}

func TestDisconnect(t *testing.T) {
	for name, revoke := range map[string]error{
		"revoked": nil, "revoke fails": &vendorapi.RetryAfterError{After: time.Minute}, "revoke is refused": &vendorapi.PermanentError{Code: "oauth_refused"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			s.connectedWithBlocks(t, s.owner)
			s.connectedWithBlocks(t, s.artist)
			tok := s.token(t, s.artist)
			s.fake.FailNext(revoke)
			for range 2 {
				if rec := s.call(t, s.artist, http.MethodDelete, "/agenda/calendar", nil); rec.Code != http.StatusNoContent {
					t.Fatalf("disconnect: %d %s", rec.Code, rec.Body)
				}
			}
			if got := s.status(t, s.artist); got.Status != "none" {
				t.Errorf("status = %q, want none", got.Status)
			}
			_, err := s.fake.Fake.Refresh(context.Background(), tok)
			if (err != nil) != (revoke == nil) {
				t.Errorf("the token afterwards: %v", err)
			}
			// The colleague's stay, and so does what the artist entered by hand.
			if n := s.count(t, s.artist, `SELECT count(*) FROM busy_blocks WHERE artist_user_id = $1`, s.artist.id); n != 1 {
				t.Errorf("%d blocks left, want the manual one", n)
			}
			if n := s.count(t, s.owner, `SELECT count(*) FROM busy_blocks WHERE artist_user_id = $1`, s.owner.id); n != 2 {
				t.Errorf("%d blocks of the owner, want 2", n)
			}
			if n := s.count(t, s.artist, `SELECT count(*) FROM calendar_events`); n != 1 {
				t.Errorf("%d calendar events, want the owner's", n)
			}
			if n := s.count(t, s.artist, `SELECT count(*) FROM appointments`); n != 2 {
				t.Errorf("%d sessions, want both", n)
			}
		})
	}
}

// The row goes first (ruling R71): a job that ran while the access is being ended would find it
// over, and mail an artist who is leaving. What follows does not hang on the request.
func TestDisconnectForgetsFirst(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	tok := s.token(t, s.artist)
	p := tenancy.Principal{UserID: s.artist.id, TenantID: s.artist.studio, Role: "artist"}
	calls, asked := s.fake.Calls(), false
	ctx, leave := context.WithCancel(context.Background())
	s.fake.during("revoke", func() {
		asked = true
		if s.row(t, s.artist) != nil {
			t.Error("the connection is still there while the access is being ended")
		}
		// A second tab at the same moment has nothing left to end.
		if rec := s.call(t, s.artist, http.MethodDelete, "/agenda/calendar", nil); rec.Code != http.StatusNoContent {
			t.Errorf("the second disconnect: %d %s", rec.Code, rec.Body)
		}
		leave()
	})
	if err := s.service(s.config()).Disconnect(ctx, p); err != nil {
		t.Fatal(err)
	}
	if n := s.fake.Calls() - calls; !asked || n != 1 {
		t.Errorf("%d calls to the vendor, want the one that ends the access", n)
	}
	if _, err := s.fake.Fake.Refresh(context.Background(), tok); !errors.Is(err, vendorapi.ErrReconnect) {
		t.Errorf("the token afterwards: %v, want ErrReconnect", err)
	}

	// The browser may have left before anything happened.
	s.connect(t, s.artist)
	if err := s.service(s.config()).Disconnect(ctx, p); err != nil {
		t.Fatal(err)
	}
	if s.row(t, s.artist) != nil {
		t.Error("the connection stays when the browser leaves")
	}
}

// Someone who starts and gives up can take it back: the state no longer works.
func TestDisconnectPending(t *testing.T) {
	s := newSite(t)
	query := s.start(t, s.artist)
	if rec := s.call(t, s.artist, http.MethodDelete, "/agenda/calendar", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("disconnect: %d %s", rec.Code, rec.Body)
	}
	if got := s.back(t, s.artist.session, query); got != "failed" {
		t.Errorf("callback: %q, want failed", got)
	}
	if n := s.fake.Calls(); n != 0 {
		t.Errorf("%d calls to the vendor, want none", n)
	}
}

func TestStatusNeverCallsVendor(t *testing.T) {
	s := newSite(t)
	s.status(t, s.artist)
	s.start(t, s.artist)
	s.status(t, s.artist)
	if n := s.fake.Calls(); n != 0 {
		t.Errorf("%d calls before connecting, want none", n)
	}
	s.connect(t, s.artist)
	calls := s.fake.Calls()
	s.status(t, s.artist)
	s.fake.RevokeAccess()
	if got := s.status(t, s.artist); got.Status != "active" {
		t.Errorf("status = %q, want what is stored", got.Status)
	}
	if n := s.fake.Calls() - calls; n != 0 {
		t.Errorf("%d calls, want none", n)
	}
}

func TestVendorUnavailable(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	list := func() {
		t.Helper()
		log.Reset()
		wantError(t, s.call(t, s.artist, http.MethodGet, "/agenda/calendar/calendars", nil), http.StatusServiceUnavailable, "calendar_unavailable")
	}
	s.fake.FailNext(&vendorapi.PermanentError{Code: "api_not_enabled"})
	list()
	if !strings.Contains(log.String(), `"code":"api_not_enabled"`) {
		t.Errorf("the log does not hold the code: %s", log.String())
	}
	s.fake.FailNext(&vendorapi.RetryAfterError{After: time.Minute})
	list()
	// From the refresh.
	s.fake.FailNext(calendars.ErrTokenExpired, &vendorapi.PermanentError{Code: "oauth_refused"})
	list()
	if !strings.Contains(log.String(), `"code":"oauth_refused"`) {
		t.Errorf("the log does not hold the code: %s", log.String())
	}
	s.fake.FailNext(&vendorapi.RetryAfterError{After: time.Minute})
	wantError(t, s.choose(t, s.artist, pessoalID), http.StatusServiceUnavailable, "calendar_unavailable")
	if got := s.status(t, s.artist); got.Status != "active" {
		t.Errorf("status = %q, want active", got.Status)
	}
}
