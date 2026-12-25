package agenda_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/platform/jobs/jobstest"
)

// stale stores a request for an hour with artist that expires at expires, straight to the
// database.
func (s site) stale(t *testing.T, artist member, start, expires time.Time) uuid.UUID {
	t.Helper()
	name, phone := "Old", "+351911111111"
	var id uuid.UUID
	s.system(t, s.a.ID, func(ctx context.Context, q *sqlc.Queries) error {
		row, err := q.CreateAppointment(ctx, sqlc.CreateAppointmentParams{
			TenantID: s.a.ID, ArtistUserID: artist.id, ServiceName: "Flash", StartsAt: start, EndsAt: start.Add(time.Hour),
			Status: "requested", ExpiresAt: &expires, TimeSetAt: testNow, Name: &name, PhoneE164: &phone,
		})
		id = row.ID
		return err
	})
	return id
}

func (s site) isExpired(t *testing.T, id uuid.UUID) {
	t.Helper()
	if row := s.row(t, id); row.Status != "expired" || row.ExpiresAt != nil || row.Revision != 2 {
		t.Errorf("the old request is %s until %v at revision %d, want expired at 2", row.Status, row.ExpiresAt, row.Revision)
	}
}

// Every write of a session marks the studio's old requests expired first, so none of them
// keeps a time from it or is changed as if it were open.
func TestSlotWritesExpireOldRequests(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	who := map[string]any{"clientId": client}
	elsewhere := s.stale(t, s.other, on(25, 10), testNow) // another artist's
	waiting := s.stale(t, s.other, on(26, 10), testNow.Add(time.Second))

	old := s.stale(t, s.artist, on(14, 10), testNow)
	s.booked(t, "", s.asked(flash, on(14, 10), nil))
	s.isExpired(t, old)
	s.isExpired(t, elsewhere)

	old = s.stale(t, s.artist, on(15, 10), testNow)
	id := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(15, 10), who)), http.StatusCreated).Appointment.Id
	s.isExpired(t, old)

	old = s.stale(t, s.other, on(16, 10), testNow)
	want[api.AppointmentSaved](t, s.post(t, "/"+id.String()+"/move", moveTo(on(16, 10), map[string]any{"artistId": s.other.id})), http.StatusOK)
	s.isExpired(t, old)

	// The old request itself is over for staff too.
	for path, body := range map[string]any{"/cancel": nil, "/move": moveTo(on(20, 10), nil)} {
		old = s.stale(t, s.artist, on(18, 10), testNow)
		wantError(t, s.post(t, "/"+old.String()+path, body), http.StatusConflict, "invalid_transition")
		s.isExpired(t, old)
	}
	if row := s.row(t, waiting); row.Status != "requested" || row.Revision != 1 {
		t.Errorf("a request with a second to go is %s at revision %d", row.Status, row.Revision)
	}

	// Another studio's are its own.
	theirs := s.seed(t, s.bArtist, s.client(t, s.b.ID, sqlc.CreateClientWithIDParams{}), "requested", on(14, 10))
	s.offset.Store(int64(time.Hour))
	s.booked(t, "", s.asked(flash, on(18, 14), nil))
	s.system(t, s.b.ID, func(ctx context.Context, q *sqlc.Queries) error {
		row, err := q.GetAppointment(ctx, theirs)
		if row.Status != "requested" {
			t.Errorf("beta's request is %s", row.Status)
		}
		return err
	})
}

// Staff see a request as over the moment its time to be answered ends, as the client's link
// does, although nothing has marked it yet, and reading writes nothing (ruling R48).
func TestOldRequestReadsAsExpired(t *testing.T) {
	s := newSite(t)
	old := s.stale(t, s.artist, on(14, 10), testNow)
	open := s.stale(t, s.artist, on(15, 10), testNow.Add(time.Second))
	for _, start := range []time.Time{on(14, 10), on(15, 10)} {
		want[any](t, s.call(t, s.owner, http.MethodPost, "/agenda/busy-blocks", blockInput(s.artist, start, start.Add(time.Hour), nil)), http.StatusCreated)
	}
	check := func(where string, a api.Appointment) {
		t.Helper()
		switch a.Id {
		case old:
			if a.Status != "expired" || a.ExpiresAt != nil || a.Conflict {
				t.Errorf("%s: the old request is %s until %v, conflict %t; want expired, with no end and no conflict", where, a.Status, a.ExpiresAt, a.Conflict)
			}
		case open:
			if a.Status != "requested" || a.ExpiresAt == nil || !a.Conflict {
				t.Errorf("%s: a request with a second to go is %s until %v, conflict %t", where, a.Status, a.ExpiresAt, a.Conflict)
			}
		}
	}
	for _, id := range []uuid.UUID{old, open} {
		check("getAppointment", want[api.Appointment](t, s.call(t, s.assistant, http.MethodGet, "/agenda/appointments/"+id.String(), nil), http.StatusOK))
	}
	week := want[api.Agenda](t, s.call(t, s.assistant, http.MethodGet, "/agenda?from=2027-01-11T00:00:00Z&to=2027-01-18T00:00:00Z", nil), http.StatusOK)
	if len(week.Appointments) != 2 || len(week.Requests) != 1 {
		t.Fatalf("the week has %d sessions and %d requests, want 2 and 1", len(week.Appointments), len(week.Requests))
	}
	for i := range week.Appointments {
		check("listAgenda", week.Appointments[i])
	}
	if row := s.row(t, old); row.Status != "requested" || row.ExpiresAt == nil || row.Revision != 1 {
		t.Errorf("reading made it %s until %v at revision %d", row.Status, row.ExpiresAt, row.Revision)
	}
}

// Opening a message marks the old requests first, so what staff send says what is stored.
func TestMessageExpiresOldRequests(t *testing.T) {
	s := newSite(t)
	old := s.stale(t, s.artist, on(14, 10), testNow)
	if msg := s.message(t, old, "expired"); msg.Text == "" {
		t.Errorf("message %+v", msg)
	}
	s.isExpired(t, old)
}

// Marking old requests expired takes their artists' agendas before their rows, as every other
// write does, and is done with them before the write that caused it takes its own.
func TestExpireTakesTheAgendaFirst(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	old := s.stale(t, s.other, on(14, 10), testNow)
	agendaOf := func(m member) func() {
		return s.hold(t, `SELECT pg_advisory_xact_lock(hashtextextended('agenda.artist:' || $1::text || ':' || $2::text, 0))`,
			s.a.ID.String(), m.id.String())
	}
	releaseOther, releaseOwn := agendaOf(s.other), agendaOf(s.artist)
	body := s.asked(flash, on(14, 10), nil)
	rec := later(func() *httptest.ResponseRecorder { return s.ask(t, "", body) })
	s.blocked(t, 1)
	if row := s.row(t, old); row.Status != "requested" {
		t.Fatalf("the old request is %s with its artist's agenda taken", row.Status)
	}
	// Its row is free while the write waits for that agenda.
	s.hold(t, `SELECT 1 FROM appointments WHERE id = $1 FOR UPDATE NOWAIT`, old)()
	releaseOther()
	// While it waits for its own artist's, the other is changed by whoever likes.
	deadline := time.Now().Add(20 * time.Second)
	for s.row(t, old).Status != "expired" {
		if time.Now().After(deadline) {
			t.Fatal("the old request is not expired while the write waits")
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.blocked(t, 1)
	agendaOf(s.other)()
	releaseOwn()
	want[api.BookingRequested](t, answer(t, rec), http.StatusCreated)
}

// A request whose time to be answered ends while a change of it waits for its artist's agenda
// is over for that change too, whoever makes it.
func TestExpiresWhileAChangeWaits(t *testing.T) {
	s := newSite(t)
	for i, c := range []struct {
		name   string
		change func(t *testing.T, id uuid.UUID, raw string) *httptest.ResponseRecorder
	}{
		{"the client cancels", func(t *testing.T, _ uuid.UUID, raw string) *httptest.ResponseRecorder { return s.callOff(t, raw) }},
		{"staff move it", func(t *testing.T, id uuid.UUID, _ string) *httptest.ResponseRecorder {
			return s.post(t, "/"+id.String()+"/move", moveTo(on(21, 10), nil))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s.offset.Store(0)
			id := s.stale(t, s.artist, on(20, 10+i), testNow.Add(time.Minute))
			raw := s.link(t, id)
			release := s.hold(t, `SELECT pg_advisory_xact_lock(hashtextextended('agenda.artist:' || $1::text || ':' || $2::text, 0))`,
				s.a.ID.String(), s.artist.id.String())
			rec := later(func() *httptest.ResponseRecorder { return c.change(t, id, raw) })
			s.blocked(t, 1)
			s.offset.Store(int64(time.Minute))
			release()
			wantError(t, answer(t, rec), http.StatusConflict, "invalid_transition")
			s.isExpired(t, id)
		})
	}
}

// A request that no write can change is tried once more, not for ever. Here nothing may change
// any session: an answer to one still open finds none, and one past its expiry, which cannot be
// marked so, takes no answer.
func TestChangeGivesUp(t *testing.T) {
	s := newSite(t)
	open := s.stale(t, s.artist, on(20, 10), testNow.Add(time.Minute))
	old := s.stale(t, s.artist, on(20, 12), testNow)
	if _, err := s.d.Owner.Exec(t.Context(), `
		CREATE FUNCTION no_change() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RETURN NULL; END';
		CREATE TRIGGER no_change BEFORE UPDATE ON appointments FOR EACH ROW EXECUTE FUNCTION no_change()`); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(ctx context.Context, id uuid.UUID) error{
		"confirm": func(ctx context.Context, id uuid.UUID) error {
			_, err := s.svc.ConfirmBooking(ctx, s.owner.as("owner"), id)
			return err
		},
		"decline": func(ctx context.Context, id uuid.UUID) error {
			_, err := s.svc.DeclineBooking(ctx, s.owner.as("owner"), id, nil)
			return err
		},
	} {
		for id, want := range map[uuid.UUID]error{open: agenda.ErrAppointmentNotFound, old: agenda.ErrInvalidTransition} {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			if err := change(ctx, id); !errors.Is(err, want) {
				t.Errorf("%s: %v, want %v", name, err, want)
			}
			cancel()
		}
	}
}

// Writes for two artists at once, while old requests of one of them expire under them. Two of
// the writes have a clock a minute behind, as one that began just before the expiry has: they
// take agendas while another write is expiring the requests on them. None may end in a
// deadlock, which Postgres would break by failing one of the two.
func TestExpireRace(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	want[artistBody](t, s.call(t, s.other, http.MethodPut, artistPath(s.other), artistInput("Ana", everyDay()...)), http.StatusOK)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	behind := agenda.NewService(jobstest.Runner(t, s.d.Runtime), func() time.Time { return testNow.Add(-time.Minute) }, nil, nil, nil, nil, nil, agenda.Config{})
	s.align(t)
	ctx, service := context.Background(), "Tattoo"
	for round := range 20 {
		at := func(hour int) time.Time { return on(14, hour).AddDate(0, 0, round) }
		request := func(m member, hour int) func() error {
			phone, bucket := fmt.Sprintf("+35193%07d", callers.Add(1)), address()
			return func() error {
				_, err := s.svc.RequestBooking(ctx, s.a.ID, bucket, "", agenda.BookingRequest{
					ServiceID: flash, ArtistID: m.id, StartsAt: at(hour), Contact: agenda.Contact{Name: "Eva", Phone: &phone}, Locale: "en",
				})
				return err
			}
		}
		create := func(svc *agenda.Service, m member, hour int) func() error {
			return func() error {
				_, err := svc.CreateAppointment(ctx, s.owner.as("owner"), agenda.AppointmentInput{
					ArtistID: m.id, ServiceName: &service, StartsAt: at(hour), DurationMinutes: 60, ClientID: &client,
				})
				return err
			}
		}
		// Each has the old requests in turn: a move takes the two agendas in id order.
		free, busy := s.artist, s.other
		if round%2 == 1 {
			free, busy = busy, free
		}
		moved := s.seed(t, free, client, "confirmed", at(16))
		var old []uuid.UUID
		for _, hour := range []int{10, 12, 14} {
			old = append(old, s.stale(t, busy, at(hour), testNow.Add(-30*time.Second)))
		}
		errs, _ := together(
			request(free, 10), request(busy, 10), create(s.svc, free, 12),
			create(behind, busy, 12),
			func() error {
				_, err := behind.MoveAppointment(ctx, s.owner.as("owner"), moved, agenda.MoveInput{StartsAt: at(14), DurationMinutes: 60, ArtistID: &busy.id})
				return err
			},
		)
		for i, err := range errs {
			// To the clock that is behind, the old request may still hold its time.
			if err != nil && (i < 3 || !errors.Is(err, agenda.ErrSlotTaken)) {
				t.Fatalf("round %d, write %d: %v", round, i, err)
			}
		}
		for _, id := range old {
			s.isExpired(t, id)
		}
		s.clear(t)
	}
}
