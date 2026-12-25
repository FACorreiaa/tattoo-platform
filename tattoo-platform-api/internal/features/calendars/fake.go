package calendars

import (
	"context"
	"crypto/rand"
	"maps"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // Europe/Lisbon in any image, as in cmd/server

	"tt-platform-api/internal/platform/vendorapi"
)

// fakePrefix starts the id of every calendar a Fake makes. A calendar from before a restart
// is known by it.
const fakePrefix = "fake-calendar-"

const (
	fakePrincipal = "principal@example.com"
	fakePessoal   = "pessoal@example.com"
	fakeFamilia   = "familia@example.com"
)

// Fake is the calendar of dev, the tests and the demo studio: in memory, with no network,
// safe for concurrent use. Everyone who connects has the same three calendars and the same
// busy times. It takes any token and any calendar id with its own prefix, so a connection
// saved before a restart still works after it; the events it held are gone.
type Fake struct {
	now    func() time.Time
	lisbon *time.Location

	mu         sync.Mutex
	made       map[string][]Info           // the app's calendars, by the refresh token they were made with
	events     map[string]map[string]Event // by calendar and event id
	dropped    map[string]bool             // calendars, by id
	unreadable map[string]bool             // calendars, by id
	unticked   []string                    // scopes the next Exchange leaves out
	account    string                      // the primary of the next Exchange, "" for the usual one
	primaries  map[string]string           // by refresh token, of the ones that are not the usual one
	calls      int                         // calls that would reach the vendor
	fail       []error                     // what the next calls answer
	revoked    map[string]bool             // refresh tokens
	// onlyNew is set by RevokeAccess: from then on only the refresh tokens in issued work.
	onlyNew bool
	issued  map[string]bool
}

// NewFake returns a Fake with no events, whose tokens expire an hour after now.
func NewFake(now func() time.Time) *Fake {
	lisbon, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		panic("calendars: Europe/Lisbon is not in the time zone data: " + err.Error())
	}
	return &Fake{
		now: now, lisbon: lisbon, made: map[string][]Info{},
		events: map[string]map[string]Event{}, dropped: map[string]bool{}, unreadable: map[string]bool{},
		primaries: map[string]string{}, revoked: map[string]bool{}, issued: map[string]bool{},
	}
}

// AuthorizeURL is redirectURL itself with a code and the state: the browser comes straight back.
func (f *Fake) AuthorizeURL(state, redirectURL string) string {
	u, err := url.Parse(redirectURL)
	if err != nil {
		return redirectURL
	}
	q := u.Query()
	q.Set("code", "fake-code")
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String()
}

// Exchange takes any code and grants every scope but those Untick named.
func (f *Fake) Exchange(_ context.Context, code, _ string) (Token, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.nextFailure(); err != nil {
		return Token{}, err
	}
	if code == "" {
		return Token{}, vendorapi.ErrReconnect
	}
	t := f.renewed(Token{Refresh: "fake-refresh-" + rand.Text()})
	for _, scope := range []string{ScopeAppCalendars, ScopeCalendarList, ScopeFreeBusy} {
		if !slices.Contains(f.unticked, scope) {
			t.Scopes = append(t.Scopes, scope)
		}
	}
	f.issued[t.Refresh] = true
	if f.account != "" {
		f.primaries[t.Refresh], f.account = f.account, ""
	}
	return t, nil
}

// Refresh gives t a new access token. The old one keeps working.
func (f *Fake) Refresh(_ context.Context, t Token) (Token, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.nextFailure(); err != nil {
		return Token{}, err
	}
	if t.Refresh == "" || f.isRevoked(t) {
		return Token{}, vendorapi.ErrReconnect
	}
	return f.renewed(t), nil
}

// Revoke ends t.
func (f *Fake) Revoke(_ context.Context, t Token) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.nextFailure(); err != nil {
		return err
	}
	f.revoked[t.Refresh] = true
	return nil
}

// ListCalendars returns the three calendars, and then those the app made with t since the
// last restart: a real list may hold them too, so whoever shows it must leave them out.
func (f *Fake) ListCalendars(_ context.Context, t Token) ([]Info, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.check(t); err != nil {
		return nil, err
	}
	list := []Info{
		{ID: f.primary(t), Name: "Principal", Primary: true},
		{ID: fakePessoal, Name: "Pessoal"},
		{ID: fakeFamilia, Name: "Família"},
	}
	for _, c := range f.made[t.Refresh] {
		if !f.dropped[c.ID] {
			list = append(list, c)
		}
	}
	return list, nil
}

// CreateCalendar gives a new id with the fake's prefix.
func (f *Fake) CreateCalendar(_ context.Context, t Token, name, _ string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.check(t); err != nil {
		return "", err
	}
	id := fakePrefix + strings.ToLower(rand.Text())
	f.made[t.Refresh] = append(f.made[t.Refresh], Info{ID: id, Name: name})
	return id, nil
}

// PutEvent stores e, in place of the one with its id.
func (f *Fake) PutEvent(_ context.Context, t Token, calendarID string, e Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.check(t); err != nil {
		return err
	}
	if !f.isOwn(calendarID) {
		return ErrCalendarGone
	}
	if f.events[calendarID] == nil {
		f.events[calendarID] = map[string]Event{}
	}
	f.events[calendarID][e.ID] = e
	return nil
}

// DeleteEvent forgets the event, if it is there.
func (f *Fake) DeleteEvent(_ context.Context, t Token, calendarID, eventID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.check(t); err != nil {
		return err
	}
	delete(f.events[calendarID], eventID)
	return nil
}

// FreeBusy computes the busy times from the dates, whole spans even where they reach outside
// the range: "Pessoal" is busy every weekday from 10:00 to 12:00 in Lisbon and "Família"
// every Saturday from 14:00 to 16:00. The primary never is, nor is a calendar the app made.
// An empty range has no answer, not even failed.
func (f *Fake) FreeBusy(_ context.Context, t Token, calendarIDs []string, from, to time.Time) (busy []Busy, failed []string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.check(t); err != nil {
		return nil, nil, err
	}
	if !from.Before(to) {
		return nil, nil, nil
	}
	read := map[string]bool{}
	for _, id := range calendarIDs {
		known := id == f.primary(t) || id == fakePessoal || id == fakeFamilia || f.isOwn(id)
		switch {
		case known && !f.unreadable[id]:
			read[id] = true
		case !slices.Contains(failed, id):
			failed = append(failed, id)
		}
	}
	first := from.In(f.lisbon)
	for i := 0; ; i++ {
		hour := func(h int) time.Time {
			return time.Date(first.Year(), first.Month(), first.Day()+i, h, 0, 0, 0, f.lisbon)
		}
		day := hour(0)
		if !day.Before(to) {
			return busy, failed, nil
		}
		var b Busy
		switch weekday := day.Weekday(); {
		case weekday == time.Saturday && read[fakeFamilia]:
			b = Busy{Start: hour(14), End: hour(16)}
		case weekday != time.Saturday && weekday != time.Sunday && read[fakePessoal]:
			b = Busy{Start: hour(10), End: hour(12)}
		}
		if b.End.After(from) && b.Start.Before(to) {
			busy = append(busy, b)
		}
	}
}

// FailNext makes the next calls that would reach the vendor answer errs, one each, in order.
// A nil lets its call through.
func (f *Fake) FailNext(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = append(f.fail, errs...)
}

// RevokeAccess is the person removing the app at the vendor: every token given so far stops
// working, whoever holds it. The ones Exchange gives later work.
func (f *Fake) RevokeAccess() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.onlyNew = true
	clear(f.issued)
}

// UseAccount makes the next Exchange give a token of another account: the one whose primary
// calendar is primary.
func (f *Fake) UseAccount(primary string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.account = primary
}

// Calls is how many calls would have reached the vendor so far, the failed ones included.
func (f *Fake) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// Untick makes Exchange leave these scopes out from now on. None: it grants them all again.
func (f *Fake) Untick(scopes ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unticked = slices.Clone(scopes)
}

// DropCalendar is the person deleting a calendar the app made, with its events.
func (f *Fake) DropCalendar(calendarID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropped[calendarID] = true
	delete(f.events, calendarID)
}

// MarkUnreadable makes FreeBusy report the calendar as failed.
func (f *Fake) MarkUnreadable(calendarID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unreadable[calendarID] = true
}

// Events returns the events stored in a calendar, by start.
func (f *Fake) Events(calendarID string) []Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.SortedFunc(maps.Values(f.events[calendarID]), func(a, b Event) int {
		if c := a.Start.Compare(b.Start); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
}

// check is what every call on the calendars starts with. The caller holds f.mu, as for the
// helpers below.
func (f *Fake) check(t Token) error {
	if err := f.nextFailure(); err != nil {
		return err
	}
	if t.Access == "" || f.isRevoked(t) {
		return ErrTokenExpired
	}
	return nil
}

// nextFailure is where every call that would reach the vendor passes, once.
func (f *Fake) nextFailure() error {
	f.calls++
	if len(f.fail) == 0 {
		return nil
	}
	err := f.fail[0]
	f.fail = f.fail[1:]
	return err
}

func (f *Fake) isRevoked(t Token) bool {
	return f.revoked[t.Refresh] || (f.onlyNew && !f.issued[t.Refresh])
}

func (f *Fake) primary(t Token) string {
	if id, ok := f.primaries[t.Refresh]; ok {
		return id
	}
	return fakePrincipal
}

func (f *Fake) isOwn(calendarID string) bool {
	return strings.HasPrefix(calendarID, fakePrefix) && !f.dropped[calendarID]
}

func (f *Fake) renewed(t Token) Token {
	t.Access = "fake-access-" + rand.Text()
	t.ExpiresAt = f.now().Add(time.Hour)
	return t
}
