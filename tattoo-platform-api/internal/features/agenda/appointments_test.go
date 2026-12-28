package agenda_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/rls"
)

const appointments = "/agenda/appointments"

// on is hour o'clock, in UTC and in Lisbon, on a day of January 2027. The 12th is today.
func on(day, hour int) time.Time { return time.Date(2027, 1, day, hour, 0, 0, 0, time.UTC) }

func (m member) as(role string) tenancy.Principal {
	return tenancy.Principal{UserID: m.id, TenantID: m.studio, Role: role}
}

// system runs fn as the system scope of a studio.
func (s site) system(t *testing.T, tenant uuid.UUID, fn func(ctx context.Context, q *sqlc.Queries) error) {
	t.Helper()
	ctx := context.Background()
	if err := rls.New(s.d.Runtime).WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error { return fn(ctx, q) }); err != nil {
		t.Fatal(err)
	}
}

// text is the one value query selects, as text. The owner pool is under the policies too,
// so it reads as alpha's system scope.
func (s site) text(t *testing.T, query string, args ...any) string {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, s.a.ID.String()); err != nil {
		t.Fatal(err)
	}
	var out string
	if err := tx.QueryRow(ctx, query, args...).Scan(&out); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return out
}

func (s site) client(t *testing.T, tenant uuid.UUID, in sqlc.CreateClientWithIDParams) uuid.UUID {
	t.Helper()
	in.TenantID, in.ID = tenant, uuid.New()
	if in.Name == "" {
		in.Name = "Ana Segredo"
	}
	s.system(t, tenant, func(ctx context.Context, q *sqlc.Queries) error {
		_, err := q.CreateClientWithID(ctx, in)
		return err
	})
	return in.ID
}

// seed stores a session of artist's studio in status, an hour from start.
func (s site) seed(t *testing.T, artist member, client uuid.UUID, status string, start time.Time) uuid.UUID {
	t.Helper()
	in := sqlc.CreateAppointmentParams{
		TenantID: artist.studio, ArtistUserID: artist.id, ClientID: &client, ServiceName: "Tattoo",
		StartsAt: start, EndsAt: start.Add(time.Hour), Status: status, TimeSetAt: testNow,
	}
	if status == "requested" {
		expires := testNow.Add(time.Hour)
		in.ExpiresAt = &expires
	}
	var id uuid.UUID
	s.system(t, artist.studio, func(ctx context.Context, q *sqlc.Queries) error {
		row, err := q.CreateAppointment(ctx, in)
		id = row.ID
		return err
	})
	return id
}

func (s site) row(t *testing.T, id uuid.UUID) sqlc.Appointment {
	t.Helper()
	var row sqlc.Appointment
	s.system(t, s.a.ID, func(ctx context.Context, q *sqlc.Queries) error {
		var err error
		row, err = q.GetAppointment(ctx, id)
		return err
	})
	return row
}

func (s site) post(t *testing.T, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return s.call(t, s.assistant, http.MethodPost, appointments+path, body)
}

func (s site) service(t *testing.T, change map[string]any) uuid.UUID {
	t.Helper()
	return want[serviceBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/services", serviceInput(change)), http.StatusCreated).ID
}

func booking(artist member, start time.Time, change map[string]any) map[string]any {
	in := map[string]any{"artistId": artist.id, "serviceName": "Tattoo", "startsAt": start, "durationMinutes": 60}
	maps.Copy(in, change)
	maps.DeleteFunc(in, func(_ string, v any) bool { return v == nil })
	return in
}

func moveTo(start time.Time, change map[string]any) map[string]any {
	in := map[string]any{"startsAt": start, "durationMinutes": 60}
	maps.Copy(in, change)
	return in
}

func same(a, b *time.Time) bool { return a == b || (a != nil && b != nil && a.Equal(*b)) }

// Planning ruling 1, for the changes this slice has: from every status, by every one.
func TestTransitions(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	past, day := on(11, 9), 0
	changes := []struct {
		name, path string
		body       any
		to         string // "" keeps the status
		from       []string
	}{
		{"move", "/move", nil, "", []string{"requested", "confirmed"}},
		{"cancel", "/cancel", nil, "cancelled", []string{"requested", "confirmed"}},
		{"completed", "/outcome", map[string]any{"outcome": "completed"}, "completed", []string{"confirmed", "no_show"}},
		{"no_show", "/outcome", map[string]any{"outcome": "no_show"}, "no_show", []string{"confirmed", "completed"}},
	}
	for _, from := range []string{"requested", "confirmed", "declined", "expired", "cancelled", "completed", "no_show"} {
		for _, c := range changes {
			t.Run(from+" "+c.name, func(t *testing.T) {
				day++
				id := s.seed(t, s.artist, client, from, past.AddDate(0, 0, -day))
				before := s.row(t, id)
				body := c.body
				if c.name == "move" {
					body = moveTo(on(20, 9).AddDate(0, 0, day), nil)
				}
				rec := s.post(t, "/"+id.String()+c.path, body)
				after := s.row(t, id)
				switch {
				case slices.Contains(c.from, from):
					status := c.to
					if status == "" {
						status = from
					}
					if rec.Code != http.StatusOK || after.Status != status || after.Revision != before.Revision+1 {
						t.Fatalf("%d %s; stored %s at revision %d, want %s at %d", rec.Code, rec.Body, after.Status, after.Revision, status, before.Revision+1)
					}
					if (after.ExpiresAt != nil) != (status == "requested") {
						t.Fatalf("expires_at = %v for %s", after.ExpiresAt, status)
					}
				case from == c.to && c.path == "/outcome":
					if got := want[api.Appointment](t, rec, http.StatusOK); string(got.Status) != from || after.Revision != before.Revision {
						t.Fatalf("the same outcome again: %+v, stored revision %d", got, after.Revision)
					}
				default:
					wantError(t, rec, http.StatusConflict, "invalid_transition")
					if after.Status != from || after.Revision != before.Revision {
						t.Fatalf("refused, but stored %s at revision %d", after.Status, after.Revision)
					}
				}
			})
		}
	}
}

// The query holds its allowed states itself, whatever a caller asks.
func TestSetAppointmentOutcomeQuery(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	all := []string{"requested", "confirmed", "declined", "expired", "cancelled", "completed", "no_show"}
	closed := []string{"completed", "no_show"}
	for i, from := range all {
		for j, to := range all {
			id := s.seed(t, s.artist, client, from, on(1, 9).AddDate(0, -j, -i))
			err := rls.New(s.d.Runtime).WithTenant(context.Background(), rls.System(s.a.ID), func(q *sqlc.Queries) error {
				_, err := q.SetAppointmentOutcome(context.Background(), sqlc.SetAppointmentOutcomeParams{ID: id, ToStatus: to})
				return err
			})
			allowed := slices.Contains(closed, to) && from != to && (from == "confirmed" || slices.Contains(closed, from))
			if (err == nil) != allowed {
				t.Errorf("%s to %s: err = %v, want allowed %t", from, to, err, allowed)
			}
		}
	}
}

// together starts fns at one moment, each in its own goroutine, and returns their errors and
// how long the slowest took.
func together(fns ...func() error) ([]error, time.Duration) {
	type result struct {
		i   int
		err error
	}
	start, results := make(chan struct{}), make(chan result, len(fns))
	for i, fn := range fns {
		go func() {
			<-start
			results <- result{i, fn()}
		}()
	}
	began := time.Now()
	close(start)
	errs := make([]error, len(fns))
	for range fns {
		r := <-results
		errs[r.i] = r.err
	}
	return errs, time.Since(began)
}

// align makes every write of a session wait for the next 20 ms mark of the database's clock.
// Two that nothing keeps apart then write within microseconds of each other, which is what it
// takes for appointments_no_overlap to end in a deadlock.
func (s site) align(t *testing.T) {
	t.Helper()
	if _, err := s.d.Owner.Exec(context.Background(), `
		CREATE FUNCTION align() RETURNS trigger LANGUAGE plpgsql AS $$
		DECLARE mark double precision := floor(extract(epoch FROM clock_timestamp()) * 50) + 1;
		BEGIN
			WHILE extract(epoch FROM clock_timestamp()) * 50 < mark LOOP END LOOP;
			RETURN NEW;
		END $$;
		CREATE TRIGGER align BEFORE INSERT OR UPDATE ON appointments FOR EACH ROW EXECUTE FUNCTION align()`); err != nil {
		t.Fatal(err)
	}
}

// roundLimit is Postgres's deadlock_timeout: a round over it has waited for a deadlock to be
// found.
const roundLimit = time.Second

// Two bookings of one slot at once: one gets it and the other is told, with no deadlock,
// which is how the constraint alone ends some of these.
func TestCreateRace(t *testing.T) {
	s := newSite(t)
	s.align(t)
	ctx := context.Background()
	service := "Tattoo"
	for round := range 20 {
		start := on(13, 10).AddDate(0, 0, round)
		create := func(n int) func() error {
			phone := fmt.Sprintf("+3519100%03d%02d", round, n)
			return func() error {
				_, err := s.svc.CreateAppointment(ctx, s.artist.as("artist"), agenda.AppointmentInput{
					ArtistID: s.artist.id, ServiceName: &service, StartsAt: start, DurationMinutes: 60,
					Contact: &agenda.Contact{Name: "Rui", Phone: &phone},
				})
				return err
			}
		}
		errs, took := together(create(1), create(2))
		booked, taken := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				booked++
			case errors.Is(err, agenda.ErrSlotTaken):
				taken++
			default:
				t.Fatalf("round %d: %v", round, err)
			}
		}
		if booked != 1 || taken != 1 || took > roundLimit {
			t.Fatalf("round %d: %d booked and %d slot_taken in %v", round, booked, taken, took)
		}
		if n := s.text(t, `SELECT count(*)::text FROM appointments WHERE starts_at = $1`, start); n != "1" {
			t.Fatalf("round %d: %s rows, want 1", round, n)
		}
	}
	// The loser's client went with its booking.
	if n := s.text(t, `SELECT count(*)::text FROM clients`); n != "20" {
		t.Fatalf("%s clients, want one for each session", n)
	}
}

// Two sessions change places between two artists at once, so each move needs both agendas.
func TestSwapArtistsRace(t *testing.T) {
	s := newSite(t)
	ctx := context.Background()
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	first := s.seed(t, s.artist, client, "confirmed", on(13, 10))
	second := s.seed(t, s.other, client, "confirmed", on(13, 14))
	a, b := s.artist, s.other // who has first, and who has second
	move := func(id uuid.UUID, start time.Time, to member) func() error {
		return func() error {
			_, err := s.svc.MoveAppointment(ctx, s.owner.as("owner"), id, agenda.MoveInput{StartsAt: start, DurationMinutes: 60, ArtistID: &to.id})
			return err
		}
	}
	for round := range 20 {
		errs, took := together(move(first, on(13, 10), b), move(second, on(13, 14), a))
		if err := errors.Join(errs...); err != nil || took > roundLimit {
			t.Fatalf("round %d: %v in %v, want both moved", round, err, took)
		}
		a, b = b, a
		if one, two := s.row(t, first), s.row(t, second); one.ArtistUserID != a.id || two.ArtistUserID != b.id {
			t.Fatalf("round %d: the sessions did not change places", round)
		}
	}
	if got := s.row(t, first).Revision; got != 21 {
		t.Fatalf("revision %d after 20 moves, want 21", got)
	}
}

// Every change of a session waits for its artist's agenda before it takes the row, the ones
// that set no slot too: Postgres checks the exclusion constraint again for an UPDATE.
func TestChangesTakeTheAgendaFirst(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	for i, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPatch, "", map[string]any{"internalNote": "x"}},
		{http.MethodPost, "/move", moveTo(on(20, 9), nil)},
		{http.MethodPost, "/outcome", map[string]any{"outcome": "no_show"}},
		{http.MethodPost, "/cancel", nil},
	} {
		id := s.seed(t, s.artist, client, "confirmed", on(11-i, 9))
		release := s.hold(t, `SELECT pg_advisory_xact_lock(hashtextextended('agenda.artist:' || $1::text || ':' || $2::text, 0))`,
			s.a.ID.String(), s.artist.id.String())
		rec := later(func() *httptest.ResponseRecorder {
			return s.call(t, s.owner, c.method, appointments+"/"+id.String()+c.path, c.body)
		})
		s.blocked(t, 1)
		// The row is free while it waits.
		s.hold(t, `SELECT 1 FROM appointments WHERE id = $1 FOR UPDATE NOWAIT`, id)()
		release()
		if got := answer(t, rec); got.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", c.method, c.path, got.Code, got.Body)
		}
	}
}

// The session is given to another artist while a move waits for the first one's agenda: the
// move starts over and takes the new artist's.
func TestMoveArtistChangedMeanwhile(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	id := s.seed(t, s.artist, client, "confirmed", on(13, 9))
	release := s.hold(t, `WITH held AS MATERIALIZED (
			SELECT pg_advisory_xact_lock(hashtextextended('agenda.artist:' || $1::text || ':' || $2::text, 0)))
		UPDATE appointments SET artist_user_id = $3 FROM held WHERE id = $4`,
		s.a.ID.String(), s.artist.id.String(), s.other.id, id)
	releaseOther := s.hold(t, `SELECT pg_advisory_xact_lock(hashtextextended('agenda.artist:' || $1::text || ':' || $2::text, 0))`,
		s.a.ID.String(), s.other.id.String())
	rec := later(func() *httptest.ResponseRecorder { return s.post(t, "/"+id.String()+"/move", moveTo(on(14, 9), nil)) })
	s.blocked(t, 1)
	release()
	s.blocked(t, 1) // it started over, and waits for the new artist's agenda
	releaseOther()
	got := want[api.AppointmentSaved](t, answer(t, rec), http.StatusOK).Appointment
	if got.ArtistId != s.other.id || !got.StartsAt.Equal(on(14, 9)) {
		t.Fatalf("moved to %v of artist %s, want the new time and the new artist", got.StartsAt, got.ArtistId)
	}
}

func TestOutcomeLedger(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	start := on(12, 9)
	id := s.seed(t, s.artist, client, "confirmed", start)
	path := "/" + id.String() + "/outcome"
	outcome := func(name string, value any) api.Appointment {
		t.Helper()
		body := map[string]any{"outcome": name}
		if value != nil {
			body["valueCents"] = value
		}
		return want[api.Appointment](t, s.post(t, path, body), http.StatusOK)
	}
	// Every event that is not a void: kind, value, date, author and whether it is void.
	ledger := func() string {
		t.Helper()
		return s.text(t, `SELECT coalesce(string_agg(concat_ws(' ', e.kind, e.value_cents,
				e.occurred_at = $2 AND e.created_by = $3,
				EXISTS (SELECT 1 FROM client_events v WHERE v.voids_event_id = e.id)), ', ' ORDER BY e.created_at, e.kind), '')
			FROM client_events e WHERE e.client_id = $1 AND e.kind <> 'void'`, client, start, s.assistant.id)
	}
	worked := func(n int) {
		t.Helper()
		if got := jobstest.WorkAvailable(t, s.d.Runtime, s.jobs); got != n {
			t.Fatalf("worked %d jobs, want %d", got, n)
		}
	}
	check := func(when, wantLedger string, jobs, events int) {
		t.Helper()
		if got := ledger(); got != wantLedger {
			t.Fatalf("%s: ledger %q, want %q", when, got, wantLedger)
		}
		if got := len(s.row(t, id).LedgerEventIds); got != events {
			t.Fatalf("%s: the session names %d events, want %d", when, got, events)
		}
		worked(jobs)
	}
	const first, firstVoid = "booking_kept 0 t f, session 12000 t f", "booking_kept 0 t t, session 12000 t t"

	outcome("completed", 12000)
	check("completed", first, 1, 2)
	outcome("completed", 99999)
	check("completed again", first, 0, 2)
	outcome("no_show", nil)
	check("no_show", firstVoid, 1, 0)
	outcome("no_show", nil)
	check("no_show again", firstVoid, 0, 0)
	outcome("completed", 5000)
	check("completed after all", firstVoid+", booking_kept 0 t f, session 5000 t f", 1, 2)

	// Someone voids the session by hand first; the correction still goes through.
	ids := s.row(t, id).LedgerEventIds
	s.system(t, s.a.ID, func(ctx context.Context, q *sqlc.Queries) error {
		_, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{
			TenantID: s.a.ID, ClientID: client, Kind: "void", OccurredAt: testNow, VoidsEventID: &ids[1],
		})
		return err
	})
	if got := outcome("no_show", nil); got.Status != "no_show" {
		t.Fatalf("status %s", got.Status)
	}
	check("no_show after a void by hand", firstVoid+", booking_kept 0 t t, session 5000 t t", 1, 0)
}

// Two taps on completed at once: the session is worth its points once.
func TestCompletedTwiceAtOnce(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	value := int64(9000)
	for round := range 10 {
		id := s.seed(t, s.artist, client, "confirmed", on(11, 9).AddDate(0, 0, -round))
		complete := func() error {
			_, err := s.svc.SetOutcome(context.Background(), s.owner.as("owner"), id, "completed", &value)
			return err
		}
		errs, _ := together(complete, complete)
		if err := errors.Join(errs...); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		events := s.text(t, `SELECT string_agg(kind, ' ' ORDER BY kind) FROM client_events WHERE occurred_at = $1`, on(11, 9).AddDate(0, 0, -round))
		if row := s.row(t, id); events != "booking_kept session" || len(row.LedgerEventIds) != 2 || row.Revision != 2 {
			t.Fatalf("round %d: events %q, %d of them named, revision %d", round, events, len(row.LedgerEventIds), row.Revision)
		}
	}
}

func TestOutcomeValues(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	worth := func(id uuid.UUID) string {
		return s.text(t, `SELECT value_cents::text FROM client_events WHERE kind = 'session' AND id = ANY($1)`, s.row(t, id).LedgerEventIds)
	}
	book := func(day int, price any) uuid.UUID {
		t.Helper()
		return want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(day, 9),
			map[string]any{"clientId": client, "priceCents": price})), http.StatusCreated).Appointment.Id
	}
	for day, c := range map[int]struct {
		price any
		want  string
	}{4: {8000, "8000"}, 5: {nil, "0"}} {
		id := book(day, c.price)
		want[api.Appointment](t, s.post(t, "/"+id.String()+"/outcome", map[string]any{"outcome": "completed"}), http.StatusOK)
		if got := worth(id); got != c.want {
			t.Errorf("no value given, price %v: session of %s, want %s", c.price, got, c.want)
		}
	}

	id := book(6, nil)
	path := "/" + id.String() + "/outcome"
	for name, body := range map[string]map[string]any{
		"over the ledger's limit": {"outcome": "completed", "valueCents": 1_000_000_001},
		"negative":                {"outcome": "completed", "valueCents": -1},
		"for a no-show":           {"outcome": "no_show", "valueCents": 100},
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, s.post(t, path, body), http.StatusUnprocessableEntity, "invalid_value")
		})
	}
	wantError(t, s.post(t, path, map[string]any{"outcome": "cancelled"}), http.StatusBadRequest, "invalid_request")
	if row := s.row(t, id); row.Status != "confirmed" || row.Revision != 1 {
		t.Fatalf("a refused outcome stored %s at revision %d", row.Status, row.Revision)
	}

	// The session that starts now may end; the next one may not yet.
	now, next := s.seed(t, s.artist, client, "confirmed", testNow), s.seed(t, s.other, client, "confirmed", testNow.Add(time.Minute))
	want[api.Appointment](t, s.post(t, "/"+now.String()+"/outcome", map[string]any{"outcome": "completed"}), http.StatusOK)
	for _, outcome := range []string{"completed", "no_show"} {
		wantError(t, s.post(t, "/"+next.String()+"/outcome", map[string]any{"outcome": outcome}), http.StatusUnprocessableEntity, "too_early")
	}
}

func TestCreateAppointment(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	service := s.service(t, map[string]any{"name": "Flash", "priceCents": 8000, "priceFrom": true, "depositCents": 2000})

	got := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(4, 9), map[string]any{ // in the past
		"serviceName": nil, "serviceId": service, "clientId": client, "internalNote": " Bring\r\nice ",
	})), http.StatusCreated)
	a := got.Appointment
	if a.ServiceName != "Flash" || a.ServiceId == nil || *a.ServiceId != service || a.PriceCents == nil || *a.PriceCents != 8000 || !a.PriceFrom ||
		a.DepositCents != 2000 || a.DepositPaid || a.Status != "confirmed" || a.Revision != 1 || a.Conflict || a.ArtistId != s.artist.id ||
		!a.StartsAt.Equal(on(4, 9)) || !a.EndsAt.Equal(on(4, 10)) || a.Client == nil || a.Client.Id != client || a.Client.Name != "Ana Segredo" ||
		a.Contact != nil || a.InternalNote == nil || *a.InternalNote != "Bring\nice" || a.WhatsappUrl != nil || got.Warnings == nil {
		t.Fatalf("booked %+v", got)
	}
	if row := s.row(t, a.Id); !same(row.ConfirmedAt, &testNow) || !row.TimeSetAt.Equal(testNow) {
		t.Fatalf("confirmed_at %v and time_set_at %v, want now", row.ConfirmedAt, row.TimeSetAt)
	}

	// What the request says wins over the service, and a price it gives is an agreed one.
	a = want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(4, 10), map[string]any{
		"serviceName": " Big flash ", "serviceId": service, "clientId": client, "priceCents": 0, "depositCents": 0,
	})), http.StatusCreated).Appointment
	if a.ServiceName != "Big flash" || *a.PriceCents != 0 || a.PriceFrom || a.DepositCents != 0 {
		t.Fatalf("booked %+v", a)
	}
	// The service's own price is agreed too, once staff type it.
	a = want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(4, 12), map[string]any{
		"serviceId": service, "clientId": client, "priceCents": 8000,
	})), http.StatusCreated).Appointment
	if *a.PriceCents != 8000 || a.PriceFrom || a.DepositCents != 2000 {
		t.Fatalf("booked %+v", a)
	}
	// No service, no price.
	a = want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(4, 11), map[string]any{"clientId": client, "depositCents": 500})),
		http.StatusCreated).Appointment
	if a.ServiceId != nil || a.PriceCents != nil || a.PriceFrom || a.DepositCents != 500 {
		t.Fatalf("booked %+v", a)
	}
}

func TestCreateAppointmentForContact(t *testing.T) {
	s := newSite(t)
	contact := map[string]any{"name": " Rui  Costa ", "phone": "+351 912 345 678", "email": "Rui@Example.PT", "instagram": "@Rui.Ink"}
	a := want[api.AppointmentSaved](t, s.post(t, "", booking(s.other, on(13, 9), map[string]any{"contact": contact})), http.StatusCreated).Appointment
	if a.Client == nil || a.Client.Name != "Rui  Costa" || a.Contact == nil || a.Contact.Name != "Rui  Costa" || *a.Contact.Phone != "+351912345678" ||
		*a.Contact.Email != "rui@example.pt" || *a.Contact.Instagram != "rui.ink" {
		t.Fatalf("booked %+v", a)
	}
	if got := s.text(t, `SELECT concat_ws('|', name, email, phone_e164, instagram_handle, locale, coalesce(source, 'none')) FROM clients WHERE id = $1`,
		a.Client.Id); got != "Rui  Costa|rui@example.pt|+351912345678|rui.ink|en|none" {
		t.Fatalf("client %q", got)
	}
	// The session's artist gets the client, not the assistant who booked it.
	if got := s.text(t, `SELECT string_agg(user_id::text, ',') FROM client_artists WHERE client_id = $1`, a.Client.Id); got != s.other.id.String() {
		t.Fatalf("assigned to %s, want %s", got, s.other.id)
	}

	// The same phone under another name is the same client, who stays as they were.
	again := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(13, 9), map[string]any{
		"contact": map[string]any{"name": "R. Costa", "phone": "00351912345678", "email": " "},
	})), http.StatusCreated).Appointment
	if again.Client.Id != a.Client.Id || again.Client.Name != "Rui  Costa" || again.Contact.Name != "R. Costa" || again.Contact.Email != nil {
		t.Fatalf("booked %+v", again)
	}
	if got := s.text(t, `SELECT count(*)::text FROM client_artists`); got != "1" {
		t.Fatalf("%s assignments, want a matched client's left alone", got)
	}

	// A taken slot leaves no client behind.
	wantError(t, s.post(t, "", booking(s.other, on(13, 9), map[string]any{"contact": map[string]any{"name": "Eva", "instagram": "eva"}})),
		http.StatusConflict, "slot_taken")
	if got := s.text(t, `SELECT count(*)::text FROM clients`); got != "1" {
		t.Fatalf("%s clients after a refused booking, want 1", got)
	}
}

func TestCreateAppointmentRefuses(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	service, archived := s.service(t, nil), s.service(t, nil)
	want[serviceBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/services/"+archived.String()+"/archive", nil), http.StatusOK)
	who := func(change map[string]any) map[string]any {
		in := map[string]any{"name": "Rui", "phone": "+351912345678"}
		maps.Copy(in, change)
		return map[string]any{"clientId": nil, "contact": in}
	}
	const unprocessable, missing = http.StatusUnprocessableEntity, http.StatusNotFound
	for i, c := range []struct {
		name   string
		change map[string]any
		status int
		code   string // "" means accepted
	}{
		{"no service", map[string]any{"serviceName": nil}, unprocessable, "service_required"},
		{"blank service name", map[string]any{"serviceName": " "}, unprocessable, "invalid_name"},
		{"80 runes of service name", map[string]any{"serviceName": strings.Repeat("ã", 80)}, 0, ""},
		{"81 runes of service name", map[string]any{"serviceName": strings.Repeat("ã", 81)}, unprocessable, "invalid_name"},
		{"unknown service", map[string]any{"serviceId": uuid.New()}, missing, "service_not_found"},
		{"archived service", map[string]any{"serviceId": archived}, missing, "service_not_found"},
		{"unknown artist", map[string]any{"artistId": uuid.New()}, missing, "artist_not_found"},
		{"no artist", map[string]any{"artistId": nil}, missing, "artist_not_found"},
		{"an assistant", map[string]any{"artistId": s.assistant.id}, missing, "artist_not_found"},
		{"a guest", map[string]any{"artistId": s.guest.id}, missing, "artist_not_found"},
		{"unknown client", map[string]any{"clientId": uuid.New()}, missing, "client_not_found"},
		{"nobody", map[string]any{"clientId": nil}, unprocessable, "contact_required"},
		{"client and contact", map[string]any{"contact": map[string]any{"name": "Rui", "phone": "+351912345678"}}, unprocessable, "contact_required"},
		{"client and lead", map[string]any{"intakeId": uuid.New()}, unprocessable, "contact_required"},
		{"contact and lead", map[string]any{"clientId": nil, "contact": map[string]any{"name": "Rui", "phone": "+351912345678"}, "intakeId": uuid.New()}, unprocessable, "contact_required"},
		{"all three", map[string]any{"contact": map[string]any{"name": "Rui", "phone": "+351912345678"}, "intakeId": uuid.New()}, unprocessable, "contact_required"},
		{"no way to reach them", who(map[string]any{"phone": " "}), unprocessable, "contact_required"},
		{"blank contact name", who(map[string]any{"name": " "}), unprocessable, "invalid_contact_name"},
		{"81 runes of contact name", who(map[string]any{"name": strings.Repeat("ã", 81)}), unprocessable, "invalid_contact_name"},
		{"a phone of another country without its code", who(map[string]any{"phone": "612345678"}), unprocessable, "invalid_phone"},
		{"bad email", who(map[string]any{"email": "rui"}), unprocessable, "invalid_email"},
		{"bad handle", who(map[string]any{"instagram": "a b"}), unprocessable, "invalid_instagram"},
		{"no start", map[string]any{"startsAt": nil}, unprocessable, "invalid_time"},
		{"two years ago", map[string]any{"startsAt": testNow.AddDate(-2, 0, 0)}, 0, ""},
		{"longer ago", map[string]any{"startsAt": testNow.AddDate(-2, 0, 0).Add(-time.Second)}, unprocessable, "invalid_time"},
		{"in two years", map[string]any{"startsAt": testNow.AddDate(2, 0, 0)}, 0, ""},
		{"later", map[string]any{"startsAt": testNow.AddDate(2, 0, 0).Add(time.Second)}, unprocessable, "invalid_time"},
		{"no duration", map[string]any{"durationMinutes": nil}, unprocessable, "invalid_duration"},
		{"not a step of 15", map[string]any{"durationMinutes": 50}, unprocessable, "invalid_duration"},
		{"the longest", map[string]any{"durationMinutes": 720}, 0, ""},
		{"over it", map[string]any{"durationMinutes": 735}, unprocessable, "invalid_duration"},
		{"negative price", map[string]any{"priceCents": -1}, unprocessable, "invalid_price"},
		{"price over the limit", map[string]any{"priceCents": 1_000_001}, unprocessable, "invalid_price"},
		{"negative deposit", map[string]any{"depositCents": -1}, unprocessable, "invalid_deposit"},
		{"deposit over the price", map[string]any{"priceCents": 100, "depositCents": 101}, unprocessable, "invalid_deposit"},
		{"the service's deposit over the price", map[string]any{"serviceId": service, "priceCents": 100}, unprocessable, "invalid_deposit"},
		{"deposit over any price", map[string]any{"depositCents": 1_000_001}, unprocessable, "invalid_deposit"},
		{"501 runes of note", map[string]any{"internalNote": strings.Repeat("ã", 501)}, unprocessable, "invalid_note"},
	} {
		t.Run(c.name, func(t *testing.T) {
			change := map[string]any{"clientId": client}
			maps.Copy(change, c.change)
			rec := s.post(t, "", booking(s.artist, on(13, 9).AddDate(0, 0, i), change))
			if c.code != "" {
				wantError(t, rec, c.status, c.code)
				return
			}
			want[api.AppointmentSaved](t, rec, http.StatusCreated)
		})
	}
	if got := s.text(t, `SELECT count(*)::text FROM clients`); got != "1" {
		t.Fatalf("%s clients, want the refused bookings to make none", got)
	}
}

func TestSlotTaken(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	who := map[string]any{"clientId": client}
	s.seed(t, s.artist, client, "requested", on(13, 9))
	wantError(t, s.post(t, "", booking(s.artist, on(13, 9).Add(30*time.Minute), who)), http.StatusConflict, "slot_taken")
	id := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(13, 10), who)), http.StatusCreated).Appointment.Id
	path := "/" + id.String() + "/move"
	wantError(t, s.post(t, path, moveTo(on(13, 9), nil)), http.StatusConflict, "slot_taken")
	if row := s.row(t, id); !row.StartsAt.Equal(on(13, 10)) || row.Revision != 1 {
		t.Fatalf("a refused move stored %v at revision %d", row.StartsAt, row.Revision)
	}
	// Over its own old time, and over another artist's.
	want[api.AppointmentSaved](t, s.post(t, path, moveTo(on(13, 10).Add(30*time.Minute), nil)), http.StatusOK)
	got := want[api.AppointmentSaved](t, s.post(t, path, moveTo(on(13, 9), map[string]any{"artistId": s.other.id})), http.StatusOK)
	if got.Appointment.ArtistId != s.other.id || got.Appointment.Revision != 3 {
		t.Fatalf("moved %+v", got.Appointment)
	}
	for _, m := range []member{s.assistant, s.guest, s.bArtist, {id: uuid.New()}} {
		wantError(t, s.post(t, path, moveTo(on(13, 12), map[string]any{"artistId": m.id})), http.StatusNotFound, "artist_not_found")
	}
	wantError(t, s.post(t, path, map[string]any{"startsAt": on(13, 9)}), http.StatusUnprocessableEntity, "invalid_duration")
	wantError(t, s.post(t, path, map[string]any{"durationMinutes": 60}), http.StatusUnprocessableEntity, "invalid_time")
}

// A request that is moved holds its new slot for 48 hours, and never into the last two
// before it.
func TestMoveRequest(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	id := s.seed(t, s.artist, client, "requested", on(25, 9))
	path := "/" + id.String() + "/move"
	soon := testNow.Add(2*time.Hour + time.Minute)
	for _, c := range []struct{ start, expires time.Time }{
		{on(26, 9), testNow.Add(48 * time.Hour)},
		{on(13, 9), on(13, 7)},
		{soon, testNow.Add(time.Minute)},
	} {
		want[api.AppointmentSaved](t, s.post(t, path, moveTo(c.start, nil)), http.StatusOK)
		if row := s.row(t, id); !same(row.ExpiresAt, &c.expires) || row.Status != "requested" || !row.TimeSetAt.Equal(testNow) {
			t.Fatalf("moved to %v: %s until %v, want until %v", c.start, row.Status, row.ExpiresAt, c.expires)
		}
	}
	for _, start := range []time.Time{testNow.Add(2 * time.Hour), testNow.Add(-time.Hour)} {
		wantError(t, s.post(t, path, moveTo(start, nil)), http.StatusUnprocessableEntity, "invalid_time")
	}
	if row := s.row(t, id); !row.StartsAt.Equal(soon) || row.Revision != 4 {
		t.Fatalf("a refused move stored %v at revision %d", row.StartsAt, row.Revision)
	}
}

// A move to where the session is changes nothing: a double tap must not mail twice.
func TestMoveToTheSameTime(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	want[blockBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/busy-blocks", blockInput(s.artist, on(13, 9), on(13, 10), nil)), http.StatusCreated)
	for _, c := range []struct {
		status string
		start  time.Time
	}{
		{"confirmed", on(13, 9)},
		{"requested", testNow.Add(time.Hour)}, // too soon for a request that moves
	} {
		id := s.seed(t, s.artist, client, c.status, c.start)
		s.hold(t, `UPDATE appointments SET time_set_at = $2 WHERE id = $1`, id, testNow.Add(-time.Hour))()
		before, path := s.row(t, id), "/"+id.String()+"/move"
		for _, change := range []map[string]any{nil, {"artistId": s.artist.id}, {"startsAt": c.start.Add(time.Nanosecond)}} {
			got := want[api.AppointmentSaved](t, s.post(t, path, moveTo(c.start, change)), http.StatusOK)
			if got.Appointment.Id != id || !got.Appointment.StartsAt.Equal(c.start) || got.Appointment.Revision != 1 {
				t.Fatalf("%s: answered %+v", c.status, got.Appointment)
			}
			if over := slices.Equal(got.Warnings, []api.AppointmentWarning{"over_busy"}); over != (c.status == "confirmed") {
				t.Fatalf("%s: warnings %v", c.status, got.Warnings)
			}
			if after := s.row(t, id); after.Revision != 1 || !after.TimeSetAt.Equal(before.TimeSetAt) ||
				!after.UpdatedAt.Equal(before.UpdatedAt) || !same(after.ExpiresAt, before.ExpiresAt) {
				t.Fatalf("%s: stored %+v, want %+v", c.status, after, before)
			}
		}
	}

	// Another length or another artist is a move.
	id := s.seed(t, s.artist, client, "confirmed", on(14, 9))
	path := "/" + id.String() + "/move"
	longer := want[api.AppointmentSaved](t, s.post(t, path, moveTo(on(14, 9), map[string]any{"durationMinutes": 75})), http.StatusOK).Appointment
	other := want[api.AppointmentSaved](t, s.post(t, path, moveTo(on(14, 9), map[string]any{"durationMinutes": 75, "artistId": s.other.id})), http.StatusOK).Appointment
	if longer.Revision != 2 || other.Revision != 3 {
		t.Fatalf("revisions %d and %d, want 2 and 3", longer.Revision, other.Revision)
	}
}

func TestUpdateAppointment(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	id := s.seed(t, s.artist, client, "confirmed", on(11, 9))
	patch := func(body map[string]any) *httptest.ResponseRecorder {
		return s.call(t, s.artist, http.MethodPatch, appointments+"/"+id.String(), body)
	}
	change := func(body map[string]any) api.Appointment { return want[api.Appointment](t, patch(body), http.StatusOK) }

	a := change(map[string]any{"internalNote": " Ice ", "priceCents": 9000, "depositCents": 3000, "depositPaid": true})
	if a.InternalNote == nil || *a.InternalNote != "Ice" || *a.PriceCents != 9000 || a.DepositCents != 3000 || !a.DepositPaid || a.Revision != 1 {
		t.Fatalf("changed %+v", a)
	}
	// Paid once: saying so again keeps the first time.
	paid := testNow.Add(-24 * time.Hour)
	s.hold(t, `UPDATE appointments SET deposit_paid_at = $2 WHERE id = $1`, id, paid)()
	a = change(map[string]any{"depositPaid": true})
	if got := s.row(t, id).DepositPaidAt; !same(got, &paid) || *a.InternalNote != "Ice" || *a.PriceCents != 9000 || a.DepositCents != 3000 {
		t.Fatalf("paid at %v; a field left out changed: %+v", got, a)
	}
	if a = change(map[string]any{"depositPaid": false, "internalNote": " "}); a.DepositPaid || a.InternalNote != nil {
		t.Fatalf("changed %+v", a)
	}

	// A starting price stays one until a price is given.
	s.hold(t, `UPDATE appointments SET price_from = true WHERE id = $1`, id)()
	if a = change(map[string]any{"internalNote": "Ice", "depositCents": 2000}); !a.PriceFrom || *a.PriceCents != 9000 {
		t.Fatalf("with no price given %+v", a)
	}
	if a = change(map[string]any{"priceCents": 9000, "depositCents": 3000}); a.PriceFrom || *a.PriceCents != 9000 {
		t.Fatalf("with the price given %+v", a)
	}

	for code, body := range map[string]map[string]any{
		"invalid_price":   {"priceCents": 1_000_001},
		"invalid_deposit": {"priceCents": 2999}, // under the deposit it has
		"invalid_note":    {"internalNote": strings.Repeat("ã", 501)},
	} {
		wantError(t, patch(body), http.StatusUnprocessableEntity, code)
	}
	want[api.Appointment](t, s.post(t, "/"+id.String()+"/outcome", map[string]any{"outcome": "completed"}), http.StatusOK)
	if a = change(map[string]any{"priceCents": 10000}); *a.PriceCents != 10000 || a.Status != "completed" {
		t.Fatalf("after the session %+v", a)
	}
}

func TestWarningsDoNotBlock(t *testing.T) {
	s := newSite(t)
	who := map[string]any{"clientId": s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})}
	want[artistBody](t, s.call(t, s.owner, http.MethodPut, artistPath(s.artist), // Wednesday the 13th
		artistInput("Rui", rule{3, 540, 720}, rule{3, 720, 840}, rule{3, 960, 1080})), http.StatusOK)
	block := func(artist member, from, to time.Time) {
		want[blockBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/busy-blocks", blockInput(artist, from, to, nil)), http.StatusCreated)
	}
	block(s.artist, on(13, 17), on(13, 19))
	block(s.other, on(13, 9), on(13, 12)) // someone else's

	check := func(name string, rec *httptest.ResponseRecorder, status int, warnings ...api.AppointmentWarning) uuid.UUID {
		t.Helper()
		got := want[api.AppointmentSaved](t, rec, status)
		if !slices.Equal(got.Warnings, warnings) {
			t.Fatalf("%s: warnings %v, want %v", name, got.Warnings, warnings)
		}
		if over := slices.Contains(warnings, "over_busy"); got.Appointment.Conflict != over {
			t.Fatalf("%s: conflict %t, want %t", name, got.Appointment.Conflict, over)
		}
		return got.Appointment.Id
	}
	create := func(artist member, start time.Time) *httptest.ResponseRecorder {
		return s.post(t, "", booking(artist, start, who))
	}
	id := check("across two openings that touch", create(s.artist, on(13, 11).Add(30*time.Minute)), http.StatusCreated)
	check("over the end of one", create(s.artist, on(13, 13).Add(30*time.Minute)), http.StatusCreated, "outside_hours")
	check("a day with none", create(s.artist, on(14, 9)), http.StatusCreated, "outside_hours")
	check("inside, over time off", create(s.artist, on(13, 17)), http.StatusCreated, "over_busy")
	check("no hours at all", create(s.other, on(13, 20)), http.StatusCreated)
	path := "/" + id.String() + "/move"
	check("moved to both", s.post(t, path, moveTo(on(13, 18), nil)), http.StatusOK, "outside_hours", "over_busy")
	check("moved to another artist", s.post(t, path, moveTo(on(13, 12), map[string]any{"artistId": s.other.id})), http.StatusOK)
}

func TestAppointmentOtherStudio(t *testing.T) {
	s := newSite(t)
	theirClient := s.client(t, s.b.ID, sqlc.CreateClientWithIDParams{})
	theirs := s.seed(t, s.bArtist, theirClient, "confirmed", on(11, 9))
	theirService := want[serviceBody](t, s.call(t, s.bOwner, http.MethodPost, "/agenda/services", serviceInput(nil)), http.StatusCreated).ID
	ours := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})

	for _, id := range []uuid.UUID{theirs, uuid.New()} {
		path := "/" + id.String()
		for name, rec := range map[string]*httptest.ResponseRecorder{
			"get":     s.call(t, s.owner, http.MethodGet, appointments+path, nil),
			"update":  s.call(t, s.owner, http.MethodPatch, appointments+path, map[string]any{"internalNote": "x"}),
			"move":    s.post(t, path+"/move", moveTo(on(13, 9), nil)),
			"cancel":  s.post(t, path+"/cancel", nil),
			"outcome": s.post(t, path+"/outcome", map[string]any{"outcome": "completed"}),
		} {
			t.Run(name, func(t *testing.T) { wantError(t, rec, http.StatusNotFound, "appointment_not_found") })
		}
	}
	for code, change := range map[string]map[string]any{
		"client_not_found":  {"clientId": theirClient},
		"service_not_found": {"clientId": ours, "serviceId": theirService},
		"artist_not_found":  {"clientId": ours, "artistId": s.bArtist.id},
	} {
		wantError(t, s.post(t, "", booking(s.artist, on(13, 9), change)), http.StatusNotFound, code)
	}
	got := want[api.Appointment](t, s.call(t, s.bOwner, http.MethodGet, appointments+"/"+theirs.String(), nil), http.StatusOK)
	if got.Status != "confirmed" || got.Revision != 1 || got.InternalNote != nil {
		t.Fatalf("theirs is now %+v", got)
	}
}

func TestAppointmentWhatsApp(t *testing.T) {
	s := newSite(t) // the studio writes in English
	phone, pt := "+351912345678", "pt-PT"
	link := func(id uuid.UUID) string {
		t.Helper()
		a := want[api.Appointment](t, s.call(t, s.artist, http.MethodGet, appointments+"/"+id.String(), nil), http.StatusOK)
		if a.WhatsappUrl == nil {
			return ""
		}
		return *a.WhatsappUrl
	}
	const chat = "https://wa.me/351912345678?text="
	for i, c := range []struct {
		client sqlc.CreateClientWithIDParams
		want   string
	}{
		{sqlc.CreateClientWithIDParams{Name: "João Silva", PhoneE164: &phone, Locale: &pt}, chat + "Ol%C3%A1%20Jo%C3%A3o%21"},
		{sqlc.CreateClientWithIDParams{Name: "Ana Segredo", PhoneE164: &phone}, chat + "Hi%20Ana%21"},
		{sqlc.CreateClientWithIDParams{Name: "evil.example", PhoneE164: &phone}, chat + "Hi%21"},
		{sqlc.CreateClientWithIDParams{Name: "Ana Segredo"}, ""},
	} {
		if got := link(s.seed(t, s.artist, s.client(t, s.a.ID, c.client), "confirmed", on(13+i, 9))); got != c.want {
			t.Errorf("%s: %q, want %q", c.client.Name, got, c.want)
		}
	}
	// The client has no phone, but the contact they were booked with has, and is greeted by the
	// name they gave with it.
	email := "eva@example.pt"
	s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Eva Dias", Email: &email})
	booked := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(20, 9), map[string]any{
		"contact": map[string]any{"name": "Evinha", "email": email, "phone": phone},
	})), http.StatusCreated).Appointment
	if got := link(booked.Id); got != chat+"Hi%20Evinha%21" {
		t.Errorf("a contact's phone: %q", got)
	}
}

func TestListAgenda(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	get := func(from, to time.Time, artist string) *httptest.ResponseRecorder {
		path := "/agenda?from=" + from.Format("2006-01-02T15:04:05Z") + "&to=" + to.Format("2006-01-02T15:04:05Z")
		if artist != "" {
			path += "&artistId=" + artist
		}
		return s.call(t, s.assistant, http.MethodGet, path, nil)
	}
	ids := func(list []api.Appointment) []uuid.UUID {
		out := []uuid.UUID{}
		for i := range list {
			out = append(out, list[i].Id)
		}
		return out
	}
	expect := func(name string, got, wanted []uuid.UUID) {
		t.Helper()
		if !slices.Equal(got, wanted) {
			t.Fatalf("%s = %v, want %v", name, got, wanted)
		}
	}

	empty := want[api.Agenda](t, get(on(13, 0), on(14, 0), ""), http.StatusOK)
	if empty.TimeZone != "Europe/Lisbon" || len(empty.Artists) != 3 || empty.Appointments == nil || empty.Busy == nil || empty.NeedsOutcome == nil ||
		len(empty.Appointments)+len(empty.Busy)+len(empty.NeedsOutcome) != 0 {
		t.Fatalf("empty agenda %+v", empty)
	}

	// The day of the 13th, 08:00 to 18:00.
	s.seed(t, s.artist, client, "confirmed", on(13, 7))  // ends as it starts
	s.seed(t, s.artist, client, "confirmed", on(13, 18)) // starts as it ends
	early := s.seed(t, s.artist, client, "requested", on(13, 7).Add(time.Hour+time.Minute))
	late := s.seed(t, s.artist, client, "confirmed", on(13, 17).Add(-time.Minute))
	theirs := s.seed(t, s.other, client, "confirmed", on(13, 12))
	done := s.seed(t, s.artist, client, "completed", on(13, 10))
	missed := s.seed(t, s.artist, client, "no_show", on(13, 11))
	for _, status := range []string{"cancelled", "declined", "expired"} {
		s.seed(t, s.artist, client, status, on(13, 14))
	}
	s.seed(t, s.bArtist, s.client(t, s.b.ID, sqlc.CreateClientWithIDParams{}), "confirmed", on(13, 12))
	// Over, with nothing said about them. Today's is still running at noon.
	older := s.seed(t, s.other, client, "confirmed", on(2, 9))
	newer := s.seed(t, s.artist, client, "confirmed", on(12, 11)) // ends at noon
	s.seed(t, s.artist, client, "confirmed", on(12, 12))

	block := func(artist member, from, to time.Time) uuid.UUID {
		return want[blockBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/busy-blocks", blockInput(artist, from, to, nil)), http.StatusCreated).ID
	}
	mine := block(s.artist, on(13, 10), on(13, 12)) // over the two that are over
	other := block(s.other, on(13, 12), on(13, 20))
	block(s.other, on(2, 9), on(2, 10))

	day := want[api.Agenda](t, get(on(13, 8), on(13, 18), ""), http.StatusOK)
	expect("appointments", ids(day.Appointments), []uuid.UUID{early, done, missed, theirs, late})
	expect("needsOutcome", ids(day.NeedsOutcome), []uuid.UUID{older, newer})
	if len(day.Busy) != 2 || day.Busy[0].Id != mine || day.Busy[1].Id != other {
		t.Fatalf("busy %+v", day.Busy)
	}
	for _, a := range slices.Concat(day.Appointments, day.NeedsOutcome) {
		if wanted := a.Id == theirs || a.Id == older; a.Conflict != wanted {
			t.Errorf("conflict %t for the %s session at %v", a.Conflict, a.Status, a.StartsAt)
		}
		if a.WhatsappUrl != nil {
			t.Error("a list carries whatsappUrl")
		}
	}

	one := want[api.Agenda](t, get(on(13, 8), on(13, 18), s.other.id.String()), http.StatusOK)
	expect("one artist's appointments", ids(one.Appointments), []uuid.UUID{theirs})
	expect("one artist's needsOutcome", ids(one.NeedsOutcome), []uuid.UUID{older})
	if len(one.Busy) != 1 || one.Busy[0].Id != other || len(one.Artists) != 3 {
		t.Fatalf("one artist's agenda %+v", one)
	}
	for _, id := range []uuid.UUID{uuid.New(), s.bArtist.id, s.assistant.id} {
		wantError(t, get(on(13, 8), on(13, 18), id.String()), http.StatusNotFound, "artist_not_found")
	}
}

func TestListAgendaRange(t *testing.T) {
	s := newSite(t)
	get := func(from, to time.Time) *httptest.ResponseRecorder {
		return s.call(t, s.owner, http.MethodGet, "/agenda?from="+from.Format("2006-01-02T15:04:05Z")+"&to="+to.Format("2006-01-02T15:04:05Z"), nil)
	}
	const day = 24 * time.Hour
	october := time.Date(2027, 10, 3, 23, 0, 0, 0, time.UTC) // midnight in Lisbon, in summer time
	for _, c := range []struct {
		name     string
		from, to time.Time
		ok       bool
	}{
		{"a second", on(13, 0), on(13, 0).Add(time.Second), true},
		{"empty", on(13, 0), on(13, 0), false},
		{"backwards", on(14, 0), on(13, 0), false},
		{"42 days", on(13, 0), on(13, 0).Add(42 * day), true},
		{"over 42 days", on(13, 0), on(13, 0).Add(42*day + time.Second), false},
		{"six local weeks with the end of summer time", october, october.Add(42*day + time.Hour), true},
		{"over them", october, october.Add(42*day + time.Hour + time.Second), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := get(c.from, c.to)
			if !c.ok {
				wantError(t, rec, http.StatusUnprocessableEntity, "invalid_range")
				return
			}
			want[api.Agenda](t, rec, http.StatusOK)
		})
	}
	wantError(t, s.call(t, s.owner, http.MethodGet, "/agenda", nil), http.StatusBadRequest, "invalid_request")
}

// At most 50 sessions wait for an outcome in one answer, the oldest.
func TestNeedsOutcomeLimit(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	for i := range 51 {
		s.seed(t, s.artist, client, "confirmed", on(11, 9).AddDate(0, 0, -i))
	}
	got := want[api.Agenda](t, s.call(t, s.owner, http.MethodGet, "/agenda?from=2027-01-13T00:00:00Z&to=2027-01-14T00:00:00Z", nil), http.StatusOK).NeedsOutcome
	if len(got) != 50 || !got[0].StartsAt.Equal(on(11, 9).AddDate(0, 0, -50)) || !got[49].StartsAt.Equal(on(11, 9).AddDate(0, 0, -1)) {
		t.Fatalf("%d sessions", len(got))
	}
}

// Two bookings at once for one new email, with two artists: nothing but the email keeps
// them apart, and both get the one client.
func TestCreateForOneNewEmailAtOnce(t *testing.T) {
	s := newSite(t)
	service, email := "Tattoo", "rui@example.pt"
	for round := range 10 {
		address := fmt.Sprintf("%d-%s", round, email)
		create := func(artist member) func() error {
			return func() error {
				_, err := s.svc.CreateAppointment(context.Background(), s.owner.as("owner"), agenda.AppointmentInput{
					ArtistID: artist.id, ServiceName: &service, StartsAt: on(13+round, 10), DurationMinutes: 60,
					Contact: &agenda.Contact{Name: "Rui", Email: &address},
				})
				return err
			}
		}
		errs, _ := together(create(s.artist), create(s.other))
		if err := errors.Join(errs...); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if n := s.text(t, `SELECT count(*) || ' ' || count(DISTINCT client_id) FROM appointments WHERE email = $1`, address); n != "2 1" {
			t.Fatalf("round %d: sessions and clients %q, want 2 and 1", round, n)
		}
	}
}

// A guest with no access: what is for members or staff is refused, a session is not there.
func TestAppointmentsAreForStaff(t *testing.T) {
	s := newSite(t)
	id := s.seed(t, s.artist, s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{}), "confirmed", on(11, 9))
	path := appointments + "/" + id.String()
	for _, c := range []struct {
		method, path string
		body         any
		status       int
		code         string
	}{
		{http.MethodGet, "/agenda?from=2027-01-13T00:00:00Z&to=2027-01-14T00:00:00Z", nil, http.StatusForbidden, "guest_spot_inactive"},
		{http.MethodPost, appointments, booking(s.artist, on(13, 9), nil), http.StatusForbidden, "guest_spot_inactive"},
		{http.MethodPatch, path, map[string]any{"internalNote": "x"}, http.StatusForbidden, "guest_spot_inactive"},
		{http.MethodGet, path, nil, http.StatusNotFound, "appointment_not_found"},
		{http.MethodPost, path + "/move", moveTo(on(13, 9), nil), http.StatusNotFound, "appointment_not_found"},
		{http.MethodPost, path + "/cancel", nil, http.StatusNotFound, "appointment_not_found"},
		{http.MethodPost, path + "/outcome", map[string]any{"outcome": "completed"}, http.StatusNotFound, "appointment_not_found"},
	} {
		wantError(t, s.call(t, s.guest, c.method, c.path, c.body), c.status, c.code)
	}
	if row := s.row(t, id); row.Status != "confirmed" || row.Revision != 1 || row.InternalNote != nil {
		t.Fatalf("a guest changed the session: %+v", row)
	}
}

// What no check names must still not reach the database as an error of its own.
func TestCreateAppointmentOddInput(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	who := func(field, v string) map[string]any {
		in := map[string]any{"name": "Rui", "phone": "+351912345678"}
		in[field] = v
		return map[string]any{"contact": in}
	}
	for i, c := range []struct {
		name   string
		change map[string]any
	}{
		{"a very long email", who("email", strings.Repeat("a", 9000)+"@example.pt")},
		{"an email that lowers oddly", who("email", "İ@example.pt")},
		{"a very long handle", who("instagram", strings.Repeat("a", 31))},
		{"a very long phone", who("phone", "+"+strings.Repeat("1", 40))},
		{"a NUL in the contact name", who("name", "R\x00ui")},
		{"a NUL in the email", who("email", "r\x00ui@example.pt")},
		{"a NUL in the service name", map[string]any{"clientId": client, "serviceName": "T\x00"}},
		{"a NUL in the note", map[string]any{"clientId": client, "internalNote": "T\x00"}},
	} {
		rec := s.post(t, "", booking(s.artist, on(13, 9).AddDate(0, 0, i), c.change))
		if rec.Code != http.StatusCreated && rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body)
		}
	}
}
