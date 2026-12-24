package intake_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/platform/rls"
)

// userID is one of alpha's members.
func (s site) userID(t *testing.T, email string) uuid.UUID {
	t.Helper()
	return uuid.MustParse(s.text(t, `SELECT id::text FROM users WHERE email = $1`, email))
}

// BookIn from every status. The rest of a booking is tested where it is made, in agenda.
func TestBookIn(t *testing.T) {
	s := newSite(t)
	ctx, artist := context.Background(), s.userID(t, "artist@alpha.test")
	book := func(id uuid.UUID) (client uuid.UUID, err error) {
		err = s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
			client, err = s.svc.BookIn(ctx, q, s.a.ID, id, artist)
			return err
		})
		return client, err
	}
	for i, status := range []string{"new", "replied", "booked", "archived"} {
		t.Run(status, func(t *testing.T) {
			handle := string(rune('a' + i))
			id := s.seedLead(t, sqlc.CreateIntakeParams{InstagramHandle: &handle})
			s.move(t, id, status)
			before := s.intake(t, id)
			client, err := book(id)
			after := s.intake(t, id)
			if status == "archived" {
				if !errors.Is(err, intake.ErrLeadArchived) || after.Status != "archived" || after.Client != nil {
					t.Fatalf("%v; the lead is now %+v", err, after)
				}
				return
			}
			if err != nil || after.Status != "booked" || after.Client == nil || after.Client.Id != client {
				t.Fatalf("client %s, %v; the lead is now %+v", client, err, after)
			}
			if moved := !after.StatusChangedAt.Equal(before.StatusChangedAt); moved != (status != "booked") {
				t.Fatalf("status_changed_at moved: %t", moved)
			}
			if again, err := book(id); err != nil || again != client {
				t.Fatalf("a second session: client %s, %v; want %s", again, err, client)
			}
		})
	}
	if _, err := book(uuid.New()); !errors.Is(err, intake.ErrIntakeNotFound) {
		t.Fatalf("no such lead: %v", err)
	}
	if got := s.clients(t); got != "3" {
		t.Fatalf("%s clients, want 3", got)
	}
}

// A lead shows its last session by start, one that stands before any that was cancelled, declined
// or expired, and none of another's.
func TestIntakeAppointment(t *testing.T) {
	s := newSite(t)
	artist, client := s.userID(t, "artist@alpha.test"), s.newClient(t, s.a.ID, sqlc.CreateClientFromIntakeParams{})
	mine, other, none := s.seedLead(t, sqlc.CreateIntakeParams{}), s.seedLead(t, sqlc.CreateIntakeParams{}), s.seedLead(t, sqlc.CreateIntakeParams{})
	given := s.seedLead(t, sqlc.CreateIntakeParams{})
	start := time.Date(2027, 1, 13, 9, 0, 0, 0, time.UTC)
	seed := func(lead uuid.UUID, days int, status string) (id uuid.UUID) {
		t.Helper()
		at := start.AddDate(0, 0, days)
		if err := s.sys.WithTenant(context.Background(), rls.System(s.a.ID), func(q *sqlc.Queries) error {
			row, err := q.CreateAppointment(context.Background(), sqlc.CreateAppointmentParams{
				TenantID: s.a.ID, ArtistUserID: artist, ClientID: &client, ServiceName: "Tattoo", StartsAt: at, EndsAt: at.Add(time.Hour),
				Status: status, TimeSetAt: start, IntakeID: &lead,
			})
			id = row.ID
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	seed(mine, 5, "cancelled")
	live := seed(mine, 3, "confirmed") // booked again, for an earlier day
	seed(mine, 1, "completed")
	seed(mine, 6, "declined")
	seed(mine, 8, "expired")
	theirs := seed(other, 9, "no_show")
	last := seed(given, 7, "cancelled")
	seed(given, 2, "cancelled")
	seed(given, 4, "expired")
	refused := s.seedLead(t, sqlc.CreateIntakeParams{})
	seed(refused, 3, "cancelled")
	declined := seed(refused, 4, "declined")

	if got := s.intake(t, mine).Appointment; got == nil || got.Id != live || got.Status != "confirmed" || !got.StartsAt.Equal(start.AddDate(0, 0, 3)) {
		t.Errorf("appointment %+v, want the last one that stands", got)
	}
	if got := s.intake(t, given).Appointment; got == nil || got.Id != last || got.Status != "cancelled" {
		t.Errorf("appointment %+v, want the last of those called off", got)
	}
	if got := s.intake(t, refused).Appointment; got == nil || got.Id != declined || got.Status != "declined" {
		t.Errorf("appointment %+v, want the declined one, the last of those called off", got)
	}
	if got := s.intake(t, other).Appointment; got == nil || got.Id != theirs {
		t.Errorf("the other lead's appointment %+v", got)
	}
	if got := s.intake(t, none).Appointment; got != nil {
		t.Errorf("appointment %+v of a lead with none", got)
	}
}
