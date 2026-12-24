package calendars_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/vendorapi"
)

// chosen is linked, with the busy times of ids read.
func chosen(t *testing.T, ids ...string) *desk {
	t.Helper()
	d := linked(t)
	d.chooses(t, ids...)
	d.works(t, 1)
	return d
}

func (d *desk) chooses(t *testing.T, ids ...string) {
	t.Helper()
	if rec := d.choose(t, d.artist, ids...); rec.Code != http.StatusOK {
		t.Fatalf("choose: %d %s", rec.Code, rec.Body)
	}
}

func ids(blocks []block) []string {
	out := []string{}
	for _, b := range blocks {
		out = append(out, b.id)
	}
	return out
}

// The fake is busy on weekdays from 10:00 to 12:00 in "Pessoal", and on Saturdays from 14:00 to
// 16:00 in "Família".
func TestReadBusyReplaces(t *testing.T) {
	d := chosen(t, pessoalID, familiaID)
	d.exec(t, d.artist, `INSERT INTO busy_blocks (tenant_id, artist_user_id, starts_at, ends_at, source) VALUES ($1, $2, now(), now() + interval '1 hour', 'manual')`, d.a.ID, d.artist.id)
	// From the start of today to the end of the last day of the horizon, 60 days on.
	if a := d.fake.asked; !a.from.Equal(lisbon(time.March, 20, 0, 0)) || !a.to.Equal(lisbon(time.May, 20, 0, 0)) {
		t.Errorf("asked from %v to %v", a.from, a.to)
	}
	got := d.blocks(t, d.artist)
	if len(got) != 52 { // 43 weekdays and 9 Saturdays
		t.Fatalf("%d blocks, want 52", len(got))
	}
	if !got[0].start.Equal(lisbon(time.March, 20, 14, 0)) || !got[0].end.Equal(lisbon(time.March, 20, 16, 0)) || !got[1].start.Equal(monday) {
		t.Errorf("the first blocks are %+v", got[:2])
	}
	read := d.row(t, d.artist).LastReadAt
	if read == nil || !read.Equal(d.now()) {
		t.Errorf("last read at %v, want %v", read, d.now())
	}

	// Nothing changed: the blocks are the same rows, and the reading counts.
	d.offset.Store(int64(time.Hour))
	d.read(t, d.artist)
	d.works(t, 1)
	if again := d.blocks(t, d.artist); !slices.Equal(ids(again), ids(got)) {
		t.Error("the blocks were written again though nothing changed")
	}
	if read := d.row(t, d.artist).LastReadAt; !read.Equal(d.now()) {
		t.Errorf("last read at %v, want %v", read, d.now())
	}

	d.chooses(t, familiaID)
	d.works(t, 1)
	got = d.blocks(t, d.artist)
	if len(got) != 9 || !got[0].start.Equal(lisbon(time.March, 20, 14, 0)) || !got[1].start.Equal(lisbon(time.March, 27, 14, 0)) {
		t.Errorf("%d blocks, want the 9 Saturdays", len(got))
	}
	if n := d.count(t, d.artist, `SELECT count(*) FROM busy_blocks WHERE source = 'manual'`); n != 1 {
		t.Errorf("%d blocks by hand, want 1", n)
	}
}

func TestReadBusyClips(t *testing.T) {
	d := linked(t)
	from, to := lisbon(time.March, 20, 0, 0), lisbon(time.May, 20, 0, 0)
	d.fake.busy = []calendars.Busy{
		{Start: from.Add(-3 * time.Hour), End: from},                   // over before the range
		{Start: from.Add(-time.Hour), End: from.Add(time.Hour)},        // running when it starts
		{Start: from.Add(2 * time.Hour), End: from.Add(2 * time.Hour)}, // empty
		{Start: from.Add(5 * time.Hour), End: from.Add(4 * time.Hour)}, // inverted
		{Start: to.Add(-time.Hour), End: to.Add(time.Hour)},
		{Start: to, End: to.Add(time.Hour)},
	}
	d.read(t, d.artist)
	d.works(t, 1)
	got := d.blocks(t, d.artist)
	if len(got) != 2 || !got[0].start.Equal(from) || !got[0].end.Equal(from.Add(time.Hour)) || !got[1].start.Equal(to.Add(-time.Hour)) || !got[1].end.Equal(to) {
		t.Errorf("blocks = %+v", got)
	}
}

func TestReadBusyKeepsOnError(t *testing.T) {
	d := chosen(t, pessoalID)
	before, read := d.blocks(t, d.artist), d.row(t, d.artist).LastReadAt
	if len(before) != 43 {
		t.Fatalf("%d blocks, want the 43 weekdays", len(before))
	}
	d.offset.Store(int64(48 * time.Hour))
	for i, failure := range []error{&vendorapi.RetryAfterError{After: time.Minute}, &vendorapi.PermanentError{Code: "refused"}, vendorapi.ErrReconnect} {
		d.fake.FailNext(failure)
		d.read(t, d.artist)
		d.works(t, []int{1, 1, 2}[i]) // the last with the mail
		if got := d.blocks(t, d.artist); !slices.Equal(ids(got), ids(before)) {
			t.Errorf("%v: %d blocks, want the old ones", failure, len(got))
		}
		if at := d.row(t, d.artist).LastReadAt; !at.Equal(*read) {
			t.Errorf("%v: read at %v, want the last time that worked", failure, at)
		}
	}
	if got := d.status(t, d.artist); got.Status != "needs_reauth" {
		t.Errorf("status = %q, want needs_reauth", got.Status)
	}
}

func TestUnreadableCalendarSkipped(t *testing.T) {
	d := chosen(t, pessoalID, familiaID)
	d.fake.MarkUnreadable(pessoalID)
	d.read(t, d.artist)
	d.works(t, 1)
	if got := d.blocks(t, d.artist); len(got) != 9 {
		t.Errorf("%d blocks, want the 9 of the calendar that can be read", len(got))
	}
	if got := d.status(t, d.artist); !slices.Equal(got.Unreadable, []string{pessoalID}) {
		t.Errorf("unreadable = %v", got.Unreadable)
	}
	// None can be read: what was read last stays, and so does when.
	d.offset.Store(int64(time.Hour))
	d.fake.MarkUnreadable(familiaID)
	d.read(t, d.artist)
	d.works(t, 1)
	if got := d.blocks(t, d.artist); len(got) != 9 {
		t.Errorf("%d blocks, want the old 9", len(got))
	}
	got := d.status(t, d.artist)
	if !slices.Equal(got.Unreadable, []string{pessoalID, familiaID}) || got.LastReadAt == nil || !got.LastReadAt.Equal(fakeNow) {
		t.Errorf("unreadable %v, read at %v", got.Unreadable, got.LastReadAt)
	}
	// Chosen anew, one that can be read clears the names.
	d.chooses(t, principalID)
	d.works(t, 1)
	if got := d.status(t, d.artist); len(got.Unreadable) != 0 || len(d.blocks(t, d.artist)) != 0 || !got.LastReadAt.Equal(d.now()) {
		t.Errorf("status = %+v, %d blocks", got, len(d.blocks(t, d.artist)))
	}
}

func TestBusyBlocksPublicSlot(t *testing.T) {
	d := linked(t)
	service := d.takesBookings(t)
	free := func(start time.Time) bool {
		t.Helper()
		slots, err := d.agenda.PublicSlots(context.Background(), d.a.ID, service, d.artist.id, start, 1)
		if err != nil || len(slots) == 0 {
			t.Fatalf("slots = %v (%v)", slots, err)
		}
		return slices.ContainsFunc(slots, start.Equal)
	}
	if !free(monday) {
		t.Fatal("Monday at 10:00 is not free to begin with")
	}
	d.chooses(t, pessoalID)
	d.works(t, 1)
	for hour, want := range map[int]bool{9: true, 10: false, 11: false, 12: true} {
		if got := free(lisbon(time.March, 22, hour, 0)); got != want {
			t.Errorf("Monday at %d:00 free: %t, want %t", hour, got, want)
		}
	}
	// The last day that can be booked is read too.
	if start := lisbon(time.May, 19, 10, 0); free(start) {
		t.Errorf("%v is free", start)
	}
}

func TestOwnSessionsAreNotBusy(t *testing.T) {
	d := chosen(t, pessoalID)
	d.book(t, d.artist, monday.Add(5*time.Hour))
	d.works(t, 1)
	own := d.calendar(t, d.artist)
	// It cannot be chosen; were it among them all the same, it would not be asked for.
	d.exec(t, d.artist, `UPDATE calendar_connections SET busy_calendar_ids = busy_calendar_ids || $1::text`, own)
	d.read(t, d.artist)
	d.works(t, 1)
	if got := d.fake.asked.ids; !slices.Equal(got, []string{pessoalID}) {
		t.Errorf("asked for %v, want the artist's calendar alone", got)
	}
	if got := d.blocks(t, d.artist); len(got) != 43 {
		t.Errorf("%d blocks, want the 43 weekdays", len(got))
	}
	d.exec(t, d.artist, `UPDATE calendar_connections SET busy_calendar_ids = ARRAY[$1::text]`, own)
	d.read(t, d.artist)
	d.silent(t, 1)
}

// Planning ruling 3: what Google says never changes a session.
func TestBusyOverConfirmed(t *testing.T) {
	d := linked(t)
	id := d.book(t, d.artist, monday)
	d.works(t, 1)
	d.chooses(t, pessoalID)
	d.works(t, 1) // the reading and nothing more
	got, err := d.agenda.Agenda(context.Background(), d.staff(), monday, monday.Add(time.Hour), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Appointments) != 1 || got.Appointments[0].ID != id {
		t.Fatalf("sessions = %+v", got.Appointments)
	}
	if a := got.Appointments[0]; !a.Conflict || a.Status != "confirmed" || a.Revision != 1 || !a.StartsAt.Equal(monday) {
		t.Errorf("session = %+v, want it as it was, in conflict", a)
	}
	d.holds(t, d.artist, id)
}

// Another account's busy times would hide the artist's hours for as long as nothing replaces
// them, and without permission nothing ever would.
func TestOtherAccountDropsBlocks(t *testing.T) {
	for name, sign := range map[string]func(*desk){
		"another account": func(d *desk) {
			d.fake.Untick(calendars.ScopeFreeBusy)
			d.fake.UseAccount(otherID)
		},
		"an unknown one": func(d *desk) { d.fake.Untick(calendars.ScopeFreeBusy, calendars.ScopeCalendarList) },
	} {
		t.Run(name, func(t *testing.T) {
			d := chosen(t, pessoalID)
			if n := len(d.blocks(t, d.artist)); n != 43 {
				t.Fatalf("%d blocks to begin with", n)
			}
			d.exec(t, d.artist, `INSERT INTO busy_blocks (tenant_id, artist_user_id, starts_at, ends_at, source) VALUES ($1, $2, now(), now() + interval '1 hour', 'manual')`, d.a.ID, d.artist.id)
			sign(d)
			d.connect(t, d.artist)
			if n := len(d.blocks(t, d.artist)); n != 0 { // before any job
				t.Errorf("%d blocks of the old account, want none", n)
			}
			if n := d.count(t, d.artist, `SELECT count(*) FROM busy_blocks`); n != 1 {
				t.Errorf("%d blocks by hand, want 1", n)
			}
		})
	}
	t.Run("the same account", func(t *testing.T) {
		d := chosen(t, pessoalID)
		d.connect(t, d.artist)
		if n := len(d.blocks(t, d.artist)); n != 43 {
			t.Errorf("%d blocks, want them kept until they are read again", n)
		}
	})
}

func TestNoCalendarsDropsBlocks(t *testing.T) {
	d := chosen(t, pessoalID)
	d.chooses(t)
	if n := len(d.blocks(t, d.artist)); n != 0 { // before any job
		t.Errorf("%d blocks, want none", n)
	}
	if at := d.row(t, d.artist).LastReadAt; at != nil {
		t.Errorf("last read at %v, want nothing that looks current", at)
	}
	d.silent(t, 1)
}

// The permission to read busy times is gone: what was read with it goes too.
func TestNoPermissionToRead(t *testing.T) {
	d := chosen(t, pessoalID, familiaID)
	d.fake.MarkUnreadable(familiaID)
	d.read(t, d.artist)
	d.works(t, 1)
	d.fake.Untick(calendars.ScopeFreeBusy)
	d.connect(t, d.artist)
	d.silent(t, 2) // the calendar is there, so the catch-up has nothing to ask either
	if n := len(d.blocks(t, d.artist)); n != 0 {
		t.Errorf("%d blocks, want none", n)
	}
	// Ruling R77: nothing old is shown as if it were current.
	if c := d.row(t, d.artist); c.LastReadAt != nil || len(c.UnreadableCalendarIds) != 0 {
		t.Errorf("last read at %v, unreadable %v, want neither", c.LastReadAt, c.UnreadableCalendarIds)
	}
}

// What an old reading brings back is about calendars that no longer count.
func TestChoiceChangesDuringReading(t *testing.T) {
	d := chosen(t, pessoalID)
	d.read(t, d.artist)
	d.fake.during("free busy", func() { d.chooses(t) })
	d.works(t, 2)
	if n := len(d.blocks(t, d.artist)); n != 0 {
		t.Errorf("none chosen, and %d blocks", n)
	}
	// The same when another pod has read the new choice already, so nothing comes to put it right.
	d.chooses(t, pessoalID)
	d.fake.during("free busy", func() {
		d.chooses(t)
		d.sql(t, `UPDATE river_job SET state = 'completed', finalized_at = now() WHERE state = 'available'`)
	})
	d.works(t, 1)
	if n := len(d.blocks(t, d.artist)); n != 0 {
		t.Errorf("none chosen, read by another pod, and %d blocks", n)
	}
	d.chooses(t, pessoalID)
	d.fake.during("free busy", func() {
		d.fake.Untick(calendars.ScopeFreeBusy)
		d.fake.UseAccount(otherID)
		d.connect(t, d.artist)
	})
	d.works(t, 3)
	if n := len(d.blocks(t, d.artist)); n != 0 {
		t.Errorf("another account, and %d blocks of the old one", n)
	}
	d.fake.Untick()
	d.connect(t, d.artist)
	d.chooses(t, pessoalID)
	d.fake.during("free busy", func() {
		if rec := d.call(t, d.artist, http.MethodDelete, "/agenda/calendar", nil); rec.Code != http.StatusNoContent {
			t.Errorf("disconnect: %d %s", rec.Code, rec.Body)
		}
	})
	d.works(t, 3)
	if n := len(d.blocks(t, d.artist)); n != 0 {
		t.Errorf("disconnected, and %d blocks", n)
	}
}

// Every quarter of an hour, each active connection of each studio is read, once.
func TestReadBusyFansOut(t *testing.T) {
	d := linked(t)
	d.start(t, d.owner) // in alpha, and never came back: not active
	d.switchTo(t, &d.owner, d.b)
	d.connect(t, d.owner)
	d.works(t, 2)
	d.offset.Store(int64(time.Hour))
	d.queue(t, calendars.ReadBusyAllArgs{})
	d.works(t, 5) // itself, the studios and their connections
	for _, m := range []member{d.artist, d.owner} {
		if at := d.row(t, m).LastReadAt; at == nil || !at.Equal(d.now()) {
			t.Errorf("read at %v, want %v", at, d.now())
		}
	}
	var queues string
	if err := d.d.Runtime.QueryRow(context.Background(), `SELECT string_agg(DISTINCT queue, ' ') FROM river_job WHERE kind = 'read_busy'`).Scan(&queues); err != nil || queues != "integrations" {
		t.Errorf("read_busy ran on %q (%v), want integrations alone", queues, err)
	}
	// While one waits, the next quarter adds none. The artist's own choice does.
	d.fake.FailNext(&vendorapi.RetryAfterError{After: time.Hour}, &vendorapi.RetryAfterError{After: time.Hour})
	d.queue(t, calendars.ReadBusyAllArgs{})
	d.works(t, 5)
	d.queue(t, calendars.ReadBusyAllArgs{})
	d.silent(t, 3)
	if n := len(d.jobs(t, "scheduled")); n != 2 {
		t.Errorf("%d readings wait, want one per connection", n)
	}
	d.chooses(t, pessoalID)
	d.works(t, 1)
	if n := len(d.blocks(t, d.artist)); n != 43 {
		t.Errorf("%d blocks, want the new choice read at once", n)
	}
}

// Another studio's connection is no connection.
func TestJobsStayInTheirStudio(t *testing.T) {
	d := linked(t)
	id, connection := d.book(t, d.artist, monday), d.row(t, d.artist).ID
	d.works(t, 1)
	calls := d.fake.Calls()
	for _, args := range []river.JobArgs{
		calendars.SyncEventArgs{TenantID: d.b.ID, AppointmentID: id},
		calendars.CatchUpArgs{TenantID: d.b.ID, ConnectionID: connection},
		calendars.ReadBusyArgs{TenantID: d.b.ID, ConnectionID: connection},
		calendars.ReconnectMailArgs{TenantID: d.b.ID, ConnectionID: connection},
	} {
		d.queue(t, args)
	}
	d.works(t, 4)
	if d.fake.Calls() != calls || len(d.mail.All()) != 0 {
		t.Error("beta's jobs reached alpha's connection")
	}
}

// Ruling R91: what was read before a studio was switched off does not close its hours for good.
func TestSwitchedOffStudioLosesItsBusyTimes(t *testing.T) {
	for _, state := range []string{"active", "needs_reauth"} {
		t.Run(state, func(t *testing.T) {
			d := chosen(t, pessoalID)
			service := d.takesBookings(t)
			free := func(start time.Time) bool {
				t.Helper()
				slots, err := d.agenda.PublicSlots(context.Background(), d.a.ID, service, d.artist.id, start, 1)
				if err != nil || len(slots) == 0 {
					t.Fatalf("slots = %v (%v)", slots, err)
				}
				return slices.ContainsFunc(slots, start.Equal)
			}
			// A block of the artist's own at three, and the owner's calendar in beta, both to stay.
			manual := monday.Add(5 * time.Hour)
			d.exec(t, d.artist, `INSERT INTO busy_blocks (tenant_id, artist_user_id, starts_at, ends_at, source) VALUES ($1, $2, $3, $4, 'manual')`,
				d.a.ID, d.artist.id, manual, manual.Add(time.Hour))
			d.switchTo(t, &d.owner, d.b)
			d.connect(t, d.owner)
			d.works(t, 2)
			if rec := d.choose(t, d.owner, pessoalID); rec.Code != http.StatusOK {
				t.Fatalf("choose: %d %s", rec.Code, rec.Body)
			}
			d.works(t, 1)
			elsewhere := ids(d.blocks(t, d.owner))
			if len(elsewhere) == 0 || len(d.blocks(t, d.artist)) == 0 || free(monday) {
				t.Fatal("nothing was read to begin with")
			}
			d.exec(t, d.artist, `UPDATE calendar_connections SET status = $1, unreadable_calendar_ids = busy_calendar_ids`, state)

			cfg := d.config()
			cfg.FakeAll, cfg.FakeSlugs = false, []string{"beta"}
			workers := river.NewWorkers()
			d.service(cfg).AddWorkers(workers)
			round := func() {
				t.Helper()
				d.round(t)
				calls := d.fake.Calls()
				if n := jobstest.WorkAvailable(t, d.d.Runtime, workers); n != 1 || d.fake.Calls() != calls {
					t.Errorf("worked %d jobs with %d calls to the vendor, want the round alone and none", n, d.fake.Calls()-calls)
				}
			}
			round()
			if got := d.blocks(t, d.artist); len(got) != 0 {
				t.Errorf("%d blocks from Google are left", len(got))
			}
			if !free(monday) {
				t.Error("Monday at 10:00 is still closed")
			}
			if free(manual) {
				t.Error("the artist's own time off went too")
			}
			if got := ids(d.blocks(t, d.owner)); !slices.Equal(got, elsewhere) {
				t.Errorf("beta has %d blocks, want its %d as they were", len(got), len(elsewhere))
			}
			c := d.row(t, d.artist)
			if c.LastReadAt != nil || len(c.UnreadableCalendarIds) != 0 || c.Status != state || !slices.Equal(c.BusyCalendarIds, []string{pessoalID}) {
				t.Errorf("read at %v, unreadable %v, status %q, busy %v; want only the reading gone",
					c.LastReadAt, c.UnreadableCalendarIds, c.Status, c.BusyCalendarIds)
			}
			// There is nothing left to empty, so the next round writes nothing.
			round()
			if after := d.row(t, d.artist); !after.UpdatedAt.Equal(c.UpdatedAt) {
				t.Error("the second round wrote to the connection")
			}
		})
	}
}

// Ruling R91: a studio that is switched off keeps its old busy times until a round takes them away,
// so the rounds go on for as long as there is a key, whatever else is set.
func TestPeriodicWithAKey(t *testing.T) {
	box, fake := newBox(t, "k"), newFake()
	for name, c := range map[string]struct {
		cfg  calendars.Config
		want int
	}{
		"nothing":          {calendars.Config{Fake: fake}, 0},
		"no key":           {calendars.Config{Fake: fake, Vendor: fake, FakeAll: true, FakeSlugs: []string{"demo"}}, 0},
		"a key alone":      {calendars.Config{Fake: fake, Box: box}, 1},
		"google":           {calendars.Config{Fake: fake, Box: box, Vendor: fake}, 1},
		"dev":              {calendars.Config{Fake: fake, Box: box, FakeAll: true}, 1},
		"a studio's fakes": {calendars.Config{Fake: fake, Box: box, FakeSlugs: []string{"demo"}}, 1},
	} {
		if got := len(calendars.NewService(nil, time.Now, nil, c.cfg).PeriodicJobs()); got != c.want {
			t.Errorf("%s: %d periodic jobs, want %d", name, got, c.want)
		}
	}
}
