package agenda_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
)

// confirm is staff saying yes to a request.
func (s site) confirm(t *testing.T, id uuid.UUID) api.BookingConfirmed {
	t.Helper()
	return want[api.BookingConfirmed](t, s.post(t, "/"+id.String()+"/confirm", nil), http.StatusOK)
}

// message is what the console shows staff to send by hand.
func (s site) message(t *testing.T, id uuid.UUID, kind string) api.AppointmentMessage {
	t.Helper()
	return want[api.AppointmentMessage](t, s.post(t, "/"+id.String()+"/message", map[string]any{"kind": kind}), http.StatusOK)
}

// tick runs the agenda's quarter-hourly job for both studios.
func (s site) tick(t *testing.T, mails int) []string {
	t.Helper()
	s.enqueue(t, agenda.AgendaTickAllArgs{})
	return s.worked(t, 3+mails)
}

func TestConfirmSendsOnce(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	_, row := s.booked(t, "", s.asked(flash, on(20, 10), map[string]any{
		"name": "Eva Sol", "email": "eva@example.pt", "phone": "+351912345678", "instagram": "eva.sol", "note": "sou diabética", "locale": "es",
	}))
	s.worked(t, 2)
	s.offset.Store(int64(time.Hour))

	got := s.confirm(t, row.ID)
	a := got.Appointment
	if !got.Client.Created || got.Client.Name != "Eva Sol" || a.Client == nil || a.Client.Id != got.Client.Id ||
		a.Status != "confirmed" || a.Revision != 2 || a.ExpiresAt != nil || a.ContactByHand || !a.StartsAt.Equal(row.StartsAt) {
		t.Errorf("confirmed: %+v", got)
	}
	if after := s.row(t, row.ID); after.ConfirmedAt == nil || !after.ConfirmedAt.Equal(testNow.Add(time.Hour)) || after.ExpiresAt != nil {
		t.Errorf("confirmed at %v, expires at %v", after.ConfirmedAt, after.ExpiresAt)
	}
	// The new client is as they wrote it, and the artist's.
	if got := s.text(t, `SELECT concat_ws(' ', c.name, c.email, c.phone_e164, c.instagram_handle, c.locale, c.source,
			(SELECT string_agg(a.user_id::text, ',') FROM client_artists a WHERE a.client_id = c.id))
		FROM clients c WHERE c.id = $1`, got.Client.Id); got != "Eva Sol eva@example.pt +351912345678 eva.sol es website "+s.artist.id.String() {
		t.Errorf("the client is %q", got)
	}
	wantMails(t, s.worked(t, 1), "appointment_confirmed to eva@example.pt")
	if m := s.latest(t, "eva@example.pt"); m.Subject != "Tu sesión está confirmada" {
		t.Errorf("subject %q", m.Subject)
	}

	// It is decided: nothing more happens, and nothing more is sent.
	for _, path := range []string{"/confirm", "/decline"} {
		wantError(t, s.post(t, "/"+row.ID.String()+path, nil), http.StatusConflict, "invalid_transition")
	}
	s.worked(t, 0)

	wantError(t, s.post(t, "/"+uuid.NewString()+"/confirm", nil), http.StatusNotFound, "appointment_not_found")
	theirs := s.seed(t, s.bArtist, s.client(t, s.b.ID, sqlc.CreateClientWithIDParams{}), "requested", on(20, 10))
	wantError(t, s.post(t, "/"+theirs.String()+"/confirm", nil), http.StatusNotFound, "appointment_not_found")
}

// What the visitor typed is matched when staff confirm, and the client found stays as it is.
// One who asked through their personal link is matched with nobody.
func TestConfirmMatches(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	phone, email := "+351912345678", "stored@example.pt"
	known := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana Segredo", PhoneE164: &phone, Email: &email})
	_, row := s.booked(t, "", s.asked(flash, on(20, 10), map[string]any{"name": "Rosa", "phone": phone, "email": "rosa@example.pt"}))
	if got := s.confirm(t, row.ID); got.Client.Created || got.Client.Id != known || got.Client.Name != "Ana Segredo" {
		t.Errorf("client %+v, want the one with that phone", got.Client)
	}
	if got := s.text(t, `SELECT concat_ws(' ', name, email) FROM clients WHERE id = $1`, known); got != "Ana Segredo stored@example.pt" {
		t.Errorf("the client is now %q", got)
	}
	// The mail goes to who asked, and does not say whose phone that is.
	wantMails(t, s.worked(t, 3), "appointment_confirmed to rosa@example.pt")
	if m := s.latest(t, "rosa@example.pt"); strings.Contains(m.Text+m.HTML, "Ana") || !strings.HasPrefix(m.Text, "Hi Rosa!") {
		t.Errorf("the mail:\n%s", m.Text)
	}

	id := s.seed(t, s.artist, known, "requested", on(21, 10))
	before := s.clients(t)
	if got := s.confirm(t, id); got.Client.Created || got.Client.Id != known {
		t.Errorf("client %+v", got.Client)
	}
	if after := s.clients(t); after != before {
		t.Errorf("clients %q, want %q", after, before)
	}
}

// Two requests of one new person, confirmed at once for two artists, are one client.
func TestConfirmTwoAtOnce(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	want[artistBody](t, s.call(t, s.other, http.MethodPut, artistPath(s.other), artistInput("Ana", everyDay()...)), http.StatusOK)
	s.align(t)
	for i := range 5 {
		handle := map[string]any{"phone": nil, "instagram": "eva.sol" + string(rune('a'+i))}
		_, one := s.booked(t, "", s.asked(flash, on(20+i, 10), handle))
		handle["artistId"] = s.other.id
		_, two := s.booked(t, "", s.asked(flash, on(20+i, 12), handle))
		confirm := func(id uuid.UUID) func() error {
			return func() error {
				_, err := s.svc.ConfirmBooking(context.Background(), s.owner.as("owner"), id)
				return err
			}
		}
		errs, _ := together(confirm(one.ID), confirm(two.ID))
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
		if a, b := s.row(t, one.ID).ClientID, s.row(t, two.ID).ClientID; *a != *b {
			t.Fatalf("round %d: clients %s and %s", i, a, b)
		}
	}
}

func TestConfirmWithoutEmail(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	_, row := s.booked(t, "", s.asked(flash, on(20, 10), map[string]any{"phone": "+351912345678", "note": "sou diabética", "locale": "pt-PT"}))
	s.worked(t, 2)
	if got := s.confirm(t, row.ID); !got.Appointment.ContactByHand {
		t.Error("no contactByHand")
	}
	before := s.links(t)
	wantMails(t, s.worked(t, 1))
	if after := s.links(t); after != before {
		t.Errorf("a mail to nobody made a link: %s, was %s", after, before)
	}

	msg := s.message(t, row.ID, "confirmed")
	raw := linkIn(t, msg.Text)
	if msg.Text != `Olá Eva!

alpha confirmou a tua sessão.

Serviço: Flash
Artista: Rui
Quando: quarta, 20 de janeiro, 10:00 às 11:00 (hora de Lisboa)
Sinal: 20 €

Antes da sessão, preenche a ficha na página da marcação.

Se não puderes vir, cancela a marcação neste link.

Ver a marcação:
http://app.test/alpha/booking/`+raw {
		t.Errorf("the text:\n%s", msg.Text)
	}
	if msg.WhatsappUrl == nil {
		t.Fatal("no WhatsApp link")
	}
	u, err := url.Parse(*msg.WhatsappUrl)
	if err != nil || u.Host != "wa.me" || u.Path != "/351912345678" || u.Query().Get("text") != msg.Text {
		t.Errorf("the WhatsApp link is %s, %v", *msg.WhatsappUrl, err)
	}
	if got := s.look(t, raw); got.Status != "confirmed" {
		t.Errorf("the link shows %s", got.Status)
	}
	// Each opening has a link of its own, and the earlier one still works.
	if again := linkIn(t, s.message(t, row.ID, "confirmed").Text); again == raw {
		t.Error("the same link twice")
	}
	s.look(t, raw)
	s.worked(t, 0)
}

// The text says what the session is now, or there is none.
func TestMessageKindsFitTheSession(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	kinds := []string{"request_received", "confirmed", "declined", "expired", "moved", "cancelled_by_studio"}
	check := func(name string, id uuid.UUID, fits ...string) {
		t.Helper()
		before := s.links(t)
		for _, kind := range kinds {
			if slices.Contains(fits, kind) {
				continue
			}
			wantError(t, s.post(t, "/"+id.String()+"/message", map[string]any{"kind": kind}), http.StatusConflict, "invalid_transition")
		}
		if after := s.links(t); after != before {
			t.Errorf("%s: a refusal made a link", name)
		}
		for _, kind := range fits {
			if msg := s.message(t, id, kind); msg.Text == "" {
				t.Errorf("%s %s: %+v", name, kind, msg)
			}
		}
	}
	_, open := s.booked(t, "", s.asked(flash, on(20, 10), nil))
	check("open", open.ID, "request_received", "moved")
	check("confirmed", s.seed(t, s.artist, client, "confirmed", on(20, 12)), "confirmed", "moved")
	check("completed", s.seed(t, s.artist, client, "completed", on(11, 12)))
	check("expired", s.stale(t, s.artist, on(20, 14), testNow), "expired") // not marked so yet
	cancelled := s.seed(t, s.artist, client, "confirmed", on(20, 16))
	want[api.Appointment](t, s.post(t, "/"+cancelled.String()+"/cancel", nil), http.StatusOK)
	check("cancelled", cancelled, "cancelled_by_studio")
	got, theirs := s.booked(t, "", s.asked(flash, on(21, 10), nil))
	want[api.PublicAppointment](t, s.callOff(t, got.Token), http.StatusOK)
	check("cancelled by the client", theirs.ID)

	// Neither of these is a client's.
	for _, kind := range []string{"request_new", "cancelled_by_client", "h48", ""} {
		wantError(t, s.post(t, "/"+open.ID.String()+"/message", map[string]any{"kind": kind}), http.StatusBadRequest, "invalid_request")
	}
	wantError(t, s.post(t, "/"+uuid.NewString()+"/message", map[string]any{"kind": "confirmed"}), http.StatusNotFound, "appointment_not_found")
	// No phone, no WhatsApp; the text is there to copy.
	if msg := s.message(t, cancelled, "cancelled_by_studio"); msg.WhatsappUrl != nil || !strings.Contains(msg.Text, "alpha has cancelled your booking") {
		t.Errorf("no phone: %+v", msg)
	}
}

func TestConfirmExpired(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	for i, path := range []string{"/confirm", "/decline"} {
		_, row := s.booked(t, "", s.asked(flash, on(20, 10+i), nil))
		s.offset.Add(int64(48 * time.Hour))
		before := s.clients(t)
		wantError(t, s.post(t, "/"+row.ID.String()+path, nil), http.StatusConflict, "invalid_transition")
		s.isExpired(t, row.ID)
		if after := s.clients(t); after != before {
			t.Errorf("clients %q, want %q", after, before)
		}
	}
}

func TestDecline(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	ask := func(hour int, change map[string]any) uuid.UUID {
		in := map[string]any{"locale": "pt-PT"}
		for k, v := range change {
			in[k] = v
		}
		_, row := s.booked(t, "", s.asked(flash, on(20, hour), in))
		s.worked(t, 2)
		return row.ID
	}
	id := ask(10, map[string]any{"email": "eva@example.pt"})
	path := "/" + id.String() + "/decline"
	for _, bad := range []string{strings.Repeat("ã", 501), "a\x00b"} {
		wantError(t, s.post(t, path, map[string]any{"message": bad}), http.StatusUnprocessableEntity, "invalid_message")
	}
	got := want[api.Appointment](t, s.post(t, path, map[string]any{"message": " Estou de <b>férias</b>.\r\nVolta em março! "}), http.StatusOK)
	if got.Status != "declined" || got.Client != nil || got.ExpiresAt != nil || got.Revision != 2 {
		t.Errorf("declined: %+v", got)
	}
	wantMails(t, s.worked(t, 1), "appointment_declined to eva@example.pt")
	m := s.latest(t, "eva@example.pt")
	raw := linkIn(t, m.Text)
	if m.Subject != "O teu pedido não foi aceite" || m.Text != `Olá Eva!

alpha não pode aceitar o teu pedido de marcação.

Mensagem do estúdio:
Estou de <b>férias</b>.
Volta em março!

Serviço: Flash
Artista: Rui
Quando: quarta, 20 de janeiro, 10:00 às 11:00 (hora de Lisboa)

Ver a marcação:
http://app.test/alpha/booking/`+raw+"\n" {
		t.Errorf("%q:\n%s", m.Subject, m.Text)
	}
	if !strings.Contains(m.HTML, "Estou de &lt;b&gt;férias&lt;/b&gt;.<br>Volta em março!") {
		t.Errorf("the html:\n%s", m.HTML)
	}
	// Nobody became a client, and the public page does not have the studio's words.
	if got := s.clients(t); got != "0 clients, 0 assigned" {
		t.Error(got)
	}
	if body := s.visit(t, bookings+"/"+raw).Body.String(); strings.Contains(body, "férias") || !strings.Contains(body, "declined") {
		t.Errorf("the public page: %s", body)
	}

	// Its time is free again. Without words, or with blank ones, the mail has none.
	for i, body := range []any{nil, map[string]any{}, map[string]any{"message": " \n "}} {
		id := ask(10, map[string]any{"email": []string{"a@example.pt", "b@example.pt", "c@example.pt"}[i]})
		want[api.Appointment](t, s.post(t, "/"+id.String()+"/decline", body), http.StatusOK)
		s.worked(t, 1)
		all := s.mail.All()
		if m := all[len(all)-1]; m.Purpose != "appointment_declined" || strings.Contains(m.Text, "Mensagem") {
			t.Errorf("body %v: %s\n%s", body, m.Purpose, m.Text)
		}
	}
	// With no email, the words wait for staff to open the text.
	id = ask(12, nil)
	want[api.Appointment](t, s.post(t, "/"+id.String()+"/decline", map[string]any{"message": "Volta em março!"}), http.StatusOK)
	wantMails(t, s.worked(t, 1))
	if msg := s.message(t, id, "declined"); !strings.Contains(msg.Text, "Mensagem do estúdio:\nVolta em março!\n") {
		t.Errorf("the text:\n%s", msg.Text)
	}
}

func TestExpirySweep(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	_, row := s.booked(t, "", s.asked(flash, on(20, 10), map[string]any{"email": "eva@example.pt", "locale": "pt-PT"}))
	s.worked(t, 2)
	wantMails(t, s.tick(t, 0))
	if got := s.row(t, row.ID); got.Status != "requested" {
		t.Fatalf("the request is %s with two days to go", got.Status)
	}
	s.offset.Store(int64(48 * time.Hour))
	wantMails(t, s.tick(t, 1), "appointment_expired to eva@example.pt")
	s.isExpired(t, row.ID)
	if m := s.latest(t, "eva@example.pt"); m.Subject != "O teu pedido expirou" || !strings.Contains(m.Text, "O teu pedido de marcação a alpha expirou") {
		t.Errorf("%q:\n%s", m.Subject, m.Text)
	}
	if !slices.Contains(s.starts(t, flash, "2027-01-20", 1), "01-20 10:00") {
		t.Error("its time is not free")
	}
	wantMails(t, s.tick(t, 0)) // worked, and nothing to do
}

// A studio's tick waits to run once, however often the clock asks for it; one that is done
// does not stop the next.
func TestOneTickAtATime(t *testing.T) {
	s := newSite(t)
	for range 3 {
		s.enqueue(t, agenda.AgendaTickArgs{TenantID: s.a.ID})
	}
	s.worked(t, 1)
	s.enqueue(t, agenda.AgendaTickArgs{TenantID: s.a.ID})
	s.worked(t, 1)
}

func TestExpiredByNewRequest(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	_, first := s.booked(t, "", s.asked(flash, on(20, 10), map[string]any{"email": "eva@example.pt"}))
	s.worked(t, 2)
	s.offset.Store(int64(48 * time.Hour))
	s.booked(t, "", s.asked(flash, on(20, 10), map[string]any{"email": "ana@example.pt"}))
	s.isExpired(t, first.ID)
	wantMails(t, s.worked(t, 3), "appointment_expired to eva@example.pt",
		"appointment_request_received to ana@example.pt", "appointment_request_new to "+artistAddress)
	wantMails(t, s.tick(t, 0))
}

// Thirty days after their end, the requests that never became a client's are deleted, with
// their links. What is a client's stays.
func TestPurgeRequests(t *testing.T) {
	s := newSite(t)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	store := func(status string, start time.Time, of *uuid.UUID) uuid.UUID {
		id := s.stale(t, s.other, start, testNow.Add(time.Hour))
		if status != "requested" {
			s.hold(t, `UPDATE appointments SET status = $2, expires_at = NULL, client_id = $3,
				cancelled_by = CASE WHEN $2 = 'cancelled' THEN 'client' END WHERE id = $1`, id, status, of)()
		}
		s.link(t, id)
		return id
	}
	long, short := testNow.AddDate(0, 0, -30).Add(-time.Hour), testNow.AddDate(0, 0, -30).Add(-59*time.Minute)
	var gone, kept []uuid.UUID
	for i, status := range []string{"declined", "expired", "cancelled"} {
		gone = append(gone, store(status, long, nil))
		kept = append(kept, store(status, long.AddDate(0, 0, -i), &client), store(status, short, nil))
	}
	kept = append(kept, store("requested", long, nil))
	theirs := s.seedTheirs(t, long)
	theirsExists := func() bool {
		return s.rows(t, s.b.ID, func(q *sqlc.Queries) (int, error) {
			_, err := q.GetAppointment(context.Background(), theirs)
			if errors.Is(err, pgx.ErrNoRows) {
				return 0, nil
			}
			return 1, err
		}) == 1
	}
	s.enqueue(t, agenda.PurgeRequestsArgs{TenantID: s.a.ID})
	wantMails(t, s.worked(t, 1))
	if !theirsExists() {
		t.Error("alpha's purge deleted beta's request")
	}
	exist := func(id uuid.UUID) string {
		return s.text(t, `SELECT (SELECT count(*) FROM appointments WHERE id = $1) || ' ' || (SELECT count(*) FROM appointment_links WHERE appointment_id = $1)`, id)
	}
	for i, id := range gone {
		if got := exist(id); got != "0 0" {
			t.Errorf("request %d and its link: %s, want none", i, got)
		}
	}
	for i, id := range kept {
		if got := exist(id); got != "1 1" {
			t.Errorf("kept session %d and its link: %s, want both", i, got)
		}
	}
	// The nightly job purges every studio.
	s.enqueue(t, agenda.PurgeAllRequestsArgs{})
	wantMails(t, s.worked(t, 3))
	if theirsExists() {
		t.Error("beta's old request is still there")
	}
}

// seedTheirs stores an expired request of beta's, with no client, straight to the database.
func (s site) seedTheirs(t *testing.T, start time.Time) uuid.UUID {
	t.Helper()
	name, phone := "Old", "+351911111111"
	var id uuid.UUID
	s.system(t, s.b.ID, func(ctx context.Context, q *sqlc.Queries) error {
		row, err := q.CreateAppointment(ctx, sqlc.CreateAppointmentParams{
			TenantID: s.b.ID, ArtistUserID: s.bArtist.id, ServiceName: "Flash", StartsAt: start, EndsAt: start.Add(time.Hour),
			Status: "expired", TimeSetAt: testNow, Name: &name, PhoneE164: &phone,
		})
		id = row.ID
		return err
	})
	return id
}

// Someone matched by their Instagram handle who typed a new number is written to on that one
// (ruling R41).
func TestWhatsAppUsesTheSessionsPhone(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	handle, stored := "eva.sol", "+351913333333"
	known := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana Segredo", InstagramHandle: &handle, PhoneE164: &stored})
	_, row := s.booked(t, "", s.asked(flash, on(20, 10), map[string]any{"name": "Eva Sol", "phone": "+351912345678", "instagram": handle}))
	if got := s.confirm(t, row.ID); got.Client.Id != known {
		t.Fatalf("matched %+v", got.Client)
	}
	const chat = "https://wa.me/351912345678?text=Hi%20Eva%21"
	if msg := s.message(t, row.ID, "confirmed"); msg.WhatsappUrl == nil || !strings.HasPrefix(*msg.WhatsappUrl, chat) {
		t.Errorf("the message goes to %s", str(msg.WhatsappUrl))
	}
	a := want[api.Appointment](t, s.call(t, s.artist, http.MethodGet, appointments+"/"+row.ID.String(), nil), http.StatusOK)
	if str(a.WhatsappUrl) != chat {
		t.Errorf("the session's link is %s", str(a.WhatsappUrl))
	}
}

// The console's list of requests has every open one, whatever the week shown.
func TestAgendaRequests(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	week := "/agenda?from=2027-01-11T00:00:00Z&to=2027-01-18T00:00:00Z"
	agendaOf := func(query string) api.Agenda {
		t.Helper()
		return want[api.Agenda](t, s.call(t, s.assistant, http.MethodGet, week+query, nil), http.StatusOK)
	}
	if got := agendaOf(""); got.Requests == nil || len(got.Requests) != 0 || s.paused(t) != "" {
		t.Errorf("no requests: %+v, paused by %s", got.Requests, s.paused(t))
	}
	_, later := s.booked(t, "", s.asked(flash, on(28, 10), map[string]any{"note": "Uma rosa", "email": "eva@example.pt"}))
	_, sooner := s.booked(t, "", s.asked(flash, on(14, 10), nil)) // expires 2 hours before
	other := s.stale(t, s.other, on(15, 10), testNow.Add(time.Hour))
	s.stale(t, s.artist, on(15, 10), testNow) // over, and nothing has marked it yet
	ids := func(list []api.Appointment) []uuid.UUID {
		out := []uuid.UUID{}
		for i := range list {
			out = append(out, list[i].Id)
		}
		return out
	}
	got := agendaOf("")
	if !slices.Equal(ids(got.Requests), []uuid.UUID{other, sooner.ID, later.ID}) {
		t.Fatalf("requests %v, want %v", ids(got.Requests), []uuid.UUID{other, sooner.ID, later.ID})
	}
	last := got.Requests[2]
	if last.ExpiresAt == nil || !last.ExpiresAt.Equal(*later.ExpiresAt) || last.Contact == nil || last.Contact.Name != "Eva Sol" || str(last.ClientNote) != "Uma rosa" ||
		last.ContactByHand || !got.Requests[1].ContactByHand {
		t.Errorf("the last request: %+v", last)
	}
	if !slices.Contains(ids(got.Appointments), sooner.ID) {
		t.Error("the week does not show its request")
	}
	if got := ids(agendaOf("&artistId=" + s.artist.id.String()).Requests); !slices.Equal(got, []uuid.UUID{sooner.ID, later.ID}) {
		t.Errorf("one artist's requests: %v", got)
	}

	for i := range 17 {
		s.stale(t, s.other, on(16, 1).Add(time.Duration(i)*time.Hour), testNow.Add(time.Hour))
		if i == 15 && s.paused(t) != "" {
			t.Error("paused with 19 requests")
		}
	}
	if why := s.paused(t); why != api.BookingPauseReasonOpenRequests {
		t.Errorf("why with 20 requests: %s", why)
	}
}
