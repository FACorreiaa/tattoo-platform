package campaigns_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/campaigns"
	"tt-platform-api/internal/features/consent"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/token"
)

var listUnsubscribe = regexp.MustCompile(`^<http://localhost:5173/api/public/unsubscribe/([A-Za-z0-9_-]{43})>$`)

// workers are the campaign workers of svc.
func workers(svc *campaigns.Service) *river.Workers {
	w := river.NewWorkers()
	svc.AddWorkers(w)
	return w
}

// sendPromo creates and sends a promo email campaign to tier as owner.
func (f fixture) sendPromo(t *testing.T, owner tenancy.Principal, tier uuid.UUID, in campaigns.Input) uuid.UUID {
	t.Helper()
	if in.Kind == "" {
		in = promoEmail(audience(tier))
	}
	c, err := f.svc.Create(context.Background(), owner, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Send(context.Background(), owner, c.ID); err != nil {
		t.Fatal(err)
	}
	return c.ID
}

// setLocale sets a client's locale, as the system scope on the owner pool.
func (f fixture) setLocale(t *testing.T, tenantID, clientID uuid.UUID, locale string) {
	t.Helper()
	ctx := context.Background()
	tx, err := f.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, tenantID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE clients SET locale = $1 WHERE id = $2`, locale, clientID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// unsubscribeTokens counts the unsubscribe tokens of a client (a global table).
func (f fixture) unsubscribeTokens(t *testing.T, clientID uuid.UUID) int {
	t.Helper()
	var n int
	if err := f.d.Owner.QueryRow(context.Background(), `SELECT count(*) FROM unsubscribe_tokens WHERE client_id = $1`, clientID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// tokenOf returns the raw unsubscribe token in a campaign email's List-Unsubscribe.
func tokenOf(t *testing.T, m *mailer.Message) string {
	t.Helper()
	g := listUnsubscribe.FindStringSubmatch(m.Headers["List-Unsubscribe"])
	if g == nil {
		t.Fatalf("List-Unsubscribe = %q, want <http://localhost:5173/api/public/unsubscribe/{token}>", m.Headers["List-Unsubscribe"])
	}
	return g[1]
}

func TestSendCampaignEmail(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	ana := f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	ben := f.client(t, a, person{name: "Ben", email: "ben@x.test", tier: gold, consents: []string{"email"}})
	f.setLocale(t, a, ben, "en")
	id := f.sendPromo(t, owner, gold, campaigns.Input{})

	var maxAttempts int
	if err := f.d.Owner.QueryRow(ctx, `SELECT max_attempts FROM river_job WHERE kind = 'send_campaign_email' LIMIT 1`).Scan(&maxAttempts); err != nil {
		t.Fatal(err)
	}
	if maxAttempts != 5 {
		t.Errorf("max_attempts = %d, want 5", maxAttempts)
	}

	if n := jobstest.WorkAvailable(t, f.d.Runtime, workers(f.svc)); n != 2 {
		t.Fatalf("worked %d jobs, want 2", n)
	}
	if n := len(f.outbox.All()); n != 2 {
		t.Fatalf("outbox has %d messages, want 2", n)
	}
	m, ok := f.outbox.Latest("ana@x.test")
	if !ok {
		t.Fatal("no email to Ana")
	}
	if m.FromName != "Studio alpha" || m.Subject != "Para ti, Ana" || m.Purpose != "campaign_email" {
		t.Fatalf("Ana's email: from %q, subject %q, purpose %q", m.FromName, m.Subject, m.Purpose)
	}
	raw := tokenOf(t, &m)
	if got := m.Headers["List-Unsubscribe-Post"]; got != "List-Unsubscribe=One-Click" {
		t.Errorf("List-Unsubscribe-Post = %q", got)
	}
	link := "http://localhost:5173/u/" + raw
	if !strings.Contains(m.Text, "/u/") || !strings.Contains(m.Text, link) || !strings.Contains(m.HTML, `href="`+link+`"`) {
		t.Errorf("the unsubscribe link %s is missing:\ntext:\n%s\nhtml:\n%s", link, m.Text, m.HTML)
	}
	if !strings.Contains(m.Text, "Olá Ana, como cliente Gold tens 10% de desconto. Studio alpha") {
		t.Errorf("text lacks the stored body:\n%s", m.Text)
	}
	for _, part := range []string{m.Text, m.HTML} {
		if !strings.Contains(part, "Cancelar subscrição") {
			t.Errorf("Ana (no locale, pt-PT studio) lacks the pt-PT footer:\n%s", part)
		}
	}
	mb, _ := f.outbox.Latest("ben@x.test")
	if !strings.Contains(mb.Text, "Unsubscribe") || strings.Contains(mb.Text, "Cancelar subscrição") {
		t.Errorf("Ben (locale en) lacks the English footer:\n%s", mb.Text)
	}
	if tokenOf(t, &mb) == raw {
		t.Error("two clients share an unsubscribe token")
	}

	// Only the hash is stored, for Ana's email channel.
	var client uuid.UUID
	var channel string
	if err := f.d.Owner.QueryRow(ctx, `SELECT client_id, channel FROM unsubscribe_tokens WHERE token_hash = $1`, token.Hash(raw)).Scan(&client, &channel); err != nil {
		t.Fatalf("token row: %v", err)
	}
	if client != ana || channel != "email" {
		t.Errorf("token names client %s channel %s, want Ana's email", client, channel)
	}

	for _, msg := range f.messages(t, a, id) {
		if msg.status != "sent" || msg.sentAt == nil || msg.reason != nil {
			t.Errorf("message %s: status %s, sent_at %v, reason %v; want sent", msg.id, msg.status, msg.sentAt, msg.reason)
		}
	}
}

func TestSendSkipsWithdrawnConsent(t *testing.T) {
	f := newFixture(t)
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	ana := f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	id := f.sendPromo(t, owner, gold, campaigns.Input{})
	f.consent(t, a, ana, "email", "withdrawn")

	if n := jobstest.WorkAvailable(t, f.d.Runtime, workers(f.svc)); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}
	if n := len(f.outbox.All()); n != 0 {
		t.Fatalf("outbox has %d messages, want none", n)
	}
	msgs := f.messages(t, a, id)
	if len(msgs) != 1 || msgs[0].status != "skipped" || msgs[0].reason == nil || *msgs[0].reason != "consent_withdrawn" || msgs[0].sentAt != nil {
		t.Fatalf("messages = %+v, want one skipped for consent_withdrawn", msgs)
	}
	if n := f.unsubscribeTokens(t, ana); n != 0 {
		t.Errorf("%d unsubscribe tokens minted for a skipped message", n)
	}
}

func TestSendIsIdempotent(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	id := f.sendPromo(t, owner, gold, campaigns.Input{})
	w := workers(f.svc)
	if n := jobstest.WorkAvailable(t, f.d.Runtime, w); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}

	// The same message's job again, as a retry after a lost acknowledgement would be.
	msgs := f.messages(t, a, id)
	err := jobstest.Runner(t, f.d.Runtime).WithTenantJobs(ctx, rls.System(a), func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, campaigns.SendCampaignEmailArgs{TenantID: a, MessageID: msgs[0].id}, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := jobstest.WorkAvailable(t, f.d.Runtime, w); n != 1 {
		t.Fatalf("worked %d jobs the second time, want 1", n)
	}
	if n := len(f.outbox.All()); n != 1 {
		t.Fatalf("outbox has %d messages, want 1", n)
	}
	if m := f.messages(t, a, id)[0]; m.status != "sent" {
		t.Fatalf("message status %s, want sent", m.status)
	}
}

func TestHTMLEscaped(t *testing.T) {
	f := newFixture(t)
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	in := promoEmail(audience(gold))
	in.Body = "Linha um\r\nLinha dois\n\n<script>x</script>"
	f.sendPromo(t, owner, gold, in)

	if n := jobstest.WorkAvailable(t, f.d.Runtime, workers(f.svc)); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}
	m, ok := f.outbox.Latest("ana@x.test")
	if !ok {
		t.Fatal("no email")
	}
	if !strings.Contains(m.HTML, "&lt;script&gt;x&lt;/script&gt;") || strings.Contains(m.HTML, "<script>") {
		t.Errorf("HTML not escaped:\n%s", m.HTML)
	}
	if !strings.Contains(m.HTML, "Linha um<br>Linha dois</p>") {
		t.Errorf("HTML lacks a <br> between the lines of a paragraph:\n%s", m.HTML)
	}
	if !strings.Contains(m.Text, "<script>x</script>") {
		t.Errorf("text should carry the body as it is:\n%s", m.Text)
	}
}

// failingMailer refuses every message.
type failingMailer struct{}

var errMailDown = errors.New("mail down")

func (failingMailer) Send(context.Context, mailer.Message) error { return errMailDown }

func TestFinalAttemptMarksFailed(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	id := f.sendPromo(t, owner, gold, campaigns.Input{})
	msgID := f.messages(t, a, id)[0].id

	w := campaigns.EmailWorker(campaigns.NewService(jobstest.Runner(t, f.d.Runtime), failingMailer{}, testConfig))
	job := func(attempt int) *river.Job[campaigns.SendCampaignEmailArgs] {
		return &river.Job[campaigns.SendCampaignEmailArgs]{
			JobRow: &rivertype.JobRow{Attempt: attempt, MaxAttempts: 5},
			Args:   campaigns.SendCampaignEmailArgs{TenantID: a, MessageID: msgID},
		}
	}

	if err := w.Work(ctx, job(1)); !errors.Is(err, errMailDown) {
		t.Fatalf("attempt 1: %v, want the send error", err)
	}
	if m := f.messages(t, a, id)[0]; m.status != "queued" || m.reason != nil {
		t.Fatalf("after attempt 1: status %s, reason %v; want queued for a retry", m.status, m.reason)
	}
	if err := w.Work(ctx, job(5)); !errors.Is(err, errMailDown) {
		t.Fatalf("attempt 5: %v, want the send error", err)
	}
	m := f.messages(t, a, id)[0]
	if m.status != "failed" || m.reason == nil || *m.reason != "send_failed" || m.sentAt != nil {
		t.Fatalf("after the final attempt: %+v, want failed for send_failed", m)
	}
	// Each attempt minted its own token before sending; a failed send's token stays,
	// held by no one, because app_runtime cannot delete tokens.
	if n := f.unsubscribeTokens(t, m.client); n != 2 {
		t.Errorf("%d unsubscribe tokens after two attempts, want 2", n)
	}
}

// rateLimitedMailer refuses every message as rate limited, for d.
type rateLimitedMailer struct{ d time.Duration }

func (r rateLimitedMailer) Send(context.Context, mailer.Message) error {
	return mailer.RateLimited(r.d)
}

// A rate limit snoozes, even on the final attempt: the message stays queued, with no
// reason, and is never marked failed for it.
func TestRateLimitSnoozesFinalAttempt(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	id := f.sendPromo(t, owner, gold, campaigns.Input{})
	msgID := f.messages(t, a, id)[0].id

	w := campaigns.EmailWorker(campaigns.NewService(jobstest.Runner(t, f.d.Runtime), rateLimitedMailer{d: 7 * time.Second}, testConfig))
	err := w.Work(ctx, &river.Job[campaigns.SendCampaignEmailArgs]{
		JobRow: &rivertype.JobRow{Attempt: 5, MaxAttempts: 5},
		Args:   campaigns.SendCampaignEmailArgs{TenantID: a, MessageID: msgID},
	})
	var snooze *river.JobSnoozeError
	if !errors.As(err, &snooze) || snooze.Duration != 7*time.Second {
		t.Fatalf("final attempt: %v, want a 7s snooze", err)
	}
	if m := f.messages(t, a, id)[0]; m.status != "queued" || m.reason != nil || m.sentAt != nil {
		t.Fatalf("after a rate limit: %+v, want still queued", m)
	}
}

// Through River: a rate-limited campaign email is snoozed (scheduled, no attempt spent)
// and its message stays queued; worked again after the wait, it is sent.
func TestRateLimitSnoozesCampaignEmail(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	id := f.sendPromo(t, owner, gold, campaigns.Input{})
	f.outbox.RateLimitNext(1, time.Minute)

	if n := jobstest.WorkAvailable(t, f.d.Runtime, workers(f.svc)); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}
	var n int
	if err := f.d.Owner.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind = 'send_campaign_email'
		AND state = 'scheduled' AND attempt = 0 AND scheduled_at > now() + interval '30 seconds'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("the rate-limited job is not snoozed about a minute with no attempt spent")
	}
	if m := f.messages(t, a, id)[0]; m.status != "queued" || m.reason != nil || len(f.outbox.All()) != 0 {
		t.Fatalf("after a rate limit: %+v and %d sent, want queued and none", m, len(f.outbox.All()))
	}

	if _, err := f.d.Owner.Exec(ctx, `UPDATE river_job SET state = 'available', scheduled_at = now() WHERE kind = 'send_campaign_email'`); err != nil {
		t.Fatal(err)
	}
	if n := jobstest.WorkAvailable(t, f.d.Runtime, workers(f.svc)); n != 1 {
		t.Fatalf("worked %d jobs after the wait, want 1", n)
	}
	if m := f.messages(t, a, id)[0]; m.status != "sent" || len(f.outbox.All()) != 1 {
		t.Fatalf("after the wait: %+v and %d sent, want sent and 1", m, len(f.outbox.All()))
	}
}

// TestSendSkipsRemovedEmail: a client whose email was removed after the send is skipped,
// with no token minted.
func TestSendSkipsRemovedEmail(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	ana := f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	id := f.sendPromo(t, owner, gold, campaigns.Input{})
	tx, err := f.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, a.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE clients SET email = NULL WHERE id = $1`, ana); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if n := jobstest.WorkAvailable(t, f.d.Runtime, workers(f.svc)); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}
	if n := len(f.outbox.All()); n != 0 {
		t.Fatalf("outbox has %d messages, want none", n)
	}
	msgs := f.messages(t, a, id)
	if len(msgs) != 1 || msgs[0].status != "skipped" || msgs[0].reason == nil || *msgs[0].reason != "no_email" {
		t.Fatalf("messages = %+v, want one skipped for no_email", msgs)
	}
	if n := f.unsubscribeTokens(t, ana); n != 0 {
		t.Errorf("%d unsubscribe tokens minted for a skipped message", n)
	}
}

// TestStudioNameCannotInjectHeaders: a studio name is user input that reaches the From
// name and, through {studio}, the subject. Line breaks in it are spaces by then.
func TestStudioNameCannotInjectHeaders(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	q := sqlc.New(f.d.Owner)
	evil, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{Slug: "evil", Name: "Tinta\r\nBcc: x@evil.test", DefaultLocale: "pt-PT"})
	if err != nil {
		t.Fatal(err)
	}
	blank, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{Slug: "blank", Name: "\r\n\t", DefaultLocale: "pt-PT"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tn := range []uuid.UUID{evil.ID, blank.ID} {
		owner := f.member(t, tn, "owner")
		gold := f.tier(t, tn, 3, "Gold", 10)
		f.client(t, tn, person{name: "Ana", email: "ana-" + tn.String() + "@x.test", tier: gold, consents: []string{"email"}})
		in := promoEmail(audience(gold))
		in.Subject = "Novidades de {studio}"
		f.sendPromo(t, owner, gold, in)
	}

	if n := jobstest.WorkAvailable(t, f.d.Runtime, workers(f.svc)); n != 2 {
		t.Fatalf("worked %d jobs, want 2", n)
	}
	m, ok := f.outbox.Latest("ana-" + evil.ID.String() + "@x.test")
	if !ok {
		t.Fatal("no email from the studio with line breaks in its name")
	}
	if m.FromName != "Tinta Bcc: x@evil.test" {
		t.Errorf("From name = %q, want the name on one line", m.FromName)
	}
	if m.Subject != "Novidades de Tinta  Bcc: x@evil.test" {
		t.Errorf("subject = %q, want the line breaks as spaces", m.Subject)
	}
	b, ok := f.outbox.Latest("ana-" + blank.ID.String() + "@x.test")
	if !ok {
		t.Fatal("no email from the studio whose name is only control characters")
	}
	if b.FromName != "" || strings.ContainsAny(b.Subject, "\r\n\t") {
		t.Errorf("blank studio: From name %q (want empty, the default sender), subject %q", b.FromName, b.Subject)
	}
}

// TestUnsubscribeFromSentEmail: the one-click POST to the link in the header withdraws
// the client's email consent, and the next campaign leaves them out.
func TestUnsubscribeFromSentEmail(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	ana := f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	f.sendPromo(t, owner, gold, campaigns.Input{})
	if n := jobstest.WorkAvailable(t, f.d.Runtime, workers(f.svc)); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}
	m, ok := f.outbox.Latest("ana@x.test")
	if !ok {
		t.Fatal("no email")
	}
	raw := tokenOf(t, &m)

	runtime := jobstest.Runner(t, f.d.Runtime)
	server := httpx.NewServer(httpx.Deps{
		Env:     "dev",
		Tenancy: tenancy.NewService(runtime),
		Consent: consent.NewHandler(consent.NewService(runtime)),
		Outbox:  f.outbox,
	})
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/public/unsubscribe/"+raw, strings.NewReader("List-Unsubscribe=One-Click"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("one-click POST = %d %s", rec.Code, rec.Body)
	}

	f.as(t, a, func(q *sqlc.Queries) error {
		c, err := q.CurrentClientConsent(ctx, sqlc.CurrentClientConsentParams{ClientID: ana, Channel: "email"})
		if err != nil {
			return err
		}
		if c.Status != "withdrawn" {
			t.Errorf("current email consent = %s, want withdrawn", c.Status)
		}
		return nil
	})
	next, err := f.svc.Create(ctx, owner, promoEmail(audience(gold)))
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.svc.Preview(ctx, owner, next.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Eligible != 0 || p.Excluded.NoConsent != 1 {
		t.Fatalf("preview after unsubscribing = %+v, want Ana in NoConsent", p)
	}
}

// With an interval, campaign emails leave at least that far apart; the first goes at once.
func TestCampaignEmailsArePaced(t *testing.T) {
	f := newFixture(t)
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	for _, n := range []string{"ana", "rui", "eva"} {
		f.client(t, a, person{name: n, email: n + "@x.test", tier: gold, consents: []string{"email"}})
	}
	f.sendPromo(t, owner, gold, campaigns.Input{})

	const interval = 500 * time.Millisecond
	cfg := testConfig
	cfg.EmailInterval = interval
	rec := &timingMailer{}
	svc := campaigns.NewService(jobstest.Runner(t, f.d.Runtime), rec, cfg)
	start := time.Now()
	if n := jobstest.WorkAvailable(t, f.d.Runtime, workers(svc)); n != 3 {
		t.Fatalf("worked %d jobs, want 3", n)
	}
	if len(rec.at) != 3 {
		t.Fatalf("%d emails sent, want 3", len(rec.at))
	}
	// The limiter spaces the turns, and a job reads the database between its turn and its send,
	// so a slow first send makes the gaps between sends shorter than the interval. Measured from
	// before the first turn, the third send is never early, however slow the machine.
	if got := rec.at[2].Sub(start); got < 2*interval {
		t.Errorf("3 emails in %s, want at least %s", got, 2*interval)
	}
}

// timingMailer records when each message was sent. The email queue has one worker, so it
// needs no lock.
type timingMailer struct{ at []time.Time }

func (m *timingMailer) Send(context.Context, mailer.Message) error {
	m.at = append(m.at, time.Now())
	return nil
}

// A job cut short while it waits for its turn has done nothing: no email, no token, and
// the message is still queued, even on the final attempt. It snoozes, spending no attempt.
func TestWaitCutShortLeavesMessageQueued(t *testing.T) {
	f := newFixture(t)
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	f.client(t, a, person{name: "Rui", email: "rui@x.test", tier: gold, consents: []string{"email"}})
	id := f.sendPromo(t, owner, gold, campaigns.Input{})
	msgs := f.messages(t, a, id)

	cfg := testConfig
	cfg.EmailInterval = time.Hour
	w := campaigns.EmailWorker(campaigns.NewService(jobstest.Runner(t, f.d.Runtime), f.outbox, cfg))
	job := func(msgID uuid.UUID) *river.Job[campaigns.SendCampaignEmailArgs] {
		return &river.Job[campaigns.SendCampaignEmailArgs]{
			JobRow: &rivertype.JobRow{Attempt: 5, MaxAttempts: 5},
			Args:   campaigns.SendCampaignEmailArgs{TenantID: a, MessageID: msgID},
		}
	}
	if err := w.Work(context.Background(), job(msgs[0].id)); err != nil {
		t.Fatalf("the first email waits for nothing: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := w.Work(ctx, job(msgs[1].id))
	var snooze *river.JobSnoozeError
	if !errors.As(err, &snooze) {
		t.Fatalf("the second email: %v, want a snooze", err)
	}
	for _, m := range f.messages(t, a, id) {
		if m.id != msgs[1].id {
			continue
		}
		if m.status != "queued" || m.reason != nil {
			t.Errorf("status %s, reason %v; want still queued", m.status, m.reason)
		}
		if n := f.unsubscribeTokens(t, m.client); n != 0 {
			t.Errorf("%d unsubscribe tokens, want none", n)
		}
	}
}

var pageLink = regexp.MustCompile(`http://localhost:5173/c/([A-Za-z0-9_-]{43})`)

// TestEmailPageLinkMinted: {page} becomes the client's own personal link, minted by the
// job; the stored body keeps the placeholder.
func TestEmailPageLinkMinted(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	ana := f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	ben := f.client(t, a, person{name: "Ben", email: "ben@x.test", tier: gold, consents: []string{"email"}})
	in := promoEmail(audience(gold))
	in.Body = "Olá {name}, a tua página: {page}"
	id := f.sendPromo(t, owner, gold, in)
	for _, m := range f.messages(t, a, id) {
		if m.body == nil || !strings.Contains(*m.body, "{page}") {
			t.Fatalf("stored body %v lost the placeholder", m.body)
		}
	}
	if n := jobstest.WorkAvailable(t, f.d.Runtime, workers(f.svc)); n != 2 {
		t.Fatalf("worked %d jobs, want 2", n)
	}
	for email, want := range map[string]uuid.UUID{"ana@x.test": ana, "ben@x.test": ben} {
		m, ok := f.outbox.Latest(email)
		if !ok {
			t.Fatalf("no email to %s", email)
		}
		g := pageLink.FindStringSubmatch(m.Text)
		if g == nil || !pageLink.MatchString(m.HTML) || strings.Contains(m.Text, "{page}") {
			t.Fatalf("%s: no personal link in:\n%s", email, m.Text)
		}
		var client, studio uuid.UUID
		if err := f.d.Owner.QueryRow(ctx, `SELECT client_id, studio_id FROM client_links WHERE token_hash = $1 AND revoked_at IS NULL`, token.Hash(g[1])).Scan(&client, &studio); err != nil {
			t.Fatalf("%s: link row: %v", email, err)
		}
		if client != want || studio != a {
			t.Errorf("%s: link names client %s studio %s, want %s / %s", email, client, studio, want, a)
		}
	}
}

// TestEmailWithoutPageMintsNoLink: a body with no {page} leaves client_links alone.
func TestEmailWithoutPageMintsNoLink(t *testing.T) {
	f := newFixture(t)
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	f.sendPromo(t, owner, gold, campaigns.Input{})
	jobstest.WorkAvailable(t, f.d.Runtime, workers(f.svc))
	var n int
	if err := f.d.Owner.QueryRow(context.Background(), `SELECT count(*) FROM client_links`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("client_links rows = %d, %v; want 0", n, err)
	}
}

// TestNoRawTokenInJobArgs: neither the unsubscribe token nor the personal link token is in
// river_job.args or in a stored message, before or after the job runs.
func TestNoRawTokenInJobArgs(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	in := promoEmail(audience(gold))
	in.Body = "Olá {name}, {page}"
	id := f.sendPromo(t, owner, gold, in)
	if n := jobstest.WorkAvailable(t, f.d.Runtime, workers(f.svc)); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}
	m, _ := f.outbox.Latest("ana@x.test")
	page := pageLink.FindStringSubmatch(m.Text)
	if page == nil {
		t.Fatalf("no page link in:\n%s", m.Text)
	}
	for name, raw := range map[string]string{"unsubscribe": tokenOf(t, &m), "page": page[1]} {
		var inArgs int
		if err := f.d.Owner.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE args::text LIKE '%' || $1 || '%'`, raw).Scan(&inArgs); err != nil || inArgs != 0 {
			t.Errorf("%s token is in river_job.args (%d rows, %v)", name, inArgs, err)
		}
		for _, msg := range f.messages(t, a, id) {
			if strings.Contains(*msg.body, raw) || (msg.subject != nil && strings.Contains(*msg.subject, raw)) {
				t.Errorf("%s token is in the stored message", name)
			}
		}
	}
	var args string
	if err := f.d.Owner.QueryRow(ctx, `SELECT args::text FROM river_job WHERE kind = 'send_campaign_email'`).Scan(&args); err != nil || !strings.Contains(args, "MessageID") {
		t.Fatalf("job args %q, %v: the check inspected the wrong thing", args, err)
	}
}
