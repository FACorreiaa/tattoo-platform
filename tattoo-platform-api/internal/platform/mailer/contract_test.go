package mailer_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"tt-platform-api/internal/platform/mailer"
)

// TestMailerContract runs the same checks on the fake (Outbox) and the real adapter
// (Resend against a stub server): Send accepts a full message and what arrives is
// that message, addressed to that one recipient.
func TestMailerContract(t *testing.T) {
	msg := mailer.Message{To: "ana@example.com", Subject: "S", Text: "T", HTML: "<p>H</p>", Purpose: "login_link"}

	type delivered struct{ to, subject, text, html string }
	adapters := map[string]func(t *testing.T) (mailer.Mailer, func() []delivered){
		"outbox": func(t *testing.T) (mailer.Mailer, func() []delivered) {
			o := mailer.NewOutbox()
			return o, func() []delivered {
				var out []delivered
				for _, m := range o.All() {
					out = append(out, delivered{m.To, m.Subject, m.Text, m.HTML})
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
				}
				_ = json.NewDecoder(r.Body).Decode(&p)
				for _, to := range p.To {
					out = append(out, delivered{to, p.Subject, p.Text, p.HTML})
				}
				_, _ = w.Write([]byte(`{"id":"em_1"}`))
			}))
			t.Cleanup(srv.Close)
			return mailer.Resend{APIKey: "k", From: "f@example.com", BaseURL: srv.URL, Client: srv.Client()}, func() []delivered { return out }
		},
	}

	for name, newAdapter := range adapters {
		t.Run(name, func(t *testing.T) {
			m, sent := newAdapter(t)
			if err := m.Send(t.Context(), msg); err != nil {
				t.Fatal(err)
			}
			got := sent()
			want := delivered{msg.To, msg.Subject, msg.Text, msg.HTML}
			if len(got) != 1 || got[0] != want {
				t.Fatalf("delivered %+v, want exactly %+v", got, want)
			}
		})
	}
}
