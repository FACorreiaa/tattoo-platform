package insights

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

const (
	kindLinkOpen  = "link_open"
	kindStyleView = "style_view"
	kindPostView  = "post_view"
	kindIntake    = "intake"
)

// The public pages whose openings are counted by day (studio_visit_daily). They are no
// client's signals.
const (
	visitStudioPage  = "studio_page"
	visitIntakeOpen  = "intake_open"
	visitBookingOpen = "booking_open"
)

// signalsPerMinute is how many signals one caller bucket may send a minute. Over it, a
// signal is dropped.
const signalsPerMinute = 120

// recordLinkOpen records the client's link_open for the studio's day at t: one a day,
// the unique index ignores a repeat. Both the grant and a follow of the link call it, in
// their own transaction.
func recordLinkOpen(ctx context.Context, q *sqlc.Queries, st studio, clientID uuid.UUID, t time.Time) error {
	_, err := q.InsertSignal(ctx, sqlc.InsertSignalParams{
		TenantID: st.ID, ClientID: clientID, Kind: kindLinkOpen, Day: st.today(t),
	})
	return err
}

// RecordLinkOpen records today's link_open when the visitor's consent is granted, and
// does nothing otherwise.
func (s *Service) RecordLinkOpen(ctx context.Context, v Visitor) error {
	var zone string
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		zone, err = q.GetTenantTimeZone(ctx, v.StudioID)
		return err
	})
	if err != nil {
		return wrap("link open", err)
	}
	st := studio{ID: v.StudioID, Loc: loadZone(zone)}
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		c, err := consentOf(ctx, q, v.ClientID)
		if err != nil || c != consentGranted {
			return err
		}
		return recordLinkOpen(ctx, q, st, v.ClientID, s.now())
	})
	return wrap("link open", err)
}

// RecordIntake records today's intake signal of a client of the studio: one a day. The
// caller has checked the client's consent.
func (s *Service) RecordIntake(ctx context.Context, studioID, clientID uuid.UUID) error {
	var zone string
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		zone, err = q.GetTenantTimeZone(ctx, studioID)
		return err
	})
	if err != nil {
		return wrap("intake signal", err)
	}
	st := studio{ID: studioID, Loc: loadZone(zone)}
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		_, err := q.InsertSignal(ctx, sqlc.InsertSignalParams{
			TenantID: st.ID, ClientID: clientID, Kind: kindIntake, Day: st.today(s.now()),
		})
		return err
	})
	return wrap("intake signal", err)
}

// RecordStyleView records that someone viewed a style of the studio named by slug. It
// returns no error for anything that is the caller's doing: an unknown studio, an unknown
// or archived style, a caller over the limit are dropped. A visitor with a live link of
// this studio and a granted consent is a client signal; anyone else is a counter.
// bucket is the caller's rate-limit key.
func (s *Service) RecordStyleView(ctx context.Context, slug, cookie, bucket string, styleID uuid.UUID) error {
	if !s.limiter.Allow(bucket) {
		return nil
	}
	st, err := s.publicStudio(ctx, slug)
	if errors.Is(err, ErrStudioNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	v, known, err := s.visitor(ctx, st, cookie)
	if err != nil {
		return err
	}
	day := st.today(s.now())
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		// Only an active post-group value counts: a Tipo value, an archived one and a
		// value of an archived group are dropped.
		if _, err := q.GetActivePostStyle(ctx, styleID); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if known {
			c, err := consentOf(ctx, q, v.ClientID)
			if err != nil {
				return err
			}
			if c == consentGranted {
				_, err := q.InsertSignal(ctx, sqlc.InsertSignalParams{
					TenantID: st.ID, ClientID: v.ClientID, Kind: kindStyleView, StyleID: &styleID, Day: day,
				})
				return err
			}
		}
		return q.IncrementStyleView(ctx, sqlc.IncrementStyleViewParams{TenantID: st.ID, StyleID: styleID, Day: day})
	})
	return wrap("style view", err)
}

// RecordPostView records that someone viewed a published post of the studio named by slug,
// which is also a view of each active style the post is tagged with. As RecordStyleView, it
// returns no error for anything that is the caller's doing: an unknown studio, a post that
// is unknown, another studio's, a draft or unpublished, a caller over the limit are dropped.
// It spends one of the same allowance as a style view, whatever the number of tags, before
// anything is read or written. A visitor with a live link of this studio and a granted
// consent gets a post_view signal and a style_view signal per tag, each once a day; anyone
// else moves the post's counter and the tags' counters.
func (s *Service) RecordPostView(ctx context.Context, slug, cookie, bucket string, postID uuid.UUID) error {
	if !s.limiter.Allow(bucket) {
		return nil
	}
	st, err := s.publicStudio(ctx, slug)
	if errors.Is(err, ErrStudioNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	v, known, err := s.visitor(ctx, st, cookie)
	if err != nil {
		return err
	}
	day := st.today(s.now())
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		if _, err := q.GetPublishedPost(ctx, postID); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		tags, err := q.ListPostStyles(ctx, []uuid.UUID{postID})
		if err != nil {
			return err
		}
		if known {
			c, err := consentOf(ctx, q, v.ClientID)
			if err != nil {
				return err
			}
			if c == consentGranted {
				if _, err := q.InsertSignal(ctx, sqlc.InsertSignalParams{
					TenantID: st.ID, ClientID: v.ClientID, Kind: kindPostView, SubjectID: &postID, Day: day,
				}); err != nil {
					return err
				}
				for _, t := range tags {
					if _, err := q.InsertSignal(ctx, sqlc.InsertSignalParams{
						TenantID: st.ID, ClientID: v.ClientID, Kind: kindStyleView, StyleID: &t.StyleID, Day: day,
					}); err != nil {
						return err
					}
				}
				return nil
			}
		}
		if err := q.IncrementPostView(ctx, sqlc.IncrementPostViewParams{TenantID: st.ID, PostID: postID, Day: day}); err != nil {
			return err
		}
		for _, t := range tags {
			if err := q.IncrementStyleView(ctx, sqlc.IncrementStyleViewParams{TenantID: st.ID, StyleID: t.StyleID, Day: day}); err != nil {
				return err
			}
		}
		return nil
	})
	return wrap("post view", err)
}

// RecordVisit records that somebody opened one of the studio's public pages: a counter for
// the studio's day, whoever they are. It spends one of the same allowance as a view. As
// RecordStyleView, it returns no error for an unknown studio or a caller over the limit.
func (s *Service) RecordVisit(ctx context.Context, slug, bucket, kind string) error {
	if !s.limiter.Allow(bucket) {
		return nil
	}
	st, err := s.publicStudio(ctx, slug)
	if errors.Is(err, ErrStudioNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		return q.IncrementStudioVisit(ctx, sqlc.IncrementStudioVisitParams{TenantID: st.ID, Kind: kind, Day: st.today(s.now())})
	})
	return wrap("visit", err)
}

// logDropped is for failures a beacon cannot report: the handler still answers 204.
func logDropped(ctx context.Context, op string, err error) {
	slog.WarnContext(ctx, "insights: signal dropped", "op", op, "error", err)
}
