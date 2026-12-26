package portfolio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/imaging"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
)

const (
	// variantsAttempts is how often River tries a variants job. Only storage errors are
	// retried: a bad image fails the media at once, and retrying cannot change that.
	variantsAttempts = 3
	// variantsTimeout bounds one variants job. River's default, a minute, is close to
	// what a large progressive photo takes on a small pod; a job that times out on its
	// last attempt fails its media as processing_failed, like any other last error.
	variantsTimeout = 5 * time.Minute
	// giveUpTimeout bounds recording that the last attempt failed. It runs on a context
	// detached from the job's, which a timeout has already cancelled.
	giveUpTimeout = 10 * time.Second
	// eraseAgainAfter is when EraseMedia deletes the objects a second time: well after the
	// presigned upload URLs have expired (media.UploadTTL) and any variants job is over.
	eraseAgainAfter = time.Hour
	// sweepHour is when the daily sweep runs, in UTC: a quiet hour in Europe.
	sweepHour = 3
)

// MakeVariantsArgs makes and stores the variants of one completed upload.
type MakeVariantsArgs struct {
	TenantID uuid.UUID `json:"tenant_id"`
	MediaID  uuid.UUID `json:"media_id"`
}

// Kind implements river.JobArgs.
func (MakeVariantsArgs) Kind() string { return "make_media_variants" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (MakeVariantsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueMedia, MaxAttempts: variantsAttempts}
}

// DeleteObjectsArgs deletes blobs whose media rows are already gone. A key that does not
// exist is a success, so the job can run any number of times. It runs on the default
// queue, as the sweeps do: it decodes nothing, so it need not wait behind image work on
// the media queue.
type DeleteObjectsArgs struct {
	TenantID uuid.UUID `json:"tenant_id"`
	Keys     []string  `json:"keys"`
}

// Kind implements river.JobArgs.
func (DeleteObjectsArgs) Kind() string { return "delete_media_objects" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (DeleteObjectsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// SweepMediaArgs deletes one studio's abandoned media (ListSweepableMedia).
type SweepMediaArgs struct {
	TenantID uuid.UUID `json:"tenant_id"`
}

// Kind implements river.JobArgs.
func (SweepMediaArgs) Kind() string { return "sweep_media" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (SweepMediaArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// SweepAllTenantsArgs is the daily sweep. It only fans out: one SweepMedia per studio.
type SweepAllTenantsArgs struct{}

// Kind implements river.JobArgs.
func (SweepAllTenantsArgs) Kind() string { return "sweep_media_all_tenants" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (SweepAllTenantsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueDefault}
}

// AddWorkers registers portfolio's workers.
func (s *Service) AddWorkers(w *river.Workers) {
	river.AddWorker(w, &makeVariantsWorker{svc: s})
	river.AddWorker(w, &makeRenditionWorker{svc: s})
	river.AddWorker(w, &deleteObjectsWorker{svc: s})
	river.AddWorker(w, &sweepMediaWorker{svc: s})
	river.AddWorker(w, &sweepAllTenantsWorker{svc: s})
}

// PeriodicJobs are portfolio's scheduled jobs: the media sweep, daily at 03:00 UTC.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(jobs.DailyAt(sweepHour, time.UTC), func() (river.JobArgs, *river.InsertOpts) {
			return SweepAllTenantsArgs{}, nil
		}, nil),
	}
}

type makeVariantsWorker struct {
	river.WorkerDefaults[MakeVariantsArgs]
	svc *Service
}

func (*makeVariantsWorker) Timeout(*river.Job[MakeVariantsArgs]) time.Duration {
	return variantsTimeout
}

// Work makes the variants. When the last attempt fails too, the media fails at once as
// processing_failed, so the console tells the artist to upload again instead of showing it
// as processing until the daily sweep. The error is still returned, so River records it
// and discards the job.
func (w *makeVariantsWorker) Work(ctx context.Context, job *river.Job[MakeVariantsArgs]) error {
	err := w.svc.MakeVariants(ctx, job.Args.TenantID, job.Args.MediaID)
	if err == nil || job.Attempt < job.MaxAttempts {
		return err
	}
	giveUp, cancel := context.WithTimeout(context.WithoutCancel(ctx), giveUpTimeout)
	defer cancel()
	return errors.Join(err, w.svc.fail(giveUp, rls.System(job.Args.TenantID), job.Args.MediaID, reasonProcessingFailed))
}

type deleteObjectsWorker struct {
	river.WorkerDefaults[DeleteObjectsArgs]
	svc *Service
}

func (w *deleteObjectsWorker) Work(ctx context.Context, job *river.Job[DeleteObjectsArgs]) error {
	if err := w.svc.store.Delete(ctx, job.Args.Keys...); err != nil {
		return fmt.Errorf("portfolio: delete media objects: %w", err)
	}
	return nil
}

type sweepMediaWorker struct {
	river.WorkerDefaults[SweepMediaArgs]
	svc *Service
}

func (w *sweepMediaWorker) Work(ctx context.Context, job *river.Job[SweepMediaArgs]) error {
	return w.svc.SweepMedia(ctx, job.Args.TenantID)
}

type sweepAllTenantsWorker struct {
	river.WorkerDefaults[SweepAllTenantsArgs]
	svc *Service
}

func (w *sweepAllTenantsWorker) Work(ctx context.Context, _ *river.Job[SweepAllTenantsArgs]) error {
	n := 0
	err := w.svc.db.GlobalJobs(ctx, func(q *sqlc.Queries, enq rls.Enqueuer) error {
		ids, err := q.ListTenantIDs(ctx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := enq.Enqueue(ctx, SweepMediaArgs{TenantID: id}, nil); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	if err != nil {
		return fmt.Errorf("portfolio: sweep all tenants: %w", err)
	}
	slog.InfoContext(ctx, "media sweep enqueued", "tenants", n)
	return nil
}

// MakeVariants is the variants job. It reads the row, then does the storage and image
// work with no transaction open, then records the outcome. A bad image fails the media,
// which is final, and the job succeeds; a storage or database error is returned, so River
// retries the whole job (the Puts overwrite what an earlier attempt stored). The seed calls
// it directly, having no worker; the job Complete queued then finds the media ready and
// does nothing.
func (s *Service) MakeVariants(ctx context.Context, tenantID, mediaID uuid.UUID) error {
	scope := rls.System(tenantID)
	m, err := s.get(ctx, scope, mediaID)
	if errors.Is(err, ErrNotFound) {
		// Deleted meanwhile: nothing to make. An attempt that was cut short may have stored
		// variants after the deletion of the files it knew.
		return s.deleteLeftovers(ctx, tenantID, mediaID)
	}
	if err != nil {
		return err
	}
	if m.State != stateProcessing {
		return nil // an earlier attempt finished it
	}

	data, err := s.readOriginal(ctx, tenantID, mediaID)
	switch {
	case errors.Is(err, errOriginalTooLarge):
		return s.fail(ctx, scope, mediaID, reasonTooLarge)
	case errors.Is(err, storage.ErrNotFound):
		// complete saw it, so it was removed since: what is stored is not the upload.
		return s.fail(ctx, scope, mediaID, reasonUploadMismatch)
	case err != nil:
		return fmt.Errorf("portfolio: make variants: %w", err)
	}

	info, variants, err := imaging.MakeVariants(data, media.Widths, media.MaxPixels)
	switch {
	case errors.Is(err, imaging.ErrTooLarge):
		return s.fail(ctx, scope, mediaID, reasonTooLarge)
	case errors.Is(err, imaging.ErrUnsupported):
		return s.fail(ctx, scope, mediaID, reasonUnsupported)
	case err != nil:
		return fmt.Errorf("portfolio: make variants: %w", err)
	}
	// A real PNG sent as image/jpeg decodes fine; the declared type is what the browser
	// and the store were told, so a mismatch fails the media before anything is stored.
	if "image/"+info.Format != m.ContentType {
		return s.fail(ctx, scope, mediaID, reasonUploadMismatch)
	}

	keys := make([]string, 0, len(variants))
	// The labels, and each variant's real size at the same index.
	widths := make([]int32, 0, len(variants))
	vw, vh := make([]int32, 0, len(variants)), make([]int32, 0, len(variants))
	for _, v := range variants {
		key := media.VariantKey(tenantID, mediaID, v.Box, info.Ext)
		if err := s.store.Put(ctx, key, bytes.NewReader(v.Data), int64(len(v.Data)), contentTypeFor(info.Ext)); err != nil {
			return fmt.Errorf("portfolio: store variant: %w", err)
		}
		keys = append(keys, key)
		widths = append(widths, int32(v.Box)) //nolint:gosec // a box is one of media.Widths or smaller
		vw = append(vw, int32(v.Width))       //nolint:gosec // at most 1600
		vh = append(vh, int32(v.Height))      //nolint:gosec // at most 3200
	}

	w, h, ext := int32(info.Width), int32(info.Height), info.Ext //nolint:gosec // under media.MaxPixels
	var n int64
	err = s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		n, err = q.MarkMediaReady(ctx, sqlc.MarkMediaReadyParams{
			Width: &w, Height: &h, Widths: widths, VariantWidths: vw, VariantHeights: vh,
			VariantFormat: &ext, ID: mediaID,
		})
		return err
	})
	if err != nil {
		return fmt.Errorf("portfolio: mark media ready: %w", err)
	}
	if n == 0 {
		// No longer processing. If another attempt finished it, these Puts rewrote its
		// own variants: keep them. If it was deleted meanwhile, its sweep removed the
		// original and the keys it knew, which did not include these: delete them.
		if _, err := s.get(ctx, scope, mediaID); !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := s.store.Delete(ctx, keys...); err != nil {
			return fmt.Errorf("portfolio: delete orphan variants: %w", err)
		}
	}
	return nil
}

var errOriginalTooLarge = errors.New("portfolio: original over media.MaxBytes")

// readOriginal reads the original, at most media.MaxBytes of it.
func (s *Service) readOriginal(ctx context.Context, tenantID, mediaID uuid.UUID) ([]byte, error) {
	return s.readObject(ctx, media.OriginalKey(tenantID, mediaID))
}

// readObject reads the object at key, at most media.MaxBytes of it.
func (s *Service) readObject(ctx context.Context, key string) ([]byte, error) {
	rc, _, err := s.store.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, media.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > media.MaxBytes {
		return nil, errOriginalTooLarge
	}
	return data, nil
}

// fail records a final failure. Zero rows means the media is no longer processing
// (deleted, or finished by an earlier attempt), which needs nothing more.
func (s *Service) fail(ctx context.Context, scope rls.Scope, mediaID uuid.UUID, reason string) error {
	err := s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		_, err := q.MarkMediaFailed(ctx, sqlc.MarkMediaFailedParams{Reason: &reason, ID: mediaID})
		return err
	})
	if err != nil {
		return fmt.Errorf("portfolio: mark media failed: %w", err)
	}
	slog.InfoContext(ctx, "media failed", "media_id", mediaID, "reason", reason)
	return nil
}

// SweepMedia fails the studio's stuck media (FailStuckMedia), deletes its abandoned media
// (ListSweepableMedia, which keeps a visitor's uploads for the 8 days of a draft and a
// lead's for good), both as of the service's clock, and queues the deletion of their
// objects, in one transaction: the objects go only if the rows did. Media in a post is
// never listed (ListSweepableMedia); one put in a post between the list and the delete
// makes the delete fail on the foreign key, and River retries the sweep.
func (s *Service) SweepMedia(ctx context.Context, tenantID uuid.UUID) error {
	n := 0
	err := s.db.WithTenantJobs(ctx, rls.System(tenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		stuck, err := q.FailStuckMedia(ctx, s.now())
		if err != nil {
			return err
		}
		if stuck > 0 {
			slog.InfoContext(ctx, "stuck media failed", "tenant_id", tenantID, "media", stuck)
		}
		rows, err := q.ListSweepableMedia(ctx, s.now())
		if err != nil || len(rows) == 0 {
			return err
		}
		ids := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		n, err = s.DeleteMedia(ctx, q, enq, tenantID, ids)
		return err
	})
	if err != nil {
		return fmt.Errorf("portfolio: sweep media: %w", err)
	}
	if n > 0 {
		slog.InfoContext(ctx, "media swept", "tenant_id", tenantID, "media", n)
	}
	return nil
}

// DeleteMedia deletes the media rows of ids that q's scope sees, in the caller's
// transaction, and queues the deletion of their objects with enq: the objects go only if
// the rows do. It returns how many rows went. A media still in a post or a lead fails it
// on the foreign key.
func (s *Service) DeleteMedia(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID uuid.UUID, ids []uuid.UUID) (int, error) {
	n, keys, err := deleteMediaRows(ctx, q, tenantID, ids)
	if err != nil || n == 0 {
		return 0, err
	}
	return n, enq.Enqueue(ctx, DeleteObjectsArgs{TenantID: tenantID, Keys: keys}, nil)
}

// EraseMedia is DeleteMedia for images that must not come back. It queues a second
// deletion for later: a presigned URL cannot be revoked, so whoever holds one could send
// the file again after the first, and no sweep would find an object that has no row.
func (s *Service) EraseMedia(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID uuid.UUID, ids []uuid.UUID) error {
	n, keys, err := deleteMediaRows(ctx, q, tenantID, ids)
	if err != nil || n == 0 {
		return err
	}
	args := DeleteObjectsArgs{TenantID: tenantID, Keys: keys}
	if err := enq.Enqueue(ctx, args, nil); err != nil {
		return err
	}
	return enq.Enqueue(ctx, args, &river.InsertOpts{ScheduledAt: s.now().Add(eraseAgainAfter)})
}

// deleteMediaRows deletes the media rows of ids that q's scope sees, and returns how many
// went and the keys of their objects.
func deleteMediaRows(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, ids []uuid.UUID) (int, []string, error) {
	deleted, err := q.DeleteMedia(ctx, ids)
	if err != nil {
		return 0, nil, fmt.Errorf("portfolio: delete media: %w", err)
	}
	var keys []string
	for _, d := range deleted {
		keys = append(keys, objectKeys(tenantID, d.ID, d.Widths, d.VariantFormat)...)
		if d.State == stateProcessing || d.State == stateFailed {
			keys = append(keys, unknownVariantKeys(tenantID, d.ID)...)
		}
	}
	return len(deleted), keys, nil
}

// deleteLeftovers deletes the objects of a media whose row is gone. A store that is
// switched off has none.
func (s *Service) deleteLeftovers(ctx context.Context, tenantID, mediaID uuid.UUID) error {
	keys := append(objectKeys(tenantID, mediaID, nil, nil), unknownVariantKeys(tenantID, mediaID)...)
	err := s.store.Delete(ctx, keys...)
	if err != nil && !errors.Is(err, storage.ErrUnavailable) {
		return fmt.Errorf("portfolio: delete leftover objects: %w", err)
	}
	return nil
}

// unknownVariantKeys are the variants that a job cut short before it marked its media
// ready may have stored: every label of media.Widths. They leave out the one variant of an
// image that fits in the smallest box, which is labelled with its own width.
func unknownVariantKeys(tenantID, mediaID uuid.UUID) []string {
	var keys []string
	for _, w := range media.Widths {
		keys = append(keys, media.VariantKey(tenantID, mediaID, w, "jpg"), media.VariantKey(tenantID, mediaID, w, "png"))
	}
	return keys
}

// objectKeys are the blobs a media's row knows: its original and, once it is ready, its
// variants and the Instagram copy it may have.
func objectKeys(tenantID, mediaID uuid.UUID, widths []int32, format *string) []string {
	keys := []string{media.OriginalKey(tenantID, mediaID)}
	if format == nil {
		return keys
	}
	for _, w := range widths {
		keys = append(keys, media.VariantKey(tenantID, mediaID, int(w), *format))
	}
	return append(keys, media.RenditionKey(tenantID, mediaID))
}

func contentTypeFor(ext string) string {
	if strings.EqualFold(ext, "png") {
		return "image/png"
	}
	return "image/jpeg"
}
