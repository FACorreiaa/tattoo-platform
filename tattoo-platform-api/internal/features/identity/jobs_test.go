package identity_test

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/platform/rls"
)

// tokenShaped matches 32 random bytes in base64url, the form of every token we mint.
var tokenShaped = regexp.MustCompile(`[A-Za-z0-9_-]{43}`)

// RequestLink only enqueues: the job's arguments hold the address, the locale inputs and
// the requester's bucket, never a token, and no link row exists until the job runs and
// mints one. An unknown address is enqueued like a known one; an invalid one is not.
func TestRequestLinkEnqueues(t *testing.T) {
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	if err := f.svc.RequestLink(from("198.51.100.7"), "Ana@Example.com", "en", "es"); err != nil {
		t.Fatal(err)
	}

	var raw string
	if err := f.d.Owner.QueryRow(context.Background(),
		`SELECT args::text FROM river_job WHERE kind = 'send_login_link' AND queue = 'auth_email'`).Scan(&raw); err != nil {
		t.Fatalf("one send_login_link job on auth_email: %v", err)
	}
	if tokenShaped.MatchString(raw) {
		t.Fatalf("job args hold a token-shaped string: %s", raw)
	}
	var args identity.SendLoginLinkArgs
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		t.Fatal(err)
	}
	if want := (identity.SendLoginLinkArgs{Email: "ana@example.com", Locale: "en", AcceptLanguage: "es", Requester: "198.51.100.7"}); args != want {
		t.Fatalf("args = %+v, want %+v", args, want)
	}
	if n := f.count(t, `SELECT count(*) FROM magic_links`); n != 0 || len(f.outbox.All()) != 0 {
		t.Fatalf("before the job runs: %d links, %d messages; want none", n, len(f.outbox.All()))
	}

	if n := f.work(t); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM magic_links`); n != 1 || len(f.outbox.All()) != 1 {
		t.Fatalf("after the job ran: %d links, %d messages; want 1, 1", n, len(f.outbox.All()))
	}

	for _, email := range []string{"ghost@example.com", "nope"} {
		if err := f.svc.RequestLink(context.Background(), email, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM river_job WHERE state = 'available'`); n != 1 {
		t.Fatalf("%d jobs enqueued for an unknown and an invalid address, want 1", n)
	}
	if n := f.work(t); n != 1 || len(f.outbox.All()) != 1 {
		t.Fatalf("worked %d jobs and sent %d messages in all, want 1 and still 1", n, len(f.outbox.All()))
	}
}

// The purge drops unused links a day past expiry, used links over a year old and expired
// sessions. It keeps used links younger than a year: the account-cap exemption reads them.
func TestPurgeExpiredAuth(t *testing.T) {
	f := newFixture(t)
	u := f.user(t, "ana@example.com", nil)
	// used is '' for an unused link.
	link := func(name, expires, used string) {
		t.Helper()
		f.exec(t, `INSERT INTO magic_links (token_hash, user_id, expires_at, used_at, created_at)
			VALUES (sha256(convert_to($1, 'UTF8')), $2, now() + $3::interval, now() + nullif($4, '')::interval, now() + $3::interval - interval '15 minutes')`,
			name, u.ID, expires, used)
	}
	session := func(name, expires string) {
		t.Helper()
		f.exec(t, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (sha256(convert_to($1, 'UTF8')), $2, now() + $3::interval)`,
			name, u.ID, expires)
	}
	link("unused-expired-2-days", "-2 days", "")
	link("unused-expired-12-hours", "-12 hours", "")
	link("unused-live", "10 minutes", "")
	link("used-200-days", "-200 days", "-200 days")
	link("used-400-days", "-400 days", "-400 days")
	session("session-expired", "-1 minute")
	session("session-live", "20 days")
	// The day limit counts from the service's clock; two studios, for the job works each in turn.
	studios := []uuid.UUID{f.tenant(t, "purge-a", "pt-PT").ID, f.tenant(t, "purge-b", "pt-PT").ID}
	for _, id := range studios {
		for _, ago := range []int{0, 180, 181, 400} {
			f.consoleDay(t, id, u.ID, testNow.AddDate(0, 0, -ago))
		}
	}

	ctx := context.Background()
	err := f.runner.GlobalJobs(ctx, func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, identity.PurgeExpiredAuthArgs{}, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := f.work(t); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}

	for name, want := range map[string]int{
		"unused-expired-2-days": 0, "unused-expired-12-hours": 1, "unused-live": 1,
		"used-200-days": 1, "used-400-days": 0,
	} {
		if n := f.count(t, `SELECT count(*) FROM magic_links WHERE token_hash = sha256(convert_to($1, 'UTF8'))`, name); n != want {
			t.Errorf("link %s: %d rows, want %d", name, n, want)
		}
	}
	for _, id := range studios {
		if got := f.consoleDays(t, id); len(got) != 2 || got[0] != testNow.AddDate(0, 0, -180).Format(time.DateOnly) {
			t.Errorf("console days left = %v, want today and 180 days ago", got)
		}
	}
	for name, want := range map[string]int{"session-expired": 0, "session-live": 1} {
		if n := f.count(t, `SELECT count(*) FROM sessions WHERE token_hash = sha256(convert_to($1, 'UTF8'))`, name); n != want {
			t.Errorf("session %s: %d rows, want %d", name, n, want)
		}
	}
}

// A rate limit snoozes the job instead of failing it: no attempt is spent, the link it
// minted is deleted (so no live token was never sent), and nothing is logged at Error.
// Worked again once the limit has passed, the job mints one fresh link and sends it, and
// that link signs in.
func TestSendLoginLinkSnoozesOnRateLimit(t *testing.T) {
	logs := captureLogs(t)
	f := newFixture(t)
	f.user(t, "ana@example.com", nil)
	f.outbox.RateLimitNext(1, time.Minute)
	if err := f.svc.RequestLink(context.Background(), "ana@example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	f.requireWorked(t, 1)

	if n := f.count(t, `SELECT count(*) FROM river_job WHERE kind = 'send_login_link'
		AND state = 'scheduled' AND attempt = 0 AND max_attempts = 3 AND scheduled_at > now() + interval '30 seconds'`); n != 1 {
		t.Fatal("the rate-limited job is not snoozed about a minute with no attempt spent")
	}
	if n := f.count(t, `SELECT count(*) FROM magic_links`); n != 0 || len(f.outbox.All()) != 0 {
		t.Fatalf("after the rate limit: %d links, %d messages; want none", n, len(f.outbox.All()))
	}
	for line := range strings.Lines(logs.String()) {
		var rec map[string]any
		if json.Unmarshal([]byte(line), &rec) == nil && rec["level"] == "ERROR" {
			t.Errorf("a rate limit logged at Error: %s", line)
		}
	}

	f.exec(t, `UPDATE river_job SET state = 'available', scheduled_at = now() WHERE kind = 'send_login_link'`)
	f.requireWorked(t, 1)
	if n := f.count(t, `SELECT count(*) FROM magic_links`); n != 1 || len(f.outbox.All()) != 1 {
		t.Fatalf("after the retry: %d links, %d messages; want 1, 1", n, len(f.outbox.All()))
	}
	if n := f.count(t, `SELECT count(*) FROM river_job WHERE kind = 'send_login_link' AND state = 'completed' AND attempt = 1`); n != 1 {
		t.Fatal("the retried job did not complete on its first counted attempt")
	}
	m, _ := f.outbox.Latest("ana@example.com")
	match := tokenInLink.FindStringSubmatch(m.Text)
	if match == nil {
		t.Fatalf("no link in message text: %q", m.Text)
	}
	if _, err := f.svc.VerifyLink(context.Background(), match[1]); err != nil {
		t.Fatalf("the link sent after the snooze does not sign in: %v", err)
	}
}
