package calendars_test

import (
	"errors"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/features/calendars/calendartest"
	"tt-platform-api/internal/platform/vendorapi"
)

var fakeNow = time.Date(2027, 3, 20, 9, 0, 0, 0, time.UTC)

func newFake() *calendars.Fake {
	return calendars.NewFake(func() time.Time { return fakeNow })
}

func TestFakeContract(t *testing.T) {
	calendartest.Run(t, func(*testing.T) calendartest.Subject {
		f := newFake()
		return calendartest.Subject{Calendar: f, Events: f.Events, MarkUnreadable: f.MarkUnreadable}
	})
}

func TestTokenPermissions(t *testing.T) {
	for _, tc := range []struct {
		name            string
		scopes          []string
		write, readBusy bool
	}{
		{"all", []string{calendars.ScopeAppCalendars, calendars.ScopeCalendarList, calendars.ScopeFreeBusy}, true, true},
		{"none", nil, false, false},
		{"write only", []string{calendars.ScopeAppCalendars}, true, false},
		{"no list", []string{calendars.ScopeAppCalendars, calendars.ScopeFreeBusy}, true, false},
		{"no freebusy", []string{calendars.ScopeAppCalendars, calendars.ScopeCalendarList}, true, false},
		{"read only", []string{calendars.ScopeFreeBusy, calendars.ScopeCalendarList}, false, true},
	} {
		tok := calendars.Token{Scopes: tc.scopes}
		if tok.CanWrite() != tc.write || tok.CanReadBusy() != tc.readBusy {
			t.Errorf("%s: CanWrite %t, CanReadBusy %t; want %t, %t", tc.name, tok.CanWrite(), tok.CanReadBusy(), tc.write, tc.readBusy)
		}
	}
}

// The browser comes straight back, with a code Exchange takes and the state it left with.
func TestFakeAuthorizeURLComesBack(t *testing.T) {
	f := newFake()
	u, err := url.Parse(f.AuthorizeURL("st&te", calendartest.RedirectURL+"?a=b"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("state") != "st&te" || q.Get("code") == "" || q.Get("a") != "b" || len(q) != 3 {
		t.Errorf("query = %v", q)
	}
	if u.RawQuery = ""; u.String() != calendartest.RedirectURL {
		t.Errorf("address = %s", u)
	}
	tok, err := f.Exchange(t.Context(), q.Get("code"), calendartest.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	if want := fakeNow.Add(time.Hour); !tok.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v", tok.ExpiresAt, want)
	}
	if _, err := f.Exchange(t.Context(), "", calendartest.RedirectURL); !errors.Is(err, vendorapi.ErrReconnect) {
		t.Errorf("Exchange of no code = %v, want ErrReconnect", err)
	}
}

// Dev restarts often: a new fake takes the token and the calendar an older one gave.
func TestFakeSurvivesRestart(t *testing.T) {
	old := newFake()
	tok, err := old.Exchange(t.Context(), "code", calendartest.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	id, err := old.CreateCalendar(t.Context(), tok, "Estúdio", "Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}

	f := newFake()
	e := calendars.Event{ID: "abcde", Title: "Fineline", Start: fakeNow, End: fakeNow.Add(time.Hour), TimeZone: "Europe/Lisbon"}
	if err := f.PutEvent(t.Context(), tok, id, e); err != nil {
		t.Fatalf("PutEvent: %v", err)
	}
	if got := f.Events(id); len(got) != 1 || got[0] != e {
		t.Errorf("Events = %+v", got)
	}
	if _, err := f.Refresh(t.Context(), tok); err != nil {
		t.Errorf("Refresh: %v", err)
	}
	if _, failed, err := f.FreeBusy(t.Context(), tok, []string{id}, calendartest.From, calendartest.To); err != nil || failed != nil {
		t.Errorf("FreeBusy of the app's calendar: %q, %v", failed, err)
	}
	// The app may write only to a calendar it made.
	list, err := f.ListCalendars(t.Context(), tok)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.PutEvent(t.Context(), tok, list[0].ID, e); !errors.Is(err, calendars.ErrCalendarGone) {
		t.Errorf("PutEvent into a calendar of the person = %v, want ErrCalendarGone", err)
	}
	if _, err := f.ListCalendars(t.Context(), calendars.Token{}); !errors.Is(err, calendars.ErrTokenExpired) {
		t.Errorf("ListCalendars with no token = %v, want ErrTokenExpired", err)
	}
	if _, err := f.Refresh(t.Context(), calendars.Token{}); !errors.Is(err, vendorapi.ErrReconnect) {
		t.Errorf("Refresh with no token = %v, want ErrReconnect", err)
	}
}

// The list holds the calendars this person's app made, so that whoever shows it has to leave
// them out, until they are dropped. Someone else's are not in it.
func TestFakeListsMadeCalendars(t *testing.T) {
	f := newFake()
	tok, _ := connected(t, f)
	other, _ := connected(t, f)
	id, err := f.CreateCalendar(t.Context(), tok, "Estúdio", "Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	made := calendars.Info{ID: id, Name: "Estúdio"}
	lists := func(tok calendars.Token) bool {
		list, err := f.ListCalendars(t.Context(), tok)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(list, made)
	}
	if !lists(tok) || lists(other) {
		t.Errorf("listed for its owner: %t, for another: %t; want true, false", lists(tok), lists(other))
	}
	if f.DropCalendar(id); lists(tok) {
		t.Error("a dropped calendar is still listed")
	}
}

// A span that only partly falls in the range counts, and one that touches it does not.
func TestFakeBusyAtTheEdges(t *testing.T) {
	f := newFake()
	tok, ids := connected(t, f)
	pessoal := calendartest.PessoalBusy()[0] // Monday 10:00 to 12:00
	for _, tc := range []struct {
		name     string
		from, to time.Time
		want     int
	}{
		{"inside it", pessoal.Start.Add(30 * time.Minute), pessoal.Start.Add(time.Hour), 1},
		{"ends as it starts", pessoal.Start.Add(-time.Hour), pessoal.Start, 0},
		{"starts as it ends", pessoal.End, pessoal.End.Add(time.Hour), 0},
	} {
		busy, _, err := f.FreeBusy(t.Context(), tok, []string{ids["Pessoal"], ids["Pessoal"]}, tc.from, tc.to)
		if err != nil || len(busy) != tc.want {
			t.Errorf("%s: %v, %v; want %d", tc.name, busy, err, tc.want)
		}
	}
}

func TestFakeFailNext(t *testing.T) {
	f := newFake()
	tok, _ := connected(t, f)
	f.FailNext(calendars.ErrTokenExpired, nil, vendorapi.ErrReconnect)
	if _, err := f.ListCalendars(t.Context(), tok); !errors.Is(err, calendars.ErrTokenExpired) {
		t.Errorf("first call = %v", err)
	}
	if _, err := f.Refresh(t.Context(), tok); err != nil {
		t.Errorf("second call = %v", err)
	}
	if err := f.Revoke(t.Context(), tok); !errors.Is(err, vendorapi.ErrReconnect) {
		t.Errorf("third call = %v", err)
	}
	if _, err := f.ListCalendars(t.Context(), tok); err != nil {
		t.Errorf("fourth call = %v", err)
	}
}

// RevokeAccess is the person removing the app at Google: every token given so far is over,
// also one from before a restart, and connecting again works.
func TestFakeRevokeAccess(t *testing.T) {
	f := newFake()
	tok, _ := connected(t, f)
	older := calendars.Token{Access: "older", Refresh: "older"}
	f.RevokeAccess()
	for _, dead := range []calendars.Token{tok, older} {
		if _, err := f.ListCalendars(t.Context(), dead); !errors.Is(err, calendars.ErrTokenExpired) {
			t.Errorf("ListCalendars = %v, want ErrTokenExpired", err)
		}
		if _, err := f.Refresh(t.Context(), dead); !errors.Is(err, vendorapi.ErrReconnect) {
			t.Errorf("Refresh = %v, want ErrReconnect", err)
		}
	}
	again, _ := connected(t, f)
	if _, err := f.Refresh(t.Context(), again); err != nil {
		t.Errorf("Refresh of the new token = %v", err)
	}
	if _, err := f.ListCalendars(t.Context(), tok); !errors.Is(err, calendars.ErrTokenExpired) {
		t.Errorf("the old token works again: %v", err)
	}
}

func TestFakeUntick(t *testing.T) {
	f := newFake()
	f.Untick(calendars.ScopeFreeBusy)
	tok, err := f.Exchange(t.Context(), "code", calendartest.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	if !tok.CanWrite() || tok.CanReadBusy() || !slices.Contains(tok.Scopes, calendars.ScopeCalendarList) {
		t.Errorf("scopes = %v", tok.Scopes)
	}
	f.Untick()
	if tok, err = f.Exchange(t.Context(), "code", calendartest.RedirectURL); err != nil || !tok.CanReadBusy() {
		t.Errorf("after ticking all again: %v, %v", tok.Scopes, err)
	}
}

func TestFakeDropCalendar(t *testing.T) {
	f := newFake()
	tok, _ := connected(t, f)
	id, err := f.CreateCalendar(t.Context(), tok, "Estúdio", "Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	e := calendars.Event{ID: "abcde", Start: fakeNow, End: fakeNow.Add(time.Hour)}
	if err := f.PutEvent(t.Context(), tok, id, e); err != nil {
		t.Fatal(err)
	}
	f.DropCalendar(id)
	if got := f.Events(id); len(got) != 0 {
		t.Errorf("events of a dropped calendar = %+v", got)
	}
	if err := f.PutEvent(t.Context(), tok, id, e); !errors.Is(err, calendars.ErrCalendarGone) {
		t.Errorf("PutEvent = %v, want ErrCalendarGone", err)
	}
	if err := f.DeleteEvent(t.Context(), tok, id, e.ID); err != nil {
		t.Errorf("DeleteEvent = %v, want nil", err)
	}
}

// Requests and jobs share one fake; -race checks its lock.
func TestFakeConcurrentUse(t *testing.T) {
	f := newFake()
	tok, ids := connected(t, f)
	id, err := f.CreateCalendar(t.Context(), tok, "Estúdio", "Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			e := calendars.Event{ID: "event" + string(rune('a'+i)), Start: fakeNow, End: fakeNow.Add(time.Hour)}
			if err := f.PutEvent(t.Context(), tok, id, e); err != nil {
				t.Errorf("PutEvent: %v", err)
			}
			if _, _, err := f.FreeBusy(t.Context(), tok, []string{ids["Pessoal"]}, calendartest.From, calendartest.To); err != nil {
				t.Errorf("FreeBusy: %v", err)
			}
			f.MarkUnreadable(ids["Família"])
			f.Untick()
			if _, err := f.Exchange(t.Context(), "code", calendartest.RedirectURL); err != nil {
				t.Errorf("Exchange: %v", err)
			}
		})
	}
	wg.Wait()
	if n := len(f.Events(id)); n != 20 {
		t.Errorf("%d events, want 20", n)
	}
}

func connected(t *testing.T, f *calendars.Fake) (calendars.Token, map[string]string) {
	t.Helper()
	tok, err := f.Exchange(t.Context(), "code", calendartest.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	list, err := f.ListCalendars(t.Context(), tok)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, c := range list {
		ids[c.Name] = c.ID
	}
	return tok, ids
}

// UseAccount is for one Exchange, and Calls counts what would reach the vendor.
func TestFakeAccountAndCalls(t *testing.T) {
	f := newFake()
	f.UseAccount("other@example.com")
	primaryOfNext := func() string {
		tok, err := f.Exchange(t.Context(), "code", calendartest.RedirectURL)
		if err != nil {
			t.Fatal(err)
		}
		list, err := f.ListCalendars(t.Context(), tok)
		if err != nil {
			t.Fatal(err)
		}
		_, failed, err := f.FreeBusy(t.Context(), tok, []string{list[0].ID}, calendartest.From, calendartest.To)
		if err != nil || len(failed) != 0 {
			t.Fatalf("FreeBusy of the account's own primary: failed %v, %v", failed, err)
		}
		return list[0].ID
	}
	if got := primaryOfNext(); got != "other@example.com" {
		t.Errorf("primary = %q, want the other account's", got)
	}
	if got := primaryOfNext(); got != "principal@example.com" {
		t.Errorf("primary of the Exchange after = %q, want the usual one", got)
	}
	if f.AuthorizeURL("state", calendartest.RedirectURL); f.Calls() != 6 {
		t.Errorf("Calls = %d, want 6: AuthorizeURL reaches nobody", f.Calls())
	}
}
