package calendars

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/token"
)

var (
	// ErrDenied means the person said no at the vendor.
	ErrDenied = errors.New("calendars: denied")
	// ErrBadState means a state that is not the caller's in this studio, was used, was
	// replaced by a later one, or is over ten minutes old.
	ErrBadState = errors.New("calendars: bad state")
	// errRefused means the vendor sent the browser back with an error that is not a no.
	errRefused = errors.New("calendars: refused at the vendor")
	// errExchange means the vendor did not give a token for the code. It stands for the
	// vendor's own error, so that no code can reach a log with it.
	errExchange = errors.New("calendars: no token for the code")
)

const (
	// stateTTL is how long a sign-in at the vendor may take.
	stateTTL = 10 * time.Minute
	// callbackPath is where the browser comes back, on Config.PublicBaseURL. The vendor knows
	// it as a whole address, so it cannot change alone.
	callbackPath = "/api/oauth/google/callback"
	// accessDenied is the error the vendor sends back for a no (RFC 6749, 4.1.2.1).
	accessDenied = "access_denied"
)

// Connect starts a sign-in at the vendor and returns the address to send the browser to. A
// connection that is there keeps working until Callback replaces it. Only the last sign-in
// that started can finish.
func (s *Service) Connect(ctx context.Context, p tenancy.Principal) (string, error) {
	_, cal, err := s.mine(ctx, p)
	if err != nil {
		return "", wrap("connect", err)
	}
	if cal == nil {
		return "", ErrOff
	}
	state, hash := token.New()
	expires := s.now().Add(stateTTL)
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		return q.StartCalendarConnection(ctx, sqlc.StartCalendarConnectionParams{
			TenantID: p.TenantID, UserID: p.UserID, StateHash: hash, StateExpiresAt: &expires,
		})
	})
	if err != nil {
		return "", wrap("connect", err)
	}
	return cal.AuthorizeURL(state, s.redirectURL()), nil
}

func (s *Service) redirectURL() string { return s.cfg.PublicBaseURL + callbackPath }

// Callback finishes a sign-in with what the vendor sent the browser back with. The state must
// be the one that p started last, in p's studio, and works once whatever comes of it: it is
// used up before the vendor is asked. Any failure leaves the connection that was there as it
// was. No error it returns holds code, state or vendorError.
func (s *Service) Callback(ctx context.Context, p tenancy.Principal, code, state, vendorError string) error {
	_, cal, err := s.mine(ctx, p)
	if err != nil {
		return wrap("callback", err)
	}
	if cal == nil {
		return ErrOff
	}
	id, err := s.claimState(ctx, p, state)
	if err != nil {
		return wrap("callback", err)
	}
	switch {
	case vendorError == accessDenied:
		return ErrDenied
	case vendorError != "" || code == "":
		return errRefused
	}
	tok, err := cal.Exchange(ctx, code, s.redirectURL())
	if err != nil {
		logVendor(ctx, "calendar sign-in refused", p.TenantID, err)
		return errExchange
	}
	// The code is used up and this is the only token for it, so from here on nothing hangs on the
	// request. The list and the storing have a limit each: a slow list must not cost the token.
	ctx = context.WithoutCancel(ctx)
	var list []Info
	if canList(tok) {
		listCtx, cancel := context.WithTimeout(ctx, listTimeout)
		list, err = cal.ListCalendars(listCtx, tok)
		cancel()
		if err != nil {
			// The connection is good without it; only the account stays unknown.
			logVendor(ctx, "calendars not listed at sign-in", p.TenantID, err)
			list = nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return wrap("callback", s.activate(ctx, p, id, tok, list))
}

// claimState uses up the state of the caller's sign-in and returns their connection's id.
func (s *Service) claimState(ctx context.Context, p tenancy.Principal, state string) (uuid.UUID, error) {
	var claimed sqlc.ClaimCalendarStateRow
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		claimed, err = q.ClaimCalendarState(ctx, sqlc.ClaimCalendarStateParams{UserID: p.UserID, StateHash: token.Hash(state)})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrBadState
	}
	if err != nil {
		return uuid.Nil, err
	}
	if claimed.StateExpiresAt == nil || !s.now().Before(*claimed.StateExpiresAt) {
		return uuid.Nil, ErrBadState
	}
	return claimed.ID, nil
}

// activate stores the token of a sign-in that succeeded. list is the account's calendars, nil
// when they are not known.
//
// The account is its primary calendar's id. A different one than before starts afresh. One
// that was not known before, or is not now, keeps the app's calendar: whether it is still
// there is found out when a session is written to it. What the last reading said, the busy
// blocks it left, and the note that a calendar was asked for stay only when the account is known
// to be the same one: a calendar that is being made for it must not be stored for another.
func (s *Service) activate(ctx context.Context, p tenancy.Principal, id uuid.UUID, tok Token, list []Info) error {
	sealed, err := s.sealToken(tok, p.TenantID, id)
	if err != nil {
		return err
	}
	account := accountOf(list)
	return s.db.WithTenantJobs(ctx, p.Scope(), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		// Locked, so that of two sign-ins that end together the second sees what the first left.
		c, err := q.GetCalendarConnectionForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotConnected // disconnected meanwhile
		}
		if err != nil {
			return err
		}
		next := sqlc.ActivateCalendarConnectionParams{
			ID: id, TokenSealed: sealed, Scopes: orEmpty(tok.Scopes), AccountLabel: account,
			AppCalendarID: c.AppCalendarID, AppCalendarCreatedAt: c.AppCalendarCreatedAt,
			BusyCalendarIds: c.BusyCalendarIds, UnreadableCalendarIds: []string{},
		}
		switch {
		case account == nil:
		case sameLabel(c.AccountLabel, account):
			next.UnreadableCalendarIds, next.LastReadAt = keep(c.UnreadableCalendarIds, c.BusyCalendarIds), c.LastReadAt
			next.AppCalendarAskedAt = c.AppCalendarAskedAt
		case c.AccountLabel != nil:
			// It gets a calendar at once, whenever the other account's was made.
			next.AppCalendarID, next.AppCalendarCreatedAt = nil, nil
			next.BusyCalendarIds = []string{*account}
		default:
			next.BusyCalendarIds = firstChoice(c.BusyCalendarIds, list, *account)
		}
		if err := q.ActivateCalendarConnection(ctx, next); err != nil {
			return err
		}
		if account == nil || !sameLabel(c.AccountLabel, account) {
			if err := q.DeleteCalendarBlocks(ctx, id); err != nil {
				return err
			}
		}
		return s.onActive(ctx, q, enq, p.TenantID, id)
	})
}

// accountOf is whose calendars list are: the id of the primary, nil when there is none.
func accountOf(list []Info) *string {
	if i := slices.IndexFunc(list, func(i Info) bool { return i.Primary }); i >= 0 {
		return &list[i].ID
	}
	return nil
}

// firstChoice is what counts the first time the account is known: of what was chosen before,
// what is in its list, or else its primary.
func firstChoice(chosen []string, list []Info, account string) []string {
	mine := slices.DeleteFunc(slices.Clone(chosen), func(id string) bool {
		return !slices.ContainsFunc(list, func(i Info) bool { return i.ID == id })
	})
	if len(mine) == 0 {
		return []string{account}
	}
	return mine
}

// onActive queues writing the sessions and reading the busy times. It runs in the transaction
// that makes a connection active, each time an artist connects.
func (s *Service) onActive(ctx context.Context, _ *sqlc.Queries, enq rls.Enqueuer, tenantID, connectionID uuid.UUID) error {
	if err := enq.Enqueue(ctx, CatchUpArgs{TenantID: tenantID, ConnectionID: connectionID}, nil); err != nil {
		return err
	}
	return enq.Enqueue(ctx, ReadBusyArgs{TenantID: tenantID, ConnectionID: connectionID}, nil)
}
