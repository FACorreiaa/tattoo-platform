package portfolio

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
)

// A visitor's media kinds (00020_intake.sql). They go through the same upload flow as the
// studio's own, but no user makes them: an intake session does, and it limits them. They
// are never public, and staff read them as any other media.
const (
	KindReference = "reference"
	KindCroqui    = "croqui"
)

// croquiType is the only type of a croqui: the web exports the canvas as a PNG.
const croquiType = "image/png"

// ErrTooManyUploads is a session that has used all its uploads of the kind.
var ErrTooManyUploads = errors.New("portfolio: the session has no uploads of this kind left")

// CreateIntakeUpload presigns an anonymous upload of kind reference or croqui for an
// intake session, under rls.System(tenantID). The caller has checked the session is the
// tenant's and live. A bad kind, type or size is refused first and costs nothing. Then one
// of the session's slots is taken and committed, so that a presign that fails spends it
// (planning ruling 7).
func (s *Service) CreateIntakeUpload(ctx context.Context, tenantID, sessionID uuid.UUID, kind, contentType string, size int64) (Upload, error) {
	take := (*sqlc.Queries).TakeReferenceSlot
	switch kind {
	case KindReference:
		if !media.AllowedType(contentType) {
			return Upload{}, ErrInvalidType
		}
	case KindCroqui:
		if contentType != croquiType {
			return Upload{}, ErrInvalidType
		}
		take = (*sqlc.Queries).TakeCroquiSlot
	default:
		return Upload{}, ErrInvalidKind
	}
	if size < 1 || size > media.MaxIntakeBytes {
		return Upload{}, ErrInvalidSize
	}
	scope := rls.System(tenantID)
	err := s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		_, err := take(q, ctx, sessionID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Upload{}, ErrTooManyUploads
	}
	if err != nil {
		return Upload{}, fmt.Errorf("portfolio: take upload slot: %w", err)
	}
	return s.createPending(ctx, scope, contentType, size, func(q *sqlc.Queries) (sqlc.Media, error) {
		return q.CreateIntakeMedia(ctx, sqlc.CreateIntakeMediaParams{
			TenantID: tenantID, Kind: kind, ContentType: contentType, Bytes: size, IntakeSessionID: sessionID,
		})
	})
}

// CompleteIntakeUpload is Complete for a media of that session. Any other media is
// ErrNotFound: the system scope sees every media of the studio, so the session is checked
// here, before the store is asked anything that would tell them apart.
func (s *Service) CompleteIntakeUpload(ctx context.Context, tenantID, sessionID, mediaID uuid.UUID) (Media, error) {
	scope := rls.System(tenantID)
	m, err := s.get(ctx, scope, mediaID)
	if err != nil {
		return Media{}, err
	}
	// Only a reference or a croqui has a session.
	if m.IntakeSessionID == nil || *m.IntakeSessionID != sessionID {
		return Media{}, ErrNotFound
	}
	return s.finishUpload(ctx, scope, m)
}
