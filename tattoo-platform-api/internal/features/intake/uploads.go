package intake

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// Upload is a visitor's pending media and where its original goes.
type Upload struct {
	MediaID   uuid.UUID
	URL       string
	Headers   map[string]string
	ExpiresAt time.Time
}

// Uploads is the upload flow of the studio's media, as far as the intake needs it. An
// adapter over *portfolio.Service implements it in cmd/server, and answers the errors
// below.
type Uploads interface {
	// Create starts an upload of kind reference or croqui for the session.
	Create(ctx context.Context, tenantID, sessionID uuid.UUID, kind, contentType string, size int64) (Upload, error)
	// Complete says the file of an upload of the session was sent, and returns its state.
	Complete(ctx context.Context, tenantID, sessionID, mediaID uuid.UUID) (state string, err error)
	// Erase deletes the media rows in the caller's transaction, q, and queues the deletion
	// of their files with enq, so the files go only if the rows do. A file that its sender
	// sends once more does not stay either.
	Erase(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID uuid.UUID, mediaIDs []uuid.UUID) error
}

var (
	// ErrInvalidKind is a kind other than reference or croqui.
	ErrInvalidKind = errors.New("intake: unknown upload kind")
	// ErrInvalidType is a content type the kind does not take.
	ErrInvalidType = errors.New("intake: unsupported media type")
	// ErrInvalidSize is a declared size outside 1 byte to 10 MiB.
	ErrInvalidSize = errors.New("intake: media size out of range")
	// ErrTooManyUploads is a session that has used all its uploads of the kind.
	ErrTooManyUploads = errors.New("intake: too many uploads")
	// ErrUnavailable is a deployment that cannot take uploads.
	ErrUnavailable = errors.New("intake: uploads unavailable")
	// ErrMediaNotFound is a media that is not an upload of the session.
	ErrMediaNotFound = errors.New("intake: media not found")
	// ErrIncomplete is a complete call for a file that has not arrived.
	ErrIncomplete = errors.New("intake: upload incomplete")
)

// createUpload starts an upload for the session raw stands for at the studio.
func (s *Service) createUpload(ctx context.Context, studioID uuid.UUID, raw, kind, contentType string, size int64) (Upload, error) {
	sessionID, err := s.session(ctx, studioID, raw)
	if err != nil {
		return Upload{}, err
	}
	return s.uploads.Create(ctx, studioID, sessionID, kind, contentType, size)
}

// completeUpload completes an upload of the session raw stands for at the studio.
func (s *Service) completeUpload(ctx context.Context, studioID uuid.UUID, raw string, mediaID uuid.UUID) (string, error) {
	sessionID, err := s.session(ctx, studioID, raw)
	if err != nil {
		return "", err
	}
	return s.uploads.Complete(ctx, studioID, sessionID, mediaID)
}
