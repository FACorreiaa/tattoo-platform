// Package insights is what a studio learns from how its clients behave: personal links
// that tie a visit to a client, the consented signals a visit records, and the engagement
// the nightly job derives from them. A personal link is a token in a global table of ids
// (client_links); it never carries more than a studio and a client.
package insights

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/ratelimit"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/token"
)

// ErrClientNotFound means the scope sees no client with this id.
var ErrClientNotFound = errors.New("insights: client not found")

// Service mints, revokes and resolves personal client links.
type Service struct {
	db      *rls.Runner
	now     func() time.Time
	baseURL string
	limiter *ratelimit.Limiter
}

// NewService returns a Service on r. publicBaseURL is the web origin the minted links start
// with. now is for the signals later tasks record.
func NewService(r *rls.Runner, now func() time.Time, publicBaseURL string) *Service {
	return &Service{db: r, now: now, baseURL: publicBaseURL, limiter: ratelimit.New(signalsPerMinute, time.Minute, now)}
}

// Visitor is whom a personal link stands for.
type Visitor struct {
	StudioID, ClientID uuid.UUID
	LinkCreated        time.Time
}

// URL is the link a raw token stands for.
func (s *Service) URL(raw string) string { return s.baseURL + "/c/" + raw }

// clientVisible returns ErrClientNotFound unless scope sees client id.
func (s *Service) clientVisible(ctx context.Context, scope rls.Scope, id uuid.UUID) error {
	var ok bool
	err := s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		var err error
		ok, err = q.ClientVisible(ctx, id)
		return err
	})
	if err != nil {
		return err
	}
	if !ok {
		return ErrClientNotFound
	}
	return nil
}

// MintLink checks that scope sees the client, then stores a new link for it and returns
// the raw token, which exists nowhere else. The client_links foreign key keeps the client
// in the scope's studio even if the check were skipped.
func (s *Service) MintLink(ctx context.Context, scope rls.Scope, clientID uuid.UUID) (string, error) {
	if err := s.clientVisible(ctx, scope, clientID); err != nil {
		return "", wrap("mint link", err)
	}
	raw, hash := token.New()
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		return q.InsertClientLink(ctx, sqlc.InsertClientLinkParams{TokenHash: hash, StudioID: scope.TenantID, ClientID: clientID})
	})
	if err != nil {
		return "", wrap("mint link", err)
	}
	return raw, nil
}

// RevokeLinks revokes every live link of the client. It changes nothing for a client with
// none, and never touches another studio's rows: studio_id is the scope's.
func (s *Service) RevokeLinks(ctx context.Context, scope rls.Scope, clientID uuid.UUID) error {
	if err := s.clientVisible(ctx, scope, clientID); err != nil {
		return wrap("revoke links", err)
	}
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		return q.RevokeClientLinks(ctx, sqlc.RevokeClientLinksParams{StudioID: scope.TenantID, ClientID: clientID})
	})
	return wrap("revoke links", err)
}

// Resolve says whom the raw token stands for. It answers false, with no error, for a
// malformed, unknown or revoked token alike.
func (s *Service) Resolve(ctx context.Context, raw string) (Visitor, bool, error) {
	if !token.WellFormed(raw) {
		return Visitor{}, false, nil
	}
	var row sqlc.GetClientLinkRow
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		row, err = q.GetClientLink(ctx, token.Hash(raw))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Visitor{}, false, nil
	}
	if err != nil {
		return Visitor{}, false, wrap("resolve link", err)
	}
	if row.RevokedAt != nil {
		return Visitor{}, false, nil
	}
	return Visitor{StudioID: row.StudioID, ClientID: row.ClientID, LinkCreated: row.CreatedAt}, true, nil
}

// studioSlug is the slug of a studio, for the redirect.
func (s *Service) studioSlug(ctx context.Context, id uuid.UUID) (string, error) {
	var slug string
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		slug, err = q.GetTenantSlug(ctx, id)
		return err
	})
	return slug, wrap("studio slug", err)
}

func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("insights: %s: %w", op, err)
}
