package social

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/vendorapi"
)

// Why a cross-post failed (crossposts.error_code), beside the port's codes.
const (
	// failCheck: publishing was asked for and nobody knows what came of it. It is the only one
	// after which the post may be on the profile.
	failCheck        = "check_instagram"
	failNotConnected = "not_connected"
	failNotPublished = "post_not_published"
	failNotReady     = "not_ready"
	failRefused      = "refused"
)

const (
	// copyEvery and copyLimit are how often, and for how long, the job looks for the photos'
	// Instagram copies. Their own job says when one cannot be made; the limit is for one that
	// got lost.
	copyEvery = 10 * time.Second
	copyLimit = time.Hour
	// pollEvery and maxPolls are Instagram's own advice for a container: for five minutes.
	pollEvery = 30 * time.Second
	maxPolls  = 10
	// linkLimit is how long the address of a published post is asked for.
	linkLimit = time.Hour
)

// sending is a cross-post with all that a step of it needs, read in one transaction.
type sending struct {
	row    sqlc.Crosspost
	slug   string
	photos []sqlc.ListCrosspostMediaRow
	onPage bool // the post is still on the studio's page
	conn   *sqlc.SocialConnection
	pub    SocialPublisher
}

// publish takes a cross-post as far as it can go now. What it returns is for River: nil when there
// is nothing left to do, a snooze to go on later, or a failure of our own.
//
// The post must never be published twice, whatever is lost on the way. So a container's id is
// stored before anything is done with it, and that publishing is about to be asked for is
// stored before it is asked. A job that finds it was asked asks how far the container is, and
// never makes another.
func (s *Service) publish(ctx context.Context, a PublishArgs) error {
	for {
		w, err := s.load(ctx, a)
		if err != nil || w == nil {
			return wrap("publish", err)
		}
		if again, err := s.step(ctx, w); err != nil || !again {
			return err
		}
	}
}

func (s *Service) load(ctx context.Context, a PublishArgs) (*sending, error) {
	w := &sending{}
	err := s.db.WithTenant(ctx, rls.System(a.TenantID), func(q *sqlc.Queries) error {
		var err error
		if w.row, err = q.GetCrosspost(ctx, a.CrosspostID); err != nil {
			return err
		}
		post, err := q.GetPost(ctx, w.row.PostID)
		if err != nil {
			return err
		}
		w.onPage = post.State == statePublished
		if w.slug, err = q.GetTenantSlug(ctx, a.TenantID); err != nil {
			return err
		}
		if w.photos, err = q.ListCrosspostMedia(ctx, sqlc.ListCrosspostMediaParams{PostID: w.row.PostID, MediaIds: w.row.MediaIds}); err != nil {
			return err
		}
		w.conn, w.pub, err = s.stored(ctx, q, a.TenantID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil // deleted with its post
	}
	return w, err
}

// step does the next thing. again says that there is another one to do at once.
func (s *Service) step(ctx context.Context, w *sending) (again bool, err error) {
	switch {
	case w.row.State == statePublished:
		return false, s.link(ctx, w)
	case w.row.State == stateFailed:
		return false, nil
	}
	on, err := s.open(ctx, w.conn, w.pub)
	if err != nil {
		return false, s.settle(ctx, w, on, err)
	}
	if on.account.UserID != w.row.ExternalID {
		return false, s.fail(ctx, w, failNotConnected) // another account by now
	}
	if !w.onPage && w.row.PublishAskedAt == nil {
		return false, s.fail(ctx, w, failNotPublished)
	}
	if w.row.State == stateQueued {
		return s.makeContainer(ctx, w, on)
	}
	return s.publishContainer(ctx, w, on)
}

func (s *Service) makeContainer(ctx context.Context, w *sending, on access) (bool, error) {
	post := Post{Caption: w.row.Caption}
	waiting := false
	for _, id := range w.row.MediaIds {
		i := slices.IndexFunc(w.photos, func(m sqlc.ListCrosspostMediaRow) bool { return m.ID == id })
		if i < 0 || w.photos[i].IgFailure != nil {
			return false, s.fail(ctx, w, CodePhoto) // taken out of the post, or Instagram takes no such photo
		}
		waiting = waiting || w.photos[i].IgWidth == nil
		image := Image{URL: s.cfg.PublicBaseURL + media.PublicRenditionPath(w.slug, id)}
		if w.photos[i].Alt != nil {
			image.Alt = *w.photos[i].Alt
		}
		post.Images = append(post.Images, image)
	}
	if waiting {
		if !s.now().Before(w.row.RequestedAt.Add(copyLimit)) {
			return false, s.fail(ctx, w, CodePhoto)
		}
		return false, river.JobSnooze(copyEvery)
	}
	id, err := on.pub.CreateContainer(ctx, on.account, post)
	if err != nil {
		return false, s.settle(ctx, w, on, err)
	}
	// Lost, the container would only expire; stored, it is not made twice.
	return true, s.write(ctx, w, func(ctx context.Context, q *sqlc.Queries) error {
		_, err := q.SetCrosspostContainer(ctx, sqlc.SetCrosspostContainerParams{ID: w.row.ID, ContainerID: id})
		return err
	})
}

func (s *Service) publishContainer(ctx context.Context, w *sending, on access) (bool, error) {
	status, err := on.pub.ContainerStatus(ctx, on.account, *w.row.ContainerID)
	if err != nil {
		return false, s.settle(ctx, w, on, err)
	}
	switch status {
	case StatusFinished:
	case StatusPublished: // and the answer that said so was lost, with the post's id
		return false, s.published(ctx, w, nil)
	case StatusInProgress:
		return false, s.poll(ctx, w, pollEvery)
	case StatusExpired:
		return false, s.failForSure(ctx, w, failNotReady)
	default:
		return false, s.failForSure(ctx, w, CodePhoto)
	}

	if !w.onPage {
		// Asked for before, and not done as far as anybody knows; the post is gone since.
		return false, s.fail(ctx, w, failNotPublished)
	}
	before, asked := w.row.PublishAskedAt, s.now()
	var n int64
	err = s.write(ctx, w, func(ctx context.Context, q *sqlc.Queries) error {
		var err error
		n, err = q.AskCrosspostPublish(ctx, sqlc.AskCrosspostPublishParams{ID: w.row.ID, AskedAt: asked, Before: before})
		return err
	})
	if err != nil || n == 0 { // 0: another job is at it
		return false, err
	}
	w.row.PublishAskedAt = &asked
	id, err := on.pub.Publish(ctx, on.account, *w.row.ContainerID)
	if err == nil {
		return true, s.published(ctx, w, &id)
	}
	// A clear no to the first request means that nothing was published. To a later one it may
	// mean that the first did it after all, so then it proves nothing.
	if before == nil && (errors.Is(err, vendorapi.ErrRefused) || errors.Is(err, vendorapi.ErrReconnect)) {
		if err := s.write(ctx, w, func(ctx context.Context, q *sqlc.Queries) error { return q.UnaskCrosspostPublish(ctx, w.row.ID) }); err != nil {
			return false, err
		}
		w.row.PublishAskedAt = nil
	}
	return false, s.settle(ctx, w, on, err)
}

// settle is what follows from a failure: the cross-post goes on later or fails, or, when the
// failure is our own, River tries again.
func (s *Service) settle(ctx context.Context, w *sending, on access, err error) error {
	if errors.Is(err, vendorapi.ErrReconnect) {
		err = s.over(ctx, on)
	}
	var (
		permanent *vendorapi.PermanentError
		later     *vendorapi.RetryAfterError
	)
	switch {
	case errors.Is(err, ErrOff), errors.Is(err, ErrNotConnected), errors.Is(err, ErrNeedsReauth):
		return s.fail(ctx, w, failNotConnected)
	case errors.As(err, &later):
		return s.poll(ctx, w, later.After)
	case errors.As(err, &permanent):
		logVendor(ctx, "instagram refused a post", w.row.TenantID, err, "crosspost_id", w.row.ID)
		switch permanent.Code {
		case CodeNoPermission, CodeRestricted, CodeCaption, CodePhoto:
			return s.fail(ctx, w, permanent.Code)
		}
		return s.fail(ctx, w, failRefused)
	}
	return wrap("publish", err)
}

// poll goes on after wait, maxPolls times in a row: until then the platform had its chance.
func (s *Service) poll(ctx context.Context, w *sending, wait time.Duration) error {
	var n int32
	err := s.write(ctx, w, func(ctx context.Context, q *sqlc.Queries) error {
		var err error
		n, err = q.CountCrosspostPoll(ctx, w.row.ID)
		return err
	})
	switch {
	case err != nil:
		return err
	case n >= maxPolls:
		return s.fail(ctx, w, failNotReady)
	}
	return river.JobSnooze(wait)
}

// fail ends the cross-post with code, or with failCheck when publishing was asked for: then the
// container stays, so that a next try asks about it instead of making another post.
func (s *Service) fail(ctx context.Context, w *sending, code string) error {
	if w.row.PublishAskedAt == nil {
		return s.failForSure(ctx, w, code)
	}
	return s.store(ctx, w, failCheck, true)
}

// failForSure is fail when it is certain that nothing was published.
func (s *Service) failForSure(ctx context.Context, w *sending, code string) error {
	return s.store(ctx, w, code, false)
}

func (s *Service) store(ctx context.Context, w *sending, code string, keep bool) error {
	slog.InfoContext(ctx, "crosspost failed", "tenant_id", w.row.TenantID, "crosspost_id", w.row.ID, "code", code)
	return s.write(ctx, w, func(ctx context.Context, q *sqlc.Queries) error {
		return q.FailCrosspost(ctx, sqlc.FailCrosspostParams{ID: w.row.ID, ErrorCode: code, KeepContainer: keep})
	})
}

func (s *Service) published(ctx context.Context, w *sending, mediaID *string) error {
	return s.write(ctx, w, func(ctx context.Context, q *sqlc.Queries) error {
		return q.MarkCrosspostPublished(ctx, sqlc.MarkCrosspostPublishedParams{ID: w.row.ID, IgMediaID: mediaID})
	})
}

// link asks for a published post's address. It is a courtesy: the post is there without it.
func (s *Service) link(ctx context.Context, w *sending) error {
	if w.row.IgMediaID == nil || w.row.Permalink != nil {
		return nil
	}
	on, err := s.open(ctx, w.conn, w.pub)
	if err == nil && on.account.UserID != w.row.ExternalID {
		return nil
	}
	var link string
	if err == nil {
		link, err = on.pub.Permalink(ctx, on.account, *w.row.IgMediaID)
	}
	var later *vendorapi.RetryAfterError
	switch {
	case err == nil:
		return s.write(ctx, w, func(ctx context.Context, q *sqlc.Queries) error {
			return q.SetCrosspostPermalink(ctx, sqlc.SetCrosspostPermalinkParams{ID: w.row.ID, Permalink: link})
		})
	case errors.As(err, &later) && s.now().Before(w.row.RequestedAt.Add(linkLimit)):
		return river.JobSnooze(later.After)
	case vendorCode(err) != "":
		logVendor(ctx, "no address for an instagram post", w.row.TenantID, err, "crosspost_id", w.row.ID)
		return nil
	case errors.Is(err, ErrOff), errors.Is(err, ErrNotConnected), errors.Is(err, ErrNeedsReauth):
		return nil
	}
	return wrap("permalink", err)
}

// giveUp ends a cross-post whose job will not run again, so that the console does not wait for
// it for ever.
func (s *Service) giveUp(ctx context.Context, a PublishArgs) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	w, err := s.load(ctx, a)
	if err != nil || w == nil {
		return wrap("give up", err)
	}
	return s.fail(ctx, w, failRefused) // changes nothing of one that ended
}

// write stores a step. It does not hang on the job's own time: what the platform did is known only
// here.
func (s *Service) write(ctx context.Context, w *sending, fn func(context.Context, *sqlc.Queries) error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	return wrap("store", s.db.WithTenant(ctx, rls.System(w.row.TenantID), func(q *sqlc.Queries) error { return fn(ctx, q) }))
}

// PublishArgs sends a cross-post.
type PublishArgs struct {
	TenantID    uuid.UUID `json:"tenant_id"`
	CrosspostID uuid.UUID `json:"crosspost_id"`
}
