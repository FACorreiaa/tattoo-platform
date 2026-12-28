package mailer_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tt-platform-api/internal/platform/mailer"
)

// captureLogs points slog's default logger at a buffer for the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestResendSendsPayload(t *testing.T) {
	logs := captureLogs(t)
	var got map[string]any
	var auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"id":"em_1"}`))
	}))
	defer srv.Close()

	m := mailer.Resend{APIKey: "k", FromEmail: "no-reply@example.com", FromName: "Tattoo Platform", BaseURL: srv.URL + "/", Client: srv.Client()}
	err := m.Send(t.Context(), mailer.Message{To: "ana@example.com", Subject: "S", Text: "T", HTML: "<p>H</p>", Purpose: "login_link"})
	if err != nil {
		t.Fatal(err)
	}
	if path != "/emails" {
		t.Errorf("path = %q, want /emails", path)
	}
	if auth != "Bearer k" {
		t.Errorf("Authorization = %q", auth)
	}
	if got["from"] != "Tattoo Platform <no-reply@example.com>" || got["subject"] != "S" || got["text"] != "T" || got["html"] != "<p>H</p>" {
		t.Errorf("payload %v", got)
	}
	if to, _ := got["to"].([]any); len(to) != 1 || to[0] != "ana@example.com" {
		t.Errorf("to = %v", got["to"])
	}
	if out := logs.String(); strings.Contains(out, "ana@example.com") || !strings.Contains(out, "em_1") {
		t.Errorf("logs leak the address or miss the id: %s", out)
	}
}

func TestResendOmitsEmptyHTML(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"id":"em_2"}`))
	}))
	defer srv.Close()
	m := mailer.Resend{APIKey: "k", FromEmail: "f@example.com", BaseURL: srv.URL}
	if err := m.Send(t.Context(), mailer.Message{To: "a@b.com", Subject: "S", Text: "T"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["html"]; ok {
		t.Errorf("html present: %v", got)
	}
}

func TestResendNon2xxIsError(t *testing.T) {
	logs := captureLogs(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"bad"}`))
	}))
	defer srv.Close()
	m := mailer.Resend{APIKey: "k", FromEmail: "f@example.com", BaseURL: srv.URL}
	err := m.Send(t.Context(), mailer.Message{To: "ana@example.com", Subject: "S", Text: "secret-link"})
	if err == nil || !strings.Contains(err.Error(), "422") {
		t.Fatalf("err = %v, want an error naming 422", err)
	}
	if out := logs.String() + err.Error(); strings.Contains(out, "ana@example.com") || strings.Contains(out, "secret-link") {
		t.Errorf("leaked address or body: %s", out)
	}
}

func TestOutboxLatest(t *testing.T) {
	logs := captureLogs(t)
	o := mailer.NewOutbox()
	if _, ok := o.Latest("ana@example.com"); ok {
		t.Fatal("empty outbox has a message")
	}
	for _, s := range []string{"one", "two"} {
		if err := o.Send(t.Context(), mailer.Message{To: "ana@example.com", Subject: s, Text: "body " + s}); err != nil {
			t.Fatal(err)
		}
	}
	_ = o.Send(t.Context(), mailer.Message{To: "bo@example.com", Subject: "other"})

	got, ok := o.Latest("ana@example.com")
	if !ok || got.Subject != "two" {
		t.Fatalf("Latest = %+v, %v; want subject two", got, ok)
	}
	if n := len(o.All()); n != 3 {
		t.Fatalf("All has %d messages, want 3", n)
	}
	if out := logs.String(); strings.Contains(out, "ana@example.com") || strings.Contains(out, "body one") {
		t.Errorf("outbox log leaks: %s", out)
	}
}

func TestNew(t *testing.T) {
	configured := mailer.Settings{APIKey: "k", FromEmail: "no-reply@example.com", FromName: "Tattoo Platform"}

	m, err := mailer.New(configured, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.(*mailer.Outbox); !ok {
		t.Errorf("dev: got %T, want *mailer.Outbox", m)
	}

	m, err = mailer.New(configured, "prod")
	if err != nil {
		t.Fatal(err)
	}
	r, ok := m.(mailer.Resend)
	if !ok {
		t.Fatalf("prod: got %T, want mailer.Resend", m)
	}
	if r.FromEmail != "no-reply@example.com" || r.FromName != "Tattoo Platform" || r.APIKey != "k" {
		t.Errorf("prod: %+v", r)
	}

	if _, err := mailer.New(mailer.Settings{FromName: "Tattoo Platform"}, "prod"); err == nil {
		t.Error("prod without RESEND_API_KEY/MAIL_FROM: want a startup error, got nil")
	}
}

func TestRedactEmail(t *testing.T) {
	for in, want := range map[string]string{
		"ana@example.com": "<redacted>@<redacted>.com",
		"nope":            "<redacted>",
		"a@localhost":     "<redacted>@<redacted>.localhost",
	} {
		if got := mailer.RedactEmail(in); got != want {
			t.Errorf("RedactEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResendFromFormatting(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"Estúdio Demo", "Estúdio Demo <noreply@example.com>"},
		{"Ink, Co.", `"Ink, Co." <noreply@example.com>`},
		{`Say "hi" \ you`, `"Say \"hi\" \\ you" <noreply@example.com>`},
		{"", "noreply@example.com"},
	} {
		var got map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&got)
			_, _ = w.Write([]byte(`{"id":"em_3"}`))
		}))
		m := mailer.Resend{APIKey: "k", FromEmail: "noreply@example.com", FromName: "default", BaseURL: srv.URL}
		msg := mailer.Message{To: "a@b.com", Subject: "S", Text: "T", FromName: tc.name}
		if tc.name == "" {
			m.FromName = ""
		}
		if err := m.Send(t.Context(), msg); err != nil {
			t.Fatal(err)
		}
		srv.Close()
		if got["from"] != tc.want {
			t.Errorf("FromName %q: from = %q, want %q", tc.name, got["from"], tc.want)
		}
	}
}

func TestSettingsFromQuotesSpecials(t *testing.T) {
	s := mailer.Settings{FromEmail: "n@example.com", FromName: "Ink, Co."}
	if got := s.From(); got != `"Ink, Co." <n@example.com>` {
		t.Errorf("From() = %q", got)
	}
}

func TestResendFallsBackToConfiguredName(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"id":"em_4"}`))
	}))
	defer srv.Close()
	m := mailer.Resend{APIKey: "k", FromEmail: "n@example.com", FromName: "Ink, Co.", BaseURL: srv.URL}
	if err := m.Send(t.Context(), mailer.Message{To: "a@b.com", Subject: "S", Text: "T"}); err != nil {
		t.Fatal(err)
	}
	if got["from"] != `"Ink, Co." <n@example.com>` {
		t.Errorf("from = %v", got["from"])
	}
	if _, ok := got["headers"]; ok {
		t.Errorf("headers present without any: %v", got)
	}
}

// A 429 is a rate limit, not a failure: the error carries Retry-After (seconds, or an
// HTTP date), a default when it is absent, unparsable or not in the future, and a cap
// when it is longer. It is logged at Warn, without the address, and the response body
// is neither logged nor returned.
func TestResendRateLimited(t *testing.T) {
	for _, tc := range []struct {
		name       string
		retryAfter string
		want       time.Duration
	}{
		{"seconds", "7", 7 * time.Second},
		{"absent", "", mailer.DefaultRetryAfter},
		{"unparsable", "soon", mailer.DefaultRetryAfter},
		{"zero", "0", mailer.DefaultRetryAfter},
		{"negative", "-3", mailer.DefaultRetryAfter},
		{"past date", "Wed, 21 Oct 2015 07:28:00 GMT", mailer.DefaultRetryAfter},
		{"too long", "86400", mailer.MaxRetryAfter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLogs(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"name":"rate_limit_exceeded","message":"ana@example.com too fast","statusCode":429}`))
			}))
			defer srv.Close()
			m := mailer.Resend{APIKey: "k", FromEmail: "f@example.com", BaseURL: srv.URL, Client: srv.Client()}
			err := m.Send(t.Context(), mailer.Message{To: "ana@example.com", Subject: "S", Text: "T"})
			d, ok := mailer.RetryAfter(err)
			if !ok || d != tc.want {
				t.Fatalf("RetryAfter(%v) = %v, %v; want %v, true", err, d, ok, tc.want)
			}
			out := logs.String()
			if strings.Contains(out, "level=ERROR") || !strings.Contains(out, "level=WARN") {
				t.Errorf("a rate limit should log at Warn, not Error: %s", out)
			}
			if out += err.Error(); strings.Contains(out, "ana@example.com") {
				t.Errorf("leaked the address: %s", out)
			}
		})
	}
}

// An HTTP-date Retry-After in the future is the time until then.
func TestResendRetryAfterDate(t *testing.T) {
	at := time.Now().Add(20 * time.Second).UTC().Format(http.TimeFormat)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", at)
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	m := mailer.Resend{APIKey: "k", FromEmail: "f@example.com", BaseURL: srv.URL, Client: srv.Client()}
	d, ok := mailer.RetryAfter(m.Send(t.Context(), mailer.Message{To: "a@b.com", Subject: "S", Text: "T"}))
	if !ok || d < 10*time.Second || d > 21*time.Second {
		t.Fatalf("RetryAfter = %v, %v; want about 20s", d, ok)
	}
}

// A 429 for a spent daily or monthly quota is not worth waiting seconds for: it is an
// ordinary failure, so River's attempts and backoff bound it.
func TestResendQuotaIsAFailure(t *testing.T) {
	for _, name := range []string{"daily_quota_exceeded", "monthly_quota_exceeded"} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"name":"` + name + `","message":"quota","statusCode":429}`))
			}))
			defer srv.Close()
			m := mailer.Resend{APIKey: "k", FromEmail: "f@example.com", BaseURL: srv.URL, Client: srv.Client()}
			err := m.Send(t.Context(), mailer.Message{To: "a@b.com", Subject: "S", Text: "T"})
			if err == nil || !strings.Contains(err.Error(), "429") {
				t.Fatalf("err = %v, want an error naming 429", err)
			}
			if _, ok := mailer.RetryAfter(err); ok {
				t.Fatalf("a spent quota is a rate limit: %v", err)
			}
		})
	}
}

// RetryAfter sees through wrapping, and says nothing of other errors.
func TestRetryAfterUnwraps(t *testing.T) {
	err := fmt.Errorf("job: %w", mailer.RateLimited(3*time.Second))
	if d, ok := mailer.RetryAfter(err); !ok || d != 3*time.Second {
		t.Fatalf("RetryAfter(wrapped) = %v, %v", d, ok)
	}
	for _, other := range []error{nil, errors.New("down"), mailer.ErrBadHeader} {
		if _, ok := mailer.RetryAfter(other); ok {
			t.Errorf("RetryAfter(%v) is a rate limit", other)
		}
	}
}

// The Outbox can be told to rate-limit its next sends, recording none of them.
func TestOutboxRateLimitNext(t *testing.T) {
	o := mailer.NewOutbox()
	o.RateLimitNext(2, 9*time.Second)
	msg := mailer.Message{To: "a@b.com", Subject: "S", Text: "T"}
	for i := range 2 {
		if d, ok := mailer.RetryAfter(o.Send(t.Context(), msg)); !ok || d != 9*time.Second {
			t.Fatalf("send %d: RetryAfter = %v, %v; want 9s", i+1, d, ok)
		}
	}
	if err := o.Send(t.Context(), msg); err != nil {
		t.Fatal(err)
	}
	if n := len(o.All()); n != 1 {
		t.Fatalf("%d recorded, want 1: rate-limited sends record nothing", n)
	}
}

// Only an answer that says no is a refusal. A server error or no answer may come after the
// message was taken.
func TestResendRefused(t *testing.T) {
	msg := mailer.Message{To: "ana@example.com", Subject: "S", Text: "T"}
	for status, want := range map[int]bool{400: true, 401: true, 403: true, 422: true, 429: true, 408: false, 500: false, 502: false, 504: false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"name":"daily_quota_exceeded"}`))
		}))
		err := mailer.Resend{APIKey: "k", FromEmail: "f@example.com", BaseURL: srv.URL, Client: srv.Client()}.Send(t.Context(), msg)
		srv.Close()
		if err == nil || mailer.Refused(fmt.Errorf("job: %w", err)) != want {
			t.Errorf("%d: Refused(%v) = %t, want %t", status, err, !want, want)
		}
	}

	// The provider takes the message, and the answer never comes.
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	client := &http.Client{Timeout: 50 * time.Millisecond}
	if err := (mailer.Resend{APIKey: "k", FromEmail: "f@example.com", BaseURL: srv.URL, Client: client}).Send(t.Context(), msg); err == nil || mailer.Refused(err) {
		t.Errorf("a timeout: %v, want an error that is no refusal", err)
	}
	if mailer.Refused(nil) {
		t.Error("no error is a refusal")
	}
}

// Every send that fails is one line at Error, whoever asked for it. The alert rules in the infra
// repository (observability/alerts/platform_rules.py, tattoo-*) select on its message, status and
// purpose. Change both together.
func TestResendLogsEveryFailure(t *testing.T) {
	answer := func(status int, body string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
	}
	gone := answer(http.StatusOK, "")
	gone.Close()
	for name, tt := range map[string]struct {
		srv    *httptest.Server
		status string
	}{
		"bad key":     {answer(http.StatusUnauthorized, `{}`), "401"},
		"spent quota": {answer(http.StatusTooManyRequests, `{"name":"daily_quota_exceeded"}`), "429"},
		"their fault": {answer(http.StatusBadGateway, ``), "502"},
		"no answer":   {gone, "0"},
	} {
		t.Run(name, func(t *testing.T) {
			defer tt.srv.Close()
			logs := captureLogs(t)
			m := mailer.Resend{APIKey: "k", FromEmail: "f@example.com", BaseURL: tt.srv.URL}
			if err := m.Send(t.Context(), mailer.Message{To: "ana@example.com", Subject: "S", Text: "secret-link", Purpose: "login_link"}); err == nil {
				t.Fatal("no error")
			}
			out := logs.String()
			if strings.Contains(out, "ana@example.com") || strings.Contains(out, "secret-link") {
				t.Errorf("leaked address or body: %s", out)
			}
			if strings.Count(out, "\n") != 1 {
				t.Errorf("want one line: %q", out)
			}
			for _, want := range []string{"level=ERROR ", `msg="resend mail failed" `, "status=" + tt.status + " ", "purpose=login_link"} {
				if !strings.Contains(out, want) {
					t.Errorf("no %s in %s", want, out)
				}
			}
		})
	}
}
