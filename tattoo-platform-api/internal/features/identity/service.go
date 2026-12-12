package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/clientip"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/requestid"
	"tt-platform-api/internal/platform/rls"
)

const (
	linkTTLMinutes = 15 // magic-link lifetime, also shown in the email
	sessionTTLDays = 30 // session lifetime, renewed by sliding expiry
	// Rolling-hour limits, counted in magic_links. The first is per requester (one IPv4
	// address or IPv6 /64), so a stranger who knows an owner's address spends only their
	// own allowance and cannot lock the owner out; the second caps one inbox however many
	// addresses ask. A requester whose link was used in the last 30 days skips the second,
	// so a few addresses together cannot shut the owner out of a place they sign in from.
	maxLinksPerRequester = 5
	maxLinksPerUser      = 20
	maxEmailLength       = 254
	linkWorkTimeout      = 10 * time.Second // bound on one dispatched link request
	maxPendingLinks      = 32               // dispatched link requests allowed at once
)

var (
	// ErrInvalidLink means the magic link is unknown, already used or expired. Callers
	// cannot tell which, by design.
	ErrInvalidLink = errors.New("identity: invalid or expired link")
	// ErrNotAMember means the user has no membership in the studio, or it does not exist.
	ErrNotAMember = errors.New("identity: not a member of that studio")
)

// Config is what the service needs from process configuration.
type Config struct {
	PublicBaseURL string // origin of the web app; links point at {PublicBaseURL}/auth/verify
	// Dispatch runs the body of a link request after RequestLink has returned. Nil
	// means a new goroutine; tests pass a synchronous function so they need no waiting.
	Dispatch func(func())
}

// Service signs users in and resolves sessions. All its tables are global, so it uses
// rls.Global only.
type Service struct {
	db      *rls.Runner
	mail    mailer.Mailer
	cfg     Config
	pending chan struct{} // semaphore over dispatched link requests
}

// NewService returns a Service.
func NewService(db *rls.Runner, mail mailer.Mailer, cfg Config) *Service {
	if cfg.Dispatch == nil {
		cfg.Dispatch = func(f func()) { go f() }
	}
	return &Service{db: db, mail: mail, cfg: cfg, pending: make(chan struct{}, maxPendingLinks)}
}

// NormalizeEmail trims and lowercases s, the form users.email stores. ok is false for
// an address that fails basic validation: no "@" with text on both sides, or longer
// than 254 characters.
func NormalizeEmail(s string) (email string, ok bool) {
	email = strings.ToLower(strings.TrimSpace(s))
	local, domain, found := strings.Cut(email, "@")
	if !found || local == "" || domain == "" || len(email) > maxEmailLength {
		return "", false
	}
	return email, true
}

// RequestLink emails a sign-in link to email if it belongs to a user.
//
// The caller's path does no database or network work at all: it normalises the
// address and dispatches the rest (lookup, rate limit, insert, render, send) to run
// afterwards, on a context detached from the request. So an unknown address, a known
// one and a rate-limited one all return in the same time, with no transaction, row
// lock or commit on the request path to tell them apart. Phase 1: River job.
//
// An invalid address dispatches nothing. An unknown address, and a user over a rate
// limit (maxLinksPerRequester from the caller's clientip.Bucket, maxLinksPerUser in
// all), send nothing: there is no account auto-creation in Phase 0. At most
// maxPendingLinks dispatches run at once; beyond that the request is dropped and
// logged, and the caller still answers 202.
//
// The error is always nil today. It is kept so callers do not change when Phase 1
// enqueues a job, which can fail.
//
// The email locale is i18n.Negotiate(locale, the user's locale, acceptLanguage, the
// default locale of the user's earliest studio).
func (s *Service) RequestLink(ctx context.Context, email, locale, acceptLanguage string) error {
	addr, ok := NormalizeEmail(email)
	if !ok {
		return nil
	}
	rid := requestid.From(ctx)
	requester := clientip.Bucket(clientip.From(ctx))
	select {
	case s.pending <- struct{}{}:
	default:
		slog.WarnContext(ctx, "magic link request dropped: too many pending", "request_id", rid,
			"recipient", mailer.RedactEmail(addr))
		return nil
	}
	s.cfg.Dispatch(func() {
		defer func() { <-s.pending }()
		s.processLink(rid, requester, addr, locale, acceptLanguage)
	})
	return nil
}

// processLink is the dispatched part of RequestLink. It gets everything by value and
// builds its own context carrying only the request id, bounded by linkWorkTimeout.
// Errors and panics are logged with a redacted address, never returned.
func (s *Service) processLink(rid, requester, addr, locale, acceptLanguage string) {
	ctx, cancel := context.WithTimeout(requestid.With(context.Background(), rid), linkWorkTimeout)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			slog.ErrorContext(ctx, "magic link request panicked", "request_id", rid,
				"recipient", mailer.RedactEmail(addr), "panic", fmt.Sprint(r))
		}
	}()
	msg, ok, err := s.prepareLink(ctx, requester, addr, locale, acceptLanguage)
	if err != nil {
		slog.ErrorContext(ctx, "magic link request failed", "request_id", rid,
			"recipient", mailer.RedactEmail(addr), "err", err)
		return
	}
	if !ok {
		return
	}
	if err := s.mail.Send(ctx, msg); err != nil {
		slog.ErrorContext(ctx, "login link send failed", "request_id", rid,
			"recipient", mailer.RedactEmail(addr), "err", err)
	}
}

// prepareLink looks the user up, applies the rate limits, stores a new link and renders
// the email. ok is false when nothing is to be sent: unknown user or rate limited.
func (s *Service) prepareLink(ctx context.Context, requester, addr, locale, acceptLanguage string) (msg mailer.Message, ok bool, err error) {
	raw, hash := NewToken()
	var userLocale, tenantDefault string
	err = s.db.Global(ctx, func(q *sqlc.Queries) error {
		// The row lock serialises concurrent requests for one user, so the count below
		// cannot be read by two of them before either inserts.
		u, err := q.GetUserByEmailForUpdate(ctx, addr)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		n, err := q.CountRecentMagicLinks(ctx, sqlc.CountRecentMagicLinksParams{Requester: requester, UserID: u.ID})
		if err != nil {
			return err
		}
		if n.FromRequester >= maxLinksPerRequester || (n.Total >= maxLinksPerUser && !n.KnownRequester) {
			slog.InfoContext(ctx, "magic link rate limited", "request_id", requestid.From(ctx), "user_id", u.ID,
				"from_requester", n.FromRequester, "total", n.Total, "known_requester", n.KnownRequester)
			return nil
		}
		if err := q.CreateMagicLink(ctx, sqlc.CreateMagicLinkParams{
			TokenHash: hash, UserID: u.ID, TtlMinutes: linkTTLMinutes, Requester: requester,
		}); err != nil {
			return err
		}
		tenantDefault, err = q.EarliestMembershipLocale(ctx, u.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if u.Locale != nil {
			userLocale = *u.Locale
		}
		ok = true
		return nil
	})
	if err != nil {
		return mailer.Message{}, false, fmt.Errorf("identity: request link: %w", err)
	}
	if !ok {
		return mailer.Message{}, false, nil
	}

	// Rendered and sent after the commit, so no transaction is held open across the
	// network call.
	link := strings.TrimSuffix(s.cfg.PublicBaseURL, "/") + "/auth/verify?token=" + url.QueryEscape(raw)
	lang := i18n.Negotiate(locale, userLocale, acceptLanguage, tenantDefault)
	subject, text, html, err := i18n.Render(lang, "login_link", i18n.LoginLinkData{URL: link, ExpiresMinutes: linkTTLMinutes})
	if err != nil {
		return mailer.Message{}, false, fmt.Errorf("identity: render login link: %w", err)
	}
	return mailer.Message{To: addr, Subject: subject, Text: text, HTML: html, Purpose: "login_link"}, true, nil
}

// VerifyLink spends a magic link and opens a session, returning the raw session token.
// The link is consumed by one atomic UPDATE, so of two concurrent verifies only one
// succeeds. The session's active tenant is the user's earliest membership, if any.
func (s *Service) VerifyLink(ctx context.Context, raw string) (string, error) {
	sessionRaw, sessionHash := NewToken()
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		userID, err := q.ConsumeMagicLink(ctx, HashToken(raw))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidLink
		}
		if err != nil {
			return err
		}
		var active *uuid.UUID
		tenantID, err := q.FirstMembershipTenant(ctx, userID)
		switch {
		case err == nil:
			active = &tenantID
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		return q.CreateSession(ctx, sqlc.CreateSessionParams{TokenHash: sessionHash, UserID: userID, ActiveTenantID: active, TtlDays: sessionTTLDays})
	})
	if errors.Is(err, ErrInvalidLink) {
		return "", ErrInvalidLink
	}
	if err != nil {
		return "", fmt.Errorf("identity: verify link: %w", err)
	}
	return sessionRaw, nil
}

// authenticate resolves a raw session token to a principal. ok is false for an
// unknown or expired session. The active tenant is re-checked against memberships on
// every call: if the membership is gone the principal has no tenant (uuid.Nil) and no
// role. A session last seen over an hour ago slides to expire 30 days from now, and
// slid reports that it did.
func (s *Service) authenticate(ctx context.Context, hash []byte) (p tenancy.Principal, ok, slid bool, err error) {
	err = s.db.Global(ctx, func(q *sqlc.Queries) error {
		row, err := q.GetSessionPrincipal(ctx, hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if row.Stale {
			n, err := q.TouchSession(ctx, sqlc.TouchSessionParams{TokenHash: hash, TtlDays: sessionTTLDays})
			if err != nil {
				return err
			}
			slid = n == 1
		}
		p = tenancy.Principal{UserID: row.UserID}
		if row.ActiveTenantID != nil && row.Role != "" {
			p.TenantID, p.Role = *row.ActiveTenantID, row.Role
		}
		ok = true
		return nil
	})
	if err != nil {
		return tenancy.Principal{}, false, false, fmt.Errorf("identity: authenticate: %w", err)
	}
	return p, ok, slid, nil
}

// logout deletes the session.
func (s *Service) logout(ctx context.Context, hash []byte) error {
	err := s.db.Global(ctx, func(q *sqlc.Queries) error { return q.DeleteSession(ctx, hash) })
	if err != nil {
		return fmt.Errorf("identity: logout: %w", err)
	}
	return nil
}

// setActiveTenant switches the session to the studio with slug, which the user must
// be a member of. An unknown slug is ErrNotAMember too, so the answer does not reveal
// which studios exist.
func (s *Service) setActiveTenant(ctx context.Context, hash []byte, slug string) error {
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		_, err := q.SetActiveTenantBySlug(ctx, sqlc.SetActiveTenantBySlugParams{TokenHash: hash, Slug: strings.TrimSpace(slug)})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotAMember
		}
		return err
	})
	if errors.Is(err, ErrNotAMember) {
		return ErrNotAMember
	}
	if err != nil {
		return fmt.Errorf("identity: set active tenant: %w", err)
	}
	return nil
}

// Studio is a studio as /me shows it.
type Studio struct {
	Slug          string
	Name          string
	DefaultLocale string
}

// Membership is one of the user's studios and their role in it.
type Membership struct {
	Studio Studio
	Role   string
}

// Me is the signed-in user.
type Me struct {
	Email        string
	Locale       *string
	ActiveTenant *Studio
	Memberships  []Membership // ordered by membership created_at
}

// Me loads the principal's user, active studio and memberships in one transaction,
// with a fixed number of queries.
func (s *Service) Me(ctx context.Context, p tenancy.Principal) (Me, error) {
	var me Me
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		u, err := q.GetUserByID(ctx, p.UserID)
		if err != nil {
			return err
		}
		me = Me{Email: u.Email, Locale: u.Locale}

		if p.TenantID != uuid.Nil {
			t, err := q.GetActiveTenant(ctx, sqlc.GetActiveTenantParams{TenantID: p.TenantID, UserID: p.UserID})
			switch {
			case err == nil:
				me.ActiveTenant = &Studio{Slug: t.Slug, Name: t.Name, DefaultLocale: t.DefaultLocale}
			case !errors.Is(err, pgx.ErrNoRows): // removed since the middleware ran: no active studio
				return err
			}
		}

		rows, err := q.ListMembershipsWithTenant(ctx, p.UserID)
		if err != nil {
			return err
		}
		me.Memberships = make([]Membership, 0, len(rows))
		for _, r := range rows {
			me.Memberships = append(me.Memberships, Membership{
				Studio: Studio{Slug: r.Slug, Name: r.Name, DefaultLocale: r.DefaultLocale},
				Role:   r.Role,
			})
		}
		return nil
	})
	if err != nil {
		return Me{}, fmt.Errorf("identity: me: %w", err)
	}
	return me, nil
}
