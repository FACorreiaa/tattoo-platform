package agenda_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
)

// worked works every job that is queued, which must be n, and returns the mails they sent as
// "purpose to address", sorted.
func (s site) worked(t *testing.T, n int) []string {
	t.Helper()
	before := len(s.mail.All())
	if got := jobstest.WorkAvailable(t, s.d.Runtime, s.jobs); got != n {
		t.Fatalf("worked %d jobs, want %d", got, n)
	}
	out := []string{}
	for _, m := range s.mail.All()[before:] {
		out = append(out, m.Purpose+" to "+m.To)
	}
	slices.Sort(out)
	return out
}

func wantMails(t *testing.T, got []string, want ...string) {
	t.Helper()
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("sent %q, want %q", got, want)
	}
}

// latest is the last mail of the agenda to address.
func (s site) latest(t *testing.T, address string) mailer.Message {
	t.Helper()
	m, ok := s.mail.Latest(address)
	if !ok {
		t.Fatalf("no mail to %s", address)
	}
	return m
}

// enqueue queues args as a write of the app does.
func (s site) enqueue(t *testing.T, args river.JobArgs) {
	t.Helper()
	ctx := context.Background()
	if err := jobstest.Runner(t, s.d.Runtime).WithTenantJobs(ctx, rls.System(s.a.ID), func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, args, nil)
	}); err != nil {
		t.Fatal(err)
	}
}

var privateLink = regexp.MustCompile(`http://app\.test/alpha/booking/([A-Za-z0-9_-]{43})\b`)

// linkIn is the token of the one private link in a text.
func linkIn(t *testing.T, text string) string {
	t.Helper()
	found := privateLink.FindAllStringSubmatch(text, -1)
	if len(found) != 1 {
		t.Fatalf("%d private links, want 1, in:\n%s", len(found), text)
	}
	return found[0][1]
}

func (s site) links(t *testing.T) string {
	t.Helper()
	return s.text(t, `SELECT count(*)::text FROM appointment_links`)
}

const (
	artistAddress = "b-artist@alpha.test"
	ownerAddress  = "a-owner@alpha.test"
)

// A request tells the visitor that the studio has it, in the language they asked in, and the
// artist that it is there. Neither mail has what the visitor wrote (ruling R38).
func TestRequestMails(t *testing.T) {
	s := newSite(t)
	s.openBooking(t)
	service := s.service(t, map[string]any{"name": "Flash", "priceCents": 8000, "depositCents": 2050, "durationMinutes": 60, "bookableOnline": true})
	_, row := s.booked(t, "", s.asked(service, on(20, 10), map[string]any{
		"name": "Eva Sol", "email": "eva@example.pt", "phone": "+351912345678", "note": "sou diabética", "locale": "pt-PT",
	}))
	wantMails(t, s.worked(t, 2), "appointment_request_received to eva@example.pt", "appointment_request_new to "+artistAddress)

	client := s.latest(t, "eva@example.pt")
	raw := linkIn(t, client.Text)
	if client.Subject != "Recebemos o teu pedido" || client.FromName != "alpha" || client.Text != `Olá Eva!

alpha recebeu o teu pedido de marcação. Ainda falta confirmar: avisamos-te assim que houver resposta.

Serviço: Flash
Artista: Rui
Quando: quarta, 20 de janeiro, 10:00 às 11:00 (hora de Lisboa)
Sinal: 20,50 €

Se não puderes vir, cancela a marcação neste link.

Ver a marcação:
http://app.test/alpha/booking/`+raw+"\n" {
		t.Errorf("%q from %q:\n%s", client.Subject, client.FromName, client.Text)
	}
	if got := s.opens(t, raw); got != row.ID {
		t.Errorf("the link opens %s, want %s", got, row.ID)
	}
	artist := s.latest(t, artistAddress)
	if artist.Subject != "New booking request" || artist.Text != `Eva asked for a booking.

Service: Flash
When: Wednesday 20 January, 10:00 to 11:00 (Lisbon time)

Open in the agenda:
http://app.test/app/agenda/`+row.ID.String()+"\n" {
		t.Errorf("%q:\n%s", artist.Subject, artist.Text)
	}
	for _, m := range []mailer.Message{client, artist} {
		body := strings.ToLower(m.Subject + m.Text + m.HTML)
		if strings.Contains(body, "diab") || strings.Contains(body, "912345678") {
			t.Errorf("%s has the note or a contact:\n%s", m.Purpose, m.Text)
		}
	}
	if body := client.Text + client.HTML; strings.Contains(body, "@") {
		t.Errorf("the client's mail has an address:\n%s", body)
	}

	// What a stranger types as a name is in a mail only when it looks like one.
	s.booked(t, "", s.asked(service, on(20, 12), map[string]any{"name": "http://evil.test now", "email": "ana@example.pt"}))
	s.worked(t, 2)
	if m := s.latest(t, "ana@example.pt"); !strings.HasPrefix(m.Text, "Hi!\n") || strings.Contains(m.Text+m.HTML, "evil") {
		t.Errorf("the client's mail:\n%s", m.Text)
	}
	if m := s.latest(t, artistAddress); !strings.HasPrefix(m.Text, "A client asked") || strings.Contains(m.Text+m.HTML, "evil") {
		t.Errorf("the artist's mail:\n%s", m.Text)
	}

	// With no email there is nobody to answer by mail, and no link is made for it.
	before := s.links(t)
	s.booked(t, "", s.asked(service, on(20, 14), nil))
	wantMails(t, s.worked(t, 2), "appointment_request_new to "+artistAddress)
	if s.text(t, `SELECT ($1::int + 1)::text`, before) != s.links(t) {
		t.Errorf("%s links after %s, want only the visitor's own", s.links(t), before)
	}
}

// Staff's own writes tell the client of a session that has not started, unless told not to.
func TestStaffWritesMailTheClient(t *testing.T) {
	s := newSite(t)
	email, locale := "ana@example.pt", "es"
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana Segredo", Email: &email, Locale: &locale})
	who := map[string]any{"clientId": client}
	create := func(day int, change map[string]any) uuid.UUID {
		t.Helper()
		in := booking(s.artist, on(day, 10), who)
		for k, v := range change {
			in[k] = v
		}
		return want[api.AppointmentSaved](t, s.post(t, "", in), http.StatusCreated).Appointment.Id
	}
	quiet := map[string]any{"notifyClient": false}

	id := create(20, nil)
	wantMails(t, s.worked(t, 1), "appointment_confirmed to "+email)
	if m := s.latest(t, email); m.Subject != "Tu sesión está confirmada" || !strings.Contains(m.Text, "miércoles, 20 de enero, de 10:00 a 11:00 (hora de Lisboa)") ||
		strings.Contains(m.Text, "Artista") || strings.Contains(m.Text, "Señal") || strings.Contains(m.Text+m.HTML, "@") {
		t.Errorf("%q:\n%s", m.Subject, m.Text)
	}
	path := "/" + id.String()
	want[api.AppointmentSaved](t, s.post(t, path+"/move", moveTo(on(21, 15), map[string]any{"notifyClient": true})), http.StatusOK)
	wantMails(t, s.worked(t, 1), "appointment_moved to "+email)
	if m := s.latest(t, email); !strings.Contains(m.Text, "jueves, 21 de enero, de 15:00 a 16:00") || !strings.Contains(m.Text, "Está confirmada") {
		t.Errorf("moved:\n%s", m.Text)
	}
	want[api.AppointmentSaved](t, s.post(t, path+"/move", moveTo(on(21, 15), nil)), http.StatusOK) // where it is
	s.worked(t, 0)
	want[api.AppointmentSaved](t, s.post(t, path+"/move", moveTo(on(22, 15), quiet)), http.StatusOK)
	s.worked(t, 0)
	want[api.Appointment](t, s.post(t, path+"/cancel", nil), http.StatusOK)
	wantMails(t, s.worked(t, 1), "appointment_cancelled_by_studio to "+email)
	if m := s.latest(t, email); strings.Contains(m.Text, "Si no puedes venir") {
		t.Errorf("a cancelled session offers to cancel:\n%s", m.Text)
	}

	want[api.Appointment](t, s.post(t, "/"+create(23, quiet).String()+"/cancel", quiet), http.StatusOK)
	s.worked(t, 0)

	// A session written down after it happened, one moved into the past and one called off once
	// it began are no news.
	past := create(11, nil)
	want[api.AppointmentSaved](t, s.post(t, "/"+past.String()+"/move", moveTo(on(11, 12), nil)), http.StatusOK)
	want[api.Appointment](t, s.post(t, "/"+past.String()+"/cancel", nil), http.StatusOK)
	want[api.AppointmentSaved](t, s.post(t, "/"+create(24, quiet).String()+"/move", moveTo(testNow, nil)), http.StatusOK)
	s.worked(t, 0)

	// A request that staff move is still one to answer.
	flash := s.openBooking(t)
	_, row := s.booked(t, "", s.asked(flash, on(25, 10), map[string]any{"email": "eva@example.pt", "locale": "pt-PT"}))
	s.worked(t, 2)
	want[api.AppointmentSaved](t, s.post(t, "/"+row.ID.String()+"/move", moveTo(on(25, 12), nil)), http.StatusOK)
	wantMails(t, s.worked(t, 1), "appointment_moved to eva@example.pt")
	if m := s.latest(t, "eva@example.pt"); m.Subject != "O teu pedido foi alterado" || !strings.Contains(m.Text, "Ainda falta confirmar") {
		t.Errorf("%q:\n%s", m.Subject, m.Text)
	}
}

// The session's own email comes before its client's, and its language too.
func TestMailGoesToTheSessionsOwnAddress(t *testing.T) {
	s := newSite(t)
	phone, stored, locale := "+351913333333", "stored@example.pt", "es"
	s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{PhoneE164: &phone, Email: &stored, Locale: &locale})
	contact := map[string]any{"name": "Ana", "phone": phone, "email": "typed@example.pt"}
	want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(20, 10), map[string]any{"contact": contact})), http.StatusCreated)
	wantMails(t, s.worked(t, 1), "appointment_confirmed to typed@example.pt")
	delete(contact, "email")
	saved := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(20, 12), map[string]any{"contact": contact})), http.StatusCreated)
	wantMails(t, s.worked(t, 1), "appointment_confirmed to "+stored)
	if saved.Appointment.ContactByHand {
		t.Error("contactByHand for a client with an email")
	}
}

// The client's cancellation tells the artist, once.
func TestClientCancelTellsTheArtist(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	got, row := s.booked(t, "", s.asked(flash, on(20, 10), map[string]any{"email": "eva@example.pt"}))
	s.worked(t, 2)
	for range 2 {
		want[api.PublicAppointment](t, s.callOff(t, got.Token), http.StatusOK)
	}
	wantMails(t, s.worked(t, 1), "appointment_cancelled_by_client to "+artistAddress)
	if m := s.latest(t, artistAddress); m.Subject != "Booking cancelled by the client" || !strings.HasPrefix(m.Text, "Eva cancelled the booking.") ||
		!strings.Contains(m.Text, "/app/agenda/"+row.ID.String()) {
		t.Errorf("%q:\n%s", m.Subject, m.Text)
	}
}

// A guest has no console page for it yet, and someone who left has none at all: the owners get
// the artist's mail, which then says whose session it is.
func TestOwnersAnswerForAGuest(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	s.system(t, s.a.ID, func(ctx context.Context, q *sqlc.Queries) error {
		_, err := q.UpsertAgendaArtist(ctx, sqlc.UpsertAgendaArtistParams{TenantID: s.a.ID, UserID: s.guest.id, DisplayName: "Gui"})
		return err
	})
	for _, artist := range []member{s.guest, {id: s.bArtist.id, studio: s.a.ID}} {
		id := s.seed(t, artist, client, "requested", on(20, 10))
		s.enqueue(t, agenda.SendAppointmentEmailArgs{TenantID: s.a.ID, AppointmentID: id, Mail: agenda.KindRequestNew, Revision: 1})
		wantMails(t, s.worked(t, 1), "appointment_request_new to "+ownerAddress)
		if m := s.latest(t, ownerAddress); strings.Contains(m.Text, "Artist: Gui") != (artist == s.guest) || strings.Contains(m.Text, "@") {
			t.Errorf("the owner's mail:\n%s", m.Text)
		}
	}
}

// Of several mails to a client about one session only the last queued is sent (ruling R39), with
// what the session is by then.
func TestStaleMailSkipped(t *testing.T) {
	s := newSite(t)
	email := "ana@example.pt"
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Email: &email})
	id := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(20, 10), map[string]any{"clientId": client})), http.StatusCreated).Appointment.Id
	for hour := range 2 {
		want[api.AppointmentSaved](t, s.post(t, "/"+id.String()+"/move", moveTo(on(20, 12+hour), nil)), http.StatusOK)
	}
	wantMails(t, s.worked(t, 3), "appointment_moved to "+email)
	if m := s.latest(t, email); !strings.Contains(m.Text, "13:00") {
		t.Errorf("sent the old time:\n%s", m.Text)
	}
	if n := s.links(t); n != "1" {
		t.Errorf("%s links, want one for the one mail", n)
	}
	// Nor for a session that is gone, or a kind its status does not say.
	s.enqueue(t, agenda.SendAppointmentEmailArgs{TenantID: s.a.ID, AppointmentID: uuid.New(), Mail: agenda.KindMoved, Revision: 1})
	s.enqueue(t, agenda.SendAppointmentEmailArgs{TenantID: s.a.ID, AppointmentID: id, Mail: agenda.KindDeclined, Revision: 3})
	s.enqueue(t, agenda.SendAppointmentEmailArgs{TenantID: s.b.ID, AppointmentID: id, Mail: agenda.KindMoved, Revision: 3})
	wantMails(t, s.worked(t, 3))
	if n := s.text(t, `SELECT count(*)::text FROM river_job WHERE kind = 'send_appointment_email' AND state <> 'completed'`); n != "0" {
		t.Errorf("%s jobs did not complete", n)
	}
}

// A change that staff make quietly takes no news from the client that staff chose to send, nor
// from the artist (ruling R39): the mail still queued goes out with the session as it is now.
func TestQuietChanges(t *testing.T) {
	type step struct {
		path  string
		hour  int // of a move
		quiet bool
	}
	s := newSite(t)
	flash := s.openBooking(t)
	for i, c := range []struct {
		name     string
		answered bool // the mails of the request itself have gone out
		steps    []step
		client   agenda.Kind // "" for no mail
		artist   bool        // gets request_new
		hours    string      // in every mail
	}{
		{"confirm, quiet move", true, []step{{"/confirm", 0, false}, {"/move", 15, true}}, agenda.KindConfirmed, false, "15:00 to 16:00"},
		{"confirm, move, quiet move", true, []step{{"/confirm", 0, false}, {"/move", 14, false}, {"/move", 16, true}}, agenda.KindMoved, false, "16:00 to 17:00"},
		{"confirm, two moves", true, []step{{"/confirm", 0, false}, {"/move", 14, false}, {"/move", 16, false}}, agenda.KindMoved, false, "16:00 to 17:00"},
		{"confirm, quiet cancel", true, []step{{"/confirm", 0, false}, {"/cancel", 0, true}}, "", false, ""},
		{"confirm, cancel", true, []step{{"/confirm", 0, false}, {"/cancel", 0, false}}, agenda.KindCancelledByStudio, false, "10:00 to 11:00"},
		{"request, move", false, []step{{"/move", 14, false}}, agenda.KindMoved, true, "14:00 to 15:00"},
		{"request, quiet move", false, []step{{"/move", 14, true}}, agenda.KindRequestReceived, true, "14:00 to 15:00"},
		// The answer overtakes both: there is nothing left for the artist to do.
		{"request, confirm", false, []step{{"/confirm", 0, false}}, agenda.KindConfirmed, false, "10:00 to 11:00"},
	} {
		t.Run(c.name, func(t *testing.T) {
			day, email := 20+i, fmt.Sprintf("eva%d@example.pt", i)
			_, row := s.booked(t, "", s.asked(flash, on(day, 10), map[string]any{"email": email}))
			jobs := 2
			if c.answered {
				s.worked(t, 2)
				jobs = 0
			}
			for _, st := range c.steps {
				body := map[string]any{}
				if st.path == "/move" {
					body = moveTo(on(day, st.hour), nil)
				}
				if st.quiet {
					body["notifyClient"] = false
				} else {
					jobs++
				}
				if rec := s.post(t, "/"+row.ID.String()+st.path, body); rec.Code != http.StatusOK {
					t.Fatalf("%s: %d %s", st.path, rec.Code, rec.Body)
				}
			}
			var wanted, to []string
			if c.client != "" {
				wanted, to = append(wanted, "appointment_"+string(c.client)+" to "+email), append(to, email)
			}
			if c.artist {
				wanted, to = append(wanted, "appointment_request_new to "+artistAddress), append(to, artistAddress)
			}
			wantMails(t, s.worked(t, jobs), wanted...)
			for _, address := range to {
				if m := s.latest(t, address); !strings.Contains(m.Text, c.hours) {
					t.Errorf("the mail to %s does not say %q:\n%s", address, c.hours, m.Text)
				}
			}
		})
	}
}

// A mail service that is down for a day costs no client their mail (ruling R40). The studio's
// own mails give up sooner: the console shows the same.
func TestMailAttempts(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	_, row := s.booked(t, "", s.asked(flash, on(20, 10), map[string]any{"email": "eva@example.pt"}))
	for _, st := range []string{"/confirm", "/cancel"} {
		if rec := s.post(t, "/"+row.ID.String()+st, nil); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", st, rec.Code, rec.Body)
		}
	}
	got, _ := s.booked(t, "", s.asked(flash, on(20, 12), map[string]any{"email": "ana@example.pt"}))
	want[api.PublicAppointment](t, s.callOff(t, got.Token), http.StatusOK)
	if attempts := s.text(t, `SELECT string_agg(DISTINCT (args->>'kind') || ' ' || max_attempts, ', ' ORDER BY (args->>'kind') || ' ' || max_attempts)
		FROM river_job WHERE kind = 'send_appointment_email'`); attempts != "cancelled_by_client 5, cancelled_by_studio 14, confirmed 14, request_new 5, request_received 14" {
		t.Errorf("attempts: %s", attempts)
	}
}

// By the time a mail gets out its session may have begun: then it says nothing new.
func TestLateMail(t *testing.T) {
	s := newSite(t)
	email := "ana@example.pt"
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Email: &email})
	create := func(hour int) string {
		return "/" + want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(13, hour), map[string]any{"clientId": client})), http.StatusCreated).Appointment.Id.String()
	}
	create(10)
	want[api.AppointmentSaved](t, s.post(t, create(12)+"/move", moveTo(on(13, 9), nil)), http.StatusOK)
	create(11)
	s.offset.Store(int64(on(13, 10).Sub(testNow)))
	wantMails(t, s.worked(t, 4), "appointment_confirmed to "+email) // the one at 11:00
	if m := s.latest(t, email); !strings.Contains(m.Text, "11:00 to 12:00") {
		t.Errorf("the mail:\n%s", m.Text)
	}
	if n := s.links(t); n != "1" {
		t.Errorf("%s links, want one for the one mail", n)
	}
}

type failing struct{ err error }

func (f failing) Send(context.Context, mailer.Message) error { return f.err }

// with is s with an agenda whose mailer is mail; its server keeps the other.
func (s site) with(t *testing.T, mail mailer.Mailer) site {
	t.Helper()
	clock := func() time.Time { return testNow.Add(time.Duration(s.offset.Load())) }
	s.jobs = river.NewWorkers()
	s.svc = agenda.NewService(jobstest.Runner(t, s.d.Runtime), clock, nil, nil, nil, nil, mail, agenda.Config{PublicBaseURL: "http://app.test"})
	s.svc.AddWorkers(s.jobs)
	return s
}

// jobStates are the states of the queue's mails with the count of their attempts and errors.
func (s site) jobStates(t *testing.T) string {
	t.Helper()
	return s.text(t, `SELECT coalesce(string_agg(state || ' ' || attempt || ' ' || coalesce(cardinality(errors), 0), ', ' ORDER BY id), '')
		FROM river_job WHERE kind = 'send_appointment_email'`)
}

func TestMailFailureLeavesNoLink(t *testing.T) {
	s := newSite(t)
	email := "ana@example.pt"
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Email: &email})
	want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(20, 10), map[string]any{"clientId": client})), http.StatusCreated)
	broken := s.with(t, failing{fmt.Errorf("%w: answered 422", mailer.ErrRefused)})
	broken.worked(t, 1)
	if got := s.jobStates(t); got != "retryable 1 1" {
		t.Errorf("the job is %q, want retryable", got)
	}
	if n := s.links(t); n != "0" {
		t.Errorf("%s links of a mail that was never sent", n)
	}
	// River's retry sends it, with a link of its own.
	s.hold(t, `UPDATE river_job SET state = 'available', scheduled_at = now() WHERE kind = 'send_appointment_email'`)()
	wantMails(t, s.worked(t, 1), "appointment_confirmed to "+email)
	s.look(t, linkIn(t, s.latest(t, email).Text))
}

// When nobody can tell whether the mail went out, its link stays: the client may have it
// (ruling R42).
func TestMailOutcomeUnknownKeepsLink(t *testing.T) {
	s := newSite(t)
	email := "ana@example.pt"
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Email: &email})
	want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(20, 10), map[string]any{"clientId": client})), http.StatusCreated)
	lost := &lossy{Outbox: mailer.NewOutbox()}
	s.with(t, lost).worked(t, 1)
	if got := s.jobStates(t); got != "retryable 1 1" {
		t.Errorf("the job is %q, want retryable", got)
	}
	m, ok := lost.Latest(email)
	if !ok {
		t.Fatal("the mail did not arrive")
	}
	s.look(t, linkIn(t, m.Text))
	// The retry may send it twice, and both links work.
	s.hold(t, `UPDATE river_job SET state = 'available', scheduled_at = now() WHERE kind = 'send_appointment_email'`)()
	wantMails(t, s.worked(t, 1), "appointment_confirmed to "+email)
	s.look(t, linkIn(t, s.latest(t, email).Text))
	s.look(t, linkIn(t, m.Text))
}

// lossy delivers every mail, and never hears that it did.
type lossy struct{ *mailer.Outbox }

func (l *lossy) Send(ctx context.Context, m mailer.Message) error {
	_ = l.Outbox.Send(ctx, m)
	return context.DeadlineExceeded
}

func TestMailRateLimitedSnoozes(t *testing.T) {
	s := newSite(t)
	email := "ana@example.pt"
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Email: &email})
	want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(20, 10), map[string]any{"clientId": client})), http.StatusCreated)
	s.mail.RateLimitNext(1, time.Minute)
	wantMails(t, s.worked(t, 1))
	if got := s.jobStates(t); got != "scheduled 0 0" {
		t.Errorf("the job is %q, want scheduled with no attempt spent and no error", got)
	}
	if n := s.links(t); n != "0" {
		t.Errorf("%s links of a mail that was never sent", n)
	}
	s.hold(t, `UPDATE river_job SET state = 'available', scheduled_at = now() WHERE kind = 'send_appointment_email'`)()
	wantMails(t, s.worked(t, 1), "appointment_confirmed to "+email)
}

// River keeps the arguments where anyone with the database reads them: they are ids, a kind
// and a number.
func TestJobArgsHoldNoToken(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	ask := func(hour int) (api.BookingRequested, sqlc.Appointment) {
		return s.booked(t, "", s.asked(flash, on(20, hour), map[string]any{"name": "Eva Sol", "email": "eva@example.pt", "note": "sou diabética"}))
	}
	first, row := ask(10)
	want[api.BookingConfirmed](t, s.post(t, "/"+row.ID.String()+"/confirm", nil), http.StatusOK)
	want[api.AppointmentSaved](t, s.post(t, "/"+row.ID.String()+"/move", moveTo(on(21, 10), nil)), http.StatusOK)
	want[api.PublicAppointment](t, s.callOff(t, first.Token), http.StatusOK)
	_, row = ask(12)
	want[api.Appointment](t, s.post(t, "/"+row.ID.String()+"/decline", map[string]any{"message": "Estou de férias"}), http.StatusOK)
	s.enqueue(t, agenda.AgendaTickAllArgs{})
	s.worked(t, 4+4+3) // two for each request, one for each change, the tick and its two studios

	allowed := map[string]bool{"tenant_id": true, "appointment_id": true, "kind": true, "revision": true}
	for key := range strings.SplitSeq(s.text(t, `SELECT string_agg(DISTINCT k, ',') FROM river_job, jsonb_object_keys(args) k
		WHERE kind LIKE '%appointment%' OR kind LIKE 'agenda%'`), ",") {
		if !allowed[key] {
			t.Errorf("an argument %q", key)
		}
	}
	args := s.text(t, `SELECT string_agg(args::text || metadata::text, ' ') FROM river_job WHERE kind LIKE '%appointment%' OR kind LIKE 'agenda%'`)
	for _, m := range s.mail.All() {
		if found := privateLink.FindStringSubmatch(m.Text); len(found) == 2 && strings.Contains(args, found[1]) {
			t.Errorf("the arguments have a token of %s", m.Purpose)
		}
	}
	for _, secret := range []string{first.Token, "eva", "Eva", "diab", "férias", "@"} {
		if strings.Contains(args, secret) {
			t.Errorf("the arguments have %q", secret)
		}
	}
}
