package identity_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/guests"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/platform/clientip"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/requestid"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

const baseURL = "http://app.test"

// testNow is the clock every test starts at: inside the access window of a spot from
// 2026-10-12 to 2026-10-20 at the defaults (14 days before, 7 after, Europe/Lisbon).
var testNow = time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)

// clock is the identity and guests services' shared clock. It counts its reads, so a
// test can tell whether a request looked at the guest access window at all.
type clock struct {
	mu    sync.Mutex
	t     time.Time
	reads int
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reads++
	return c.t
}

func (c *clock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
}

// readsDuring returns how many times the clock was read while fn ran.
func (c *clock) readsDuring(fn func()) int {
	c.mu.Lock()
	before := c.reads
	c.mu.Unlock()
	fn()
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads - before
}

// fixture is a migrated database with an identity service sending to an Outbox, and a
// guests service on the same clock for setting up guest spots. Sign-in links are sent by
// a job; work runs the enqueued jobs as the server's worker would.
type fixture struct {
	d       testdb.DB
	runner  *rls.Runner
	svc     *identity.Service
	workers *river.Workers
	outbox  *mailer.Outbox
	clock   *clock
	guests  *guests.Service
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	return newFixtureWithMailer(t, nil)
}

// newFixtureWithMailer uses m instead of the Outbox when m is not nil.
func newFixtureWithMailer(t *testing.T, m mailer.Mailer) fixture {
	t.Helper()
	d := testdb.New(t)
	o := mailer.NewOutbox()
	if m == nil {
		m = o
	}
	c := &clock{t: testNow}
	runtime := jobstest.Runner(t, d.Runtime)
	svc := identity.NewService(runtime, m, identity.Config{PublicBaseURL: baseURL + "/"}, c.now)
	w := river.NewWorkers()
	svc.AddWorkers(w)
	// Invitations go to an outbox of their own, so they never count as sign-in mail.
	gs := guests.NewService(runtime, mailer.NewOutbox(), guests.Config{PublicBaseURL: baseURL}, c.now)
	return fixture{d: d, runner: runtime, svc: svc, workers: w, outbox: o, clock: c, guests: gs}
}

// work runs every enqueued job to completion and returns how many it ran.
func (f fixture) work(t *testing.T) int {
	t.Helper()
	return jobstest.WorkAvailable(t, f.d.Runtime, f.workers)
}

// requireWorked works the enqueued jobs and fails unless there were exactly want, so a
// test that expects nothing to be sent cannot pass because nothing ran.
func (f fixture) requireWorked(t *testing.T, want int) {
	t.Helper()
	if n := f.work(t); n != want {
		t.Fatalf("worked %d jobs, want %d", n, want)
	}
}

// requestN asks for n links for ana@example.com from ctx, then works the n jobs that
// enqueues.
func (f fixture) requestN(t *testing.T, ctx context.Context, n int) {
	t.Helper()
	for range n {
		if err := f.svc.RequestLink(ctx, "ana@example.com", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	f.requireWorked(t, n)
}

func (f fixture) user(t *testing.T, email string, locale *string) sqlc.User {
	t.Helper()
	u, err := sqlc.New(f.d.Owner).CreateUser(context.Background(), sqlc.CreateUserParams{Email: email, Locale: locale})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func (f fixture) tenant(t *testing.T, slug, locale string) sqlc.Tenant {
	t.Helper()
	tn, err := sqlc.New(f.d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{Slug: slug, Name: strings.ToUpper(slug), DefaultLocale: locale})
	if err != nil {
		t.Fatal(err)
	}
	return tn
}

// member adds a membership. Successive calls get strictly increasing created_at, so
// ordering assertions do not depend on the tie-breaker.
func (f fixture) member(t *testing.T, u sqlc.User, tn sqlc.Tenant, role string) {
	t.Helper()
	if _, err := sqlc.New(f.d.Owner).CreateMembership(context.Background(), sqlc.CreateMembershipParams{UserID: u.ID, TenantID: tn.ID, Role: role}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Owner.Exec(context.Background(),
		`UPDATE memberships SET created_at = clock_timestamp() WHERE user_id = $1 AND tenant_id = $2`, u.ID, tn.ID); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.d.Owner.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.d.Owner.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

var tokenInLink = regexp.MustCompile(`/auth/verify\?token=([A-Za-z0-9_-]+)`)

// linkToken works any pending job, then returns the token in the latest message to email.
func (f fixture) linkToken(t *testing.T, email string) string {
	t.Helper()
	f.work(t)
	m, ok := f.outbox.Latest(email)
	if !ok {
		t.Fatalf("no message to %s", email)
	}
	match := tokenInLink.FindStringSubmatch(m.Text)
	if match == nil {
		t.Fatalf("no link in message text: %q", m.Text)
	}
	return match[1]
}

// session signs email in through the service and returns the raw session token.
func (f fixture) session(t *testing.T, email string) string {
	t.Helper()
	ctx := context.Background()
	if err := f.svc.RequestLink(ctx, email, "", ""); err != nil {
		t.Fatal(err)
	}
	raw, err := f.svc.VerifyLink(ctx, f.linkToken(t, email))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func ptr(s string) *string { return &s }

func TestNewToken(t *testing.T) {
	raw, hash := identity.NewToken()
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(b) != 32 {
		t.Fatalf("raw %q: %d bytes, err %v; want 32 bytes of base64url", raw, len(b), err)
	}
	want := sha256.Sum256([]byte(raw))
	if !bytes.Equal(hash, want[:]) || !bytes.Equal(identity.HashToken(raw), want[:]) {
		t.Fatal("hash is not SHA-256 of the raw token")
	}
	if other, _ := identity.NewToken(); other == raw {
		t.Fatal("two tokens are equal")
	}
}

func TestRequestMagicLinkNormalisesEmail(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)

	if err := f.svc.RequestLink(context.Background(), " Ana@Example.COM ", "pt-PT", ""); err != nil {
		t.Fatal(err)
	}
	f.work(t)
	all := f.outbox.All()
	if len(all) != 1 {
		t.Fatalf("outbox has %d messages, want 1", len(all))
	}
	m := all[0]
	if m.To != "ana@example.com" {
		t.Fatalf("To = %q", m.To)
	}
	if !strings.Contains(m.Text, baseURL+"/auth/verify?token=") || !strings.Contains(m.HTML, "/auth/verify?token=") {
		t.Fatalf("message has no verify link: %q", m.Text)
	}
	subject, _, _, _ := i18n.Render("pt-PT", "login_link", i18n.LoginLinkData{})
	if m.Subject != subject {
		t.Fatalf("subject %q, want the pt-PT subject %q", m.Subject, subject)
	}
}

func TestRequestLinkStoresOnlyHash(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	if err := f.svc.RequestLink(context.Background(), "ana@example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	raw := f.linkToken(t, "ana@example.com")
	if n := f.count(t, `SELECT count(*) FROM magic_links WHERE token_hash = $1 AND expires_at BETWEEN now() + interval '14 minutes' AND now() + interval '15 minutes'`, identity.HashToken(raw)); n != 1 {
		t.Fatalf("%d magic links stored under the hash with a 15-minute TTL, want 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM magic_links WHERE token_hash = convert_to($1, 'UTF8')`, raw); n != 0 {
		t.Fatal("raw token is stored")
	}
}

func TestRequestLinkLocaleFallsBackToEarliestStudio(t *testing.T) {
	f := newFixture(t)
	u := f.user(t, "ana@example.com", nil)
	f.member(t, u, f.tenant(t, "first", "es"), "owner")
	f.member(t, u, f.tenant(t, "second", "en"), "artist")

	if err := f.svc.RequestLink(context.Background(), "ana@example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	f.work(t)
	want, _, _, _ := i18n.Render("es", "login_link", i18n.LoginLinkData{})
	if m, _ := f.outbox.Latest("ana@example.com"); m.Subject != want {
		t.Fatalf("subject %q, want the es subject %q", m.Subject, want)
	}

	// Accept-Language outranks the studio default; the user's own locale outranks both.
	if err := f.svc.RequestLink(context.Background(), "ana@example.com", "", "en-GB,en;q=0.9"); err != nil {
		t.Fatal(err)
	}
	f.work(t)
	want, _, _, _ = i18n.Render("en", "login_link", i18n.LoginLinkData{})
	if m, _ := f.outbox.Latest("ana@example.com"); m.Subject != want {
		t.Fatalf("subject %q, want the en subject %q", m.Subject, want)
	}
	f.exec(t, `UPDATE users SET locale = 'pt-PT' WHERE id = $1`, u.ID)
	if err := f.svc.RequestLink(context.Background(), "ana@example.com", "", "en"); err != nil {
		t.Fatal(err)
	}
	f.work(t)
	want, _, _, _ = i18n.Render("pt-PT", "login_link", i18n.LoginLinkData{})
	if m, _ := f.outbox.Latest("ana@example.com"); m.Subject != want {
		t.Fatalf("subject %q, want the pt-PT subject %q", m.Subject, want)
	}
}

func TestRequestLinkUnknownOrInvalidEmailSendsNothing(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	long := strings.Repeat("a", 250) + "@x.io" // 255 characters
	for _, email := range []string{"ghost@example.com", "nope", "", long} {
		if err := f.svc.RequestLink(context.Background(), email, "", ""); err != nil {
			t.Errorf("%q: err = %v, want nil", email, err)
		}
	}
	// The unknown address is enqueued like a known one; the invalid ones are not.
	if n := f.work(t); n != 1 {
		t.Fatalf("worked %d jobs, want 1 (the unknown address)", n)
	}
	if n := len(f.outbox.All()); n != 0 {
		t.Fatalf("outbox has %d messages, want 0", n)
	}
	if n := f.count(t, `SELECT count(*) FROM magic_links`); n != 0 {
		t.Fatalf("%d magic links stored, want 0", n)
	}
	if n := f.count(t, `SELECT count(*) FROM users`); n != 1 {
		t.Fatalf("%d users, want 1 (no account auto-creation)", n)
	}
}

func TestRequestLinkRateLimited(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	f.requestN(t, context.Background(), 6)
	if n := len(f.outbox.All()); n != 5 {
		t.Fatalf("outbox has %d messages after 6 requests, want 5", n)
	}
	if n := f.count(t, `SELECT count(*) FROM magic_links`); n != 5 {
		t.Fatalf("%d magic links stored, want 5", n)
	}

	// The window is rolling: links older than an hour stop counting.
	f.exec(t, `UPDATE magic_links SET created_at = now() - interval '61 minutes'`)
	f.requestN(t, context.Background(), 1)
	if n := len(f.outbox.All()); n != 6 {
		t.Fatalf("outbox has %d messages after the window passed, want 6", n)
	}
}

// from is a request context whose caller is at ip, as httpx sets it.
func from(ip string) context.Context { return clientip.With(context.Background(), ip) }

// Someone who knows the owner's address can ask for links from their own address, but
// that spends only their own allowance: the owner, asking from elsewhere, still gets one.
func TestRequestLinkLimitIsPerRequester(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	f.requestN(t, from("198.51.100.7"), 6)
	if n := len(f.outbox.All()); n != 5 {
		t.Fatalf("outbox has %d messages after 6 requests from one address, want 5", n)
	}
	f.requestN(t, from("203.0.113.9"), 1)
	if n := len(f.outbox.All()); n != 6 {
		t.Fatalf("outbox has %d messages after the owner asked from another address, want 6", n)
	}
	// An IPv6 caller is one requester across its /64.
	for i := range 6 {
		ip := fmt.Sprintf("2001:db8:1:2::%x", i+1)
		if err := f.svc.RequestLink(from(ip), "ana@example.com", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.work(t); n != 6 {
		t.Fatalf("worked %d jobs, want 6", n)
	}
	if n := len(f.outbox.All()); n != 11 {
		t.Fatalf("outbox has %d messages after 6 requests from one /64, want 11", n)
	}
}

// However many addresses ask, one account gets at most 20 links an hour, so its inbox
// cannot be flooded.
func TestRequestLinkCapsLinksPerAccount(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	for i := range 21 {
		if err := f.svc.RequestLink(from(fmt.Sprintf("198.51.100.%d", i+1)), "ana@example.com", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.work(t); n != 21 {
		t.Fatalf("worked %d jobs, want 21", n)
	}
	if n := len(f.outbox.All()); n != 20 {
		t.Fatalf("outbox has %d messages after 21 requests from 21 addresses, want 20", n)
	}
}

// A few addresses together can reach the account cap, but not shut out an address the
// owner has signed in from: a link asked for there and then used lets that address past
// the cap (its own limit of 5 still holds). A new address stays capped.
func TestRequestLinkCapSparesARequesterThatSignedIn(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	owner := from("203.0.113.9")
	f.requestN(t, owner, 1)
	if _, err := f.svc.VerifyLink(owner, f.linkToken(t, "ana@example.com")); err != nil {
		t.Fatal(err)
	}
	// Sessions slide for 30 days, so an owner asks for a link after months of use, when
	// the session finally lapsed. That old sign-in still counts.
	f.exec(t, `UPDATE magic_links SET used_at = now() - interval '200 days'`)
	for i := range 4 {
		for range 5 {
			if err := f.svc.RequestLink(from(fmt.Sprintf("198.51.100.%d", i+1)), "ana@example.com", "", ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n := f.work(t); n != 20 {
		t.Fatalf("worked %d jobs, want 20", n)
	}
	if n := len(f.outbox.All()); n != 20 {
		t.Fatalf("outbox has %d messages after the owner's link and 4x5 others, want 20", n)
	}
	f.requestN(t, from("192.0.2.50"), 1)
	if n := len(f.outbox.All()); n != 20 {
		t.Fatalf("a new address got a link past the cap: outbox has %d messages, want 20", n)
	}
	f.requestN(t, owner, 1)
	if n := len(f.outbox.All()); n != 21 {
		t.Fatalf("the owner's address was capped: outbox has %d messages, want 21", n)
	}
}

func TestVerifyLinkSingleUse(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	ctx := context.Background()
	if err := f.svc.RequestLink(ctx, "ana@example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	token := f.linkToken(t, "ana@example.com")

	raw, err := f.svc.VerifyLink(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM sessions WHERE token_hash = $1 AND expires_at > now() + interval '29 days'`, identity.HashToken(raw)); n != 1 {
		t.Fatalf("%d sessions under the hash with a 30-day TTL, want 1", n)
	}
	if _, err := f.svc.VerifyLink(ctx, token); !errors.Is(err, identity.ErrInvalidLink) {
		t.Fatalf("second verify: err = %v, want ErrInvalidLink", err)
	}
	for _, bad := range []string{"", "garbage", raw} {
		if _, err := f.svc.VerifyLink(ctx, bad); !errors.Is(err, identity.ErrInvalidLink) {
			t.Fatalf("verify %q: err = %v, want ErrInvalidLink", bad, err)
		}
	}
}

func TestVerifyLinkExpired(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	ctx := context.Background()
	if err := f.svc.RequestLink(ctx, "ana@example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	token := f.linkToken(t, "ana@example.com")
	f.exec(t, `UPDATE magic_links SET expires_at = now() - interval '1 second'`)

	if _, err := f.svc.VerifyLink(ctx, token); !errors.Is(err, identity.ErrInvalidLink) {
		t.Fatalf("err = %v, want ErrInvalidLink", err)
	}
	if n := f.count(t, `SELECT count(*) FROM sessions`); n != 0 {
		t.Fatalf("%d sessions, want 0", n)
	}
}

func TestVerifyLinkActivatesEarliestMembership(t *testing.T) {
	f := newFixture(t)
	u := f.user(t, "ana@example.com", nil)
	first := f.tenant(t, "first", "pt-PT")
	f.member(t, u, first, "artist")
	f.member(t, u, f.tenant(t, "second", "pt-PT"), "owner")

	raw := f.session(t, "ana@example.com")
	var active *uuid.UUID
	if err := f.d.Owner.QueryRow(context.Background(), `SELECT active_tenant_id FROM sessions WHERE token_hash = $1`, identity.HashToken(raw)).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active == nil || *active != first.ID {
		t.Fatalf("active tenant = %v, want %v", active, first.ID)
	}
}

func TestVerifyLinkWithoutMembershipHasNoActiveTenant(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", ptr("en"))
	raw := f.session(t, "ana@example.com")
	if n := f.count(t, `SELECT count(*) FROM sessions WHERE token_hash = $1 AND active_tenant_id IS NULL`, identity.HashToken(raw)); n != 1 {
		t.Fatal("session without memberships has an active tenant")
	}
}

type failingMailer struct{}

func (failingMailer) Send(context.Context, mailer.Message) error { return errors.New("smtp down") }

// captureLogs points slog's default logger at a buffer for the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

// A failed send is logged with the request id and a redacted address, and leaves no
// link row behind: a retried job mints a fresh one, so a mail outage never spends the
// hourly allowance. The job is retried, at most 3 times in all.
func TestRequestLinkSendFailureIsLogged(t *testing.T) {
	logs := captureLogs(t)
	f := newFixtureWithMailer(t, failingMailer{})
	f.user(t, "ana@example.com", nil)
	ctx := requestid.With(context.Background(), "rid-send")
	if err := f.svc.RequestLink(ctx, "ana@example.com", "", ""); err != nil {
		t.Fatalf("err = %v; a send failure happens in the job and is only logged", err)
	}
	if n := f.work(t); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}
	var found bool
	for line := range strings.Lines(logs.String()) {
		var rec map[string]any
		if json.Unmarshal([]byte(line), &rec) == nil && rec["msg"] == "login link send failed" &&
			rec["request_id"] == "rid-send" && rec["recipient"] == "<redacted>@<redacted>.com" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no send-failure log line with request id and redacted recipient: %s", logs)
	}
	if strings.Contains(logs.String(), "ana@example.com") {
		t.Fatalf("log leaks the address: %s", logs)
	}
	if n := f.count(t, `SELECT count(*) FROM magic_links`); n != 0 {
		t.Fatalf("%d magic links after a failed send, want 0", n)
	}
	if n := f.count(t, `SELECT count(*) FROM river_job WHERE kind = 'send_login_link'
		AND state = 'retryable' AND attempt = 1 AND max_attempts = 3`); n != 1 {
		t.Fatal("the failed job is not waiting for a retry with 3 attempts in all")
	}
}

// recordingMailer records the context each send ran on.
type recordingMailer struct {
	err         error
	hasDeadline bool
	deadline    time.Time
	requestID   string
}

func (r *recordingMailer) Send(ctx context.Context, _ mailer.Message) error {
	r.err = ctx.Err()
	r.deadline, r.hasDeadline = ctx.Deadline()
	r.requestID = requestid.From(ctx)
	return nil
}

// The send runs in the job, after the request has finished, so it does not inherit the
// request's cancellation; it gets its own 10-second deadline and keeps the request id.
func TestRequestLinkSendSurvivesRequestCancel(t *testing.T) {
	rec := &recordingMailer{}
	f := newFixtureWithMailer(t, rec)
	f.user(t, "ana@example.com", nil)

	ctx, cancel := context.WithCancel(requestid.With(context.Background(), "rid-detached"))
	if err := f.svc.RequestLink(ctx, "ana@example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	cancel() // the response has gone out
	before := time.Now()
	if n := f.work(t); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}
	after := time.Now()

	if rec.err != nil {
		t.Fatalf("send ran on a cancelled context: %v", rec.err)
	}
	if !rec.hasDeadline || rec.deadline.Before(before.Add(10*time.Second)) || rec.deadline.After(after.Add(10*time.Second)) {
		t.Fatalf("send deadline = %v after work started (set %v), want 10s", rec.deadline.Sub(before), rec.hasDeadline)
	}
	if rec.requestID != "rid-detached" {
		t.Fatalf("request id on the send context = %q", rec.requestID)
	}
}

type panickingMailer struct{}

func (panickingMailer) Send(context.Context, mailer.Message) error { panic("mailer exploded") }

// A panic in the send fails the job, which River recovers and retries, and leaves no
// link row behind, as a returned error does.
func TestRequestLinkRecoversPanics(t *testing.T) {
	logs := captureLogs(t)
	f := newFixtureWithMailer(t, panickingMailer{})
	f.user(t, "ana@example.com", nil)
	f.requestN(t, context.Background(), 1)
	if n := f.count(t, `SELECT count(*) FROM magic_links`); n != 0 {
		t.Fatalf("%d magic links after a panicking send, want 0", n)
	}
	if n := f.count(t, `SELECT count(*) FROM river_job WHERE state = 'retryable'`); n != 1 {
		t.Fatal("the panicked job is not waiting for a retry")
	}
	if strings.Contains(logs.String(), "ana@example.com") {
		t.Fatalf("log leaks the address: %s", logs)
	}
}

func TestVerifyLinkConcurrentSingleUse(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	ctx := context.Background()
	if err := f.svc.RequestLink(ctx, "ana@example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	token := f.linkToken(t, "ana@example.com")

	const n = 8
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			_, err := f.svc.VerifyLink(ctx, token)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	ok := 0
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, identity.ErrInvalidLink):
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d concurrent verifies succeeded, want exactly 1", ok)
	}
	if c := f.count(t, `SELECT count(*) FROM sessions`); c != 1 {
		t.Fatalf("%d sessions, want 1", c)
	}
}

func TestRequestLinkRateLimitHoldsUnderConcurrency(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if err := f.svc.RequestLink(context.Background(), "ana@example.com", "", ""); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	// The jobs are worked two at a time (the auth_email queue), so they race for the count.
	if n := f.work(t); n != 12 {
		t.Fatalf("worked %d jobs, want 12", n)
	}
	if c := f.count(t, `SELECT count(*) FROM magic_links`); c != 5 {
		t.Fatalf("%d magic links after 12 concurrent requests, want 5", c)
	}
	if c := len(f.outbox.All()); c != 5 {
		t.Fatalf("%d messages after 12 concurrent requests, want 5", c)
	}
}
