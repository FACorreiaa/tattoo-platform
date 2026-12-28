package agenda_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
)

// syncs is a calendar that notes the sessions it is told of, or fails.
type syncs struct {
	got []uuid.UUID
	err error
}

func (c *syncs) EnqueueIn(ctx context.Context, q *sqlc.Queries, _ rls.Enqueuer, tenantID, id uuid.UUID) error {
	if _, err := q.GetTenantSlug(ctx, tenantID); err != nil {
		return err
	}
	c.got = append(c.got, id)
	return c.err
}

// Every exported method either tells the calendar of the session it changes, once, or is named
// here as one that leaves confirmed sessions alone. A new one fails this until it is in a list.
func TestEveryWriteSyncs(t *testing.T) {
	s := newSite(t)
	ctx := context.Background()
	calendar := &syncs{}
	runner, clock := jobstest.Runner(t, s.d.Runtime), func() time.Time { return testNow }
	svc := agenda.NewService(runner, clock, vip.NewService(runner, clock), nil, s.visitors, calendar, mailer.NewOutbox(), agenda.Config{PublicBaseURL: "http://app.test"})
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	staff, day, past := s.assistant.as("assistant"), 13, 1
	next := func(status string) uuid.UUID { // a session to come, on a day of its own
		day++
		return s.seed(t, s.artist, client, status, on(day, 9))
	}
	over := func(status string) uuid.UUID { // one that is over
		past++
		return s.seed(t, s.artist, client, status, on(past, 9))
	}
	link := func(id uuid.UUID) (raw string) {
		s.system(t, s.a.ID, func(ctx context.Context, q *sqlc.Queries) error {
			var err error
			raw, _, err = svc.MintLinkIn(ctx, q, s.a.ID, id)
			return err
		})
		return raw
	}
	move := func(id uuid.UUID, in agenda.MoveInput) error {
		in.DurationMinutes, in.Quiet = 60, true
		_, err := svc.MoveAppointment(ctx, staff, id, in)
		return err
	}
	outcome := func(id uuid.UUID, to string) error {
		_, err := svc.SetOutcome(ctx, staff, id, to, nil)
		return err
	}

	covered := map[string]bool{}
	for _, c := range []struct {
		method, name string
		tells        bool
		do           func() (uuid.UUID, error)
	}{
		{"CreateAppointment", "", true, func() (uuid.UUID, error) {
			name := "Tattoo"
			out, err := svc.CreateAppointment(ctx, staff, agenda.AppointmentInput{
				ArtistID: s.artist.id, ServiceName: &name, StartsAt: on(30, 9), DurationMinutes: 60, ClientID: &client, Quiet: true,
			})
			return out.Appointment.ID, err
		}},
		{"MoveAppointment", "in time", true, func() (uuid.UUID, error) {
			id := next("confirmed")
			return id, move(id, agenda.MoveInput{StartsAt: on(day, 14)})
		}},
		{"MoveAppointment", "to another artist", true, func() (uuid.UUID, error) {
			id := next("confirmed")
			return id, move(id, agenda.MoveInput{StartsAt: on(day, 9), ArtistID: &s.other.id})
		}},
		{"MoveAppointment", "nowhere", false, func() (uuid.UUID, error) {
			id := next("confirmed")
			return id, move(id, agenda.MoveInput{StartsAt: on(day, 9)})
		}},
		{"MoveAppointment", "of a request", false, func() (uuid.UUID, error) {
			id := next("requested")
			return id, move(id, agenda.MoveInput{StartsAt: on(day, 14)})
		}},
		{"CancelAppointment", "", true, func() (uuid.UUID, error) {
			id := next("confirmed")
			_, err := svc.CancelAppointment(ctx, staff, id, true)
			return id, err
		}},
		{"CancelAppointment", "of a request", false, func() (uuid.UUID, error) {
			id := next("requested")
			_, err := svc.CancelAppointment(ctx, staff, id, true)
			return id, err
		}},
		{"CancelByLink", "", true, func() (uuid.UUID, error) {
			id := next("confirmed")
			_, err := svc.CancelByLink(ctx, s.a.ID, link(id))
			return id, err
		}},
		{"SetOutcome", "completed", true, func() (uuid.UUID, error) {
			id := over("confirmed")
			return id, outcome(id, "completed")
		}},
		{"SetOutcome", "corrected", false, func() (uuid.UUID, error) {
			id := over("no_show")
			return id, outcome(id, "completed")
		}},
		{"ConfirmBooking", "", true, func() (uuid.UUID, error) {
			id := next("requested")
			_, err := svc.ConfirmBooking(ctx, staff, id)
			return id, err
		}},
		{"DeclineBooking", "", false, func() (uuid.UUID, error) {
			id := next("requested")
			_, err := svc.DeclineBooking(ctx, staff, id, nil)
			return id, err
		}},
		{"UpdateAppointment", "", false, func() (uuid.UUID, error) {
			id, note := next("confirmed"), "sou diabética"
			_, err := svc.UpdateAppointment(ctx, staff, id, agenda.AppointmentUpdate{InternalNote: &note})
			return id, err
		}},
		{"SubmitForm", "", false, func() (uuid.UUID, error) {
			id, none := next("confirmed"), 0
			_, err := svc.SubmitForm(ctx, s.a.ID, link(id), agenda.FormInput{Adult: true, PolicyVersion: &none})
			return id, err
		}},
	} {
		t.Run(c.method+" "+c.name, func(t *testing.T) {
			covered[c.method] = true
			calendar.got = nil
			id, err := c.do()
			if err != nil {
				t.Fatal(err)
			}
			var want []uuid.UUID
			if c.tells {
				want = []uuid.UUID{id}
			}
			if !slices.Equal(calendar.got, want) {
				t.Errorf("the calendar was told of %v, want %v", calendar.got, want)
			}
		})
	}

	// These change no session, or only requests.
	for _, name := range []string{
		"AddWorkers", "Agenda", "Appointment", "AppointmentForm", "ArchiveService", "Artists", "CreateBusyBlock", "CreateService", "DeleteBusyBlock",
		"ListServices", "MarkReminder", "MintLinkIn", "OpenMessage", "OpenReminder", "Policies", "PublicAppointment", "PublicBooking", "PublicForm",
		"PublicSlots", "PutArtist", "PutPolicies", "ReminderQueue", "RequestBooking", "Settings", "UpdateService", "UpdateSettings",
	} {
		covered[name] = true
	}
	for m := range reflect.TypeFor[*agenda.Service]().Methods() {
		if !covered[m.Name] {
			t.Errorf("%s is in no list: does it tell the calendar?", m.Name)
		}
	}
}

// The job is queued in the transaction of the change: one does not happen without the other.
func TestSyncIsPartOfTheChange(t *testing.T) {
	s := newSite(t)
	ctx, broken := context.Background(), errors.New("no queue")
	svc := agenda.NewService(jobstest.Runner(t, s.d.Runtime), func() time.Time { return testNow }, nil, nil, nil, &syncs{err: broken}, nil, agenda.Config{})
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	id := s.seed(t, s.artist, client, "confirmed", on(20, 9))
	if _, err := svc.CancelAppointment(ctx, s.assistant.as("assistant"), id, true); !errors.Is(err, broken) {
		t.Fatalf("err = %v, want the queue's", err)
	}
	if row := s.row(t, id); row.Status != "confirmed" {
		t.Errorf("status = %q: the session was cancelled and its event stays", row.Status)
	}
	name := "Tattoo"
	if _, err := svc.CreateAppointment(ctx, s.assistant.as("assistant"), agenda.AppointmentInput{
		ArtistID: s.artist.id, ServiceName: &name, StartsAt: on(21, 9), DurationMinutes: 60, ClientID: &client, Quiet: true,
	}); !errors.Is(err, broken) {
		t.Fatalf("err = %v, want the queue's", err)
	}
	if n := s.text(t, `SELECT count(*)::text FROM appointments`); n != "1" {
		t.Errorf("%s sessions, want the first alone", n)
	}
}
