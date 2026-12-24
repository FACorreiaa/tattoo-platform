package calendars_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/platform/mailer"
)

func (d *desk) mails(t *testing.T, n int) []mailer.Message {
	t.Helper()
	all := d.mail.All()
	if len(all) != n {
		t.Fatalf("%d mails, want %d", len(all), n)
	}
	return all
}

func TestRevokedMailsOnce(t *testing.T) {
	d := linked(t)
	first := d.book(t, d.artist, monday)
	d.works(t, 1)
	d.fake.RevokeAccess()
	d.book(t, d.artist, monday.Add(24*time.Hour))
	d.cancel(t, first)
	d.read(t, d.artist)
	calls := d.fake.Calls()
	d.works(t, 4) // the three that find it, and one mail
	if n := d.fake.Calls() - calls; n != 2 {
		t.Errorf("%d calls, want the refused one and the refresh", n)
	}
	m := d.mails(t, 1)[0]
	if m.To != "b-artist@alpha.test" || m.Purpose != "calendar_reconnect" || m.Subject != "Connect your Google Calendar again" ||
		!strings.Contains(m.Text, "http://app.test/app/agenda/settings#agenda-calendar\n") || !strings.Contains(m.HTML, `href="http://app.test/app/agenda/settings#agenda-calendar"`) {
		t.Errorf("mail = %+v", m)
	}
	if got := d.status(t, d.artist); got.Status != "needs_reauth" {
		t.Errorf("status = %q", got.Status)
	}
	d.read(t, d.artist)
	d.sync(t, first)
	d.queue(t, calendars.CatchUpArgs{TenantID: d.a.ID, ConnectionID: d.row(t, d.artist).ID})
	d.silent(t, 3)
	d.mails(t, 1)

	// The next break is news again, and in the artist's own language when they have one.
	d.connect(t, d.artist)
	d.works(t, 4) // the catch-up, a reading and both sessions
	if _, err := d.d.Runtime.Exec(context.Background(), `UPDATE users SET locale = 'pt-PT' WHERE id = $1`, d.artist.id); err != nil {
		t.Fatal(err)
	}
	d.fake.RevokeAccess()
	d.read(t, d.artist)
	d.works(t, 2)
	if m := d.mails(t, 2)[1]; m.Subject != "Volta a ligar o teu Google Calendar" {
		t.Errorf("subject = %q", m.Subject)
	}
}

func TestReconnectMailIsNotLate(t *testing.T) {
	d := linked(t)
	d.fake.RevokeAccess()
	d.read(t, d.artist)
	d.mail.RateLimitNext(1, time.Minute)
	d.works(t, 2)
	d.mails(t, 0)
	if got := d.jobs(t, "scheduled"); len(got) != 1 || got[0].kind != "send_calendar_reconnect" || got[0].attempt != 0 {
		t.Fatalf("waiting: %+v, want the mail with no attempt spent", got)
	}
	d.connect(t, d.artist) // before the mail went
	d.wake(t)
	d.works(t, 3)
	d.mails(t, 0)
}
