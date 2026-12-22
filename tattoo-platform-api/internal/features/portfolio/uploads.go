// Package portfolio is the artists' work: uploaded media and its variants, posts, and the
// public gallery. Phase 2a, Tasks 4 and 5.
//
// An upload goes straight from the browser to the blob store. The API creates a pending
// media row and presigns a PUT of its original (CreateUpload); the browser sends the file
// and says so (Complete); a job reads the original and stores the variants
// (make_media_variants). No transaction is ever held open across a storage call or the
// image work: the row is read, the slow part runs, and the outcome is written.
package portfolio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
)

// Media kinds. A logo or a cover is the studio's, so only the owner uploads one.
const (
	KindPost  = "post"
	KindLogo  = "logo"
	KindCover = "cover"
)

// Media states and failure reasons, as the media table spells them.
const (
	statePending    = "pending"
	stateProcessing = "processing"
	stateReady      = "ready"
	stateFailed     = "failed"

	reasonUploadMismatch = "upload_mismatch"
	reasonUnsupported    = "unsupported"
	reasonTooLarge       = "too_large"
	// reasonProcessingFailed is a media the variants job gave up on: its last attempt
	// failed, or the sweep found it stuck in processing (FailStuckMedia).
	reasonProcessingFailed = "processing_failed"
)

var (
	// ErrInvalidType is a content type the kind does not take: other than JPEG, PNG or
	// WebP, or other than PNG for a croqui.
	ErrInvalidType = errors.New("portfolio: unsupported media type")
	// ErrInvalidSize is a declared size outside 1 byte to media.MaxBytes, or to
	// media.MaxIntakeBytes for a visitor's upload.
	ErrInvalidSize = errors.New("portfolio: media size out of range")
	// ErrInvalidKind is a kind the call does not take: the studio's are post, logo and
	// cover, a visitor's reference and croqui.
	ErrInvalidKind = errors.New("portfolio: unknown media kind")
	// ErrOwnerOnly is a logo or cover asked for by someone other than the owner.
	ErrOwnerOnly = errors.New("portfolio: only the owner uploads a logo or cover")
	// ErrNotFound is a media the caller's scope cannot see, or one that does not exist.
	ErrNotFound = errors.New("portfolio: media not found")
	// ErrIncomplete is a complete call for an original that is not stored, or is stored at
	// a size other than the declared one.
	ErrIncomplete = errors.New("portfolio: upload incomplete")
)

// Service holds the database runner, the blob store, the public studio lookup and the
// clock.
type Service struct {
	db      *rls.Runner
	store   storage.Store
	studios *tenancy.Service
	now     func() time.Time
}

// NewService returns a Service. db must have a job inserter (rls.Runner.WithJobs): Complete,
// deleting a post and the sweep enqueue. studios resolves the public pages' slugs.
func NewService(db *rls.Runner, store storage.Store, studios *tenancy.Service, now func() time.Time) *Service {
	return &Service{db: db, store: store, studios: studios, now: now}
}

// Upload is a pending media and where its original goes.
type Upload struct {
	MediaID uuid.UUID
	storage.Upload
}

// Media is a media as the console sees it.
type Media struct {
	ID            uuid.UUID
	Kind          string
	State         string
	FailureReason string // empty unless failed
	Width, Height int    // the upright original's size, once ready
	Variants      []media.Variant
}

// CreateUpload creates a pending media for the caller and presigns the PUT of its
// original. The row and the presign share one transaction, so a store that cannot presign
// (storage.ErrUnavailable) leaves no row behind. Presigning is local: no network call is
// made inside the transaction.
func (s *Service) CreateUpload(ctx context.Context, p tenancy.Principal, kind, contentType string, size int64) (Upload, error) {
	switch kind {
	case KindPost:
	case KindLogo, KindCover:
		if p.Role != string(rls.RoleOwner) {
			return Upload{}, ErrOwnerOnly
		}
	default:
		return Upload{}, ErrInvalidKind
	}
	if !media.AllowedType(contentType) {
		return Upload{}, ErrInvalidType
	}
	if size < 1 || size > media.MaxBytes {
		return Upload{}, ErrInvalidSize
	}
	return s.createPending(ctx, p.Scope(), contentType, size, func(q *sqlc.Queries) (sqlc.Media, error) {
		return q.CreateMedia(ctx, sqlc.CreateMediaParams{
			TenantID: p.TenantID, Kind: kind, ContentType: contentType, Bytes: size, CreatedBy: &p.UserID,
		})
	})
}

// createPending inserts a pending media in scope with insert and presigns the PUT of its
// original, in one transaction. The caller has checked the kind, type and size.
func (s *Service) createPending(ctx context.Context, scope rls.Scope, contentType string, size int64,
	insert func(*sqlc.Queries) (sqlc.Media, error),
) (Upload, error) {
	var out Upload
	err := s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		m, err := insert(q)
		if err != nil {
			return err
		}
		up, err := s.store.PresignPut(ctx, media.OriginalKey(scope.TenantID, m.ID), contentType, size, media.UploadTTL)
		if err != nil {
			return err
		}
		out = Upload{MediaID: m.ID, Upload: up}
		return nil
	})
	if err != nil {
		return Upload{}, fmt.Errorf("portfolio: create upload: %w", err)
	}
	return out, nil
}

// Complete checks the original is stored at its declared size and queues the variants
// job. A media that is no longer pending is answered as it is, and nothing is queued: two
// completes, even at once, queue one job, because MarkMediaProcessing moves the row only
// from pending and the second waits for the first's commit, then finds nothing to move.
func (s *Service) Complete(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Media, error) {
	m, err := s.get(ctx, p.Scope(), id)
	if err != nil {
		return Media{}, err
	}
	return s.finishUpload(ctx, p.Scope(), m)
}

// finishUpload is Complete for m, which the caller has read in scope and may complete.
func (s *Service) finishUpload(ctx context.Context, scope rls.Scope, m sqlc.Media) (Media, error) {
	if m.State != statePending {
		return toMedia(m), nil
	}
	id := m.ID
	obj, err := s.store.Stat(ctx, media.OriginalKey(scope.TenantID, id))
	switch {
	case errors.Is(err, storage.ErrNotFound):
		return Media{}, ErrIncomplete
	case err != nil:
		return Media{}, fmt.Errorf("portfolio: complete upload: %w", err)
	case obj.Size != m.Bytes:
		return Media{}, ErrIncomplete
	}
	err = s.db.WithTenantJobs(ctx, scope, func(q *sqlc.Queries, enq rls.Enqueuer) error {
		moved, err := q.MarkMediaProcessing(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			// Completed meanwhile: read what it is now.
			moved, err = q.GetMedia(ctx, id)
			m = moved
			return err
		}
		if err != nil {
			return err
		}
		m = moved
		return enq.Enqueue(ctx, MakeVariantsArgs{TenantID: scope.TenantID, MediaID: id}, nil)
	})
	if err != nil {
		return Media{}, fmt.Errorf("portfolio: complete upload: %w", err)
	}
	return toMedia(m), nil
}

// Get returns one media the caller may see.
func (s *Service) Get(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Media, error) {
	m, err := s.get(ctx, p.Scope(), id)
	if err != nil {
		return Media{}, err
	}
	return toMedia(m), nil
}

// OpenVariant streams variant width.ext of a ready media the caller may see; the caller
// closes it. Anything else, the original included, is ErrNotFound.
func (s *Service) OpenVariant(ctx context.Context, p tenancy.Principal, id uuid.UUID, width int, ext string) (io.ReadCloser, storage.Object, error) {
	m, err := s.get(ctx, p.Scope(), id)
	if err != nil {
		return nil, storage.Object{}, err
	}
	if !hasVariant(m, width, ext) {
		return nil, storage.Object{}, ErrNotFound
	}
	rc, obj, err := s.store.Open(ctx, media.VariantKey(p.TenantID, id, width, ext))
	if errors.Is(err, storage.ErrNotFound) {
		return nil, storage.Object{}, ErrNotFound
	}
	if err != nil {
		return nil, storage.Object{}, fmt.Errorf("portfolio: open variant: %w", err)
	}
	return rc, obj, nil
}

// get reads one media in scope s; a row the scope cannot see is ErrNotFound.
func (s *Service) get(ctx context.Context, scope rls.Scope, id uuid.UUID) (sqlc.Media, error) {
	var m sqlc.Media
	err := s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		var err error
		m, err = q.GetMedia(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Media{}, ErrNotFound
	}
	if err != nil {
		return sqlc.Media{}, fmt.Errorf("portfolio: get media: %w", err)
	}
	return m, nil
}

// hasVariant reports whether m is ready and has variant width.ext.
func hasVariant(m sqlc.Media, width int, ext string) bool {
	return m.State == stateReady && m.VariantFormat != nil && *m.VariantFormat == ext &&
		slices.Contains(m.Widths, int32(width)) //nolint:gosec // width is at most five digits (the path pattern)
}

func toMedia(m sqlc.Media) Media {
	out := Media{ID: m.ID, Kind: m.Kind, State: m.State}
	if m.FailureReason != nil {
		out.FailureReason = *m.FailureReason
	}
	if m.State != stateReady {
		return out
	}
	if m.Width != nil && m.Height != nil {
		out.Width, out.Height = int(*m.Width), int(*m.Height)
	}
	ext := ""
	if m.VariantFormat != nil {
		ext = *m.VariantFormat
	}
	out.Variants = media.Variants(m.Widths, m.VariantWidths, m.VariantHeights, ext)
	return out
}
