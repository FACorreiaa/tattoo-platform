// Package calendartest is what every calendars.Calendar must do. It runs against the fake
// and against the Google adapter pointed at a stub.
package calendartest

import (
	"errors"
	"slices"
	"testing"
	"time"

	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/platform/vendorapi"
)

// Subject is a Calendar behind which are the calendars "Principal" (the primary, never
// busy), "Pessoal" and "Família", busy as PessoalBusy and FamiliaBusy say, and the ways to
// look behind it.
type Subject struct {
	Calendar calendars.Calendar
	// Events returns the events in a calendar that are not deleted.
	Events func(calendarID string) []calendars.Event
	// MarkUnreadable makes FreeBusy fail for one calendar.
	MarkUnreadable func(calendarID string)
}

// RedirectURL is the address Run exchanges its codes with.
const RedirectURL = "https://app.example.com/api/oauth/google/callback"

// From and To are the two weeks the suite reads busy times in. Lisbon's clocks go forward
// between them, on 28 March 2027.
var (
	From = time.Date(2027, 3, 22, 0, 0, 0, 0, time.UTC)
	To   = time.Date(2027, 4, 4, 23, 0, 0, 0, time.UTC)
)

// PessoalBusy is every weekday from 10:00 to 12:00 in Lisbon.
func PessoalBusy() []calendars.Busy {
	var out []calendars.Busy
	for day := 22; day <= 26; day++ {
		out = append(out, twoHours(time.March, day, 10))
	}
	for day := 29; day <= 33; day++ { // time.Date reads 32 March as 1 April
		out = append(out, twoHours(time.March, day, 9))
	}
	return out
}

// FamiliaBusy is every Saturday from 14:00 to 16:00 in Lisbon.
func FamiliaBusy() []calendars.Busy {
	return []calendars.Busy{twoHours(time.March, 27, 14), twoHours(time.April, 3, 13)}
}

func twoHours(month time.Month, day, hourUTC int) calendars.Busy {
	start := time.Date(2027, month, day, hourUTC, 0, 0, 0, time.UTC)
	return calendars.Busy{Start: start, End: start.Add(2 * time.Hour)}
}

// Run is the contract. newSubject gives a fresh one each time.
func Run(t *testing.T, newSubject func(t *testing.T) Subject) {
	t.Helper()

	t.Run("exchange, refresh and revoke", func(t *testing.T) {
		s := newSubject(t)
		tok := connect(t, s)
		if tok.Access == "" || tok.Refresh == "" || tok.ExpiresAt.IsZero() || !tok.CanWrite() || !tok.CanReadBusy() {
			t.Fatal("Exchange gave a token that lacks a part or a permission")
		}
		fresh, err := s.Calendar.Refresh(t.Context(), tok)
		if err != nil {
			t.Fatalf("Refresh: %v", err)
		}
		if fresh.Access == "" || fresh.Access == tok.Access || fresh.Refresh != tok.Refresh || !slices.Equal(fresh.Scopes, tok.Scopes) {
			t.Fatal("Refresh must change the access token and keep the refresh token and the scopes")
		}
		for i := range 2 {
			if err := s.Calendar.Revoke(t.Context(), fresh); err != nil {
				t.Fatalf("Revoke, time %d: %v", i+1, err)
			}
		}
		if _, err := s.Calendar.Refresh(t.Context(), fresh); !errors.Is(err, vendorapi.ErrReconnect) {
			t.Fatalf("Refresh after Revoke = %v, want ErrReconnect", err)
		}
		if _, err := s.Calendar.ListCalendars(t.Context(), fresh); !errors.Is(err, calendars.ErrTokenExpired) {
			t.Fatalf("ListCalendars after Revoke = %v, want ErrTokenExpired", err)
		}
	})

	t.Run("lists every calendar", func(t *testing.T) {
		s := newSubject(t)
		list, err := s.Calendar.ListCalendars(t.Context(), connect(t, s))
		if err != nil {
			t.Fatalf("ListCalendars: %v", err)
		}
		if len(list) != 3 {
			t.Fatalf("ListCalendars gave %d calendars, want 3", len(list))
		}
		for _, c := range list {
			if c.ID == "" || c.ID == "primary" || c.Primary != (c.Name == "Principal") {
				t.Errorf("calendar = %+v", c)
			}
		}
		ids := idsByName(t, s, connect(t, s))
		if ids["Principal"] == "" || ids["Pessoal"] == "" || ids["Família"] == "" {
			t.Errorf("calendars by name = %v", ids)
		}
	})

	// Not a rule of the port: a vendor may leave the app's calendar out of the list, so the
	// caller must cope with both. When it is there, it is there as itself.
	t.Run("a calendar the app made may be listed", func(t *testing.T) {
		s := newSubject(t)
		tok := connect(t, s)
		before, err := s.Calendar.ListCalendars(t.Context(), tok)
		if err != nil {
			t.Fatalf("ListCalendars: %v", err)
		}
		made := calendars.Info{ID: create(t, s, tok), Name: "Estúdio Demo"}
		after, err := s.Calendar.ListCalendars(t.Context(), tok)
		if err != nil {
			t.Fatalf("ListCalendars: %v", err)
		}
		if !slices.Equal(after, before) && !slices.Equal(after, append(slices.Clone(before), made)) {
			t.Errorf("after making %+v the list is %+v, want %+v with or without it", made, after, before)
		}
	})

	t.Run("put twice is one event with the last times", func(t *testing.T) {
		s := newSubject(t)
		tok := connect(t, s)
		id := create(t, s, tok)
		first := event(10)
		put(t, s, tok, id, first)
		moved := event(15)
		put(t, s, tok, id, moved)
		wantEvents(t, s, id, moved)

		other := event(18)
		other.ID = "0190f1c2d3e47a5b8c9d0e1f2a3b4c5e"
		put(t, s, tok, id, other)
		wantEvents(t, s, id, moved, other)
	})

	t.Run("delete twice", func(t *testing.T) {
		s := newSubject(t)
		tok := connect(t, s)
		id := create(t, s, tok)
		put(t, s, tok, id, event(10))
		for i := range 2 {
			if err := s.Calendar.DeleteEvent(t.Context(), tok, id, event(10).ID); err != nil {
				t.Fatalf("DeleteEvent, time %d: %v", i+1, err)
			}
			wantEvents(t, s, id)
		}
	})

	t.Run("delete what was never there", func(t *testing.T) {
		s := newSubject(t)
		tok := connect(t, s)
		if err := s.Calendar.DeleteEvent(t.Context(), tok, create(t, s, tok), event(10).ID); err != nil {
			t.Errorf("DeleteEvent of an unknown event = %v, want nil", err)
		}
		if err := s.Calendar.DeleteEvent(t.Context(), tok, "nobody@example.com", event(10).ID); err != nil {
			t.Errorf("DeleteEvent in an unknown calendar = %v, want nil", err)
		}
	})

	t.Run("put after delete brings the event back", func(t *testing.T) {
		s := newSubject(t)
		tok := connect(t, s)
		id := create(t, s, tok)
		put(t, s, tok, id, event(10))
		if err := s.Calendar.DeleteEvent(t.Context(), tok, id, event(10).ID); err != nil {
			t.Fatalf("DeleteEvent: %v", err)
		}
		put(t, s, tok, id, event(15))
		wantEvents(t, s, id, event(15))
	})

	t.Run("put into an unknown calendar", func(t *testing.T) {
		s := newSubject(t)
		if err := s.Calendar.PutEvent(t.Context(), connect(t, s), "nobody@example.com", event(10)); !errors.Is(err, calendars.ErrCalendarGone) {
			t.Fatalf("PutEvent = %v, want ErrCalendarGone", err)
		}
	})

	t.Run("two calendars made are two", func(t *testing.T) {
		s := newSubject(t)
		tok := connect(t, s)
		a, b := create(t, s, tok), create(t, s, tok)
		if a == b {
			t.Fatal("two calendars have one id")
		}
		put(t, s, tok, a, event(10))
		wantEvents(t, s, a, event(10))
		wantEvents(t, s, b)
	})

	t.Run("busy across two calendars", func(t *testing.T) {
		s := newSubject(t)
		tok := connect(t, s)
		ids := idsByName(t, s, tok)
		want := append(PessoalBusy(), FamiliaBusy()...)
		slices.SortFunc(want, func(a, b calendars.Busy) int { return a.Start.Compare(b.Start) })
		wantBusy(t, s, tok, []string{ids["Família"], ids["Principal"], ids["Pessoal"]}, want, nil)
		wantBusy(t, s, tok, []string{ids["Principal"]}, nil, nil)
		wantBusy(t, s, tok, nil, nil, nil)
	})

	t.Run("no range, nothing busy", func(t *testing.T) {
		s := newSubject(t)
		tok := connect(t, s)
		ids := idsByName(t, s, tok)
		monday := time.Date(2027, 3, 22, 0, 0, 0, 0, time.UTC)
		early, late := monday.Add(10*time.Hour+30*time.Minute), monday.Add(11*time.Hour+30*time.Minute) // Pessoal is busy at both
		for name, r := range map[string][2]time.Time{"inverted": {late, early}, "empty": {early, early}} {
			busy, failed, err := s.Calendar.FreeBusy(t.Context(), tok, []string{ids["Pessoal"], "nobody@example.com"}, r[0], r[1])
			if len(busy) != 0 || len(failed) != 0 || err != nil {
				t.Errorf("%s: %v, %q, %v; want nothing", name, busy, failed, err)
			}
		}
	})

	t.Run("one unreadable calendar", func(t *testing.T) {
		s := newSubject(t)
		tok := connect(t, s)
		ids := idsByName(t, s, tok)
		s.MarkUnreadable(ids["Pessoal"])
		wantBusy(t, s, tok, []string{ids["Pessoal"], ids["Família"]}, FamiliaBusy(), []string{ids["Pessoal"]})
	})

	t.Run("calendars that are not there", func(t *testing.T) {
		s := newSubject(t)
		tok := connect(t, s)
		ids := idsByName(t, s, tok)
		wantBusy(t, s, tok, []string{"nobody@example.com", ids["Família"], "primary"}, FamiliaBusy(), []string{"nobody@example.com", "primary"})
	})
}

func event(hour int) calendars.Event {
	start := time.Date(2027, 3, 30, hour, 0, 0, 0, time.UTC)
	return calendars.Event{ID: "0190f1c2d3e47a5b8c9d0e1f2a3b4c5d", Title: "Fineline · Ana", Start: start, End: start.Add(2 * time.Hour), TimeZone: "Europe/Lisbon"}
}

func connect(t *testing.T, s Subject) calendars.Token {
	t.Helper()
	tok, err := s.Calendar.Exchange(t.Context(), "a-code", RedirectURL)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	return tok
}

func create(t *testing.T, s Subject, tok calendars.Token) string {
	t.Helper()
	id, err := s.Calendar.CreateCalendar(t.Context(), tok, "Estúdio Demo", "Europe/Lisbon")
	if err != nil || id == "" {
		t.Fatalf("CreateCalendar = %q, %v", id, err)
	}
	return id
}

func put(t *testing.T, s Subject, tok calendars.Token, calendarID string, e calendars.Event) {
	t.Helper()
	if err := s.Calendar.PutEvent(t.Context(), tok, calendarID, e); err != nil {
		t.Fatalf("PutEvent: %v", err)
	}
}

func idsByName(t *testing.T, s Subject, tok calendars.Token) map[string]string {
	t.Helper()
	list, err := s.Calendar.ListCalendars(t.Context(), tok)
	if err != nil {
		t.Fatalf("ListCalendars: %v", err)
	}
	ids := map[string]string{}
	for _, c := range list {
		ids[c.Name] = c.ID
	}
	return ids
}

// wantEvents compares the stored events with want, both by start.
func wantEvents(t *testing.T, s Subject, calendarID string, want ...calendars.Event) {
	t.Helper()
	got := s.Events(calendarID)
	slices.SortFunc(got, func(a, b calendars.Event) int { return a.Start.Compare(b.Start) })
	if !slices.EqualFunc(got, want, func(a, b calendars.Event) bool {
		return a.ID == b.ID && a.Title == b.Title && a.TimeZone == b.TimeZone && a.Start.Equal(b.Start) && a.End.Equal(b.End)
	}) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
}

func wantBusy(t *testing.T, s Subject, tok calendars.Token, ids []string, want []calendars.Busy, wantFailed []string) {
	t.Helper()
	busy, failed, err := s.Calendar.FreeBusy(t.Context(), tok, ids, From, To)
	if err != nil {
		t.Fatalf("FreeBusy: %v", err)
	}
	if !slices.EqualFunc(busy, want, func(a, b calendars.Busy) bool { return a.Start.Equal(b.Start) && a.End.Equal(b.End) }) {
		t.Errorf("busy = %v, want %v", busy, want)
	}
	if !slices.Equal(failed, wantFailed) {
		t.Errorf("failed = %q, want %q", failed, wantFailed)
	}
}
