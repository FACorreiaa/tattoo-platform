package calendars

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/requestid"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/secretbox"
	"tt-platform-api/internal/platform/vendorapi"
)

var (
	// ErrArtistNotFound means the caller has no agenda of their own: only the owner and
	// artists connect a calendar.
	ErrArtistNotFound = errors.New("calendars: artist not found")
	// ErrOff means the studio has no calendar to connect to.
	ErrOff = errors.New("calendars: off")
	// ErrNotConnected means the caller has connected no calendar.
	ErrNotConnected = errors.New("calendars: not connected")
	// ErrNeedsReauth means the access is over and the caller must connect again.
	ErrNeedsReauth = errors.New("calendars: needs to connect again")
	// ErrInvalidCalendars means no choice at all, over 20 calendars, or one that is not in
	// the caller's list.
	ErrInvalidCalendars = errors.New("calendars: invalid calendars")
)

const (
	statusOff         = "off"
	statusNone        = "none"
	statusPending     = "pending"
	statusActive      = "active"
	statusNeedsReauth = "needs_reauth"

	maxBusyCalendars = 20
	// tokenPurpose is what a token is sealed for (secretbox.AAD).
	tokenPurpose = "calendar_token"
	// revokeTimeout bounds the wait for a vendor to end an access.
	revokeTimeout = 5 * time.Second
	// listTimeout bounds the wait for the list of calendars that ends a sign-in.
	listTimeout = 10 * time.Second
	// writeTimeout bounds a write of our own that does not hang on the request.
	writeTimeout = 5 * time.Second
)

// Config is what the calendars are connected with.
type Config struct {
	PublicBaseURL string // of the web app, where the vendor sends the browser back to
	// Box seals the tokens. Without one no studio has a calendar.
	Box *secretbox.Box
	// Vendor is the real calendar; nil when it is not configured.
	Vendor Calendar
	// Fake serves every studio when FakeAll, in dev, and always those in FakeSlugs.
	Fake      Calendar
	FakeAll   bool
	FakeSlugs []string
}

// provider is the calendar the studio slug connects to; nil when it has none.
func (c Config) provider(slug string) Calendar {
	switch {
	case c.Box == nil:
		return nil
	case c.FakeAll || slices.Contains(c.FakeSlugs, slug):
		return c.Fake
	default:
		return c.Vendor
	}
}

// on says that some studio may have a calendar.
func (c Config) on() bool {
	return c.Box != nil && (c.Vendor != nil || c.FakeAll || len(c.FakeSlugs) > 0)
}

// Service connects the calendars of a studio's artists, each their own.
type Service struct {
	db   *rls.Runner
	mail mailer.Mailer
	now  func() time.Time
	cfg  Config
}

// NewService returns a Service on r, which must have a job inserter (rls.Runner.WithJobs).
// now is the clock; production passes time.Now. mail takes the mail that asks an artist to
// connect again.
func NewService(r *rls.Runner, now func() time.Time, mail mailer.Mailer, cfg Config) *Service {
	cfg.PublicBaseURL = strings.TrimSuffix(cfg.PublicBaseURL, "/")
	return &Service{db: r, mail: mail, now: now, cfg: cfg}
}

// Connection is an artist's connected calendar, as it is stored.
type Connection struct {
	Status       string // off, none, active or needs_reauth
	CanWrite     bool
	CanReadBusy  bool
	Ready        bool    // the app has its calendar in the account
	AccountLabel *string // nil while it is not known
	LastReadAt   *time.Time
	Unreadable   []string // the chosen calendars that could not be read the last time, by id
}

// Choice is a calendar whose busy times can count.
type Choice struct {
	ID, Name string
	Selected bool
}

// UpdateInput is the calendars whose busy times count: all of them, not a change. Nil, none
// given, is refused.
type UpdateInput struct {
	BusyCalendarIDs []string
}

// Get returns the caller's connection. It never asks the vendor (ruling R58).
func (s *Service) Get(ctx context.Context, p tenancy.Principal) (Connection, error) {
	c, cal, err := s.mine(ctx, p)
	if err != nil {
		return Connection{}, wrap("get", err)
	}
	if cal == nil {
		return Connection{Status: statusOff, Unreadable: []string{}}, nil
	}
	return toConnection(c), nil
}

// ListCalendars asks the vendor for the caller's calendars: the primary first, then by name,
// without the app's own. Someone who did not allow that has none, and nobody is asked.
func (s *Service) ListCalendars(ctx context.Context, p tenancy.Principal) ([]Choice, error) {
	c, err := s.usable(ctx, p)
	if err != nil {
		return nil, wrap("list", err)
	}
	live, err := s.liveCalendars(ctx, p.TenantID, c.ID)
	if err != nil {
		return nil, wrap("list", err)
	}
	// Read again: a job may have made the app's calendar since, and it may be in the list.
	if c, err = s.usable(ctx, p); err != nil {
		return nil, wrap("list", err)
	}
	slices.SortFunc(live, func(a, b Info) int {
		if a.Primary != b.Primary {
			if a.Primary {
				return -1
			}
			return 1
		}
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	out := make([]Choice, 0, len(live))
	for _, i := range live {
		if !isOwn(c, i.ID) {
			out = append(out, Choice{ID: i.ID, Name: i.Name, Selected: slices.Contains(c.BusyCalendarIds, i.ID)})
		}
	}
	return out, nil
}

// Update replaces the calendars whose busy times count, and queues reading them. Choosing none
// asks nobody, and what was read before counts no longer from that moment.
func (s *Service) Update(ctx context.Context, p tenancy.Principal, in UpdateInput) (Connection, error) {
	before, err := s.usable(ctx, p)
	if err != nil {
		return Connection{}, wrap("update", err)
	}
	if in.BusyCalendarIDs == nil || len(in.BusyCalendarIDs) > maxBusyCalendars {
		return Connection{}, ErrInvalidCalendars
	}
	busy := []string{}
	if len(in.BusyCalendarIDs) > 0 {
		live, err := s.liveCalendars(ctx, p.TenantID, before.ID)
		if err != nil {
			return Connection{}, wrap("update", err)
		}
		for _, id := range in.BusyCalendarIDs {
			if !slices.ContainsFunc(live, func(i Info) bool { return i.ID == id }) {
				return Connection{}, ErrInvalidCalendars
			}
			if !slices.Contains(busy, id) {
				busy = append(busy, id)
			}
		}
	}
	var out Connection
	err = s.db.WithTenantJobs(ctx, p.Scope(), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		c, err := q.GetCalendarConnectionForUpdate(ctx, before.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotConnected
		}
		if err != nil {
			return err
		}
		if c.Status != statusActive {
			return ErrNeedsReauth
		}
		// The list may be another account's by now. The app's own calendar never counts: the
		// sessions in it would block the artist twice.
		if !sameLabel(c.AccountLabel, before.AccountLabel) ||
			slices.ContainsFunc(busy, func(id string) bool { return isOwn(c, id) }) {
			return ErrInvalidCalendars
		}
		c, err = q.SetBusyCalendars(ctx, sqlc.SetBusyCalendarsParams{
			ID: c.ID, BusyCalendarIds: busy, UnreadableCalendarIds: keep(c.UnreadableCalendarIds, busy),
		})
		if err != nil {
			return err
		}
		if len(busy) == 0 {
			if err := forgetReading(ctx, q, c.ID); err != nil {
				return err
			}
			c.LastReadAt = nil
		}
		out = toConnection(&c)
		return enq.Enqueue(ctx, ReadBusyArgs{TenantID: p.TenantID, ConnectionID: c.ID}, nil)
	})
	return out, wrap("update", err)
}

// Disconnect forgets the caller's connection with its busy blocks, then ends the access at the
// vendor as well as it can. In that order (ruling R71) no job finds the access over while the
// connection still stands, and mails an artist who is leaving. Nothing connected is success, and
// so is a studio whose calendar is off by now. Revoking ends the grant for every studio where the
// same person connected the same account (ruling R64).
func (s *Service) Disconnect(ctx context.Context, p tenancy.Principal) error {
	if !mayConnect(p) {
		return wrap("disconnect", ErrArtistNotFound)
	}
	// Once the row is gone nobody else can end the access, so none of this hangs on the request.
	ctx = context.WithoutCancel(ctx)
	c, cal, err := s.forget(ctx, p)
	if err != nil || c == nil || cal == nil || c.TokenSealed == nil {
		return wrap("disconnect", err)
	}
	tok, err := s.openToken(*c)
	if err != nil {
		return nil // it does not open: there is nothing to revoke with
	}
	ctx, cancel := context.WithTimeout(ctx, revokeTimeout)
	defer cancel()
	if err := cal.Revoke(ctx, tok); err != nil {
		logVendor(ctx, "calendar access not revoked", p.TenantID, err)
	}
	return nil
}

// forget deletes the caller's connection and returns it as it was, nil if there was none, with
// the calendar of their studio, nil if it has none.
func (s *Service) forget(ctx context.Context, p tenancy.Principal) (*sqlc.CalendarConnection, Calendar, error) {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	var (
		out *sqlc.CalendarConnection
		cal Calendar
	)
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		if cal, err = s.calendarOf(ctx, q, p.TenantID); err != nil {
			return err
		}
		c, err := q.DeleteUserCalendarConnection(ctx, p.UserID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		out = &c
		return err
	})
	return out, cal, err
}

// calendarOf is the calendar a studio connects to, nil if it has none.
func (s *Service) calendarOf(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (Calendar, error) {
	slug, err := q.GetTenantSlug(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return s.cfg.provider(slug), nil
}

// mayConnect says whether p can have a calendar connected: the artists of the studio.
func mayConnect(p tenancy.Principal) bool { return p.Role == "owner" || p.Role == "artist" }

// mine is the caller's own connection, nil if they have none, and the calendar of their
// studio, nil if it has none.
func (s *Service) mine(ctx context.Context, p tenancy.Principal) (*sqlc.CalendarConnection, Calendar, error) {
	if !mayConnect(p) {
		return nil, nil, ErrArtistNotFound
	}
	var (
		out *sqlc.CalendarConnection
		cal Calendar
	)
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		if cal, err = s.calendarOf(ctx, q, p.TenantID); err != nil {
			return err
		}
		c, err := q.GetUserCalendarConnection(ctx, p.UserID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		out = &c
		return err
	})
	return out, cal, err
}

// usable is the caller's connection if it works, as far as the row says.
func (s *Service) usable(ctx context.Context, p tenancy.Principal) (sqlc.CalendarConnection, error) {
	c, cal, err := s.mine(ctx, p)
	switch {
	case err != nil:
		return sqlc.CalendarConnection{}, err
	case cal == nil:
		return sqlc.CalendarConnection{}, ErrOff
	case c == nil:
		return sqlc.CalendarConnection{}, ErrNotConnected
	}
	return *c, usableStatus(c.Status)
}

// errChanged means the connection got another token, or another choice of calendars, while the
// vendor was asked. What it answered may be about another account, so it counts for nothing and
// everything is asked again.
var errChanged = &vendorapi.RetryAfterError{After: time.Second}

// current locks on's connection, in the transaction that acts on it or stores what came of a
// call, and returns it as it is now. When it is no longer the one on was opened from, the answer
// is ErrNotConnected, ErrNeedsReauth or errChanged, and nothing may be stored.
func current(ctx context.Context, q *sqlc.Queries, on access) (sqlc.CalendarConnection, error) {
	c, err := q.GetCalendarConnectionForUpdate(ctx, on.conn.ID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return c, ErrNotConnected
	case err != nil:
		return c, err
	case c.Status == statusActive && !bytes.Equal(c.TokenSealed, on.conn.TokenSealed):
		return c, errChanged
	}
	return c, usableStatus(c.Status)
}

func usableStatus(status string) error {
	switch status {
	case statusActive:
		return nil
	case statusNeedsReauth:
		return ErrNeedsReauth
	default: // pending
		return ErrNotConnected
	}
}

// liveCalendars asks the vendor for the calendars of a connection, the app's own included.
// None when the person did not allow the list.
func (s *Service) liveCalendars(ctx context.Context, tenantID, connectionID uuid.UUID) ([]Info, error) {
	var live []Info
	err := s.withToken(ctx, tenantID, connectionID, func(on access) error {
		live = nil
		if !canList(on.tok) {
			return nil
		}
		var err error
		live, err = on.cal.ListCalendars(ctx, on.tok)
		return err
	})
	return live, err
}

// access is an active connection with its token opened. conn is the row the token was read from,
// so that nobody uses it with another account's calendars. No two seals of a token are alike, so
// conn.TokenSealed also says which token this is.
type access struct {
	cal  Calendar
	tok  Token
	conn sqlc.CalendarConnection
}

// withToken runs fn with access to a connection, outside any transaction. When fn answers
// ErrTokenExpired, it refreshes the token once, saves it and runs fn again, so fn must be safe
// to run twice, the second time maybe with another account. When the access is over, or the
// stored token does not open (ruling R61), the connection becomes needs_reauth and the answer
// is ErrNeedsReauth.
//
// Nothing keeps two callers from doing this at once: a request beside a job, or two pods
// during a rollout, and the artist may connect again or disconnect meanwhile. So a token is
// saved, or given up, only while the one it came from is still the one stored. Whoever finds
// another goes on with that one, which may be another account's.
//
// It runs as the system, for the jobs' sake. A caller in a request has found connectionID in
// the user's own scope.
func (s *Service) withToken(ctx context.Context, tenantID, connectionID uuid.UUID, fn func(access) error) error {
	a, err := s.open(ctx, tenantID, connectionID)
	if err != nil {
		return err
	}
	err = fn(a)
	if errors.Is(err, ErrTokenExpired) {
		if a, err = s.refresh(ctx, a); err != nil {
			return err
		}
		err = fn(a)
	}
	if errors.Is(err, vendorapi.ErrReconnect) {
		broken, breakErr := s.giveUp(ctx, a)
		switch {
		case breakErr != nil:
			return breakErr
		case broken:
			return ErrNeedsReauth
		}
		// The row changed meanwhile. Without a connection that works, that is the answer.
		if _, err := s.open(ctx, tenantID, connectionID); err != nil {
			return err
		}
		// Another token has been stored since. It gets its turn with the next try.
		return errChanged
	}
	return err
}

// open loads an active connection and opens its token.
func (s *Service) open(ctx context.Context, tenantID, connectionID uuid.UUID) (access, error) {
	for {
		var a access
		err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
			var err error
			if a.cal, err = s.calendarOf(ctx, q, tenantID); err != nil {
				return err
			}
			a.conn, err = q.GetCalendarConnection(ctx, connectionID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotConnected
			}
			return err
		})
		if err != nil {
			return access{}, err
		}
		if a.cal == nil {
			return access{}, ErrOff
		}
		if err := usableStatus(a.conn.Status); err != nil {
			return access{}, err
		}
		if a.tok, err = s.openToken(a.conn); err == nil {
			return a, nil
		}
		// A lost or changed key does not come back by trying again.
		broken, err := s.giveUp(ctx, a)
		if err != nil {
			return access{}, err
		}
		if broken {
			slog.WarnContext(ctx, "calendar token does not open", "tenant_id", tenantID, "connection_id", connectionID)
			return access{}, ErrNeedsReauth
		}
		// Another token was stored in between, so look again.
	}
}

// refresh renews a's token and saves it. If another token was stored meanwhile, it returns
// that one instead, whatever came of its own.
func (s *Service) refresh(ctx context.Context, a access) (access, error) {
	fresh, err := a.cal.Refresh(ctx, a.tok)
	if errors.Is(err, vendorapi.ErrReconnect) {
		broken, err := s.giveUp(ctx, a)
		switch {
		case err != nil:
			return access{}, err
		case broken:
			return access{}, ErrNeedsReauth
		}
		return s.open(ctx, a.conn.TenantID, a.conn.ID)
	}
	if err != nil {
		return access{}, err
	}
	sealed, err := s.sealToken(fresh, a.conn.TenantID, a.conn.ID)
	if err != nil {
		return access{}, err
	}
	var saved sqlc.CalendarConnection
	err = s.db.WithTenant(ctx, rls.System(a.conn.TenantID), func(q *sqlc.Queries) error {
		var err error
		saved, err = q.SaveCalendarToken(ctx, sqlc.SaveCalendarTokenParams{
			ID: a.conn.ID, Used: a.conn.TokenSealed, Fresh: sealed, Scopes: orEmpty(fresh.Scopes),
		})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return s.open(ctx, a.conn.TenantID, a.conn.ID)
	}
	if err != nil {
		return access{}, err
	}
	a.tok, a.conn = fresh, saved
	return a, nil
}

// giveUp marks a's connection as needing to be connected again, and reports whether it did:
// not when a's token is no longer the one stored, or the connection is gone or broken already.
func (s *Service) giveUp(ctx context.Context, a access) (bool, error) {
	var broken bool
	err := s.db.WithTenantJobs(ctx, rls.System(a.conn.TenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		n, err := q.BreakCalendarConnection(ctx, sqlc.BreakCalendarConnectionParams{ID: a.conn.ID, Used: a.conn.TokenSealed})
		if err != nil || n == 0 {
			return err
		}
		broken = true
		return s.onBroken(ctx, q, enq, a.conn.TenantID, a.conn.ID)
	})
	return broken && err == nil, err
}

// onBroken queues the mail that asks to connect again. It runs in the transaction that makes an
// active connection needs_reauth, and so once each time one breaks.
func (s *Service) onBroken(ctx context.Context, _ *sqlc.Queries, enq rls.Enqueuer, tenantID, connectionID uuid.UUID) error {
	return enq.Enqueue(ctx, ReconnectMailArgs{TenantID: tenantID, ConnectionID: connectionID}, nil)
}

// storedToken is a Token as it is sealed. Its names stay as they are: tokens are stored with
// them.
type storedToken struct {
	Access    string    `json:"access"`
	Refresh   string    `json:"refresh"`
	ExpiresAt time.Time `json:"expiresAt"`
	Scopes    []string  `json:"scopes"`
}

func (s *Service) sealToken(t Token, tenantID, connectionID uuid.UUID) ([]byte, error) {
	raw, err := json.Marshal(storedToken(t))
	if err != nil {
		return nil, fmt.Errorf("seal token: %w", err)
	}
	return s.cfg.Box.Seal(raw, secretbox.AAD(tokenPurpose, tenantID, connectionID)), nil
}

func (s *Service) openToken(c sqlc.CalendarConnection) (Token, error) {
	raw, err := s.cfg.Box.Open(c.TokenSealed, secretbox.AAD(tokenPurpose, c.TenantID, c.ID))
	if err != nil {
		return Token{}, err
	}
	var t storedToken
	if json.Unmarshal(raw, &t) != nil {
		return Token{}, secretbox.ErrOpen // the JSON error could quote the token
	}
	return Token(t), nil
}

// canList reports whether the person allowed their calendars to be listed.
func canList(t Token) bool { return slices.Contains(t.Scopes, ScopeCalendarList) }

func toConnection(c *sqlc.CalendarConnection) Connection {
	if c == nil || c.Status == statusPending {
		return Connection{Status: statusNone, Unreadable: []string{}}
	}
	granted := Token{Scopes: c.Scopes}
	return Connection{
		Status: c.Status, CanWrite: granted.CanWrite(), CanReadBusy: granted.CanReadBusy(),
		Ready:        c.AppCalendarID != nil,
		AccountLabel: c.AccountLabel, LastReadAt: c.LastReadAt, Unreadable: orEmpty(c.UnreadableCalendarIds),
	}
}

// appCalendar is the id of the calendar the app made for c, "" when there is none.
func appCalendar(c *sqlc.CalendarConnection) string {
	if c.AppCalendarID == nil {
		return ""
	}
	return *c.AppCalendarID
}

// isOwn reports whether id is the calendar the app made for c.
func isOwn(c sqlc.CalendarConnection, id string) bool {
	return c.AppCalendarID != nil && *c.AppCalendarID == id
}

func sameLabel(a, b *string) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

// keep is those of ids that are in of, never nil.
func keep(ids, of []string) []string {
	out := []string{}
	for _, id := range ids {
		if slices.Contains(of, id) {
			out = append(out, id)
		}
	}
	return out
}

// orEmpty is s, or an empty slice for nil, which the columns do not take.
func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// vendorCode names a failure of the vendor for the log, in our words; "" for any other error.
func vendorCode(err error) string {
	var (
		permanent *vendorapi.PermanentError
		later     *vendorapi.RetryAfterError
	)
	switch {
	case errors.As(err, &permanent):
		return permanent.Code
	case errors.As(err, &later):
		return "retry_after"
	case errors.Is(err, vendorapi.ErrReconnect):
		return "access_over"
	case errors.Is(err, ErrTokenExpired):
		return "token_refused"
	default:
		return ""
	}
}

// logVendor logs that the vendor failed, and never what an unknown error says: the adapters
// promise that theirs hold no secret, and this keeps it so whatever they do.
func logVendor(ctx context.Context, msg string, tenantID uuid.UUID, err error) {
	slog.WarnContext(ctx, msg, "request_id", requestid.From(ctx), "tenant_id", tenantID, "code", cmp.Or(vendorCode(err), "unknown"))
}

// wrap adds the operation to an error; errors.Is still finds the refusals.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("calendars: %s: %w", op, err)
}
