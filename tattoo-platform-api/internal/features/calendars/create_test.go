package calendars_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/platform/vendorapi"
)

// refused is what a clear refusal looks like, that says when to come back or not to.
func refused(err error) error { return fmt.Errorf("%w: %w", vendorapi.ErrRefused, err) }

// Ruling R81: when nobody knows whether the calendar was made, the app waits an hour before it
// asks for another, whatever wakes its jobs.
func TestLostAnswerMakesOneCalendar(t *testing.T) {
	for name, c := range map[string]struct {
		lost error // the vendor's answer
		save bool  // the answer comes, and cannot be stored
	}{
		"no answer":         {lost: &vendorapi.RetryAfterError{After: time.Minute}},
		"a bad answer":      {lost: &vendorapi.PermanentError{Code: "bad_answer"}},
		"a save that fails": {save: true},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDesk(t)
			id := d.book(t, d.artist, monday)
			d.connect(t, d.artist)
			d.fake.lost = c.lost
			if c.save {
				d.fake.during("create", func() { d.asOwner(t, `REVOKE UPDATE ON calendar_connections FROM app_runtime`) })
			}
			d.works(t, 3) // the session's, the catch-up and the reading
			d.asOwner(t, `GRANT UPDATE ON calendar_connections TO app_runtime`)
			for range 3 {
				d.wake(t)
				d.round(t)
				d.queue(t, calendars.CatchUpArgs{TenantID: d.a.ID, ConnectionID: d.row(t, d.artist).ID})
				d.drain(t)
				d.offset.Add(int64(19 * time.Minute))
			}
			if n := d.made(t, d.artist); n != 1 {
				t.Fatalf("%d calendars after 57 minutes, want the one nobody heard of", n)
			}
			if got := d.status(t, d.artist); !got.CanWrite || got.CalendarReady {
				t.Errorf("status = %+v, want no calendar yet", got)
			}
			d.offset.Store(int64(time.Hour))
			d.round(t)
			d.works(t, 4) // itself, the reading, the catch-up and the session
			d.holds(t, d.artist, id)
			if n := d.made(t, d.artist); n != 2 {
				t.Errorf("%d calendars after an hour, want one more", n)
			}
			if got := d.status(t, d.artist); !got.CalendarReady {
				t.Errorf("status = %+v, want the calendar ready", got)
			}
			if at := d.row(t, d.artist).AppCalendarAskedAt; at != nil {
				t.Errorf("still asking since %v", at)
			}
		})
	}
}

// After a clear no the app may ask again as soon as the vendor lets it.
func TestRefusedCalendarIsAskedForAgain(t *testing.T) {
	asked := func(t *testing.T, d *desk) {
		t.Helper()
		if c := d.row(t, d.artist); c.AppCalendarAskedAt != nil || c.AppCalendarCreatedAt != nil {
			t.Errorf("asked at %v, made at %v, want neither", c.AppCalendarAskedAt, c.AppCalendarCreatedAt)
		}
	}
	made := func(t *testing.T, d *desk) {
		t.Helper()
		if n := d.made(t, d.artist); n != 1 || d.calendar(t, d.artist) == "" {
			t.Errorf("%d calendars, want one, the connection's", n)
		}
	}
	t.Run("an old token", func(t *testing.T) {
		d := newDesk(t)
		d.connect(t, d.artist)
		d.fake.FailNext(calendars.ErrTokenExpired)
		d.works(t, 2)
		made(t, d)
	})
	t.Run("an old token, and its refresh fails", func(t *testing.T) {
		d := newDesk(t)
		d.connect(t, d.artist)
		d.fake.FailNext(calendars.ErrTokenExpired, &vendorapi.RetryAfterError{After: time.Minute})
		d.works(t, 2)
		asked(t, d)
		d.wake(t)
		d.works(t, 1)
		made(t, d)
	})
	t.Run("a rate limit", func(t *testing.T) {
		d := newDesk(t)
		d.connect(t, d.artist)
		d.fake.FailNext(refused(&vendorapi.RetryAfterError{After: time.Minute}))
		d.works(t, 2)
		asked(t, d)
		d.wake(t)
		d.works(t, 1)
		made(t, d)
	})
	t.Run("a refusal for good", func(t *testing.T) {
		d := newDesk(t)
		d.connect(t, d.artist)
		d.fake.FailNext(refused(&vendorapi.PermanentError{Code: "api_not_enabled"}))
		d.works(t, 2)
		asked(t, d)
		d.round(t)
		d.works(t, 3)
		made(t, d)
	})
}

// A token renewed by a request while the calendar is being made is the same account's.
func TestTokenRenewedWhileMakingCalendar(t *testing.T) {
	d := newDesk(t)
	d.connect(t, d.artist)
	d.fake.during("create", func() {
		d.fake.FailNext(calendars.ErrTokenExpired)
		d.list(t, d.artist)
	})
	d.works(t, 2)
	if n := d.made(t, d.artist); n != 1 || d.calendar(t, d.artist) == "" {
		t.Errorf("%d calendars, want one, the connection's", n)
	}
}

// The calendar is stored on its own, so when the rest fails, the next try does only the rest.
func TestCatchUpFindsItsCalendar(t *testing.T) {
	d := newDesk(t)
	id := d.book(t, d.artist, monday)
	d.connect(t, d.artist)
	d.fake.during("create", func() { d.asOwner(t, `REVOKE UPDATE ON calendar_events FROM app_runtime`) })
	d.works(t, 3)
	d.asOwner(t, `GRANT UPDATE ON calendar_events TO app_runtime`)
	first := d.calendar(t, d.artist)
	if first == "" {
		t.Fatal("the calendar was not stored")
	}
	d.wake(t)
	d.works(t, 2) // the rest, and the session
	if n := d.made(t, d.artist); n != 1 || d.calendar(t, d.artist) != first {
		t.Errorf("%d calendars, want the first one", n)
	}
	d.holds(t, d.artist, id)
}

// The wait is one account's: another gets its calendar at once.
func TestOtherAccountDoesNotWait(t *testing.T) {
	d := newDesk(t)
	d.connect(t, d.artist)
	d.fake.lost = &vendorapi.PermanentError{Code: "bad_answer"}
	d.works(t, 2)
	if d.row(t, d.artist).AppCalendarAskedAt == nil {
		t.Fatal("not noted that a calendar was asked for")
	}
	// The same account waits on.
	d.connect(t, d.artist)
	d.works(t, 2)
	if d.calendar(t, d.artist) != "" {
		t.Error("asked again though the first may have been made")
	}
	d.fake.UseAccount(otherID)
	d.connect(t, d.artist)
	d.works(t, 2)
	if d.calendar(t, d.artist) == "" {
		t.Error("the other account has no calendar")
	}
}

// The same account signing in again without the list, so that nobody can name it, gets a second
// calendar only when nobody knows whether there is a first.
func TestUnnamedAccountAgain(t *testing.T) {
	again := func(t *testing.T, d *desk) calendars.Token {
		t.Helper()
		d.fake.Untick(calendars.ScopeCalendarList)
		d.connect(t, d.artist)
		return d.token(t, d.artist)
	}
	// The fake lists the calendars of an account by the token they were made with.
	made := func(t *testing.T, d *desk, want int, tokens ...calendars.Token) {
		t.Helper()
		n := 0
		for _, tok := range tokens {
			list, err := d.fake.ListCalendars(context.Background(), tok)
			if err != nil {
				t.Fatal(err)
			}
			n += len(list) - 3
		}
		if n != want || d.calendar(t, d.artist) == "" {
			t.Errorf("%d calendars, the connection's %q; want %d", n, d.calendar(t, d.artist), want)
		}
	}
	t.Run("its calendar is there", func(t *testing.T) {
		d := linked(t)
		first, calendar := d.token(t, d.artist), d.calendar(t, d.artist)
		second := again(t, d)
		d.works(t, 2)
		third := again(t, d)
		d.works(t, 2)
		made(t, d, 1, first, second, third)
		if got := d.calendar(t, d.artist); got != calendar {
			t.Errorf("the connection has %q, want still %q", got, calendar)
		}
	})
	t.Run("none was asked for yet", func(t *testing.T) {
		d := newDesk(t)
		first, second := again(t, d), again(t, d)
		d.works(t, 4)
		made(t, d, 1, first, second)
	})
	t.Run("the answer was lost", func(t *testing.T) {
		d := newDesk(t)
		d.fake.lost = &vendorapi.PermanentError{Code: "bad_answer"}
		first := again(t, d)
		d.works(t, 2)
		second := again(t, d)
		d.works(t, 2)
		third := again(t, d)
		d.works(t, 2)
		made(t, d, 2, first, second, third)
	})
}

// Ruling R76: whatever left a connection without the app's calendar, the round makes it.
func TestRoundMakesMissingCalendar(t *testing.T) {
	catchUps := func(t *testing.T, d *desk) (n int) {
		t.Helper()
		for _, j := range d.jobs(t, "") {
			if j.kind == "calendar_catch_up" {
				n++
			}
		}
		return n
	}
	forget := func(t *testing.T, d *desk) {
		t.Helper()
		d.sql(t, `DELETE FROM river_job`)
		d.exec(t, d.artist, `UPDATE calendar_connections SET app_calendar_id = NULL, app_calendar_created_at = NULL`)
	}
	t.Run("once", func(t *testing.T) {
		for state, fail := range map[string]func(*desk){
			"scheduled": func(d *desk) { d.fake.FailNext(refused(&vendorapi.RetryAfterError{After: time.Hour})) },
			"retryable": func(d *desk) {
				d.asOwner(t, `REVOKE UPDATE ON calendar_connections FROM app_runtime`)
			},
		} {
			d := linked(t)
			d.round(t)
			d.works(t, 2) // it has one
			forget(t, d)
			fail(d)
			d.round(t)
			d.drain(t)
			d.asOwner(t, `GRANT UPDATE ON calendar_connections TO app_runtime`)
			if got := d.jobs(t, state); !slices.ContainsFunc(got, func(j job) bool { return j.kind == "calendar_catch_up" }) {
				t.Fatalf("%s: %+v, want the catch-up", state, got)
			}
			d.round(t)
			d.drain(t)
			if n := catchUps(t, d); n != 1 {
				t.Errorf("%s: %d catch-ups, want the one that waits", state, n)
			}
			// What the artist does is not held up by it.
			d.connect(t, d.artist)
			d.works(t, 2)
			if d.calendar(t, d.artist) == "" {
				t.Errorf("%s: connecting again did not make the calendar", state)
			}
		}
	})
	t.Run("not without permission", func(t *testing.T) {
		d := newDesk(t)
		d.fake.Untick(calendars.ScopeAppCalendars)
		d.connect(t, d.artist)
		d.works(t, 2)
		d.sql(t, `DELETE FROM river_job`)
		d.round(t)
		d.works(t, 2)
		if n := catchUps(t, d); n != 0 {
			t.Errorf("%d catch-ups, want none", n)
		}
	})
}

// Ruling R83: a session just changed goes first.
func TestChangedSessionGoesFirst(t *testing.T) {
	d := linked(t)
	var want []string
	for i := range 3 {
		want = append(want, eventID(d.book(t, d.artist, monday.Add(time.Duration(24*i)*time.Hour))))
	}
	d.works(t, 3)
	d.fake.puts = nil
	d.queue(t, calendars.CatchUpArgs{TenantID: d.a.ID, ConnectionID: d.row(t, d.artist).ID})
	d.fake.during("put", func() {
		want = slices.Insert(want, 1, eventID(d.book(t, d.artist, monday.Add(5*time.Hour))))
	})
	d.works(t, 5)
	if !slices.Equal(d.fake.puts, want) {
		t.Errorf("written: %v, want %v", d.fake.puts, want)
	}
	var queues string
	if err := d.d.Runtime.QueryRow(context.Background(), `SELECT string_agg(DISTINCT queue, ' ') FROM river_job`).Scan(&queues); err != nil || queues != "integrations" {
		t.Errorf("the jobs ran on %q (%v), want integrations alone", queues, err)
	}
	// The round's reading waits as well, one that the artist asks for does not.
	priority := func() (n int) {
		t.Helper()
		if err := d.d.Runtime.QueryRow(context.Background(), `SELECT priority FROM river_job WHERE kind = 'read_busy' ORDER BY id DESC LIMIT 1`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	d.round(t)
	d.works(t, 2)
	if n := priority(); n != 2 {
		t.Errorf("the round's reading has priority %d, want 2", n)
	}
	d.chooses(t, pessoalID)
	d.works(t, 1)
	if n := priority(); n != 1 {
		t.Errorf("the artist's reading has priority %d, want 1", n)
	}
}
