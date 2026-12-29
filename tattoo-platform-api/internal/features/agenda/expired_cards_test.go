package agenda_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
)

// ranOut stores a request of alpha's for an hour from start that is past its expiry, with the
// contacts who sets.
func (s site) ranOut(t *testing.T, start time.Time, who func(*sqlc.CreateAppointmentParams)) uuid.UUID {
	t.Helper()
	name, locale := "Bia Reis", "pt-PT"
	row := sqlc.CreateAppointmentParams{
		TenantID: s.a.ID, ArtistUserID: s.artist.id, ServiceName: "Flash", StartsAt: start, EndsAt: start.Add(time.Hour),
		Status: "requested", ExpiresAt: new(testNow), TimeSetAt: testNow, Name: &name, Locale: &locale,
	}
	who(&row)
	var id uuid.UUID
	s.system(t, s.a.ID, func(ctx context.Context, q *sqlc.Queries) error {
		created, err := q.CreateAppointment(ctx, row)
		id = created.ID
		return err
	})
	return id
}

// A request nobody answered whose client has no email is a card for staff, once: no mail tells
// them, and no list of the console has the request any more.
func TestExpiredRequestWithoutEmailBecomesCard(t *testing.T) {
	s := newSite(t)
	rosa, ana := s.noEmail(t), s.ana(t)
	phone, handle, email := "+351911111111", "bia.reis", "bia@example.pt"
	byPhone := s.ranOut(t, on(14, 10), func(p *sqlc.CreateAppointmentParams) { p.PhoneE164 = &phone })
	byHandle := s.ranOut(t, on(15, 10), func(p *sqlc.CreateAppointmentParams) { p.InstagramHandle = &handle })
	known := s.ranOut(t, on(16, 10), func(p *sqlc.CreateAppointmentParams) { p.Name = nil; p.ClientID = &rosa })
	s.ranOut(t, on(17, 10), func(p *sqlc.CreateAppointmentParams) { p.Email = &email })
	s.ranOut(t, on(18, 10), func(p *sqlc.CreateAppointmentParams) { p.Name = nil; p.ClientID = &ana })
	s.stale(t, s.artist, on(19, 10), on(20, 0)) // still open

	s.setClock(on(12, 23)) // at night too: a card disturbs nobody
	if mails := s.tick(t, 5); len(mails) != 2 {
		t.Errorf("sent %q, want a mail to each of the two with an email", mails)
	}
	cards := s.cards(t)
	if len(cards) != 3 {
		t.Fatalf("%d cards, want 3: %+v", len(cards), cards)
	}
	for i, want := range []struct {
		session          uuid.UUID
		name             string
		phone, instagram string
	}{{byPhone, "Bia Reis", phone, ""}, {byHandle, "Bia Reis", "", handle}, {known, "Rosa Lima", anaPhone, ""}} {
		c := cards[i]
		if c.AppointmentId != want.session || c.Kind != "expired" || c.ClientName != want.name ||
			orNone(c.Phone) != want.phone || orNone(c.Instagram) != want.instagram {
			t.Errorf("card %d is %+v, want %+v", i, c, want)
		}
	}
	msg := s.open(t, cards[0].Id)
	if !strings.Contains(msg.Text, "expirou sem resposta") || msg.WhatsappUrl == nil {
		t.Errorf("the message is %+v", msg)
	}

	// Once said to be sent, it does not come back.
	if code := s.call(t, s.assistant, http.MethodPut, reminders+"/"+cards[0].Id.String(), map[string]any{"state": "done"}).Code; code != http.StatusNoContent {
		t.Fatalf("done = %d", code)
	}
	s.tick(t, 0)
	if got := s.cards(t); len(got) != 2 || got[0].AppointmentId != byHandle {
		t.Errorf("after the first was sent the queue is %+v", got)
	}

	// A request can end two hours before its session: whoever opens the agenda days later still finds it.
	s.setClock(on(18, 11).Add(-time.Second))
	if got := s.cards(t); len(got) != 2 {
		t.Errorf("a second before 72 hours after the end there are %d cards, want 2", len(got))
	}
	s.setClock(on(18, 11))
	if got := s.cards(t); len(got) != 1 || got[0].AppointmentId != known {
		t.Errorf("72 hours after the end the queue is %+v", got)
	}
}

// One that was marked expired by a server that makes no cards gets its own, unless it is too
// late to say.
func TestExpiredBeforeCardsGetsOne(t *testing.T) {
	s := newSite(t)
	phone := "+351911111111"
	contact := func(p *sqlc.CreateAppointmentParams) { p.PhoneE164 = &phone }
	recent := s.ranOut(t, on(14, 10), contact)
	s.ranOut(t, on(8, 10), contact)
	s.hold(t, `UPDATE appointments SET status = 'expired', expires_at = NULL WHERE tenant_id = $1`, s.a.ID)()
	wantMails(t, s.tick(t, 0))
	if got := s.cards(t); len(got) != 1 || got[0].AppointmentId != recent {
		t.Errorf("the queue is %+v, want the recent one alone", got)
	}
	s.wantReminders(t, "expired to_send")
}

func orNone(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
