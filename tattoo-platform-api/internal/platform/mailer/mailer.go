// Package mailer sends transactional email. It is a port with two adapters: Outbox,
// an in-memory fake used in dev and tests, and Resend, the real one. Ported from
// norviq-backend-v2/internal/platform/mailer.
//
// Nothing in this package logs a message body or a full address: bodies carry sign-in
// links, so logs name the purpose and a redacted recipient only.
package mailer

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Message is one email. Purpose labels it in logs ("login_link").
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
	Purpose string
	// FromName, when set, replaces MAIL_FROM_NAME as the sender's display name; the
	// address is always MAIL_FROM. CR or LF in it is ErrBadHeader.
	FromName string
	// Headers are extra mail headers. Only List-Unsubscribe and List-Unsubscribe-Post
	// are accepted, matched by exact canonical case; anything else, or a value with
	// CR or LF, is ErrBadHeader. Nil or empty is fine.
	Headers map[string]string
}

// ErrBadHeader means a message carries a header or sender name that is not allowed.
// Both adapters refuse it before doing anything.
var ErrBadHeader = errors.New("mailer: bad header")

var allowedHeaders = map[string]bool{"List-Unsubscribe": true, "List-Unsubscribe-Post": true}

// validate is the one check both adapters run before sending or recording.
func validate(m Message) error {
	if strings.ContainsAny(m.FromName, "\r\n") {
		return fmt.Errorf("%w: sender name", ErrBadHeader)
	}
	for k, v := range m.Headers {
		if !allowedHeaders[k] {
			return fmt.Errorf("%w: %q not allowed", ErrBadHeader, k)
		}
		if strings.ContainsAny(v, "\r\n") {
			return fmt.Errorf("%w: %s value", ErrBadHeader, k)
		}
	}
	return nil
}

// formatFrom renders "Name <address>", quoting the name per RFC 5322 when it holds
// specials (and escaping " and \ inside). UTF-8 stays as it is. An empty name gives
// the bare address.
func formatFrom(name, addr string) string {
	if name == "" {
		return addr
	}
	if strings.ContainsAny(name, `()<>[]:;@\,."`) {
		name = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`
	}
	return name + " <" + addr + ">"
}

// Mailer delivers a message.
type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// Settings configure the real mailer.
type Settings struct {
	APIKey    string `env:"RESEND_API_KEY"`
	FromEmail string `env:"MAIL_FROM"`
	FromName  string `env:"MAIL_FROM_NAME" envDefault:"Tattoo Platform"`
}

// Configured reports whether Resend can be used.
func (s Settings) Configured() bool { return s.APIKey != "" && s.FromEmail != "" }

// From is the sender as "Name <address>", or the bare address without a name.
func (s Settings) From() string { return formatFrom(s.FromName, s.FromEmail) }

// ErrNotConfigured means a non-dev environment has no RESEND_API_KEY or MAIL_FROM.
var ErrNotConfigured = errors.New("mailer: RESEND_API_KEY and MAIL_FROM are required outside dev")

// New returns the Outbox in dev, whatever the settings, so dev never sends real
// email. Elsewhere it returns Resend, and an unconfigured mailer is a startup error
// rather than a silent Outbox: production must not swallow sign-in links.
func New(s Settings, env string) (Mailer, error) {
	if env == "dev" {
		return NewOutbox(), nil
	}
	if !s.Configured() {
		return nil, ErrNotConfigured
	}
	return Resend{APIKey: s.APIKey, FromEmail: s.FromEmail, FromName: s.FromName}, nil
}

// RedactEmail keeps only the top-level domain: "<redacted>@<redacted>.com".
func RedactEmail(email string) string {
	_, domain, ok := strings.Cut(email, "@")
	if !ok {
		return "<redacted>"
	}
	tld := "domain"
	if i := strings.LastIndex(domain, "."); i >= 0 && i < len(domain)-1 {
		tld = domain[i+1:]
	} else if i < 0 && domain != "" {
		tld = domain
	}
	return "<redacted>@<redacted>." + tld
}

func purpose(m Message) string {
	if m.Purpose == "" {
		return "general"
	}
	return m.Purpose
}
