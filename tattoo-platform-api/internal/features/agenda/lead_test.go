package agenda_test

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
)

const (
	leadPhone  = "+351912345678"
	leadEmail  = "mariana@example.pt"
	leadHandle = "mariana.tattoo"
)

// lead stores a lead of studio tenant in status. One of no client gets a name, and a phone
// when it has no handle.
func (s site) lead(t *testing.T, tenant uuid.UUID, status string, in sqlc.CreateIntakeParams) uuid.UUID {
	t.Helper()
	in.TenantID = tenant
	name, phone := "Mariana Segredo", leadPhone
	if in.ClientID == nil {
		in.Name = &name
		if in.PhoneE164 == nil && in.InstagramHandle == nil {
			in.PhoneE164 = &phone
		}
	}
	in.Locale, in.Mode, in.Idea, in.View, in.Zone, in.Side = "es", "form", "A fern", "front", "forearm", "left"
	in.WidthCm = pgtype.Numeric{Int: big.NewInt(10), Valid: true}
	var id uuid.UUID
	s.system(t, tenant, func(ctx context.Context, q *sqlc.Queries) error {
		row, err := q.CreateIntake(ctx, in)
		if id = row.ID; err != nil || status == "new" {
			return err
		}
		_, err = q.SetIntakeStatus(ctx, sqlc.SetIntakeStatusParams{ID: id, FromStatus: "new", ToStatus: status})
		return err
	})
	return id
}

// leadRow is every column of one of alpha's leads.
func (s site) leadRow(t *testing.T, id uuid.UUID) string {
	t.Helper()
	return s.text(t, `SELECT row_to_json(i)::text FROM intakes i WHERE id = $1`, id)
}

func (s site) intake(t *testing.T, id uuid.UUID) api.Intake {
	t.Helper()
	return want[api.Intake](t, s.call(t, s.assistant, http.MethodGet, "/intakes/"+id.String(), nil), http.StatusOK)
}

// clients counts alpha's clients and who they are assigned to.
func (s site) clients(t *testing.T) string {
	t.Helper()
	return s.text(t, `SELECT (SELECT count(*) FROM clients) || ' clients, ' || (SELECT count(*) FROM client_artists) || ' assigned'`)
}

func fromLead(id uuid.UUID) map[string]any { return map[string]any{"intakeId": id} }

func TestLeadBecomesAppointment(t *testing.T) {
	phone, email, handle, source := leadPhone, leadEmail, leadHandle, "referral"
	for _, status := range []string{"new", "replied"} {
		t.Run(status, func(t *testing.T) {
			s := newSite(t)
			id := s.lead(t, s.a.ID, status, sqlc.CreateIntakeParams{PhoneE164: &phone, Email: &email, InstagramHandle: &handle, Source: &source})
			before := s.intake(t, id)
			if before.Appointment != nil {
				t.Fatalf("a lead with no session shows %+v", before.Appointment)
			}

			a := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(13, 9), fromLead(id))), http.StatusCreated).Appointment
			if a.Status != "confirmed" || a.IntakeId == nil || *a.IntakeId != id || a.Client == nil || a.Client.Name != "Mariana Segredo" ||
				a.Contact == nil || a.Contact.Name != "Mariana Segredo" || *a.Contact.Phone != phone || *a.Contact.Email != email || *a.Contact.Instagram != handle {
				t.Fatalf("booked %+v", a)
			}
			if row := s.row(t, a.Id); row.Locale == nil || *row.Locale != "es" {
				t.Fatalf("the session's language is %v, want the lead's", row.Locale)
			}
			if got := s.text(t, `SELECT concat_ws('|', name, email, phone_e164, instagram_handle, locale, source) FROM clients WHERE id = $1`,
				a.Client.Id); got != "Mariana Segredo|"+email+"|"+phone+"|"+handle+"|es|referral" {
				t.Fatalf("client %q", got)
			}

			after := s.intake(t, id)
			if after.Status != "booked" || !after.StatusChangedAt.After(before.StatusChangedAt) || after.Client == nil || after.Client.Id != a.Client.Id {
				t.Fatalf("the lead is now %+v", after)
			}
			if got := after.Appointment; got == nil || got.Id != a.Id || !got.StartsAt.Equal(on(13, 9)) || got.Status != "confirmed" {
				t.Fatalf("the lead shows the session %+v", got)
			}
			// One transaction wrote the client, the lead and the session.
			if n := s.text(t, `SELECT count(DISTINCT x)::text FROM (SELECT xmin::text x FROM clients
				UNION ALL SELECT xmin::text FROM intakes UNION ALL SELECT xmin::text FROM appointments) w`); n != "1" {
				t.Fatalf("%s transactions, want 1", n)
			}
		})
	}
}

func TestLeadSlotTakenRollsBack(t *testing.T) {
	s := newSite(t)
	s.seed(t, s.artist, s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{}), "confirmed", on(13, 9))
	id := s.lead(t, s.a.ID, "new", sqlc.CreateIntakeParams{})
	before := s.leadRow(t, id)
	wantError(t, s.post(t, "", booking(s.artist, on(13, 9), fromLead(id))), http.StatusConflict, "slot_taken")
	if after := s.leadRow(t, id); after != before {
		t.Fatalf("the lead changed:\n%s\n%s", before, after)
	}
	if got := s.clients(t); got != "1 clients, 0 assigned" {
		t.Fatalf("%s, want only the client who has the slot", got)
	}
	// The lead can still take another one.
	want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(13, 10), fromLead(id))), http.StatusCreated)
}

func TestLeadWithClient(t *testing.T) {
	s := newSite(t)
	phone := leadPhone
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{PhoneE164: &phone})
	// One was sent as a known client, with no name or contacts of its own. The other has the
	// client's phone.
	known := s.lead(t, s.a.ID, "new", sqlc.CreateIntakeParams{ClientID: &client})
	matched := s.lead(t, s.a.ID, "new", sqlc.CreateIntakeParams{})
	for i, id := range []uuid.UUID{known, matched} {
		a := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(13, 9+i), fromLead(id))), http.StatusCreated).Appointment
		if a.Client == nil || a.Client.Id != client || a.Client.Name != "Ana Segredo" || (a.Contact == nil) != (id == known) {
			t.Fatalf("booked %+v", a)
		}
		if in := s.intake(t, id); in.Status != "booked" || in.Client == nil || in.Client.Id != client {
			t.Fatalf("the lead is now %+v", in)
		}
	}
	if got := s.clients(t); got != "1 clients, 0 assigned" {
		t.Fatalf("%s, want the client who was there, left as they were", got)
	}
}

func TestLeadSecondSession(t *testing.T) {
	s := newSite(t)
	// Booked by hand, so it has no client yet.
	id := s.lead(t, s.a.ID, "booked", sqlc.CreateIntakeParams{})
	changed := s.intake(t, id).StatusChangedAt
	book := func(artist member, day int) api.Appointment {
		t.Helper()
		return want[api.AppointmentSaved](t, s.post(t, "", booking(artist, on(day, 9), fromLead(id))), http.StatusCreated).Appointment
	}
	later, sooner := book(s.artist, 20), book(s.other, 13)
	if later.Client == nil || sooner.Client == nil || later.Client.Id != sooner.Client.Id {
		t.Fatalf("booked for %+v and %+v, want one client", later.Client, sooner.Client)
	}
	if got := s.clients(t); got != "1 clients, 1 assigned" {
		t.Fatalf("%s, want one client of the first session's artist", got)
	}
	want[api.Appointment](t, s.post(t, "/"+later.Id.String()+"/cancel", nil), http.StatusOK)
	in := s.intake(t, id)
	if in.Status != "booked" || !in.StatusChangedAt.Equal(changed) {
		t.Fatalf("%s since %v, want it booked since %v", in.Status, in.StatusChangedAt, changed)
	}
	if got := in.Appointment; got == nil || got.Id != sooner.Id || got.Status != "confirmed" {
		t.Fatalf("the lead shows %+v, want the session that was not cancelled, though it starts sooner", got)
	}
}

func TestLeadClientAssigned(t *testing.T) {
	s := newSite(t)
	for i, by := range []member{s.owner, s.assistant, s.artist} {
		handle := []string{"one", "two", "three"}[i]
		id := s.lead(t, s.a.ID, "new", sqlc.CreateIntakeParams{InstagramHandle: &handle})
		a := want[api.AppointmentSaved](t, s.call(t, by, http.MethodPost, appointments, booking(s.other, on(13, 9+i), fromLead(id))), http.StatusCreated).Appointment
		if got := s.text(t, `SELECT string_agg(user_id::text, ',') FROM client_artists WHERE client_id = $1`, a.Client.Id); got != s.other.id.String() {
			t.Errorf("assigned to %s, want the session's artist %s", got, s.other.id)
		}
	}
}

func TestArchivedLead(t *testing.T) {
	s := newSite(t)
	id := s.lead(t, s.a.ID, "archived", sqlc.CreateIntakeParams{})
	before := s.leadRow(t, id)
	wantError(t, s.post(t, "", booking(s.artist, on(13, 9), fromLead(id))), http.StatusConflict, "invalid_transition")

	// Someone archives it while the booking waits for it.
	other := s.lead(t, s.a.ID, "new", sqlc.CreateIntakeParams{})
	release := s.hold(t, `UPDATE intakes SET status = 'archived' WHERE id = $1`, other)
	rec := later(func() *httptest.ResponseRecorder { return s.post(t, "", booking(s.artist, on(13, 9), fromLead(other))) })
	s.blocked(t, 1)
	release()
	wantError(t, answer(t, rec), http.StatusConflict, "invalid_transition")

	if after := s.leadRow(t, id); after != before {
		t.Fatalf("the lead changed:\n%s\n%s", before, after)
	}
	if got := s.clients(t) + ", " + s.text(t, `SELECT count(*)::text FROM appointments`); got != "0 clients, 0 assigned, 0" {
		t.Fatalf("%s, want nothing made", got)
	}
}

func TestLeadNotFound(t *testing.T) {
	s := newSite(t)
	erased := s.lead(t, s.a.ID, "new", sqlc.CreateIntakeParams{})
	if rec := s.call(t, s.owner, http.MethodDelete, "/intakes/"+erased.String(), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("erase: %d %s", rec.Code, rec.Body)
	}
	theirs := s.lead(t, s.b.ID, "new", sqlc.CreateIntakeParams{})
	for name, id := range map[string]uuid.UUID{"unknown": uuid.New(), "erased": erased, "another studio's": theirs} {
		t.Run(name, func(t *testing.T) {
			wantError(t, s.post(t, "", booking(s.artist, on(13, 9), fromLead(id))), http.StatusNotFound, "intake_not_found")
		})
	}
	if got := s.clients(t); got != "0 clients, 0 assigned" {
		t.Fatalf("%s, want none", got)
	}
}

// A booked lead is part of its client's record, so its session never loses it.
func TestBookedLeadIsNotErased(t *testing.T) {
	s := newSite(t)
	id := s.lead(t, s.a.ID, "new", sqlc.CreateIntakeParams{})
	a := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(13, 9), fromLead(id))), http.StatusCreated).Appointment
	want[api.Appointment](t, s.post(t, "/"+a.Id.String()+"/cancel", nil), http.StatusOK)
	wantError(t, s.call(t, s.owner, http.MethodDelete, "/intakes/"+id.String(), nil), http.StatusConflict, "intake_has_client")
	if row := s.row(t, a.Id); row.IntakeID == nil || *row.IntakeID != id {
		t.Fatalf("the session's lead is %v, want %s", row.IntakeID, id)
	}
}

// Two sessions of one lead at once, with two artists: nothing but the lead's lock stands
// between them and a second client, for it has no email.
func TestLeadTwiceAtOnce(t *testing.T) {
	s := newSite(t)
	service := "Tattoo"
	for round := range 10 {
		handle := string(rune('a' + round))
		id := s.lead(t, s.a.ID, "new", sqlc.CreateIntakeParams{InstagramHandle: &handle})
		book := func(artist member) func() error {
			return func() error {
				_, err := s.svc.CreateAppointment(context.Background(), s.owner.as("owner"), agenda.AppointmentInput{
					ArtistID: artist.id, ServiceName: &service, StartsAt: on(13+round, 10), DurationMinutes: 60, IntakeID: &id,
				})
				return err
			}
		}
		errs, took := together(book(s.artist), book(s.other))
		if err := errors.Join(errs...); err != nil || took > roundLimit {
			t.Fatalf("round %d: %v in %v", round, err, took)
		}
		if n := s.text(t, `SELECT count(*) || ' ' || count(DISTINCT client_id) FROM appointments WHERE intake_id = $1`, id); n != "2 1" {
			t.Fatalf("round %d: sessions and clients %q, want 2 and 1", round, n)
		}
	}
}

// A booking waits for the artist's agenda before it takes the lead, as every slot write
// takes the agenda first.
func TestLeadIsLockedAfterTheAgenda(t *testing.T) {
	s := newSite(t)
	id := s.lead(t, s.a.ID, "new", sqlc.CreateIntakeParams{})
	release := s.hold(t, `SELECT pg_advisory_xact_lock(hashtextextended('agenda.artist:' || $1::text || ':' || $2::text, 0))`,
		s.a.ID.String(), s.artist.id.String())
	rec := later(func() *httptest.ResponseRecorder { return s.post(t, "", booking(s.artist, on(13, 9), fromLead(id))) })
	s.blocked(t, 1)
	s.hold(t, `SELECT 1 FROM intakes WHERE id = $1 FOR UPDATE NOWAIT`, id)()
	release()
	want[api.AppointmentSaved](t, answer(t, rec), http.StatusCreated)
}
