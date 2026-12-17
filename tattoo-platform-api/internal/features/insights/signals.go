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
		style, err := q.GetStyle(ctx, styleID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && style.ArchivedAt != nil) {
			return nil
		}
		if err != nil {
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

// logDropped is for failures a beacon cannot report: the handler still answers 204.
func logDropped(ctx context.Context, op string, err error) {
	slog.WarnContext(ctx, "insights: signal dropped", "op", op, "error", err)
}
