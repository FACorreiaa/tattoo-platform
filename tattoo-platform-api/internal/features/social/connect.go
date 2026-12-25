package social

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/token"
)

var (
	// ErrDenied means the person said no at the platform.
	ErrDenied = errors.New("social: denied")
	// ErrBadState means a state that is not the caller's in this studio, was used, was
	// replaced by a later one, or is over ten minutes old.
	ErrBadState = errors.New("social: bad state")
	// errRefused means the platform sent the browser back with an error that is not a no.
	errRefused = errors.New("social: refused at the platform")
	// errExchange means the platform did not give an account for the code. It stands for the
	// platform's own error, so that no code can reach a log with it.
	errExchange = errors.New("social: no account for the code")
)

const (
	// stateTTL is how long a sign-in at the platform may take.
	stateTTL = 10 * time.Minute
	// callbackPath is where the browser comes back, on Config.PublicBaseURL. The platform
	// knows it as a whole address, so it cannot change alone.
	callbackPath = "/api/oauth/instagram/callback"
	// accessDenied is the error the platform sends back for a no.
	accessDenied = "access_denied"
)

// Connect starts a sign-in at the platform and returns the address to send the browser to. A
// connection that is there keeps working until Callback replaces it. Only the last sign-in that
// started can finish.
func (s *Service) Connect(ctx context.Context, p tenancy.Principal) (string, error) {
	if p.Role != "owner" {
		return "", ErrOwnerOnly
	}
	state, hash := token.New()
	var pub SocialPublisher
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		if _, pub, err = s.stored(ctx, q, p.TenantID); err != nil {
			return err
		}
		if pub == nil {
			return ErrOff
		}
		_, err = q.StartSocialConnection(ctx, sqlc.StartSocialConnectionParams{
			TenantID: p.TenantID, Platform: platform, StateHash: hash, StateUserID: p.UserID, StateExpiresAt: s.now().Add(stateTTL),
		})
		return err
	})
	if err != nil {
		return "", wrap("connect", err)
	}
	return pub.AuthorizeURL(state, s.redirectURL()), nil
}

func (s *Service) redirectURL() string { return s.cfg.PublicBaseURL + callbackPath }

// Callback finishes a sign-in with what the platform sent the browser back with. The state must
// be the last one started in p's studio, and by p, and works once whatever comes of it: it is
// used up before the platform is asked. Any failure leaves the connection that was there as it
// was. No error it returns holds code, state or vendorError.
func (s *Service) Callback(ctx context.Context, p tenancy.Principal, code, state, vendorError string) error {
	if p.Role != "owner" {
		return ErrOwnerOnly
	}
	id, pub, err := s.claimState(ctx, p, state)
	if err != nil {
		return wrap("callback", err)
	}
	switch {
	case vendorError == accessDenied:
		return ErrDenied
	case vendorError != "" || code == "":
		return errRefused
	}
	account, err := pub.Exchange(ctx, code, s.redirectURL())
	if err != nil {
		logVendor(ctx, "instagram sign-in refused", p.TenantID, err)
		return errExchange
	}
	// An answer that leaves the permissions out says nothing of them.
	if len(account.Token.Scopes) > 0 && !account.Token.CanPublish() {
		return ErrNoPermission
	}
	sealed, err := s.sealToken(account.Token, p.TenantID, id)
	if err != nil {
		return wrap("callback", err)
	}
	// The code is used up and this is the only token for it, so storing it does not hang on the
	// request.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return wrap("callback", s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		n, err := q.ActivateSocialConnection(ctx, sqlc.ActivateSocialConnectionParams{
			ID: id, ExternalID: account.UserID, Username: account.Username, TokenSealed: sealed,
			IssuedAt: account.Token.IssuedAt, ExpiresAt: account.Token.ExpiresAt,
		})
		if err == nil && n == 0 {
			return ErrNotConnected // disconnected meanwhile
		}
		return err
	}))
}

// claimState uses up the state of the caller's sign-in and returns the connection's id and the
// studio's Instagram.
func (s *Service) claimState(ctx context.Context, p tenancy.Principal, state string) (uuid.UUID, SocialPublisher, error) {
	var (
		claimed sqlc.ClaimSocialStateRow
		pub     SocialPublisher
	)
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		if _, pub, err = s.stored(ctx, q, p.TenantID); err != nil {
			return err
		}
		if pub == nil {
			return ErrOff
		}
		claimed, err = q.ClaimSocialState(ctx, sqlc.ClaimSocialStateParams{Platform: platform, StateHash: token.Hash(state), UserID: p.UserID})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, nil, ErrBadState
	case err != nil:
		return uuid.Nil, nil, err
	case claimed.StateExpiresAt == nil || !s.now().Before(*claimed.StateExpiresAt):
		return uuid.Nil, nil, ErrBadState
	}
	return claimed.ID, pub, nil
}
