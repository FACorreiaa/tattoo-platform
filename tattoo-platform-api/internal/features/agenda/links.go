package agenda

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/token"
)

// linkLife is how long after a session's end its private links still open (planning ruling 8).
const linkLife = 30 * 24 * time.Hour

// MintLinkIn gives a session of the studio one more private link, in the caller's
// transaction, and returns its token. The raw one goes to the client and is never stored or
// logged; the row has only hash.
func (s *Service) MintLinkIn(ctx context.Context, q *sqlc.Queries, tenantID, appointmentID uuid.UUID) (raw string, hash []byte, err error) {
	raw, hash = token.New()
	if err := q.CreateAppointmentLink(ctx, sqlc.CreateAppointmentLinkParams{
		TenantID: tenantID, TokenHash: hash, AppointmentID: appointmentID,
	}); err != nil {
		return "", nil, wrap("mint link", err)
	}
	return raw, hash, nil
}

// resolveLinkIn is the session a private link opens, in the transaction of the studio its
// slug names. A malformed or unknown token, one whose session ended over 30 days ago, and
// another studio's are all ErrAppointmentNotFound.
func (s *Service) resolveLinkIn(ctx context.Context, q *sqlc.Queries, raw string) (sqlc.Appointment, error) {
	if !token.WellFormed(raw) {
		return sqlc.Appointment{}, ErrAppointmentNotFound
	}
	row, err := q.GetAppointmentByLink(ctx, sqlc.GetAppointmentByLinkParams{
		TokenHash: token.Hash(raw), EndedAfter: s.now().Add(-linkLife),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Appointment{}, ErrAppointmentNotFound
	}
	return row, err
}
