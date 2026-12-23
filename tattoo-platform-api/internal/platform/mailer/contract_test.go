package mailer_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"tt-platform-api/internal/platform/mailer"
)

// TestMailerContract runs the same checks on the fake (Outbox) and the real adapter
// (Resend against a stub server): Send accepts a full message and what arrives is
// that message, addressed to that one recipient.
func TestMailerContract(t *testing.T) {
	msg := mailer.Message{To: "ana@example.com", Subject: "S", Text: "T", HTML: "<p>H</p>", Purpose: "login_link"}

	type delivered struct {
		to, subject, text, html, fromName string
		headers                           map[string]string
	}
	adapters := map[string]func(t *testing.T) (mailer.Mailer, func() []delivered){
		"outbox": func(t *testing.T) (mailer.Mailer, func() []delivered) {
			o := mailer.NewOutbox()
			return o, func() []delivered {
				var out []delivered
				for _, m := range o.All() {
					out = append(out, delivered{m.To, m.Subject, m.Text, m.HTML, m.FromName, m.Headers})
				}
				return out
			}
		},
		"resend": func(t *testing.T) (mailer.Mailer, func() []delivered) {
			var out []delivered
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var p struct {
					To                  []string
					Subject, Text, HTML string
					From                string
					Headers             map[string]string
				}
				_ = json.NewDecoder(r.Body).Decode(&p)
				for _, to := range p.To {
					out = append(out, delivered{to, p.Subject, p.Text, p.HTML, fromName(p.From), p.Headers})
				}
				_, _ = w.Write([]byte(`{"id":"em_1"}`))
			}))
			t.Cleanup(srv.Close)
			return mailer.Resend{APIKey: "k", FromEmail: "f@example.com", BaseURL: srv.URL, Client: srv.Client()}, func() []delivered { return out }
		},
	}

	for name, newAdapter := range adapters {
		t.Run(name, func(t *testing.T) {
			m, sent := newAdapter(t)
			if err := m.Send(t.Context(), msg); err != nil {
				t.Fatal(err)
			}
			got := sent()
			want := delivered{msg.To, msg.Subject, msg.Text, msg.HTML, "", nil}
			if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
				t.Fatalf("delivered %+v, want exactly %+v", got, want)
			}

			// FromName and the two list headers arrive verbatim.
			rich := msg
			rich.FromName = "Estúdio Demo"
			rich.Headers = map[string]string{
				"List-Unsubscribe":      "<https://example.com/u/abc>",
				"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
			}
			if err := m.Send(t.Context(), rich); err != nil {
				t.Fatal(err)
			}
			got = sent()
			wantRich := delivered{rich.To, rich.Subject, rich.Text, rich.HTML, "Estúdio Demo", rich.Headers}
			if len(got) != 2 || !reflect.DeepEqual(got[1], wantRich) {
				t.Fatalf("delivered %+v, want %+v second", got, wantRich)
			}

			// Bad input is refused and nothing more is delivered.
			for label, bad := range map[string]mailer.Message{
				"bcc header":     {To: msg.To, Subject: "S", Text: "T", Headers: map[string]string{"Bcc": "x@example.com"}},
				"header CRLF":    {To: msg.To, Subject: "S", Text: "T", Headers: map[string]string{"List-Unsubscribe": "<a>\r\nBcc: x"}},
				"from name CRLF": {To: msg.To, Subject: "S", Text: "T", FromName: "a\r\nBcc: x"},
				"from name LF":   {To: msg.To, Subject: "S", Text: "T", FromName: "a\nb"},
			} {
				if err := m.Send(t.Context(), bad); !errors.Is(err, mailer.ErrBadHeader) {
					t.Errorf("%s: err = %v, want ErrBadHeader", label, err)
				} else if !mailer.Refused(err) {
					t.Errorf("%s: %v is no refusal", label, err)
				}
			}
			if n := len(sent()); n != 2 {
				t.Errorf("%d delivered after refusals, want 2", n)
			}
		})
	}
}

// TestMailerRateLimitContract: both adapters can refuse a message for now, and say so
// the same way: RetryAfter reports how long to wait, and nothing is delivered.
func TestMailerRateLimitContract(t *testing.T) {
	msg := mailer.Message{To: "ana@example.com", Subject: "S", Text: "T"}
	adapters := map[string]func(t *testing.T) (mailer.Mailer, func() int){
		"outbox": func(t *testing.T) (mailer.Mailer, func() int) {
			o := mailer.NewOutbox()
			o.RateLimitNext(1, 7*time.Second)
			return o, func() int { return len(o.All()) }
		},
		"resend": func(t *testing.T) (mailer.Mailer, func() int) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "7")
				w.WriteHeader(http.StatusTooManyRequests)
			}))
			t.Cleanup(srv.Close)
			return mailer.Resend{APIKey: "k", FromEmail: "f@example.com", BaseURL: srv.URL, Client: srv.Client()}, func() int { return 0 }
		},
	}
	for name, newAdapter := range adapters {
		t.Run(name, func(t *testing.T) {
			m, delivered := newAdapter(t)
			err := m.Send(t.Context(), msg)
			if d, ok := mailer.RetryAfter(err); !ok || d != 7*time.Second {
				t.Fatalf("RetryAfter(%v) = %v, %v; want 7s", err, d, ok)
			}
			if !mailer.Refused(err) {
				t.Errorf("%v is no refusal", err)
			}
			if n := delivered(); n != 0 {
				t.Fatalf("%d delivered while rate limited, want 0", n)
			}
		})
	}
}

// fromName pulls the display name out of a from string: "Name <addr>" gives Name; a
// bare address gives "".
func fromName(from string) string {
	name, _, ok := strings.Cut(from, " <")
	if !ok {
		return ""
	}
	return name
}
