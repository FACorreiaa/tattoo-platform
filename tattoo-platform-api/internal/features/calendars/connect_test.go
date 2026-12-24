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
	"sync"
	"testing"
	"time"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/token"
	"tt-platform-api/internal/platform/vendorapi"
)

func TestConnect(t *testing.T) {
	s := newSite(t)
	if got := s.status(t, s.artist); got.Status != "none" || got.CanWrite || got.CanReadBusy || got.Unreadable == nil {
		t.Fatalf("before: %+v", got)
	}
	query := s.start(t, s.artist)
	if got := s.status(t, s.artist); got.Status != "none" {
		t.Fatalf("a connection that was only started is %q, want none", got.Status)
	}
	if got := s.back(t, s.artist.session, query); got != "connected" {
		t.Fatalf("outcome = %q", got)
	}
	got := s.status(t, s.artist)
	if got.Status != "active" || !got.CanWrite || !got.CanReadBusy || got.AccountLabel == nil || *got.AccountLabel != principalID || got.LastReadAt != nil {
		t.Fatalf("after: %+v", got)
	}
	wantList := []choice{{principalID, "Principal", true}, {familiaID, "Família", false}, {pessoalID, "Pessoal", false}}
	if list := s.list(t, s.artist); !slices.Equal(list, wantList) {
		t.Errorf("calendars = %+v, want %+v", list, wantList)
	}
	// It is the artist's own: a colleague has none, and what they do does not reach it.
	if got := s.status(t, s.owner); got.Status != "none" {
		t.Errorf("the owner's status = %q, want none", got.Status)
	}
	if rec := s.call(t, s.owner, http.MethodDelete, "/agenda/calendar", nil); rec.Code != http.StatusNoContent {
		t.Errorf("the owner disconnecting nothing: %d %s", rec.Code, rec.Body)
	}
	if got := s.status(t, s.artist); got.Status != "active" {
		t.Errorf("after the owner disconnected: %q", got.Status)
	}
}

func TestStateSingleUse(t *testing.T) {
	s := newSite(t)
	query := s.start(t, s.artist)
	if c := s.row(t, s.artist); !bytes.Equal(c.StateHash, token.Hash(query.Get("state"))) {
		t.Fatal("the row must hold the hash of the state")
	}
	outcomes := make([]string, 8)
	var wg sync.WaitGroup
	for i := range outcomes {
		wg.Go(func() { outcomes[i] = s.back(t, s.artist.session, query) })
	}
	wg.Wait()
	slices.Sort(outcomes)
	if outcomes[0] != "connected" || outcomes[1] != "failed" || outcomes[7] != "failed" {
		t.Fatalf("outcomes = %q, want one connected", outcomes)
	}
	if n := s.fake.Calls(); n != 2 { // one Exchange and one ListCalendars
		t.Errorf("%d calls to the vendor, want 2", n)
	}
	before := s.row(t, s.artist)
	if got := s.back(t, s.artist.session, query); got != "failed" {
		t.Errorf("once more: %q, want failed", got)
	}
	if after := s.row(t, s.artist); after.Status != "active" || !bytes.Equal(after.TokenSealed, before.TokenSealed) {
		t.Error("a used state changed the connection")
	}
	// Only the last sign-in that started counts.
	first, second := s.start(t, s.artist), s.start(t, s.artist)
	if got := s.back(t, s.artist.session, first); got != "failed" {
		t.Errorf("the state of an earlier tab: %q, want failed", got)
	}
	if got := s.back(t, s.artist.session, second); got != "connected" {
		t.Errorf("the state of the last tab: %q, want connected", got)
	}
}

func TestStateOtherUser(t *testing.T) {
	s := newSite(t)
	query := s.start(t, s.owner)
	s.start(t, s.artist)
	if got := s.back(t, s.artist.session, query); got != "failed" {
		t.Errorf("another artist's state: %q, want failed", got)
	}
	if n := s.fake.Calls(); n != 0 {
		t.Errorf("%d calls to the vendor, want none", n)
	}
	if got := s.status(t, s.artist); got.Status != "none" {
		t.Errorf("status = %q, want none", got.Status)
	}
	if got := s.back(t, s.owner.session, query); got != "connected" {
		t.Errorf("its own user after that: %q, want connected", got)
	}
}

func TestStateOtherStudio(t *testing.T) {
	s := newSite(t)
	query := s.start(t, s.owner)
	s.switchTo(t, &s.owner, s.b)
	s.start(t, s.owner)
	if got := s.back(t, s.owner.session, query); got != "failed" {
		t.Errorf("a state of another studio: %q, want failed", got)
	}
	if n := s.fake.Calls(); n != 0 {
		t.Errorf("%d calls to the vendor, want none", n)
	}
	if c := s.row(t, s.owner); c == nil || c.Status != "pending" {
		t.Errorf("beta's row = %+v, want it pending", c)
	}
	s.switchTo(t, &s.owner, s.a)
	if got := s.back(t, s.owner.session, query); got != "connected" {
		t.Errorf("back in its studio: %q, want connected", got)
	}
}

func TestStateExpired(t *testing.T) {
	s := newSite(t)
	query := s.start(t, s.artist)
	s.offset.Store(int64(10 * time.Minute))
	if got := s.back(t, s.artist.session, query); got != "failed" {
		t.Errorf("after ten minutes: %q, want failed", got)
	}
	s.offset.Store(0)
	if got := s.back(t, s.artist.session, query); got != "failed" {
		t.Errorf("an expired state once more: %q, want failed: it was used up", got)
	}
	if n := s.fake.Calls(); n != 0 {
		t.Errorf("%d calls to the vendor, want none", n)
	}
	query = s.start(t, s.artist)
	s.offset.Store(int64(10*time.Minute - time.Second))
	if got := s.back(t, s.artist.session, query); got != "connected" {
		t.Errorf("a second before: %q, want connected", got)
	}
}

// Starting again and giving up, in any way, leaves a working connection as it was.
func TestAbandonedReconnectKeepsConnection(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	before := s.row(t, s.artist)
	same := func(name string) {
		t.Helper()
		after := s.row(t, s.artist)
		if after.Status != "active" || !bytes.Equal(after.TokenSealed, before.TokenSealed) || !slices.Equal(after.BusyCalendarIds, before.BusyCalendarIds) {
			t.Fatalf("%s: the connection changed", name)
		}
		if got := s.status(t, s.artist); got.Status != "active" {
			t.Fatalf("%s: status = %q", name, got.Status)
		}
		if len(s.list(t, s.artist)) != 3 {
			t.Fatalf("%s: the token no longer works", name)
		}
	}
	query := s.start(t, s.artist)
	same("started")
	if got := s.back(t, s.artist.session, url.Values{"error": {"access_denied"}, "state": query["state"]}); got != "denied" {
		t.Fatalf("outcome = %q, want denied", got)
	}
	same("denied")
	for _, failure := range []error{vendorapi.ErrReconnect, &vendorapi.RetryAfterError{After: time.Minute}, &vendorapi.PermanentError{Code: "oauth_refused"}} {
		query = s.start(t, s.artist)
		s.fake.FailNext(failure)
		if got := s.back(t, s.artist.session, query); got != "failed" {
			t.Fatalf("Exchange answering %v ended as %q, want failed", failure, got)
		}
		same(failure.Error())
	}
}

func TestDenied(t *testing.T) {
	s := newSite(t)
	query := s.start(t, s.artist)
	refused := url.Values{"error": {"access_denied"}, "state": query["state"]}
	if _, err := sqlc.New(s.d.Owner).EnsureUserByEmail(t.Context(), "nowhere@example.test"); err != nil {
		t.Fatal(err)
	}
	nowhere := identitytest.SignIn(t, s.d, s.idSvc, s.outbox, "nowhere@example.test") // in no studio
	for name, c := range map[string]struct {
		session string
		query   url.Values
	}{
		"no session":      {"", refused},
		"no studio":       {nowhere, refused},
		"unknown session": {"x", refused},
		"no state":        {s.artist.session, url.Values{"error": {"access_denied"}}},
		"wrong state":     {s.artist.session, url.Values{"error": {"access_denied"}, "state": {"x"}}},
		"nothing at all":  {s.artist.session, url.Values{}},
	} {
		if got := s.back(t, c.session, c.query); got != "failed" {
			t.Errorf("%s: %q, want failed", name, got)
		}
	}
	if got := s.back(t, s.artist.session, refused); got != "denied" {
		t.Errorf("a refusal: %q, want denied", got)
	}
	if got := s.back(t, s.artist.session, refused); got != "failed" {
		t.Errorf("the same refusal again: %q, want failed", got)
	}
	query = s.start(t, s.artist)
	if got := s.back(t, s.artist.session, url.Values{"error": {"server_error"}, "code": {"c"}, "state": query["state"]}); got != "failed" {
		t.Errorf("another error: %q, want failed", got)
	}
	query = s.start(t, s.artist)
	if got := s.back(t, s.artist.session, url.Values{"state": query["state"]}); got != "failed" {
		t.Errorf("no code: %q, want failed", got)
	}
	if n := s.fake.Calls(); n != 0 {
		t.Errorf("%d calls to the vendor, want none", n)
	}
	if got := s.status(t, s.artist); got.Status != "none" {
		t.Errorf("status = %q, want none", got.Status)
	}
}

// The fake would answer anyway, so what proves the permission is that nobody asked it.
func TestPartialScopes(t *testing.T) {
	s := newSite(t)
	s.fake.Untick(calendars.ScopeCalendarList)
	s.connect(t, s.artist)
	if n := s.fake.Calls(); n != 1 {
		t.Errorf("%d calls to the vendor, want the Exchange alone", n)
	}
	if got := s.status(t, s.artist); got.Status != "active" || !got.CanWrite || got.CanReadBusy || got.AccountLabel != nil {
		t.Errorf("status = %+v", got)
	}
	if list := s.list(t, s.artist); len(list) != 0 {
		t.Errorf("calendars = %+v, want none", list)
	}
	wantError(t, s.choose(t, s.artist, pessoalID), http.StatusUnprocessableEntity, "invalid_calendars")
	if n := s.fake.Calls(); n != 1 {
		t.Errorf("%d calls to the vendor, want still 1", n)
	}

	s.fake.Untick(calendars.ScopeAppCalendars, calendars.ScopeFreeBusy)
	s.connect(t, s.artist)
	if got := s.status(t, s.artist); got.CanWrite || got.CanReadBusy || got.AccountLabel == nil {
		t.Errorf("with the list alone: %+v", got)
	}
}

// What a list that fails costs is the label and the first choice, never the connection.
func TestCallbackWithoutList(t *testing.T) {
	s := newSite(t)
	for _, failure := range []error{&vendorapi.RetryAfterError{After: time.Minute}, vendorapi.ErrReconnect, calendars.ErrTokenExpired} {
		s.fake.FailNext(nil, failure)
		s.connect(t, s.artist)
		if got := s.status(t, s.artist); got.Status != "active" || !got.CanReadBusy || got.AccountLabel != nil {
			t.Errorf("%v: status = %+v", failure, got)
		}
	}
	// The next time it is read, the account is known and its primary is the first choice.
	s.connect(t, s.artist)
	if c := s.row(t, s.artist); c.AccountLabel == nil || !slices.Equal(c.BusyCalendarIds, []string{principalID}) {
		t.Errorf("label %v, busy %v", c.AccountLabel, c.BusyCalendarIds)
	}
}

func TestOtherAccountSwitchesSelection(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	if rec := s.choose(t, s.artist, pessoalID); rec.Code != http.StatusOK {
		t.Fatalf("choose: %d %s", rec.Code, rec.Body)
	}
	used := func() {
		s.exec(t, s.artist, `UPDATE calendar_connections SET app_calendar_id = 'app', unreadable_calendar_ids = '{pessoal@example.com}', last_read_at = now()`)
	}
	used()
	check := func(name, label, app string, busy, unreadable []string, read bool) {
		t.Helper()
		c := s.row(t, s.artist)
		deref := func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		}
		if deref(c.AccountLabel) != label || deref(c.AppCalendarID) != app || !slices.Equal(c.BusyCalendarIds, busy) ||
			!slices.Equal(c.UnreadableCalendarIds, unreadable) || (c.LastReadAt != nil) != read {
			t.Errorf("%s: label %q, app %q, busy %v, unreadable %v, read %t", name,
				deref(c.AccountLabel), deref(c.AppCalendarID), c.BusyCalendarIds, c.UnreadableCalendarIds, c.LastReadAt != nil)
		}
	}
	mine := []string{pessoalID}
	s.connect(t, s.artist)
	check("the same account", principalID, "app", mine, mine, true)

	// A calendar that is no longer chosen does not stay among the unreadable ones.
	s.exec(t, s.artist, `UPDATE calendar_connections SET unreadable_calendar_ids = '{principal@example.com,pessoal@example.com}'`)
	s.connect(t, s.artist)
	check("the same account with a stale id", principalID, "app", mine, mine, true)

	// Unknown: what was chosen stays, and neither the label nor the last reading claims the old
	// account.
	s.fake.Untick(calendars.ScopeCalendarList)
	s.connect(t, s.artist)
	check("an unknown account", "", "app", mine, []string{}, false)
	used()
	s.connect(t, s.artist)
	check("an unknown account again", "", "app", mine, []string{}, false)
	// What was read in between was read from an account nobody could name.
	used()
	s.fake.Untick()
	s.connect(t, s.artist)
	check("known again", principalID, "app", mine, []string{}, false)

	used()
	s.fake.UseAccount(otherID)
	s.connect(t, s.artist)
	check("another account", otherID, "", []string{otherID}, []string{}, false)

	// Emptied by hand, it stays empty.
	if rec := s.choose(t, s.artist); rec.Code != http.StatusOK {
		t.Fatalf("choose none: %d %s", rec.Code, rec.Body)
	}
	s.fake.UseAccount(otherID)
	s.connect(t, s.artist)
	check("the same account with none chosen", otherID, "", []string{}, []string{}, false)
}

// An unknown account in between: what was chosen in the first one does not stay with another.
func TestUnknownThenOtherAccount(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.artist)
	s.exec(t, s.artist, `UPDATE calendar_connections SET busy_calendar_ids = '{principal@example.com}'`)
	s.fake.Untick(calendars.ScopeCalendarList)
	s.connect(t, s.artist)
	s.fake.Untick()
	s.fake.UseAccount(otherID)
	s.connect(t, s.artist)
	if c := s.row(t, s.artist); !slices.Equal(c.BusyCalendarIds, []string{otherID}) {
		t.Errorf("busy = %v, want the primary of the account that is connected now", c.BusyCalendarIds)
	}
}

// Disconnecting in another tab while the browser is on its way back leaves nothing connected.
func TestDisconnectDuringCallback(t *testing.T) {
	s := newSite(t)
	query := s.start(t, s.artist)
	s.fake.during("exchange", func() {
		if rec := s.call(t, s.artist, http.MethodDelete, "/agenda/calendar", nil); rec.Code != http.StatusNoContent {
			t.Errorf("disconnect: %d %s", rec.Code, rec.Body)
		}
	})
	if got := s.back(t, s.artist.session, query); got != "failed" {
		t.Errorf("outcome = %q, want failed", got)
	}
	if c := s.row(t, s.artist); c != nil {
		t.Errorf("a connection is left: %s", c.Status)
	}
}

// The code works once, so once there is a token for it, it is stored though the browser left.
func TestCallbackAfterBrowserLeft(t *testing.T) {
	s := newSite(t)
	query := s.start(t, s.artist)
	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	s.fake.during("exchange", leave)
	p := tenancy.Principal{UserID: s.artist.id, TenantID: s.artist.studio, Role: "artist"}
	if err := s.service(s.config()).Callback(ctx, p, query.Get("code"), query.Get("state"), ""); err != nil {
		t.Fatal(err)
	}
	if got := s.status(t, s.artist); got.Status != "active" || got.AccountLabel == nil {
		t.Errorf("status = %+v, want it active with its account", got)
	}
	if !s.fake.limited.Load() {
		t.Error("the list of the calendars has no limit on its time")
	}
}

// A sign-in that ends does not use up another one that started meanwhile.
func TestCallbackKeepsNewerState(t *testing.T) {
	s := newSite(t)
	var second url.Values
	s.fake.during("exchange", func() { second = s.start(t, s.artist) })
	s.connect(t, s.artist)
	if got := s.back(t, s.artist.session, second); got != "connected" {
		t.Errorf("the second tab: %q, want connected", got)
	}
}

func TestAssistantCannotConnect(t *testing.T) {
	s := newSite(t)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/agenda/calendar", nil},
		{http.MethodPost, "/agenda/calendar/connect", nil},
		{http.MethodGet, "/agenda/calendar/calendars", nil},
		{http.MethodPatch, "/agenda/calendar", map[string]any{"busyCalendarIds": []string{}}},
		{http.MethodDelete, "/agenda/calendar", nil},
	} {
		wantError(t, s.call(t, s.assistant, c.method, c.path, c.body), http.StatusNotFound, "artist_not_found")
	}
	s.exec(t, s.assistant, `INSERT INTO calendar_connections (tenant_id, user_id, state_hash, state_expires_at) VALUES ($1, $2, $3, $4)`,
		s.a.ID, s.assistant.id, token.Hash("state"), fakeNow.Add(time.Minute))
	if got := s.back(t, s.assistant.session, url.Values{"code": {"c"}, "state": {"state"}}); got != "failed" {
		t.Errorf("callback: %q, want failed", got)
	}
	if n := s.fake.Calls(); n != 0 {
		t.Errorf("%d calls to the vendor, want none", n)
	}
}

func TestGuestCannotConnect(t *testing.T) {
	s := newSite(t)
	wantError(t, s.call(t, s.guest, http.MethodPost, "/agenda/calendar/connect", nil), http.StatusForbidden, "guest_spot_inactive")
	s.exec(t, s.guest, `INSERT INTO calendar_connections (tenant_id, user_id, state_hash, state_expires_at) VALUES ($1, $2, $3, $4)`,
		s.a.ID, s.guest.id, token.Hash("state"), fakeNow.Add(time.Minute))
	if got := s.back(t, s.guest.session, url.Values{"code": {"c"}, "state": {"state"}}); got != "failed" {
		t.Errorf("callback: %q, want failed", got)
	}
	// The service holds without the access guard, for an active guest too.
	svc, ctx := s.service(s.config()), context.Background()
	p := tenancy.Principal{UserID: s.guest.id, TenantID: s.a.ID, Role: "guest", GuestActive: true}
	_, connect := svc.Connect(ctx, p)
	_, get := svc.Get(ctx, p)
	_, list := svc.ListCalendars(ctx, p)
	_, update := svc.Update(ctx, p, calendars.UpdateInput{BusyCalendarIDs: []string{}})
	for name, err := range map[string]error{
		"Connect": connect, "Get": get, "ListCalendars": list, "Update": update,
		"Callback": svc.Callback(ctx, p, "c", "state", ""), "Disconnect": svc.Disconnect(ctx, p),
	} {
		if !errors.Is(err, calendars.ErrArtistNotFound) {
			t.Errorf("%s as a guest: %v, want ErrArtistNotFound", name, err)
		}
	}
	if n := s.fake.Calls(); n != 0 {
		t.Errorf("%d calls to the vendor, want none", n)
	}
}

// echoing is a vendor whose failure names what it was given, which the port forbids. What the
// callback logs must hold even then.
type echoing struct{ *hooked }

func (e echoing) Exchange(_ context.Context, code, _ string) (calendars.Token, error) {
	return calendars.Token{}, errors.New("bad code " + code)
}

func TestCallbackNotLogged(t *testing.T) {
	s := newSite(t)
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	const code = "code-that-must-not-be-logged"
	secrets := []string{code, "a-made-up-state", "vendor-text"}
	next := func() url.Values {
		q := s.start(t, s.artist)
		q.Set("code", code)
		secrets = append(secrets, q.Get("state"))
		return q
	}
	outcomes := []string{
		s.back(t, s.artist.session, next()),
		s.back(t, "", next()),
		s.back(t, s.artist.session, url.Values{"code": {code}, "state": {"a-made-up-state"}}),
	}
	q := next()
	q.Set("error", "vendor-text")
	outcomes = append(outcomes, s.back(t, s.artist.session, q))
	q = next()
	s.fake.FailNext(&vendorapi.PermanentError{Code: "oauth_refused"})
	outcomes = append(outcomes, s.back(t, s.artist.session, q))
	cfg := s.config()
	cfg.Fake = echoing{s.fake}
	s.server = s.serve(cfg)
	outcomes = append(outcomes, s.back(t, s.artist.session, next()))
	if want := []string{"connected", "failed", "failed", "failed", "failed", "failed"}; !slices.Equal(outcomes, want) {
		t.Fatalf("outcomes = %q, want %q", outcomes, want)
	}

	text := log.String()
	if n := strings.Count(text, `"path":"/oauth/google/callback"`); n < 6 {
		t.Fatalf("%d request lines for the callback, want one each: the capture does not work", n)
	}
	if !strings.Contains(text, "oauth_refused") {
		t.Error("the log does not say why the vendor refused")
	}
	for _, secret := range append(secrets, "fake-access-", "fake-refresh-") {
		if strings.Contains(text, secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
}
