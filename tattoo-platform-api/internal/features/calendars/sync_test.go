package calendars_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/vendorapi"
)

// captured is the log from here to the end of the test.
func captured(t *testing.T) *bytes.Buffer {
	t.Helper()
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &log
}

func TestSyncIdempotent(t *testing.T) {
	d := linked(t)
	id := d.book(t, d.artist, monday)
	d.works(t, 1)
	want := calendars.Event{ID: eventID(id), Title: "Flash · Ana", Start: monday, End: monday.Add(time.Hour), TimeZone: "Europe/Lisbon"}
	check := func() {
		t.Helper()
		got := d.fake.Events(d.calendar(t, d.artist))
		if len(got) != 1 || got[0].ID != want.ID || got[0].Title != want.Title || got[0].TimeZone != want.TimeZone ||
			!got[0].Start.Equal(want.Start) || !got[0].End.Equal(want.End) {
			t.Fatalf("events = %+v, want %+v", got, want)
		}
		if n := d.synced(t, d.artist, id); n != 1 {
			t.Fatalf("synced revision = %d, want 1", n)
		}
	}
	check()
	d.sync(t, id)
	d.sync(t, id)
	d.silent(t, 2) // it has that revision
	check()
	d.exec(t, d.artist, `UPDATE calendar_events SET synced_revision = 0`)
	d.sync(t, id)
	calls := d.fake.Calls()
	d.works(t, 1)
	if n := d.fake.Calls() - calls; n != 1 {
		t.Errorf("%d calls, want 1", n)
	}
	check()
	if left := d.jobs(t, "completed"); len(left) != 6 {
		t.Errorf("%d jobs completed, want all 6", len(left))
	}
}

func TestSyncAfterMoveAndCancel(t *testing.T) {
	d := linked(t)
	moved, cancelled := d.book(t, d.artist, monday), d.book(t, d.artist, monday.Add(3*time.Hour))
	d.move(t, moved, monday.Add(24*time.Hour), d.artist)
	d.move(t, cancelled, monday.Add(48*time.Hour), d.artist)
	d.cancel(t, cancelled)
	d.reversed(t)
	d.works(t, 5)
	d.holds(t, d.artist, moved)
	if e := d.fake.Events(d.calendar(t, d.artist))[0]; !e.Start.Equal(monday.Add(24 * time.Hour)) {
		t.Errorf("the event starts at %v, want where the session was moved to", e.Start)
	}
	if n := d.synced(t, d.artist, moved); n != 2 {
		t.Errorf("synced revision = %d, want 2", n)
	}
	if n := d.synced(t, d.artist, cancelled); n != -1 {
		t.Errorf("the cancelled session has an event at revision %d", n)
	}
	// The same with an event that is there already.
	d.move(t, moved, monday, d.artist)
	d.cancel(t, moved)
	d.reversed(t)
	d.works(t, 2)
	d.holds(t, d.artist)
}

func TestCancelDeletesEvent(t *testing.T) {
	d := linked(t)
	id, other := d.book(t, d.artist, monday), d.book(t, d.artist, monday.Add(24*time.Hour))
	d.works(t, 2)
	d.holds(t, d.artist, id, other)
	d.cancel(t, id)
	d.works(t, 1)
	d.holds(t, d.artist, other)
	if n := d.synced(t, d.artist, id); n != -1 {
		t.Errorf("the event is still noted, at revision %d", n)
	}
	d.sync(t, id)
	d.silent(t, 1)
	// One that never got there costs no call.
	id = d.book(t, d.artist, monday)
	d.cancel(t, id)
	d.silent(t, 2)
}

// Ruling R56: the calendar is the artist's record of past work too.
func TestCompletedKeepsEvent(t *testing.T) {
	d := linked(t)
	id := d.book(t, d.artist, monday)
	d.works(t, 1)
	d.offset.Store(int64(72 * time.Hour))
	for i, outcome := range []string{"completed", "no_show"} {
		if _, err := d.agenda.SetOutcome(context.Background(), d.staff(), id, outcome, nil); err != nil {
			t.Fatal(err)
		}
		// The client's score each time, and the event once: a correction changes nothing in it.
		d.works(t, []int{2, 1}[i])
		d.holds(t, d.artist, id)
		if n := d.synced(t, d.artist, id); n != 2 {
			t.Errorf("after %s: synced revision = %d, want 2", outcome, n)
		}
	}
	// Written again with everything else, and still not taken out.
	d.connect(t, d.artist)
	d.works(t, 3)
	d.holds(t, d.artist, id)
}

func TestReconnectCatchesUp(t *testing.T) {
	d := linked(t)
	gone, kept := d.book(t, d.artist, monday), d.book(t, d.artist, monday.Add(24*time.Hour))
	d.works(t, 2)
	d.fake.RevokeAccess()
	d.cancel(t, gone)
	d.works(t, 2) // the deletion that finds the access over, and the mail
	d.holds(t, d.artist, gone, kept)
	booked := d.book(t, d.artist, monday.Add(48*time.Hour))
	d.move(t, kept, monday.Add(25*time.Hour), d.artist)
	d.silent(t, 2)
	calendar := d.calendar(t, d.artist)
	d.connect(t, d.artist)
	d.works(t, 5) // the catch-up, a reading and the three sessions
	if d.calendar(t, d.artist) != calendar {
		t.Error("the same account got another calendar")
	}
	d.holds(t, d.artist, kept, booked)
	if e := d.fake.Events(calendar)[0]; !e.Start.Equal(monday.Add(25 * time.Hour)) {
		t.Errorf("the event starts at %v, want where the session was moved to", e.Start)
	}
}

// The second account comes on the same day: the limit is for a calendar that keeps vanishing.
func TestOtherAccountGetsEverything(t *testing.T) {
	d := linked(t)
	past, next := d.book(t, d.artist, monday), d.book(t, d.artist, monday.Add(24*time.Hour))
	elsewhere := d.book(t, d.owner, monday)
	d.works(t, 3)
	first := d.calendar(t, d.artist)
	d.fake.UseAccount(otherID)
	d.connect(t, d.artist)
	d.works(t, 4) // the catch-up, a reading and the artist's two sessions
	if second := d.calendar(t, d.artist); second == "" || second == first {
		t.Fatalf("the calendar is %q, want one of the new account's own", second)
	}
	d.holds(t, d.artist, past, next)
	if n := d.synced(t, d.artist, elsewhere); n != -1 {
		t.Error("a colleague's session is in the artist's calendar")
	}
	if n := d.synced(t, d.artist, next); n != 1 {
		t.Errorf("synced revision = %d, want 1", n)
	}
}

func TestDeletedCalendarIsMadeAgain(t *testing.T) {
	d := linked(t)
	one, two := d.book(t, d.artist, monday.Add(24*time.Hour)), d.book(t, d.artist, monday.Add(48*time.Hour))
	d.works(t, 2)
	first := d.calendar(t, d.artist)
	d.offset.Store(int64(25 * time.Hour))
	d.fake.DropCalendar(first)
	d.move(t, one, monday.Add(25*time.Hour), d.artist)
	d.works(t, 4) // the write that finds it gone, the catch-up and both sessions
	if second := d.calendar(t, d.artist); second == "" || second == first {
		t.Fatalf("the calendar is %q, want a new one", second)
	}
	d.holds(t, d.artist, one, two)
	if at := d.row(t, d.artist).AppCalendarCreatedAt; at == nil || !at.Equal(d.now()) {
		t.Errorf("made at %v, want %v", at, d.now())
	}
}

func TestCatchUpDoesNotLoop(t *testing.T) {
	d := linked(t)
	id := d.book(t, d.artist, monday)
	d.works(t, 1)
	log := captured(t)
	d.fake.DropCalendar(d.calendar(t, d.artist))
	d.move(t, id, monday.Add(time.Hour), d.artist)
	calls := d.fake.Calls()
	d.works(t, 2) // the write that finds it gone, and the catch-up
	if n := d.fake.Calls() - calls; n != 1 {
		t.Errorf("%d calls, want the write alone", n)
	}
	if got := d.jobs(t, "cancelled"); len(got) != 1 || got[0].kind != "calendar_catch_up" {
		t.Errorf("cancelled jobs = %+v, want the catch-up", got)
	}
	if !strings.Contains(log.String(), `"level":"WARN"`) || !strings.Contains(log.String(), "made_today") {
		t.Errorf("the log does not say why: %s", log)
	}
	if d.calendar(t, d.artist) != "" {
		t.Error("the calendar that is gone is still the connection's")
	}
	d.book(t, d.artist, monday.Add(24*time.Hour))
	d.silent(t, 1)
	d.offset.Store(int64(23 * time.Hour))
	d.round(t)
	d.works(t, 2) // the studio and its reading
	// A day after the first was made the round makes another (ruling R76).
	d.offset.Store(int64(24 * time.Hour))
	d.round(t)
	d.works(t, 5) // and the catch-up and both sessions
	if n := len(d.fake.Events(d.calendar(t, d.artist))); n != 2 {
		t.Errorf("%d events, want both sessions", n)
	}
}

func TestSyncArtistChange(t *testing.T) {
	d := linked(t)
	d.connect(t, d.owner)
	d.works(t, 2)
	id := d.book(t, d.artist, monday)
	d.works(t, 1)
	d.move(t, id, monday, d.owner)
	d.works(t, 1)
	d.holds(t, d.artist)
	d.holds(t, d.owner, id)
	d.move(t, id, monday, d.artist)
	d.works(t, 1)
	d.holds(t, d.owner)
	d.holds(t, d.artist, id)
	if a, o := d.synced(t, d.artist, id), d.synced(t, d.owner, id); a != 3 || o != -1 {
		t.Errorf("synced: the artist's %d, the owner's %d; want 3 and none", a, o)
	}
	// To someone who has connected nothing, or there and back before a job ran.
	if rec := d.call(t, d.owner, "DELETE", "/agenda/calendar", nil); rec.Code != 204 {
		t.Fatalf("disconnect: %d %s", rec.Code, rec.Body)
	}
	d.move(t, id, monday, d.owner)
	d.works(t, 1)
	d.holds(t, d.artist)
	d.move(t, id, monday, d.artist)
	d.move(t, id, monday, d.owner)
	d.move(t, id, monday, d.artist)
	d.reversed(t)
	d.works(t, 3)
	d.holds(t, d.artist, id)
}

func TestOneCalendarFailsAlone(t *testing.T) {
	wait := &vendorapi.RetryAfterError{After: time.Minute}
	for name, c := range map[string]struct {
		fail   []error
		artist int // what the old artist's calendar has, and
		owner  int // the new one's, before the job runs again
	}{
		"the deletion": {[]error{wait}, 1, 1}, // the first call
		"the writing":  {[]error{nil, wait}, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			d := linked(t)
			d.connect(t, d.owner)
			d.works(t, 2)
			id := d.book(t, d.artist, monday)
			d.works(t, 1)
			d.move(t, id, monday, d.owner)
			d.fake.FailNext(c.fail...)
			d.works(t, 1)
			if a, o := len(d.fake.Events(d.calendar(t, d.artist))), len(d.fake.Events(d.calendar(t, d.owner))); a != c.artist || o != c.owner {
				t.Errorf("events: %d and %d, want %d and %d", a, o, c.artist, c.owner)
			}
			calls := d.fake.Calls()
			d.wake(t)
			d.works(t, 1)
			if n := d.fake.Calls() - calls; n != 1 {
				t.Errorf("%d calls the second time, want only what failed", n)
			}
			d.holds(t, d.artist)
			d.holds(t, d.owner, id)
		})
	}
}

func TestEventHasNoPersonalData(t *testing.T) {
	d := linked(t)
	log := captured(t)
	id := d.book(t, d.artist, monday)
	d.works(t, 1)
	raw, err := json.Marshal(d.fake.Events(d.calendar(t, d.artist)))
	if err != nil || !strings.Contains(string(raw), "Flash · Ana") {
		t.Fatalf("events = %s (%v)", raw, err)
	}
	private := []string{"Segredo", "912345678", "ana@example.pt", "diab"}
	for _, word := range private {
		if strings.Contains(string(raw), word) {
			t.Errorf("the event says %q: %s", word, raw)
		}
	}
	// What is no first name is left out, and then the title is the service alone.
	d.exec(t, d.artist, `UPDATE clients SET name = '912 345 678'`)
	d.exec(t, d.artist, `UPDATE appointments SET name = NULL`)
	d.move(t, id, monday.Add(time.Hour), d.artist)
	d.works(t, 1)
	if got := d.fake.Events(d.calendar(t, d.artist))[0].Title; got != "Flash" {
		t.Errorf("title = %q, want Flash", got)
	}
	// And the log has none of it, nor whose calendar it is, whatever the vendor answers.
	for i, failure := range []error{&vendorapi.RetryAfterError{After: time.Minute}, &vendorapi.PermanentError{Code: "refused"}, vendorapi.ErrReconnect} {
		d.move(t, id, monday.Add(time.Duration(i+2)*time.Hour), d.artist)
		d.fake.FailNext(failure)
		d.works(t, []int{1, 1, 2}[i]) // the last with the mail
	}
	for _, word := range append(private, "Flash", "Ana", principalID, "fake-", "alpha.test", d.calendar(t, d.artist)) {
		if strings.Contains(log.String(), word) {
			t.Errorf("the log says %q", word)
		}
	}
	var stored string
	if err := d.d.Runtime.QueryRow(context.Background(), `SELECT coalesce(string_agg(to_jsonb(j)::text, ' '), '') FROM river_job j`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	for _, word := range append(private, "Flash", principalID, "fake-") {
		if strings.Contains(stored, word) {
			t.Errorf("a stored job says %q", word)
		}
	}
}

func TestRequestsAreNotPushed(t *testing.T) {
	d := linked(t)
	ctx := context.Background()
	service := d.takesBookings(t)
	ask := func(start time.Time) uuid.UUID {
		t.Helper()
		phone, before := "+351912345678", d.count(t, d.artist, `SELECT count(*) FROM appointments`)
		if _, err := d.agenda.RequestBooking(ctx, d.a.ID, "bucket", "", agenda.BookingRequest{
			ServiceID: service, ArtistID: d.artist.id, StartsAt: start, Locale: "en", Contact: agenda.Contact{Name: "Eva Sol", Phone: &phone},
		}); err != nil || d.count(t, d.artist, `SELECT count(*) FROM appointments`) != before+1 {
			t.Fatalf("not stored: %v", err)
		}
		var id uuid.UUID
		if err := d.scan(t, d.artist, &id, `SELECT id FROM appointments WHERE starts_at = $1`, start); err != nil {
			t.Fatal(err)
		}
		return id
	}
	one, two := ask(monday), ask(monday.Add(24*time.Hour))
	d.sync(t, one)
	d.silent(t, 5) // two mails for each
	if _, err := d.agenda.DeclineBooking(ctx, d.staff(), two, nil); err != nil {
		t.Fatal(err)
	}
	d.sync(t, two)
	d.silent(t, 2)
	d.holds(t, d.artist)
	if _, err := d.agenda.ConfirmBooking(ctx, d.staff(), one); err != nil {
		t.Fatal(err)
	}
	d.works(t, 2) // its mail and its event
	d.holds(t, d.artist, one)
}

// The clocks go forward at 01:00 on 28 March 2027.
func TestClockChangeEvent(t *testing.T) {
	d := linked(t)
	service, phone := "Flash", "+351912345678"
	start := lisbon(time.March, 28, 0, 30)
	if _, err := d.agenda.CreateAppointment(context.Background(), d.staff(), agenda.AppointmentInput{
		ArtistID: d.artist.id, ServiceName: &service, StartsAt: start, DurationMinutes: 120, Quiet: true, Contact: &agenda.Contact{Name: "Ana", Phone: &phone},
	}); err != nil {
		t.Fatal(err)
	}
	d.works(t, 1)
	e := d.fake.Events(d.calendar(t, d.artist))[0]
	if !e.Start.Equal(start) || e.End.Sub(e.Start) != 2*time.Hour || !e.End.Equal(lisbon(time.March, 28, 3, 30)) || e.TimeZone != "Europe/Lisbon" {
		t.Errorf("event = %+v, want 00:30 to 03:30 in Lisbon", e)
	}
}

func TestDisconnectWhileJobsWait(t *testing.T) {
	d := newDesk(t)
	d.connect(t, d.artist)
	d.book(t, d.artist, monday)
	d.read(t, d.artist)
	d.queue(t, calendars.ReconnectMailArgs{TenantID: d.a.ID, ConnectionID: d.row(t, d.artist).ID})
	if rec := d.call(t, d.artist, "DELETE", "/agenda/calendar", nil); rec.Code != 204 {
		t.Fatalf("disconnect: %d %s", rec.Code, rec.Body)
	}
	d.silent(t, 5)
	if done := d.jobs(t, "completed"); len(done) != 5 {
		t.Errorf("%d jobs completed, want all 5", len(done))
	}
	if n := len(d.mail.All()); n != 0 {
		t.Errorf("%d mails, want none", n)
	}
}

func TestRateLimitSnoozes(t *testing.T) {
	d := linked(t)
	id := d.book(t, d.artist, monday)
	snoozed := func(kind string, wait time.Duration) {
		t.Helper()
		got := d.jobs(t, "scheduled")
		if len(got) != 1 || got[0].kind != kind || got[0].attempt != 0 || got[0].wait > wait || got[0].wait < wait-30*time.Second {
			t.Fatalf("waiting: %+v, want %s in %v with no attempt spent", got, kind, wait)
		}
	}
	d.fake.FailNext(&vendorapi.RetryAfterError{After: 2 * time.Minute})
	d.works(t, 1)
	snoozed("sync_calendar_event", 2*time.Minute)
	d.wake(t)
	d.works(t, 1)
	d.holds(t, d.artist, id)

	// A token that is refused right after it was renewed is the vendor's trouble, and no break.
	d.read(t, d.artist)
	d.fake.FailNext(calendars.ErrTokenExpired, nil, calendars.ErrTokenExpired)
	d.works(t, 1)
	snoozed("read_busy", 15*time.Minute)
	if got := d.status(t, d.artist); got.Status != "active" {
		t.Errorf("status = %q, want active", got.Status)
	}
	d.wake(t)
	d.works(t, 1)

	log := captured(t)
	d.move(t, id, monday.Add(time.Hour), d.artist)
	d.fake.FailNext(&vendorapi.PermanentError{Code: "api_not_enabled"})
	d.works(t, 1)
	if got := d.jobs(t, "cancelled"); len(got) != 1 || got[0].kind != "sync_calendar_event" {
		t.Errorf("cancelled = %+v, want the refused job", got)
	}
	if !strings.Contains(log.String(), `"code":"api_not_enabled"`) {
		t.Errorf("the log does not hold the code: %s", log)
	}
}

// The process dies, or its database does, between the vendor's answer and our note of it.
func TestCancelAfterLostWrite(t *testing.T) {
	d := linked(t)
	owner := func(sql string) {
		t.Helper()
		if _, err := d.d.Owner.Exec(context.Background(), sql); err != nil {
			t.Fatal(err)
		}
	}
	id := d.book(t, d.artist, monday)
	d.fake.during("after put", func() { owner(`REVOKE UPDATE ON calendar_events FROM app_runtime`) })
	d.works(t, 1)
	owner(`GRANT UPDATE ON calendar_events TO app_runtime`)
	d.holds(t, d.artist, id)
	if got := d.jobs(t, "retryable"); len(got) != 1 {
		t.Fatalf("to be tried again: %+v, want the write", got)
	}
	d.cancel(t, id)
	d.works(t, 1)
	d.holds(t, d.artist)
	d.wake(t) // the first one again
	d.silent(t, 1)
	d.holds(t, d.artist)
}

func TestSessionChangesDuringCall(t *testing.T) {
	d := linked(t)
	id := d.book(t, d.artist, monday)
	d.fake.during("put", func() { d.move(t, id, monday.Add(time.Hour), d.artist) })
	d.fake.during("after put", func() {
		if n := d.synced(t, d.artist, id); n != 0 {
			t.Errorf("noted as revision %d before the answer", n)
		}
	})
	d.works(t, 2)
	d.holds(t, d.artist, id)
	if e := d.fake.Events(d.calendar(t, d.artist))[0]; !e.Start.Equal(monday.Add(time.Hour)) || d.synced(t, d.artist, id) != 2 {
		t.Errorf("event at %v, revision %d", e.Start, d.synced(t, d.artist, id))
	}
	d.move(t, id, monday, d.artist)
	d.fake.during("put", func() { d.cancel(t, id) })
	d.works(t, 2)
	d.holds(t, d.artist)
}

// Two pods, during a rollout, work two jobs of one session at once, and the older write lands
// last.
func TestAnotherPodDuringCall(t *testing.T) {
	for name, c := range map[string]struct {
		other func(d *desk, id uuid.UUID) // the other pod's job, whole
		event bool
	}{
		"a newer write": {func(d *desk, id uuid.UUID) {
			d.move(t, id, monday.Add(time.Hour), d.artist)
			d.exec(t, d.artist, `UPDATE calendar_events SET synced_revision = 2`)
		}, true},
		"a deletion": {func(d *desk, id uuid.UUID) {
			d.cancel(t, id)
			d.exec(t, d.artist, `DELETE FROM calendar_events`)
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			d := linked(t)
			id := d.book(t, d.artist, monday)
			d.fake.during("put", func() {
				c.other(d, id)
				d.sql(t, `UPDATE river_job SET state = 'completed', finalized_at = now() WHERE state = 'available'`)
			})
			d.works(t, 1)
			if !c.event {
				d.holds(t, d.artist)
				return
			}
			d.holds(t, d.artist, id)
			if e := d.fake.Events(d.calendar(t, d.artist))[0]; !e.Start.Equal(monday.Add(time.Hour)) || d.synced(t, d.artist, id) != 2 {
				t.Errorf("event at %v, revision %d: the older write won", e.Start, d.synced(t, d.artist, id))
			}
		})
	}
}

// The session goes to another artist while its event is written, and the job of that is done by
// another pod before this one has noted the event.
func TestSessionLeavesDuringWrite(t *testing.T) {
	d := linked(t)
	d.connect(t, d.owner)
	d.works(t, 2)
	id := d.book(t, d.artist, monday)
	d.fake.during("put", func() {
		d.move(t, id, monday, d.owner)
		d.elsewhere(t)
	})
	d.works(t, 1)
	d.holds(t, d.artist)
	d.holds(t, d.owner, id)
	if a, o := d.synced(t, d.artist, id), d.synced(t, d.owner, id); a != -1 || o != 2 {
		t.Errorf("synced: the artist's %d, the owner's %d; want none and 2", a, o)
	}
}

// The event went to a calendar that is no longer the app's: what is noted is about the new one.
func TestCalendarReplacedDuringWrite(t *testing.T) {
	d := linked(t)
	id := d.book(t, d.artist, monday)
	d.fake.during("put", func() {
		second, err := d.fake.Fake.CreateCalendar(context.Background(), d.token(t, d.artist), "Alpha", "Europe/Lisbon")
		if err != nil {
			t.Error(err)
		}
		d.exec(t, d.artist, `UPDATE calendar_connections SET app_calendar_id = $1`, second)
	})
	d.works(t, 1)
	d.holds(t, d.artist, id)
}

// Another pod takes the event out, and its row with it, before the first write lands. Its answer
// is lost, so only the row can say that there is an event again.
func TestLostWriteAfterCancel(t *testing.T) {
	setup := func(t *testing.T) *desk {
		t.Helper()
		d := linked(t)
		id := d.book(t, d.artist, monday)
		d.fake.during("put", func() {
			d.cancel(t, id)
			d.exec(t, d.artist, `DELETE FROM calendar_events`)
			d.elsewhere(t)
		})
		return d
	}
	t.Run("landed", func(t *testing.T) {
		d := setup(t)
		d.fake.lost = &vendorapi.RetryAfterError{After: time.Minute}
		d.works(t, 1)
		d.wake(t)
		d.works(t, 1)
		d.holds(t, d.artist)
	})
	t.Run("refused", func(t *testing.T) {
		d := setup(t)
		d.fake.FailNext(refused(&vendorapi.RetryAfterError{After: time.Minute}))
		d.works(t, 1)
		if n := d.count(t, d.artist, `SELECT count(*) FROM calendar_events`); n != 0 {
			t.Errorf("%d events noted, want none: the vendor said no", n)
		}
		d.wake(t)
		d.silent(t, 1)
	})
	t.Run("the token was renewed meanwhile", func(t *testing.T) {
		d := setup(t)
		d.fake.during("after put", func() {
			d.fake.FailNext(calendars.ErrTokenExpired)
			d.list(t, d.artist)
		})
		d.works(t, 1)
		d.holds(t, d.artist)
	})
}

func TestAccountChangesDuringCall(t *testing.T) {
	t.Run("a write", func(t *testing.T) {
		d := linked(t)
		id := d.book(t, d.artist, monday)
		d.fake.during("put", func() {
			d.fake.UseAccount(otherID)
			d.connect(t, d.artist)
		})
		d.works(t, 4) // the write, the catch-up, its write and a reading
		d.holds(t, d.artist, id)
		if n := d.synced(t, d.artist, id); n != 1 {
			t.Errorf("synced revision = %d, want 1", n)
		}
	})
	t.Run("a new calendar", func(t *testing.T) {
		d := newDesk(t)
		d.connect(t, d.artist)
		var old string
		d.fake.during("create", func() {
			made, err := d.fake.ListCalendars(context.Background(), d.token(t, d.artist))
			if err != nil || len(made) != 4 {
				t.Errorf("calendars = %+v (%v), want the new one among them", made, err)
				return
			}
			old = made[3].ID
			d.fake.UseAccount(otherID)
			d.connect(t, d.artist)
		})
		d.works(t, 4) // a catch-up and a reading for each account
		if got := d.calendar(t, d.artist); got == "" || got == old {
			t.Errorf("the second account's calendar is %q, the first one's %q", got, old)
		}
	})
	// Nobody can say that this is the first account, so it must not get that one's calendar.
	t.Run("a new calendar, and nobody can name the account", func(t *testing.T) {
		d := newDesk(t)
		d.connect(t, d.artist)
		first := d.token(t, d.artist)
		d.fake.during("create", func() {
			d.fake.UseAccount(otherID)
			d.fake.Untick(calendars.ScopeCalendarList)
			d.connect(t, d.artist)
		})
		d.works(t, 4) // a catch-up and a reading for each account
		made, err := d.fake.ListCalendars(context.Background(), first)
		if err != nil || len(made) != 4 {
			t.Fatalf("the first account has %+v (%v), want its own three and the app's", made, err)
		}
		if got := d.calendar(t, d.artist); got == "" || got == made[3].ID {
			t.Errorf("the second account's calendar is %q, the first one's %q", got, made[3].ID)
		}
	})
	t.Run("the calendar is gone", func(t *testing.T) {
		d := linked(t)
		id := d.book(t, d.artist, monday)
		d.fake.DropCalendar(d.calendar(t, d.artist))
		d.fake.during("after put", func() {
			d.fake.UseAccount(otherID)
			d.connect(t, d.artist)
		})
		d.works(t, 4)
		d.holds(t, d.artist, id)
	})
}

func TestNoPermissionToWrite(t *testing.T) {
	d := newDesk(t)
	d.fake.Untick(calendars.ScopeAppCalendars)
	d.connect(t, d.artist)
	calls := d.fake.Calls()
	d.book(t, d.artist, monday)
	d.works(t, 3)
	if n := d.fake.Calls() - calls; n != 1 {
		t.Errorf("%d calls, want the reading alone", n)
	}
	if d.calendar(t, d.artist) != "" {
		t.Error("a calendar was made without permission")
	}
	// Taken back later, the event that is there stays noted until it can be deleted.
	d.fake.Untick()
	d.connect(t, d.artist)
	d.works(t, 3)
	d.fake.Untick(calendars.ScopeAppCalendars)
	d.connect(t, d.artist)
	d.works(t, 2)
	var id uuid.UUID
	if err := d.scan(t, d.artist, &id, `SELECT id FROM appointments`); err != nil {
		t.Fatal(err)
	}
	d.cancel(t, id)
	d.silent(t, 1)
	d.fake.Untick()
	d.connect(t, d.artist)
	d.works(t, 3)
	d.holds(t, d.artist)
}

func TestListFailedAtSignInIsMadeUpFor(t *testing.T) {
	d := newDesk(t)
	id := d.book(t, d.artist, monday)
	d.works(t, 1)
	d.fake.FailNext(nil, &vendorapi.RetryAfterError{After: time.Minute})
	d.connect(t, d.artist)
	if c := d.row(t, d.artist); c.AccountLabel != nil || len(c.BusyCalendarIds) != 0 {
		t.Fatalf("after a list that failed: %v, %v", c.AccountLabel, c.BusyCalendarIds)
	}
	// It fails again, after the calendar was made: the session is written all the same.
	d.fake.FailNext(nil, &vendorapi.RetryAfterError{After: time.Minute})
	d.works(t, 3)
	d.holds(t, d.artist, id)
	calls := d.fake.Calls()
	d.wake(t)
	d.works(t, 2)
	if n := d.fake.Calls() - calls; n != 2 {
		t.Errorf("%d calls, want the list and a reading: the sessions are done", n)
	}
	c := d.row(t, d.artist)
	if c.AccountLabel == nil || *c.AccountLabel != principalID || len(c.BusyCalendarIds) != 1 || c.BusyCalendarIds[0] != principalID || c.LastReadAt == nil {
		t.Errorf("label %v, busy %v, read %v", c.AccountLabel, c.BusyCalendarIds, c.LastReadAt)
	}
	// Known by the time the list arrives: what the artist did meanwhile stays.
	d.exec(t, d.artist, `UPDATE calendar_connections SET account_label = NULL`)
	d.queue(t, calendars.CatchUpArgs{TenantID: d.a.ID, ConnectionID: c.ID})
	d.fake.during("list", func() {
		d.exec(t, d.artist, `UPDATE calendar_connections SET account_label = 'x', busy_calendar_ids = '{}'`)
	})
	d.works(t, 2)
	if c := d.row(t, d.artist); *c.AccountLabel != "x" || len(c.BusyCalendarIds) != 0 {
		t.Errorf("label %v, busy %v, want them left alone", *c.AccountLabel, c.BusyCalendarIds)
	}
}

// A studio whose calendar is off queues nothing, and asks nobody for what was queued.
func TestOffStudioIsLeftAlone(t *testing.T) {
	d := linked(t)
	id := d.book(t, d.artist, monday)
	cfg := d.config()
	cfg.FakeAll = false
	off := d.service(cfg)
	svc := agenda.NewService(d.db, d.now, nil, nil, nil, off, d.mail, agenda.Config{})
	if _, err := svc.CancelAppointment(context.Background(), d.staff(), id, true); err != nil {
		t.Fatal(err)
	}
	workers := river.NewWorkers()
	off.AddWorkers(workers)
	d.read(t, d.artist)
	d.queue(t, calendars.ReadBusyStudioArgs{TenantID: d.a.ID})
	calls := d.fake.Calls()
	if n := jobstest.WorkAvailable(t, d.d.Runtime, workers); n != 3 || d.fake.Calls() != calls {
		t.Errorf("worked %d jobs with %d calls, want the booking's and the two readings with none", n, d.fake.Calls()-calls)
	}
	if n := len(d.jobs(t, "completed")); n != 5 {
		t.Errorf("%d jobs completed, want all 5", n)
	}
}

func TestJobArgsHoldIdsOnly(t *testing.T) {
	d := linked(t)
	d.queue(t, calendars.ReadBusyAllArgs{})
	d.works(t, 4) // itself, two studios and the artist's reading
	d.book(t, d.artist, monday)
	d.fake.RevokeAccess()
	d.works(t, 2) // the event and the mail
	kinds := map[string]bool{}
	for _, j := range d.jobs(t, "") {
		kinds[j.kind] = true
		for name, value := range j.args {
			if text, ok := value.(string); !ok || uuid.Validate(text) != nil {
				t.Errorf("%s has %s = %v, which is no id", j.kind, name, value)
			}
		}
	}
	for _, kind := range []string{"sync_calendar_event", "calendar_catch_up", "read_busy_all", "read_busy_studio", "read_busy", "send_calendar_reconnect"} {
		if !kinds[kind] {
			t.Errorf("no %s ran", kind)
		}
	}
}

// erase deletes sessions as the erase of their client does, and returns how many it says may keep
// an event.
func (d *desk) erase(t *testing.T, ids ...uuid.UUID) int {
	t.Helper()
	ctx := context.Background()
	var left int
	if err := jobstest.Runner(t, d.d.Runtime).WithTenantJobs(ctx, rls.System(d.a.ID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		if err := q.LockAppointments(ctx, ids); err != nil {
			return err
		}
		var err error
		if left, err = d.service(d.config()).RemoveIn(ctx, q, enq, d.a.ID, ids); err != nil {
			return err
		}
		_, err = q.DeleteAppointments(ctx, ids)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return left
}

// An erased session is in no table any more, and its event goes all the same.
func TestEraseTakesEventsOut(t *testing.T) {
	d := linked(t)
	erased, kept := d.book(t, d.artist, monday), d.book(t, d.artist, monday.Add(2*time.Hour))
	d.works(t, 2)
	d.holds(t, d.artist, erased, kept)
	if left := d.erase(t, erased); left != 0 {
		t.Errorf("%d events left, want none", left)
	}
	d.works(t, 1)
	d.holds(t, d.artist, kept)
}

// Nobody can reach the calendar of a connection that broke or may not write, so the erase says
// that the event may stay.
func TestEraseCountsEventsOutOfReach(t *testing.T) {
	for name, change := range map[string]string{
		"broken":        `UPDATE calendar_connections SET status = 'needs_reauth'`,
		"may not write": `UPDATE calendar_connections SET scopes = '{}'`,
	} {
		t.Run(name, func(t *testing.T) {
			d := linked(t)
			id, never := d.book(t, d.artist, monday), d.book(t, d.owner, monday)
			d.works(t, 2)
			d.exec(t, d.artist, change)
			if left := d.erase(t, id, never); left != 1 {
				t.Errorf("%d events left, want 1", left)
			}
			d.silent(t, 0)
			d.holds(t, d.artist, id)
		})
	}
}

// The connection stops working after the erase has queued the removal: nothing asks again, so the
// log must say that the event stays.
func TestEventLeftIsLogged(t *testing.T) {
	for name, change := range map[string]func(*desk){
		"broken": func(d *desk) { d.exec(t, d.artist, `UPDATE calendar_connections SET status = 'needs_reauth'`) },
		"may not write": func(d *desk) {
			d.fake.Untick(calendars.ScopeAppCalendars)
			d.connect(t, d.artist)
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := linked(t)
			id := d.book(t, d.artist, monday)
			d.works(t, 1)
			d.erase(t, id)
			change(d)
			log := captured(t)
			d.drain(t)
			d.holds(t, d.artist, id)
			if !strings.Contains(log.String(), "calendar event left") {
				t.Errorf("nothing says so in the log:\n%s", log)
			}
		})
	}
}

// The session is erased while its event is on its way to the vendor. What the erase queued ran
// before the event was there, so whoever wrote it has to take it out.
func TestEraseDuringWrite(t *testing.T) {
	for name, lost := range map[string]error{"answered": nil, "answer lost": &vendorapi.RetryAfterError{After: time.Minute}} {
		t.Run(name, func(t *testing.T) {
			d := linked(t)
			id := d.book(t, d.artist, monday)
			d.fake.lost = lost
			d.fake.during("put", func() {
				d.erase(t, id)
				d.elsewhere(t)
			})
			d.works(t, 2)
			d.holds(t, d.artist)
		})
	}
}
