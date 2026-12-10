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
	"strings"
)

// Message is one email. Purpose labels it in logs ("login_link").
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
	Purpose string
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
func (s Settings) From() string {
	if s.FromName == "" {
		return s.FromEmail
	}
	return s.FromName + " <" + s.FromEmail + ">"
}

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
	return Resend{APIKey: s.APIKey, From: s.From()}, nil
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
