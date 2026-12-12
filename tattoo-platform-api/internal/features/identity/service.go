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
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/guestwindow"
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
	// addresses ask. A requester whose link was used in the last year skips the second,
	// so a few addresses together cannot shut the owner out of a place they sign in from.
	maxLinksPerRequester = 5
	maxLinksPerUser      = 20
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

// Service signs users in and resolves sessions. Its own tables are global and it reads
// them through rls.Global. The one tenant table it reads is guest_spots, for a guest's
// access window, always under that guest's own guest_inactive scope.
type Service struct {
	db      *rls.Runner
	mail    mailer.Mailer
	cfg     Config
	now     func() time.Time
	pending chan struct{} // semaphore over dispatched link requests
}

// NewService returns a Service. now is the clock the guest access window is read at;
// production passes time.Now.
func NewService(db *rls.Runner, mail mailer.Mailer, cfg Config, now func() time.Time) *Service {
	if cfg.Dispatch == nil {
		cfg.Dispatch = func(f func()) { go f() }
	}
	return &Service{db: db, mail: mail, cfg: cfg, now: now, pending: make(chan struct{}, maxPendingLinks)}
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
	addr, ok := contact.NormalizeEmail(email)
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
//
// When the role in the active tenant is guest, GuestActive says whether one of the
// guest's spots there grants access now, checked on every request, so a spot that is
// cancelled or whose window closes stops granting access from the next one. Other roles
// run no extra query.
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
	if ok && p.Role == "guest" {
		// After the Global transaction, not inside it: one connection per request.
		if p.GuestActive, err = s.guestActive(ctx, p); err != nil {
			return tenancy.Principal{}, false, false, fmt.Errorf("identity: authenticate: %w", err)
		}
	}
	return p, ok, slid, nil
}

// guestScope is the guest's scope at tenantID before anything is known about their
// window: guest_inactive, which sees the guest's own spots and nothing else.
func guestScope(tenantID, userID uuid.UUID) rls.Scope {
	return rls.Scope{TenantID: tenantID, UserID: userID, Role: rls.RoleGuestInactive}
}

// guestActive is whether one of guest p's confirmed spots at p's tenant grants access now.
func (s *Service) guestActive(ctx context.Context, p tenancy.Principal) (bool, error) {
	now := s.now()
	var active bool
	err := s.db.WithTenant(ctx, guestScope(p.TenantID, p.UserID), func(q *sqlc.Queries) error {
		var err error
		active, err = q.GuestAccessActive(ctx, now)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("guest access: %w", err)
	}
	return active, nil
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
	// GuestSpot is the spot /me shows on a guest membership; nil for staff, and for a
	// guest with no spot at the studio.
	GuestSpot *GuestSpot
}

// GuestSpot is one of a guest's spots at a studio, as /me summarises it.
type GuestSpot struct {
	ID       uuid.UUID
	StartsOn time.Time // a date: 00:00 UTC
	EndsOn   time.Time // a date: 00:00 UTC
	Status   string    // invited, confirmed or cancelled
	Access   guestwindow.Access
	OpensAt  time.Time // the studio's window for the spot opens
	ClosesAt time.Time // and closes
	TimeZone string    // the studio's IANA zone; OpensAt and ClosesAt are midnights in it
}

// Me is the signed-in user.
type Me struct {
	Email        string
	Locale       *string
	ActiveTenant *Studio
	// ActiveTenantID is the active studio's id; uuid.Nil when ActiveTenant is nil.
	ActiveTenantID uuid.UUID
	Memberships    []Membership // ordered by membership created_at
}

// Me loads the principal's user, active studio and memberships in one transaction,
// with a fixed number of queries. Then, for each guest membership, it reads the guest's
// own spots at that studio under their guest_inactive scope, one transaction per studio,
// and summarises one of them (see summarise).
func (s *Service) Me(ctx context.Context, p tenancy.Principal) (Me, error) {
	var me Me
	var guestMemberships []guestMembership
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
				me.ActiveTenantID = p.TenantID
			case !errors.Is(err, pgx.ErrNoRows): // removed since the middleware ran: no active studio
				return err
			}
		}

		rows, err := q.ListMembershipsWithTenant(ctx, p.UserID)
		if err != nil {
			return err
		}
		me.Memberships = make([]Membership, 0, len(rows))
		for i := range rows {
			r := &rows[i]
			me.Memberships = append(me.Memberships, Membership{
				Studio: Studio{Slug: r.Slug, Name: r.Name, DefaultLocale: r.DefaultLocale},
				Role:   r.Role,
			})
			if r.Role == "guest" {
				guestMemberships = append(guestMemberships, guestMembership{
					index: i, tenantID: r.TenantID,
					daysBefore: int(r.GuestAccessDaysBefore), daysAfter: int(r.GuestAccessDaysAfter), timeZone: r.TimeZone,
				})
			}
		}
		return nil
	})
	if err != nil {
		return Me{}, fmt.Errorf("identity: me: %w", err)
	}
	if len(guestMemberships) == 0 {
		return me, nil
	}
	now := s.now()
	for _, src := range guestMemberships {
		spot, err := s.guestSpot(ctx, p.UserID, src, now)
		if err != nil {
			return Me{}, fmt.Errorf("identity: me: %w", err)
		}
		me.Memberships[src.index].GuestSpot = spot
	}
	return me, nil
}

// guestMembership is what Me keeps of a guest membership to read its spots afterwards:
// where it sits in Me.Memberships, and the studio and its access window.
type guestMembership struct {
	index                 int
	tenantID              uuid.UUID
	daysBefore, daysAfter int
	timeZone              string
}

// guestSpot reads userID's own spots at src's studio and summarises them at now; nil if
// they have none.
func (s *Service) guestSpot(ctx context.Context, userID uuid.UUID, src guestMembership, now time.Time) (*GuestSpot, error) {
	w, err := guestwindow.New(src.daysBefore, src.daysAfter, src.timeZone)
	if err != nil {
		return nil, err
	}
	var rows []sqlc.ListOwnGuestSpotsRow
	err = s.db.WithTenant(ctx, guestScope(src.tenantID, userID), func(q *sqlc.Queries) error {
		rows, err = q.ListOwnGuestSpots(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("guest spots: %w", err)
	}
	spots := make([]GuestSpot, 0, len(rows))
	for _, r := range rows {
		spots = append(spots, GuestSpot{
			ID: r.ID, StartsOn: dateOf(r.StartsOn), EndsOn: dateOf(r.EndsOn), Status: r.Status,
			Access:  w.AccessAt(r.Status, r.StartsOn, r.EndsOn, now),
			OpensAt: w.Opens(r.StartsOn), ClosesAt: w.Closes(r.EndsOn), TimeZone: src.timeZone,
		})
	}
	return summarise(spots), nil
}

// summarise picks the spot /me shows from a guest's spots at one studio, which are in
// startsOn order: the first active one; else the upcoming one that starts soonest;
// else, of the ended and cancelled ones, the one that ends latest (the later startsOn,
// then the later id, on a tie). Nil if there are none.
func summarise(spots []GuestSpot) *GuestSpot {
	var upcoming, past *GuestSpot
	for i := range spots {
		sp := &spots[i]
		switch sp.Access {
		case guestwindow.Active:
			return sp
		case guestwindow.Upcoming:
			if upcoming == nil {
				upcoming = sp
			}
		default: // ended or cancelled
			if past == nil || !sp.EndsOn.Before(past.EndsOn) {
				past = sp
			}
		}
	}
	if upcoming != nil {
		return upcoming
	}
	return past
}

// dateOf is d's calendar date at 00:00 UTC, the form the API writes a date in.
func dateOf(d time.Time) time.Time {
	y, m, dd := d.Date()
	return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC)
}
