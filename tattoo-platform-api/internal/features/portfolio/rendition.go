package portfolio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/imaging"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
)

// Why a photo has no Instagram copy (media.ig_failure). The third is reasonUnsupported and
// the last reasonProcessingFailed, as for the variants.
const reasonAspect = "aspect"

// MakeRenditionArgs makes and stores the Instagram copy of one ready photo.
type MakeRenditionArgs struct {
	TenantID uuid.UUID `json:"tenant_id"`
	MediaID  uuid.UUID `json:"media_id"`
}

// Kind implements river.JobArgs.
func (MakeRenditionArgs) Kind() string { return "make_instagram_rendition" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (MakeRenditionArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueMedia, MaxAttempts: variantsAttempts}
}

type makeRenditionWorker struct {
	river.WorkerDefaults[MakeRenditionArgs]
	svc *Service
}

func (*makeRenditionWorker) Timeout(*river.Job[MakeRenditionArgs]) time.Duration {
	return variantsTimeout
}

func (w *makeRenditionWorker) Work(ctx context.Context, job *river.Job[MakeRenditionArgs]) error {
	return w.svc.MakeRendition(ctx, job.Args.TenantID, job.Args.MediaID, job.Attempt >= job.MaxAttempts)
}

// AskForRenditions queues the Instagram copy of each ready media of ids that has none, in
// the caller's transaction. One that failed before is tried again.
func (s *Service) AskForRenditions(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID uuid.UUID, ids []uuid.UUID) error {
	missing, err := q.AskForRenditions(ctx, ids)
	if err != nil {
		return fmt.Errorf("portfolio: ask for renditions: %w", err)
	}
	for _, id := range missing {
		if err := enq.Enqueue(ctx, MakeRenditionArgs{TenantID: tenantID, MediaID: id}, nil); err != nil {
			return err
		}
	}
	return nil
}

// MakeRendition is the rendition job: it makes the Instagram copy from the largest variant,
// never from the original, and records its size. A photo Instagram would not take is said on
// the row, and the job succeeds. A storage or database error is returned, so River runs the
// job again; when isLast says that it will not, the row says so too, because a cross-post
// waits for the copy.
func (s *Service) MakeRendition(ctx context.Context, tenantID, mediaID uuid.UUID, isLast bool) error {
	err := s.makeRendition(ctx, tenantID, mediaID)
	if err == nil || !isLast {
		return err
	}
	giveUp, cancel := context.WithTimeout(context.WithoutCancel(ctx), giveUpTimeout)
	defer cancel()
	return errors.Join(err, s.failRendition(giveUp, tenantID, mediaID, reasonProcessingFailed))
}

func (s *Service) makeRendition(ctx context.Context, tenantID, mediaID uuid.UUID) error {
	scope, key := rls.System(tenantID), media.RenditionKey(tenantID, mediaID)
	var row sqlc.Media
	err := s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		var err error
		row, err = q.GetMedia(ctx, mediaID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return s.deleteRendition(ctx, key) // deleted meanwhile: an attempt cut short may have stored it
	}
	if err != nil {
		return fmt.Errorf("portfolio: make rendition: %w", err)
	}
	if row.State != stateReady || row.IgWidth != nil || row.VariantFormat == nil {
		return nil
	}
	variants := media.Variants(row.Widths, row.VariantWidths, row.VariantHeights, *row.VariantFormat)
	if len(variants) == 0 {
		return nil
	}
	largest := variants[len(variants)-1]
	data, err := s.readObject(ctx, media.VariantKey(tenantID, mediaID, largest.Box, largest.Ext))
	if err != nil {
		return fmt.Errorf("portfolio: read the variant to make a rendition from: %w", err)
	}

	rendition, w, h, err := imaging.Instagram(data)
	switch {
	case errors.Is(err, imaging.ErrAspect):
		return s.failRendition(ctx, tenantID, mediaID, reasonAspect)
	case errors.Is(err, imaging.ErrUnsupported), errors.Is(err, imaging.ErrTooLarge):
		return s.failRendition(ctx, tenantID, mediaID, reasonUnsupported)
	case err != nil:
		return fmt.Errorf("portfolio: make rendition: %w", err)
	}
	if err := s.store.Put(ctx, key, bytes.NewReader(rendition), int64(len(rendition)), "image/jpeg"); err != nil {
		return fmt.Errorf("portfolio: store rendition: %w", err)
	}
	var n int64
	err = s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		n, err = q.MarkRenditionReady(ctx, sqlc.MarkRenditionReadyParams{
			Width: int32(w), Height: int32(h), ID: mediaID, //nolint:gosec // at most 1440 × 1800
		})
		return err
	})
	if err != nil {
		return fmt.Errorf("portfolio: mark rendition ready: %w", err)
	}
	if n == 0 {
		return s.deleteRendition(ctx, key)
	}
	return nil
}

func (s *Service) failRendition(ctx context.Context, tenantID, mediaID uuid.UUID, reason string) error {
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		return q.MarkRenditionFailed(ctx, sqlc.MarkRenditionFailedParams{Reason: reason, ID: mediaID})
	})
	if err != nil {
		return fmt.Errorf("portfolio: mark rendition failed: %w", err)
	}
	slog.InfoContext(ctx, "instagram rendition failed", "media_id", mediaID, "reason", reason)
	return nil
}

// deleteRendition deletes a copy whose media row is gone. A store that is switched off has
// none.
func (s *Service) deleteRendition(ctx context.Context, key string) error {
	if err := s.store.Delete(ctx, key); err != nil && !errors.Is(err, storage.ErrUnavailable) {
		return fmt.Errorf("portfolio: delete orphan rendition: %w", err)
	}
	return nil
}

// OpenPublicRendition is OpenPublicMedia for a photo's Instagram copy, which Instagram
// fetches from the studio's public address: only of a photo in a published post.
func (s *Service) OpenPublicRendition(ctx context.Context, slug string, mediaID uuid.UUID, current func(etag string) bool) (io.ReadCloser, storage.Object, error) {
	return s.openPublic(ctx, slug, current, func(q *sqlc.Queries, tenantID uuid.UUID) (string, bool, error) {
		visible, err := q.PublicRenditionVisible(ctx, sqlc.PublicRenditionVisibleParams{TenantID: tenantID, MediaID: mediaID})
		return media.RenditionKey(tenantID, mediaID), visible, err
	})
}
