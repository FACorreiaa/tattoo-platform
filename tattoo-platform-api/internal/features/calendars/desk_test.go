package calendars_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/rls"
)

// lisbon is an hour of a day of 2027 on the studio's clocks.
func lisbon(month time.Month, day, hour, minute int) time.Time {
	loc, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		panic(err)
	}
	return time.Date(2027, month, day, hour, minute, 0, 0, loc)
}

// monday is ten in the morning of the first working day after fakeNow, a Saturday.
var monday = lisbon(time.March, 22, 10, 0)

// desk is a site with an agenda that keeps its sessions in the calendars, and the workers of
// both.
type desk struct {
	*site
	agenda  *agenda.Service
	workers *river.Workers
}

func newDesk(t *testing.T) *desk {
	t.Helper()
	d := &desk{site: newSite(t), workers: river.NewWorkers()}
	runtime := jobstest.Runner(t, d.d.Runtime)
	ledger := vip.NewService(runtime, d.now)
	// The calendars have a single connection, the agenda the whole pool: a call to the vendor
	// made inside a transaction would hang what its hook does.
	own := d.service(d.config())
	d.agenda = agenda.NewService(runtime, d.now, ledger, nil, nil, own, d.mail, agenda.Config{PublicBaseURL: "http://app.test"})
	ledger.AddWorkers(d.workers)
	own.AddWorkers(d.workers)
	d.agenda.AddWorkers(d.workers)
	d.sql(t, `DELETE FROM river_job`) // the sign-ins'
	return d
}

// linked is a desk whose artist has connected, with the jobs of that done.
func linked(t *testing.T) *desk {
	t.Helper()
	d := newDesk(t)
	d.connect(t, d.artist)
	d.works(t, 2) // the catch-up and the first reading
	return d
}

// works works every job that is ready, which must be n.
func (d *desk) works(t *testing.T, n int) {
	t.Helper()
	if got := jobstest.WorkAvailable(t, d.d.Runtime, d.workers); got != n {
		t.Fatalf("worked %d jobs, want %d", got, n)
	}
}

// silent works n jobs, which must not reach the vendor.
func (d *desk) silent(t *testing.T, n int) {
	t.Helper()
	calls := d.fake.Calls()
	d.works(t, n)
	if got := d.fake.Calls() - calls; got != 0 {
		t.Fatalf("%d calls to the vendor, want none", got)
	}
}

func (d *desk) staff() tenancy.Principal {
	return tenancy.Principal{UserID: d.owner.id, TenantID: d.a.ID, Role: "owner"}
}

// book books an hour with artist for someone new, whose mail nobody sends.
func (d *desk) book(t *testing.T, artist member, start time.Time) uuid.UUID {
	t.Helper()
	service, phone, email, note := "Flash", "+351912345678", "ana@example.pt", "sou diabética"
	out, err := d.agenda.CreateAppointment(context.Background(), d.staff(), agenda.AppointmentInput{
		ArtistID: artist.id, ServiceName: &service, StartsAt: start, DurationMinutes: 60, InternalNote: &note, Quiet: true,
		Contact: &agenda.Contact{Name: "Ana Segredo", Phone: &phone, Email: &email},
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.Appointment.ID
}

func (d *desk) move(t *testing.T, id uuid.UUID, start time.Time, to member) {
	t.Helper()
	if _, err := d.agenda.MoveAppointment(context.Background(), d.staff(), id, agenda.MoveInput{
		StartsAt: start, DurationMinutes: 60, ArtistID: &to.id, Quiet: true,
	}); err != nil {
		t.Fatal(err)
	}
}

func (d *desk) cancel(t *testing.T, id uuid.UUID) {
	t.Helper()
	if _, err := d.agenda.CancelAppointment(context.Background(), d.staff(), id, true); err != nil {
		t.Fatal(err)
	}
}

// calendar is the app's calendar in m's account, "" if there is none.
func (d *desk) calendar(t *testing.T, m member) string {
	t.Helper()
	if c := d.row(t, m); c != nil && c.AppCalendarID != nil {
		return *c.AppCalendarID
	}
	return ""
}

// holds fails unless the app's calendar in m's account has exactly the sessions ids, by start.
func (d *desk) holds(t *testing.T, m member, ids ...uuid.UUID) {
	t.Helper()
	got, want := []string{}, []string{}
	for _, e := range d.fake.Events(d.calendar(t, m)) {
		got = append(got, e.ID)
	}
	for _, id := range ids {
		want = append(want, eventID(id))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the calendar holds %v, want %v", got, want)
	}
}

func eventID(id uuid.UUID) string { return strings.ReplaceAll(id.String(), "-", "") }

// synced is the revision an event was written with to m's calendar; -1 when it has none.
func (d *desk) synced(t *testing.T, m member, id uuid.UUID) int {
	t.Helper()
	return d.count(t, m, `SELECT coalesce((SELECT synced_revision FROM calendar_events e JOIN calendar_connections c ON c.id = e.connection_id
		WHERE e.appointment_id = $1 AND c.user_id = $2), -1)`, id, m.id)
}

// block is a time m is not free, from Google.
type block struct {
	id         string
	start, end time.Time
}

func (d *desk) blocks(t *testing.T, m member) []block {
	t.Helper()
	var out []block
	err := rls.New(d.d.Runtime).WithTenant(context.Background(), rls.System(m.studio), func(q *sqlc.Queries) error {
		rows, err := q.ListBusyBlocks(context.Background(), sqlc.ListBusyBlocksParams{FromAt: fakeNow.AddDate(-1, 0, 0), ToAt: fakeNow.AddDate(1, 0, 0), ArtistUserID: &m.id})
		for i := range rows {
			if r := &rows[i]; r.Source == "google" {
				out = append(out, block{r.ID.String(), r.StartsAt, r.EndsAt})
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// queue queues args as a job does.
func (d *desk) queue(t *testing.T, args river.JobArgs) {
	t.Helper()
	if err := jobstest.Runner(t, d.d.Runtime).GlobalJobs(context.Background(), func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(context.Background(), args, nil)
	}); err != nil {
		t.Fatal(err)
	}
}

func (d *desk) sync(t *testing.T, id uuid.UUID) {
	t.Helper()
	d.queue(t, calendars.SyncEventArgs{TenantID: d.a.ID, AppointmentID: id})
}

func (d *desk) read(t *testing.T, m member) {
	t.Helper()
	d.queue(t, calendars.ReadBusyArgs{TenantID: m.studio, ConnectionID: d.row(t, m).ID})
}

type job struct {
	kind, state string
	attempt     int
	wait        time.Duration // until it runs again
	args        map[string]any
}

// jobs are the jobs in a state, or with "" all of them, the oldest first.
func (d *desk) jobs(t *testing.T, state string) []job {
	t.Helper()
	rows, err := d.d.Runtime.Query(context.Background(), `SELECT kind, state::text, attempt, extract(epoch FROM scheduled_at - now())::float8, args
		FROM river_job WHERE $1 = '' OR state::text = $1 ORDER BY id`, state)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []job
	for rows.Next() {
		var (
			j    job
			wait float64
			args []byte
		)
		if err := rows.Scan(&j.kind, &j.state, &j.attempt, &wait, &args); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(args, &j.args); err != nil {
			t.Fatal(err)
		}
		j.wait = time.Duration(wait * float64(time.Second))
		out = append(out, j)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (d *desk) sql(t *testing.T, query string) {
	t.Helper()
	if _, err := d.d.Runtime.Exec(context.Background(), query); err != nil {
		t.Fatal(err)
	}
}

// wake makes the jobs that wait for a time ready now.
func (d *desk) wake(t *testing.T) {
	t.Helper()
	d.sql(t, `UPDATE river_job SET state = 'available', scheduled_at = now() WHERE state IN ('scheduled', 'retryable')`)
}

// reversed makes the newest of the jobs that are ready the first to run.
func (d *desk) reversed(t *testing.T) {
	t.Helper()
	d.sql(t, `UPDATE river_job SET scheduled_at = now() - id * interval '1 minute' WHERE state = 'available'`)
}

// scan reads the one row query selects in m's studio.
func (d *desk) scan(t *testing.T, m member, to any, query string, args ...any) error {
	t.Helper()
	ctx := context.Background()
	tx, err := d.d.Runtime.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, m.studio.String()); err != nil {
		t.Fatal(err)
	}
	return tx.QueryRow(ctx, query, args...).Scan(to)
}

// takesBookings opens alpha for bookings with its artist, every day from 9 to 18, and returns the
// service on offer, an hour long.
func (d *desk) takesBookings(t *testing.T) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var hours []agenda.Range
	for day := 1; day <= 7; day++ {
		hours = append(hours, agenda.Range{Weekday: day, StartMin: 9 * 60, EndMin: 18 * 60})
	}
	if _, err := d.agenda.UpdateSettings(ctx, d.staff(), agenda.Settings{BookingEnabled: true, MinNoticeHours: 2, HorizonDays: 60}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.agenda.PutArtist(ctx, d.staff(), d.artist.id, agenda.ArtistInput{DisplayName: "Rui", BookableOnline: true, Rules: hours}); err != nil {
		t.Fatal(err)
	}
	service, err := d.agenda.CreateService(ctx, d.staff(), agenda.StudioService{Name: "Flash", DurationMinutes: 60, BookableOnline: true})
	if err != nil {
		t.Fatal(err)
	}
	return service.ID
}

// round queues the quarter-hourly work of alpha.
func (d *desk) round(t *testing.T) {
	t.Helper()
	d.queue(t, calendars.ReadBusyStudioArgs{TenantID: d.a.ID})
}

// made is how many calendars the app has made in m's account and are still there.
func (d *desk) made(t *testing.T, m member) int {
	t.Helper()
	list, err := d.fake.ListCalendars(context.Background(), d.token(t, m))
	if err != nil {
		t.Fatal(err)
	}
	return len(list) - 3 // the person's own
}

// asOwner runs sql as the owner of the tables.
func (d *desk) asOwner(t *testing.T, sql string) {
	t.Helper()
	if _, err := d.d.Owner.Exec(context.Background(), sql); err != nil {
		t.Fatal(err)
	}
}

// elsewhere is another pod that works, whole, the jobs that wait.
func (d *desk) elsewhere(t *testing.T) {
	t.Helper()
	d.sql(t, `UPDATE river_job SET state = 'completed', finalized_at = now() WHERE state = 'available'`)
}

// drain works every job that is ready, however many.
func (d *desk) drain(t *testing.T) {
	t.Helper()
	jobstest.WorkAvailable(t, d.d.Runtime, d.workers)
}
