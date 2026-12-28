package agenda_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/platform/mailer"
)

const (
	reminders = "/agenda/reminders"
	anaMail   = "ana@example.pt"
	anaPhone  = "+351912345678"
)

// setClock moves the agenda's clock to now.
func (s site) setClock(now time.Time) { s.offset.Store(int64(now.Sub(testNow))) }

// ana is a client of alpha who has an email.
func (s site) ana(t *testing.T) uuid.UUID {
	t.Helper()
	email, locale := anaMail, "pt-PT"
	return s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Ana Segredo", Email: &email, Locale: &locale})
}

// noEmail is a client of alpha who has a phone and no email.
func (s site) noEmail(t *testing.T) uuid.UUID {
	t.Helper()
	phone, locale := anaPhone, "pt-PT"
	return s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Rosa Lima", PhoneE164: &phone, Locale: &locale})
}

// session books an hour with alpha's artist, now, with no mail about it.
func (s site) session(t *testing.T, client uuid.UUID, start time.Time) uuid.UUID {
	t.Helper()
	return want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, start, map[string]any{
		"clientId": client, "notifyClient": false,
	})), http.StatusCreated).Appointment.Id
}

// queue makes alpha's reminders that are due, and leaves their mails waiting.
func (s site) queue(t *testing.T) {
	t.Helper()
	if err := agenda.QueueReminders(s.svc, context.Background(), s.a.ID); err != nil {
		t.Fatal(err)
	}
}

// reminders are alpha's, as "kind state", by the start they were made for.
func (s site) reminders(t *testing.T) string {
	t.Helper()
	return s.text(t, `SELECT coalesce(string_agg(kind || ' ' || state, ', ' ORDER BY starts_at, kind), '') FROM appointment_reminders`)
}

func (s site) wantReminders(t *testing.T, want string) {
	t.Helper()
	if got := s.reminders(t); got != want {
		t.Fatalf("the reminders are %q, want %q", got, want)
	}
}

// again makes the mail that waits, or failed, ready to be worked, as if it had been tried
// attempts times.
func (s site) again(t *testing.T, attempts int) {
	t.Helper()
	s.hold(t, `UPDATE river_job SET state = 'available', scheduled_at = now(), attempt = $1
		WHERE kind = 'send_appointment_email' AND state IN ('scheduled', 'retryable')`, attempts)()
}

// The agenda ticks four times an hour, and each reminder goes out once. It says what the mail
// that confirmed the session said, and has a link of its own.
func TestReminderOnce(t *testing.T) {
	s := newSite(t)
	want[artistBody](t, s.call(t, s.artist, http.MethodPut, artistPath(s.artist), artistInput("Rui")), http.StatusOK)
	id := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(20, 15), map[string]any{
		"clientId": s.ana(t), "notifyClient": false, "priceCents": 8000, "depositCents": 2050,
	})), http.StatusCreated).Appointment.Id
	for i, kind := range []string{"h48", "h24"} {
		for j := range 3 {
			s.setClock(on(18+i, 16).Add(time.Duration(j) * 15 * time.Minute))
			if j == 0 {
				wantMails(t, s.tick(t, 1), "appointment_"+kind+" to "+anaMail)
			} else {
				wantMails(t, s.tick(t, 0))
			}
		}
		m := s.latest(t, anaMail)
		raw := linkIn(t, m.Text)
		if m.Subject != "Lembrete da tua sessão" || m.FromName != "alpha" || m.Text != `Olá Ana!

alpha lembra-te da tua sessão. Até já!

Serviço: Tattoo
Artista: Rui
Quando: quarta, 20 de janeiro, 15:00 às 16:00 (hora de Lisboa)
Sinal: 20,50 €

Antes da sessão, preenche a ficha na página da marcação.

Se não puderes vir, cancela a marcação neste link.

Ver a marcação:
http://app.test/alpha/booking/`+raw+"\n" {
			t.Errorf("%q from %q:\n%s", m.Subject, m.FromName, m.Text)
		}
		if got := s.opens(t, raw); got != id {
			t.Errorf("the link opens %s, want %s", got, id)
		}
	}
	s.wantReminders(t, "h24 sent, h48 sent")
}

// While a reminder's mail waits, a tick adds none. When its job is gone and nothing was sent,
// as when a server of the version before took a kind it does not know, the next tick queues it
// again.
func TestReminderQueuedAgain(t *testing.T) {
	s := newSite(t)
	s.session(t, s.ana(t), on(20, 15))
	s.setClock(on(18, 16))
	for range 3 {
		s.queue(t)
	}
	if got := s.jobStates(t); got != "available 0 0" {
		t.Fatalf("the jobs are %q, want one that waits", got)
	}
	s.hold(t, `UPDATE river_job SET state = 'completed', finalized_at = now(), attempt = 1 WHERE kind = 'send_appointment_email'`)()
	s.wantReminders(t, "h48 queued")
	wantMails(t, s.tick(t, 1), "appointment_h48 to "+anaMail)
	s.wantReminders(t, "h48 sent")
	wantMails(t, s.tick(t, 0))
}

// A session that moves takes its reminder with it: the old time is never sent, and the new one
// has a reminder of its own.
func TestReminderAfterMove(t *testing.T) {
	s := newSite(t)
	id := s.session(t, s.ana(t), on(20, 15))
	s.setClock(on(18, 16))
	s.queue(t)
	want[api.AppointmentSaved](t, s.post(t, "/"+id.String()+"/move", moveTo(on(25, 11), nil)), http.StatusOK)
	wantMails(t, s.worked(t, 2), "appointment_moved to "+anaMail)
	s.wantReminders(t, "h48 skipped")
	s.setClock(on(23, 12))
	wantMails(t, s.tick(t, 1), "appointment_h48 to "+anaMail)
	if m := s.latest(t, anaMail); !strings.Contains(m.Text, "segunda, 25 de janeiro, 11:00") {
		t.Errorf("the mail:\n%s", m.Text)
	}
	s.wantReminders(t, "h48 skipped, h48 sent")
}

func TestReminderAfterCancel(t *testing.T) {
	s := newSite(t)
	id := s.session(t, s.ana(t), on(20, 15))
	s.setClock(on(18, 16))
	s.queue(t)
	want[api.Appointment](t, s.post(t, "/"+id.String()+"/cancel", nil), http.StatusOK)
	wantMails(t, s.worked(t, 2), "appointment_cancelled_by_studio to "+anaMail)
	s.wantReminders(t, "h48 skipped")
	wantMails(t, s.tick(t, 0))
}

// A reminder is not the session's last mail: the news that still waits goes out too.
func TestReminderDoesNotSilenceConfirmation(t *testing.T) {
	s := newSite(t)
	id := s.session(t, s.ana(t), on(20, 15))
	s.setClock(on(18, 16))
	want[api.AppointmentSaved](t, s.post(t, "/"+id.String()+"/move", moveTo(on(21, 10), nil)), http.StatusOK)
	before := s.row(t, id).ClientMailRevision
	s.setClock(on(19, 11))
	s.queue(t)
	s.wantReminders(t, "h48 queued")
	if after := s.row(t, id).ClientMailRevision; before == nil || after == nil || *before != *after {
		t.Errorf("client_mail_revision was %v and is %v", before, after)
	}
	wantMails(t, s.worked(t, 2), "appointment_h48 to "+anaMail, "appointment_moved to "+anaMail)
}

// With no email there is a card for staff, with a text to send and a link that opens. The same
// when the email went away while the mail waited.
func TestReminderWithoutEmail(t *testing.T) {
	s := newSite(t)
	id := s.session(t, s.noEmail(t), on(20, 15))
	s.setClock(on(18, 16))
	wantMails(t, s.tick(t, 0))
	s.wantReminders(t, "h48 to_send")
	if n := s.links(t); n != "0" {
		t.Errorf("%s links before anyone opened the text", n)
	}
	cards := s.cards(t)
	if len(cards) != 1 || cards[0].Kind != api.ReminderKindH48 || cards[0].AppointmentId != id {
		t.Fatalf("the queue is %+v", cards)
	}
	var texts []string
	for range 2 { // each has a link of its own
		msg := s.open(t, cards[0].Id)
		if !strings.HasPrefix(msg.Text, "Olá Rosa!\n\nalpha lembra-te da tua sessão. Até já!") {
			t.Errorf("the text:\n%s", msg.Text)
		}
		if got := s.look(t, linkIn(t, msg.Text)); got.Status != "confirmed" {
			t.Errorf("the link shows %+v", got)
		}
		if to := "https://wa.me/351912345678?text="; msg.WhatsappUrl == nil || !strings.HasPrefix(*msg.WhatsappUrl, to) {
			t.Fatalf("whatsappUrl = %v, want one of %s", msg.WhatsappUrl, to)
		} else if u, err := url.Parse(*msg.WhatsappUrl); err != nil || u.Query().Get("text") != msg.Text {
			t.Errorf("%s does not have the text typed in", *msg.WhatsappUrl)
		}
		texts = append(texts, msg.Text)
	}
	if texts[0] == texts[1] {
		t.Error("the same link twice")
	}
	s.wantReminders(t, "h48 to_send") // until it is marked

	client := s.ana(t)
	s.session(t, client, on(21, 15))
	s.setClock(on(19, 16)) // the first session has its 24 h reminder by now too
	s.hold(t, `UPDATE appointments SET time_set_at = $1, confirmed_at = $1`, testNow)()
	s.queue(t)
	s.hold(t, `UPDATE clients SET email = NULL WHERE id = $1`, client)()
	wantMails(t, s.worked(t, 1))
	s.wantReminders(t, "h24 to_send, h48 to_send, h48 to_send")
}

// A mail that its service refuses is not tried again: staff send it by hand.
func TestReminderRefusedBecomesCard(t *testing.T) {
	s := newSite(t)
	s.session(t, s.ana(t), on(20, 15))
	s.setClock(on(18, 16))
	broken := s.with(t, failing{fmt.Errorf("%w: answered 422", mailer.ErrRefused)})
	wantMails(t, broken.tick(t, 1))
	if got := s.jobStates(t); got != "completed 1 0" {
		t.Errorf("the job is %q, want done with no error", got)
	}
	s.wantReminders(t, "h48 to_send")
	if n := s.links(t); n != "0" {
		t.Errorf("%s links of a mail that was never sent", n)
	}
	wantMails(t, s.tick(t, 0))
}

// A mail that fails is tried 8 times, and is then for staff to send. Nobody knows which of
// them arrived, so their links stay.
func TestReminderLastTryBecomesCard(t *testing.T) {
	s := newSite(t)
	s.session(t, s.ana(t), on(20, 15))
	s.setClock(on(18, 16))
	broken := s.with(t, failing{errors.New("the mail service is down")})
	broken.tick(t, 1)
	if got := s.jobStates(t); got != "retryable 1 1" {
		t.Fatalf("the job is %q, want one to try again", got)
	}
	s.wantReminders(t, "h48 queued")
	broken.tick(t, 0) // it still waits: none is added
	if n := s.text(t, `SELECT max_attempts::text FROM river_job WHERE kind = 'send_appointment_email'`); n != "8" {
		t.Errorf("%s attempts, want 8", n)
	}
	s.again(t, 7)
	broken.worked(t, 1)
	if got := s.jobStates(t); got != "discarded 8 2" {
		t.Errorf("the job is %q, want given up", got)
	}
	s.wantReminders(t, "h48 to_send")
	if n := s.links(t); n != "2" {
		t.Errorf("%s links, want one for each try", n)
	}
	wantMails(t, s.tick(t, 0))
}

// The same when the mail could not even be written.
func TestReminderNeverWrittenBecomesCard(t *testing.T) {
	s := newSite(t)
	s.session(t, s.ana(t), on(20, 15))
	s.setClock(on(18, 16))
	s.queue(t)
	if _, err := s.d.Owner.Exec(t.Context(), `REVOKE INSERT ON appointment_links FROM app_runtime`); err != nil {
		t.Fatal(err)
	}
	wantMails(t, s.worked(t, 1))
	s.wantReminders(t, "h48 queued")
	s.again(t, 7)
	wantMails(t, s.worked(t, 1))
	s.wantReminders(t, "h48 to_send")
}

// A rate limit is no failure, on the last try either: the mail waits, and goes out.
func TestReminderRateLimited(t *testing.T) {
	s := newSite(t)
	s.session(t, s.ana(t), on(20, 15))
	s.setClock(on(18, 16))
	s.mail.RateLimitNext(2, time.Minute)
	wantMails(t, s.tick(t, 1))
	if got := s.jobStates(t); got != "scheduled 0 0" {
		t.Errorf("the job is %q, want scheduled with no attempt spent and no error", got)
	}
	wantMails(t, s.tick(t, 0)) // it still waits
	s.again(t, 7)
	wantMails(t, s.worked(t, 1))
	if got := s.jobStates(t); got != "scheduled 7 0" {
		t.Errorf("the job is %q, want scheduled", got)
	}
	s.wantReminders(t, "h48 queued")
	if n := s.links(t); n != "0" {
		t.Errorf("%s links of a mail that was never sent", n)
	}
	s.again(t, 7)
	wantMails(t, s.worked(t, 1), "appointment_h48 to "+anaMail)
	s.wantReminders(t, "h48 sent")
}

// A second job, which a tick adds when it reads a reminder just before the first one's mail is
// noted, finds that there is nothing left to do.
func TestReminderJobAfterTheFirst(t *testing.T) {
	s := newSite(t)
	client := s.ana(t)
	s.setClock(on(18, 20))
	for i, state := range []string{"queued", "sent", "to_send", "done", "skipped"} {
		start := on(20, 10+i)
		session := s.seed(t, s.artist, client, "confirmed", start)
		id := s.remind(t, session, agenda.KindH48, state)
		s.enqueue(t, agenda.SendAppointmentEmailArgs{TenantID: s.a.ID, AppointmentID: session, Mail: agenda.KindH48, StartsAt: start})
		mails := s.worked(t, 1)
		if state == "queued" { // the first, whose arguments are no different
			wantMails(t, mails, "appointment_h48 to "+anaMail)
			state = "sent"
		} else if len(mails) != 0 {
			t.Errorf("a reminder that is %s was mailed: %q", state, mails)
		}
		if got := s.stateOf(t, id); got != state {
			t.Errorf("a reminder that was %s is %s", state, got)
		}
	}
}

func (s site) stateOf(t *testing.T, id uuid.UUID) string {
	t.Helper()
	return s.text(t, `SELECT state FROM appointment_reminders WHERE id = $1`, id)
}

// stopping is a mailer that ends the job's context as it answers err.
type stopping struct {
	stop context.CancelFunc
	err  error
}

func (m stopping) Send(context.Context, mailer.Message) error { m.stop(); return m.err }

// What became of a mail is stored though the job's time ended with the send.
func TestReminderSettledAfterItsTime(t *testing.T) {
	for _, c := range []struct {
		name, want string
		err        error
	}{{"taken", "sent", nil}, {"the last try fails", "to_send", context.DeadlineExceeded}} {
		t.Run(c.name, func(t *testing.T) {
			s := newSite(t)
			start := on(20, 15)
			session := s.session(t, s.ana(t), start)
			s.setClock(on(18, 16))
			s.queue(t)
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			err := agenda.SendReminder(s.with(t, stopping{stop, c.err}).svc, ctx, agenda.SendAppointmentEmailArgs{
				TenantID: s.a.ID, AppointmentID: session, Mail: agenda.KindH48, StartsAt: start,
			}, true)
			if !errors.Is(err, c.err) || ctx.Err() == nil {
				t.Errorf("err = %v, want %v, and the context ended: %v", err, c.err, ctx.Err())
			}
			s.wantReminders(t, "h48 "+c.want)
		})
	}
}

// Only a reminder that waits for its mail is settled: what staff, or another job, said stays.
func TestReminderSettledOnce(t *testing.T) {
	s := newSite(t)
	client := s.ana(t)
	for i, state := range []string{"queued", "sent", "to_send", "done", "skipped"} {
		id := s.remind(t, s.seed(t, s.artist, client, "confirmed", on(20, 9+i)), agenda.KindH48, state)
		for _, to := range []string{"sent", "to_send", "skipped"} {
			agenda.SettleReminder(s.svc, t.Context(), s.a.ID, id, to)
			if state == "queued" {
				state = to
			}
			if got := s.stateOf(t, id); got != state {
				t.Errorf("a reminder that was %s is %s, settled as %s", state, got, to)
			}
		}
	}
}

// The note that a mail went out is tried 3 times. When none is stored, that job does not send
// the mail twice all the same.
func TestReminderSentIsNoted(t *testing.T) {
	for _, c := range []struct {
		fails       int
		tries, want string
	}{{1, "2", "sent"}, {2, "3", "sent"}, {9, "3", "queued"}} {
		t.Run(fmt.Sprintf("%d fail", c.fails), func(t *testing.T) {
			s := newSite(t)
			s.session(t, s.ana(t), on(20, 15))
			s.setClock(on(18, 16))
			// What a sequence has counted stays when its transaction fails.
			if _, err := s.d.Owner.Exec(t.Context(), fmt.Sprintf(`
				CREATE SEQUENCE tries;
				GRANT USAGE ON SEQUENCE tries TO app_runtime;
				CREATE FUNCTION fail_first() RETURNS trigger LANGUAGE plpgsql AS
					'BEGIN IF nextval(''tries'') <= %d THEN RAISE EXCEPTION ''broken''; END IF; RETURN NEW; END';
				CREATE TRIGGER fail_first BEFORE UPDATE ON appointment_reminders FOR EACH ROW EXECUTE FUNCTION fail_first()`, c.fails)); err != nil {
				t.Fatal(err)
			}
			wantMails(t, s.tick(t, 1), "appointment_h48 to "+anaMail)
			if got := s.jobStates(t); got != "completed 1 0" {
				t.Errorf("the job is %q, want done", got)
			}
			if got := s.text(t, `SELECT last_value::text FROM tries`); got != c.tries {
				t.Errorf("%s tries, want %s", got, c.tries)
			}
			s.wantReminders(t, "h48 "+c.want)
		})
	}
}

// A client who was to hear from the studio and did not, because the mail waited too long, is
// worth a warning. One whose session changed is not, however late it is.
func TestReminderLapseIsAWarning(t *testing.T) {
	change := func(path string, body map[string]any) func(*testing.T, site, uuid.UUID) {
		return func(t *testing.T, s site, id uuid.UUID) {
			t.Helper()
			if rec := s.post(t, "/"+id.String()+path, body); rec.Code != http.StatusOK {
				t.Fatalf("%s = %d %s", path, rec.Code, rec.Body)
			}
		}
	}
	for _, c := range []struct {
		name          string
		kind          string
		start         time.Time
		queued, tried time.Time
		change        func(*testing.T, site, uuid.UUID)
		jobs          int
		level         string
	}{
		{"h48, a day before", "h48", on(20, 10), on(18, 20), on(19, 10), nil, 1, "WARN"},
		{"h24, as it starts", "h24", on(20, 10), on(19, 20), on(20, 10), nil, 1, "WARN"},
		{"aftercare, three days later", "aftercare", on(13, 10), on(14, 12), on(16, 11), nil, 1, "WARN"},
		{"moved", "h24", on(20, 10), on(19, 20), on(20, 10), change("/move", moveTo(on(25, 11), nil)), 2, "INFO"},
		{"cancelled", "h24", on(20, 10), on(19, 20), on(20, 10), change("/cancel", nil), 2, "INFO"},
		{"answered", "aftercare", on(13, 10), on(14, 12), on(16, 11), change("/outcome", map[string]any{"outcome": "no_show"}), 1, "INFO"},
		{"no text any more", "aftercare", on(13, 10), on(14, 12), on(16, 11), func(t *testing.T, s site, _ uuid.UUID) {
			t.Helper()
			s.savePolicies(t, s.owner, map[string]any{"aftercare": ""})
		}, 1, "INFO"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newSite(t)
			s.savePolicies(t, s.owner, nil)
			id := s.session(t, s.ana(t), c.start)
			s.setClock(c.queued)
			s.queue(t)
			s.wantReminders(t, c.kind+" queued")
			if c.change != nil {
				c.change(t, s, id)
			}
			s.setClock(c.tried)

			var log bytes.Buffer
			old := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
			defer slog.SetDefault(old)
			s.worked(t, c.jobs)
			s.wantReminders(t, c.kind+" skipped")

			var lines []string
			for line := range strings.Lines(log.String()) {
				if strings.Contains(line, `"kind":"`+c.kind+`"`) {
					lines = append(lines, line)
				}
			}
			if len(lines) != 1 {
				t.Fatalf("%d lines about the reminder, want 1:\n%s", len(lines), log.String())
			}
			for _, want := range []string{`"level":"` + c.level + `"`, s.a.ID.String(), id.String()} {
				if !strings.Contains(lines[0], want) {
					t.Errorf("the line has no %s: %s", want, lines[0])
				}
			}
			for _, secret := range []string{"Ana", "Segredo", "@"} {
				if strings.Contains(lines[0], secret) {
					t.Errorf("the line has %q: %s", secret, lines[0])
				}
			}
		})
	}
}

// A try at night waits for 09:00 in the studio, and spends no attempt.
func TestReminderQuietHours(t *testing.T) {
	s := newSite(t)
	s.session(t, s.ana(t), on(20, 15))
	s.setClock(on(19, 20))
	s.queue(t)
	for _, c := range []struct {
		now   time.Time
		hours int
	}{{on(19, 22), 11}, {on(20, 3), 6}} {
		s.setClock(c.now)
		wantMails(t, s.worked(t, 1))
		if got := s.jobStates(t); got != "scheduled 0 0" {
			t.Errorf("at %s the job is %q, want scheduled", c.now, got)
		}
		if ok := s.text(t, `SELECT (scheduled_at BETWEEN now() + make_interval(hours => $1, mins => -5) AND now() + make_interval(hours => $1, mins => 1))::text
			FROM river_job WHERE kind = 'send_appointment_email'`, c.hours); ok != "true" {
			t.Errorf("at %s the mail does not wait %d hours", c.now, c.hours)
		}
		s.wantReminders(t, "h24 queued")
		s.again(t, 0)
	}
	if n := s.links(t); n != "0" {
		t.Errorf("%s links of a mail that was not sent", n)
	}
	s.setClock(on(20, 9))
	wantMails(t, s.worked(t, 1), "appointment_h24 to "+anaMail)
}

// The care of the tattoo goes out once, the day after, to whoever came, while the studio has a
// text for it. The mail does not have the text: the session's page does.
func TestAftercare(t *testing.T) {
	s := newSite(t)
	client := s.ana(t)
	came := s.session(t, client, on(13, 10))
	missed := s.session(t, client, on(13, 14))
	s.session(t, client, on(13, 16))

	s.setClock(on(14, 12))
	wantMails(t, s.tick(t, 0)) // the studio has no text
	s.wantReminders(t, "")

	s.savePolicies(t, s.owner, nil)
	s.queue(t)
	s.wantReminders(t, "aftercare queued")
	want[api.Appointment](t, s.post(t, "/"+came.String()+"/outcome", map[string]any{"outcome": "completed"}), http.StatusOK)
	wantMails(t, s.worked(t, 2), "appointment_aftercare to "+anaMail) // and the client's score
	m := s.latest(t, anaMail)
	if raw := linkIn(t, m.Text); m.Subject != "Como cuidar da tua tatuagem" || m.Text != `Olá Ana!

Obrigado por vires. Os cuidados a ter, nas palavras do estúdio alpha, estão na página da tua sessão.

Serviço: Tattoo
Quando: quarta, 13 de janeiro, 10:00 às 11:00 (hora de Lisboa)

Ver a marcação:
http://app.test/alpha/booking/`+raw+"\n" {
		t.Errorf("%q:\n%s", m.Subject, m.Text)
	} else if got := s.look(t, raw); got.Policies == nil || got.Policies.Aftercare != "Lava com água." {
		t.Errorf("the page shows %+v", got.Policies)
	}
	wantMails(t, s.tick(t, 0))
	s.wantReminders(t, "aftercare sent")

	// Not to who did not come, whether that is known before or after it was queued.
	s.setClock(on(14, 16))
	s.queue(t)
	want[api.Appointment](t, s.post(t, "/"+missed.String()+"/outcome", map[string]any{"outcome": "no_show"}), http.StatusOK)
	wantMails(t, s.worked(t, 1))
	s.wantReminders(t, "aftercare sent, aftercare skipped")
	s.hold(t, `DELETE FROM river_job`)()
	s.setClock(on(14, 18))

	// Nor when the text went away while it waited.
	s.queue(t)
	s.wantReminders(t, "aftercare sent, aftercare skipped, aftercare queued")
	s.savePolicies(t, s.owner, map[string]any{"aftercare": ""})
	wantMails(t, s.worked(t, 1))
	s.wantReminders(t, "aftercare sent, aftercare skipped, aftercare skipped")
}

func TestNoAftercareAfterNoShow(t *testing.T) {
	s := newSite(t)
	s.savePolicies(t, s.owner, nil)
	id := s.session(t, s.ana(t), on(13, 10))
	s.setClock(on(14, 9))
	want[api.Appointment](t, s.post(t, "/"+id.String()+"/outcome", map[string]any{"outcome": "no_show"}), http.StatusOK)
	s.setClock(on(14, 12))
	wantMails(t, s.tick(t, 0))
	s.wantReminders(t, "")
}

// cards is the queue as staff see it, which has as many as the agenda says.
func (s site) cards(t *testing.T) []api.Reminder {
	t.Helper()
	got := want[api.ReminderQueue](t, s.call(t, s.assistant, http.MethodGet, reminders, nil), http.StatusOK)
	if got.TimeZone != "Europe/Lisbon" {
		t.Errorf("timeZone = %q", got.TimeZone)
	}
	for _, query := range []string{"", "&artistId=" + s.artist.id.String()} {
		week := want[api.Agenda](t, s.call(t, s.assistant, http.MethodGet, "/agenda?from=2027-06-01T00:00:00Z&to=2027-06-08T00:00:00Z"+query, nil), http.StatusOK)
		if week.RemindersToSend != len(got.Reminders) {
			t.Errorf("remindersToSend is %d and the queue has %d", week.RemindersToSend, len(got.Reminders))
		}
	}
	return got.Reminders
}

func (s site) open(t *testing.T, id uuid.UUID) api.AppointmentMessage {
	t.Helper()
	return want[api.AppointmentMessage](t, s.call(t, s.assistant, http.MethodPost, reminders+"/"+id.String()+"/message", nil), http.StatusOK)
}

// remind stores a reminder of alpha's session, for its start, straight to the database.
func (s site) remind(t *testing.T, session uuid.UUID, kind agenda.Kind, state string) uuid.UUID {
	t.Helper()
	start := s.row(t, session).StartsAt
	var id uuid.UUID
	s.system(t, s.a.ID, func(ctx context.Context, q *sqlc.Queries) error {
		if _, err := q.CreateReminder(ctx, sqlc.CreateReminderParams{
			TenantID: s.a.ID, AppointmentID: session, Kind: string(kind), StartsAt: start, State: state,
		}); err != nil {
			return err
		}
		row, err := q.GetSessionReminder(ctx, sqlc.GetSessionReminderParams{AppointmentID: session, Kind: string(kind), StartsAt: start})
		id = row.ID
		return err
	})
	return id
}

func TestReminderQueue(t *testing.T) {
	s := newSite(t)
	if got := s.cards(t); len(got) != 0 {
		t.Fatalf("the queue of a studio with none is %+v", got)
	}
	s.savePolicies(t, s.owner, nil)
	rosa, handle := s.noEmail(t), "bia"
	bia := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{Name: "Bia", InstagramHandle: &handle})
	over := s.seed(t, s.artist, rosa, "completed", on(18, 10))
	early := s.seed(t, s.other, rosa, "confirmed", on(20, 10))
	late := s.seed(t, s.artist, bia, "confirmed", on(20, 18))
	next := s.seed(t, s.artist, bia, "confirmed", on(21, 18))
	s.setClock(on(19, 17))

	nextCard := s.remind(t, next, agenda.KindH48, "to_send")
	lateCard := s.remind(t, late, agenda.KindH24, "to_send")
	lateCard48 := s.remind(t, late, agenda.KindH48, "to_send") // for one more hour
	earlyCard := s.remind(t, early, agenda.KindH24, "to_send")
	overCard := s.remind(t, over, agenda.KindAftercare, "to_send")
	past := s.remind(t, early, agenda.KindH48, "to_send")
	for i, state := range []string{"queued", "sent", "skipped", "done"} {
		s.remind(t, s.seed(t, s.artist, rosa, "confirmed", on(20, 8+i)), agenda.KindH24, state)
	}

	ids := func() (out []uuid.UUID) {
		for _, c := range s.cards(t) {
			out = append(out, c.Id)
		}
		return out
	}
	wantCards := func(want ...uuid.UUID) {
		t.Helper()
		if got := ids(); !slices.Equal(got, want) {
			t.Fatalf("the queue is %v, want %v", got, want)
		}
	}
	wantCards(overCard, earlyCard, lateCard, lateCard48, nextCard)
	cards := s.cards(t)
	if c := cards[1]; c.Kind != api.ReminderKindH24 || c.AppointmentId != early || c.ArtistId != s.other.id || c.ClientName != "Rosa Lima" ||
		c.Phone == nil || *c.Phone != anaPhone || c.ServiceName != "Tattoo" || !c.StartsAt.Equal(on(20, 10)) || !c.EndsAt.Equal(on(20, 11)) {
		t.Errorf("the card is %+v", c)
	}
	if c := cards[2]; c.ClientName != "Bia" || c.Phone != nil {
		t.Errorf("the card is %+v, want one with no phone", c)
	}
	if msg := s.open(t, lateCard); msg.WhatsappUrl != nil || msg.Text == "" {
		t.Errorf("the message with no phone is %+v", msg)
	}

	path := func(id uuid.UUID) string { return reminders + "/" + id.String() }
	mark := func(m member, id uuid.UUID, state string) int {
		t.Helper()
		return s.call(t, m, http.MethodPut, path(id), map[string]any{"state": state}).Code
	}
	refused := func(id uuid.UUID, state string) {
		t.Helper()
		wantError(t, s.call(t, s.owner, http.MethodPut, path(id), map[string]any{"state": state}), http.StatusConflict, "invalid_transition")
		links := s.links(t)
		wantError(t, s.call(t, s.owner, http.MethodPost, path(id)+"/message", nil), http.StatusConflict, "invalid_transition")
		if n := s.links(t); n != links {
			t.Errorf("%s links after a refusal, want %s", n, links)
		}
	}
	// The aftercare has no card while the studio has no text for it.
	s.savePolicies(t, s.owner, map[string]any{"aftercare": ""})
	wantCards(earlyCard, lateCard, lateCard48, nextCard)
	refused(overCard, "skipped")
	s.savePolicies(t, s.owner, nil)
	wantCards(overCard, earlyCard, lateCard, lateCard48, nextCard)

	for range 2 {
		if code := mark(s.artist, earlyCard, "done"); code != http.StatusNoContent {
			t.Fatalf("done = %d", code)
		}
		if code := mark(s.assistant, overCard, "skipped"); code != http.StatusNoContent {
			t.Fatalf("skipped = %d", code)
		}
	}
	refused(earlyCard, "skipped")
	refused(overCard, "done")
	refused(past, "done") // its session is under 24 hours away
	wantCards(lateCard, lateCard48, nextCard)
	s.setClock(on(19, 18))
	refused(lateCard48, "skipped")
	wantCards(lateCard, nextCard)

	// A session that moves or is called off takes its card away.
	want[api.AppointmentSaved](t, s.post(t, "/"+next.String()+"/move", moveTo(on(22, 18), nil)), http.StatusOK)
	refused(nextCard, "done")
	want[api.Appointment](t, s.post(t, "/"+late.String()+"/cancel", nil), http.StatusOK)
	refused(lateCard, "done")
	wantCards()

	open := s.remind(t, next, agenda.KindH48, "to_send")
	for _, m := range []member{s.bOwner, s.owner} {
		id := open
		if m == s.owner {
			id = uuid.New()
		}
		wantError(t, s.call(t, m, http.MethodPut, path(id), map[string]any{"state": "done"}), http.StatusNotFound, "reminder_not_found")
		wantError(t, s.call(t, m, http.MethodPost, path(id)+"/message", nil), http.StatusNotFound, "reminder_not_found")
	}
	if got := want[api.ReminderQueue](t, s.call(t, s.bOwner, http.MethodGet, reminders, nil), http.StatusOK); len(got.Reminders) != 0 {
		t.Errorf("beta sees %+v", got.Reminders)
	}
	for _, body := range []any{map[string]any{"state": "sent"}, map[string]any{}, nil} {
		wantError(t, s.call(t, s.owner, http.MethodPut, path(open), body), http.StatusBadRequest, "invalid_request")
	}
	// A guest in their window, which is by the real clock.
	s.hold(t, `INSERT INTO guest_spots (tenant_id, user_id, guest_name, starts_on, ends_on, status)
		VALUES ($1, $2, 'Gui', CURRENT_DATE - 1, CURRENT_DATE + 1, 'confirmed')`, s.a.ID, s.guest.id)()
	wantError(t, s.call(t, s.guest, http.MethodGet, reminders, nil), http.StatusForbidden, "forbidden_for_guest")
	wantError(t, s.call(t, s.guest, http.MethodPut, path(open), map[string]any{"state": "done"}), http.StatusForbidden, "forbidden_for_guest")
	wantError(t, s.call(t, s.guest, http.MethodPost, path(open)+"/message", nil), http.StatusForbidden, "forbidden_for_guest")
	wantCards(open)
}

// The queue is 200 long at most, and the agenda says how many there are.
func TestReminderQueueIsBounded(t *testing.T) {
	s := newSite(t)
	s.savePolicies(t, s.owner, nil)
	client := s.client(t, s.a.ID, sqlc.CreateClientWithIDParams{})
	s.hold(t, `WITH sessions AS (
			INSERT INTO appointments (tenant_id, artist_user_id, client_id, service_name, starts_at, ends_at, status)
			SELECT $1, $2, $3, 'Tattoo', $4, $4::timestamptz + interval '1 hour', 'completed' FROM generate_series(1, 203)
			RETURNING tenant_id, id, starts_at)
		INSERT INTO appointment_reminders (tenant_id, appointment_id, kind, starts_at, state)
		SELECT tenant_id, id, 'aftercare', starts_at, 'to_send' FROM sessions`, s.a.ID, s.artist.id, client, on(11, 9))()
	got := want[api.ReminderQueue](t, s.call(t, s.owner, http.MethodGet, reminders, nil), http.StatusOK)
	week := want[api.Agenda](t, s.call(t, s.owner, http.MethodGet, "/agenda?from=2027-06-01T00:00:00Z&to=2027-06-08T00:00:00Z", nil), http.StatusOK)
	if len(got.Reminders) != 200 || week.RemindersToSend != 203 {
		t.Errorf("the queue has %d and the agenda says %d, want 200 and 203", len(got.Reminders), week.RemindersToSend)
	}
}

// The message of a session is about what happened to it: a reminder is opened from its card.
func TestOpenMessageRefusesReminders(t *testing.T) {
	s := newSite(t)
	id := s.session(t, s.noEmail(t), on(13, 15))
	for _, kind := range []agenda.Kind{agenda.KindH48, agenda.KindH24, agenda.KindAftercare} {
		wantError(t, s.post(t, "/"+id.String()+"/message", map[string]any{"kind": kind}), http.StatusBadRequest, "invalid_request")
		if _, err := s.svc.OpenMessage(t.Context(), s.owner.as("owner"), id, kind); !errors.Is(err, agenda.ErrInvalidTransition) {
			t.Errorf("OpenMessage of %s: %v", kind, err)
		}
	}
	if n := s.links(t); n != "0" {
		t.Errorf("%s links after refusals", n)
	}
}

// Of the two things a tick does, one that fails does not stop the other.
func TestTickPartsStandAlone(t *testing.T) {
	for _, broken := range []string{"appointments", "appointment_reminders"} {
		t.Run(broken, func(t *testing.T) {
			s := newSite(t)
			s.session(t, s.noEmail(t), on(20, 15))
			old := s.stale(t, s.artist, on(25, 10), testNow)
			s.setClock(on(18, 16))
			if _, err := s.d.Owner.Exec(t.Context(), `
				CREATE FUNCTION broken() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN RAISE EXCEPTION ''broken''; END';
				CREATE TRIGGER broken BEFORE INSERT OR UPDATE ON `+broken+` FOR EACH ROW EXECUTE FUNCTION broken()`); err != nil {
				t.Fatal(err)
			}
			s.enqueue(t, agenda.AgendaTickArgs{TenantID: s.a.ID})
			mails := 0
			if broken != "appointments" {
				mails = 1 // about the request that expired, to nobody
			}
			s.worked(t, 1+mails)
			if got := s.text(t, `SELECT state::text FROM river_job WHERE kind = 'agenda_tick'`); got != "discarded" {
				t.Errorf("the tick is %s, want failed", got)
			}
			if broken == "appointments" {
				s.wantReminders(t, "h48 to_send")
			} else {
				s.isExpired(t, old)
			}
		})
	}
}

// River keeps the arguments where anyone with the database reads them. A reminder's have the
// session's start besides, and no other mail's do.
func TestReminderArgsHoldNoPersonalData(t *testing.T) {
	s := newSite(t)
	client := s.ana(t)
	s.session(t, client, on(20, 15))
	want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(21, 18), map[string]any{"clientId": client})), http.StatusCreated)
	s.worked(t, 1)
	s.setClock(on(18, 16))
	s.tick(t, 1)
	keys := func(kind string) string {
		t.Helper()
		return s.text(t, `SELECT string_agg(k, ' ' ORDER BY k) FROM river_job, jsonb_object_keys(args) k WHERE args->>'kind' = $1`, kind)
	}
	if got := keys("h48"); got != "appointment_id kind revision starts_at tenant_id" {
		t.Errorf("a reminder's arguments are %q", got)
	}
	if got := keys("confirmed"); got != "appointment_id kind revision tenant_id" {
		t.Errorf("a confirmation's arguments are %q", got)
	}
	args := s.text(t, `SELECT string_agg(args::text || metadata::text, ' ') FROM river_job WHERE kind LIKE '%appointment%' OR kind LIKE 'agenda%'`)
	for _, secret := range []string{linkIn(t, s.latest(t, anaMail).Text), "Ana", "Segredo", "@", "Tattoo"} {
		if strings.Contains(args, secret) {
			t.Errorf("the arguments have %q:\n%s", secret, args)
		}
	}
}
