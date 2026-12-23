package intake

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/token"
)

// The limits of a visitor's session (planning ruling 7).
const (
	// sessionTTL is how long a session lives: the draft's lifetime.
	sessionTTL = 7 * 24 * time.Hour
	// sessionsPerHour is how many sessions one address (clientip.Bucket) may start.
	sessionsPerHour = 10
)

var (
	// ErrSessionInvalid is a token that stands for no live session of the studio.
	ErrSessionInvalid = errors.New("intake: session unknown or expired")
	// ErrTooManySessions is an address that started too many sessions this hour.
	ErrTooManySessions = errors.New("intake: too many sessions")
)

// StartSession starts a visitor's draft at the studio, for the address bucket. It returns
// the token, which only the visitor keeps: the row has its hash.
// Callers whose address is unknown (bucket "") share one allowance, as they do for poll
// votes and signals.
func (s *Service) StartSession(ctx context.Context, studioID uuid.UUID, bucket string) (string, time.Time, error) {
	if !s.starts.Allow(bucket) {
		return "", time.Time{}, ErrTooManySessions
	}
	raw, hash := token.New()
	expiresAt := s.now().Add(sessionTTL)
	err := s.db.WithTenant(ctx, rls.System(studioID), func(q *sqlc.Queries) error {
		_, err := q.CreateIntakeSession(ctx, sqlc.CreateIntakeSessionParams{
			TenantID: studioID, TokenHash: hash, ExpiresAt: expiresAt,
		})
		return err
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("intake: start session: %w", err)
	}
	return raw, expiresAt, nil
}

// session resolves the X-Tp-Intake header for the slug's studio. A missing, malformed,
// unknown or expired token, and another studio's, are all ErrSessionInvalid.
func (s *Service) session(ctx context.Context, studioID uuid.UUID, raw string) (uuid.UUID, error) {
	if !token.WellFormed(raw) {
		return uuid.Nil, ErrSessionInvalid
	}
	var id uuid.UUID
	err := s.db.WithTenant(ctx, rls.System(studioID), func(q *sqlc.Queries) error {
		row, err := q.GetIntakeSessionByHash(ctx, sqlc.GetIntakeSessionByHashParams{
			TokenHash: token.Hash(raw), Now: s.now(),
		})
		id = row.ID
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrSessionInvalid
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("intake: session: %w", err)
	}
	return id, nil
}

// sweepSessions deletes the studio's expired sessions.
func (s *Service) sweepSessions(ctx context.Context, tenantID uuid.UUID) error {
	var n int64
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		var err error
		n, err = q.DeleteExpiredIntakeSessions(ctx, s.now())
		return err
	})
	if err != nil {
		return fmt.Errorf("intake: sweep sessions: %w", err)
	}
	if n > 0 {
		slog.InfoContext(ctx, "intake sessions swept", "tenant_id", tenantID, "sessions", n)
	}
	return nil
}
