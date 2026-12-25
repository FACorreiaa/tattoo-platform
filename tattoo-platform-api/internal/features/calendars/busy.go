package calendars

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/platform/rls"
)

// readBusy replaces the blocks of a connection with the times its chosen calendars are busy, for
// as long ahead as the studio takes bookings (ruling R65). Whatever fails leaves them as they
// were: hours that may be free for an hour too long are better than a client in a taken one.
func (s *Service) readBusy(ctx context.Context, a ReadBusyArgs) error {
	return wrap("read busy times", s.withToken(ctx, a.TenantID, a.ConnectionID, func(on access) error {
		return s.readBusyWith(ctx, on)
	}))
}

func (s *Service) readBusyWith(ctx context.Context, on access) error {
	// The sessions are taken already. Read back, they would block a move by an hour, too.
	asked := slices.DeleteFunc(slices.Clone(on.conn.BusyCalendarIds), func(id string) bool { return isOwn(on.conn, id) })
	if !on.tok.CanReadBusy() || len(asked) == 0 {
		return s.storeRead(ctx, on, func(q *sqlc.Queries, c *sqlc.CalendarConnection) error {
			return forgetReading(ctx, q, c.ID)
		})
	}
	var from, to time.Time
	err := s.db.WithTenant(ctx, rls.System(on.conn.TenantID), func(q *sqlc.Queries) error {
		var err error
		from, to, err = agenda.BookingDays(ctx, q, on.conn.TenantID, s.now())
		return err
	})
	if err != nil {
		return err
	}
	busy, failed, err := on.cal.FreeBusy(ctx, on.tok, asked, from, to)
	if err != nil {
		return err
	}
	return s.storeRead(ctx, on, func(q *sqlc.Queries, c *sqlc.CalendarConnection) error {
		read := sqlc.SetCalendarReadParams{ID: c.ID, LastReadAt: c.LastReadAt, UnreadableCalendarIds: orEmpty(failed)}
		if len(failed) < len(asked) {
			now := s.now()
			read.LastReadAt = &now
			if err := replaceBlocks(ctx, q, c, within(busy, from, to)); err != nil {
				return err
			}
		}
		return q.SetCalendarRead(ctx, read)
	})
}

// forgetReading takes away what a connection's last reading said, when nothing is read any more:
// the blocks, when it was and what could not be read (ruling R77).
func forgetReading(ctx context.Context, q *sqlc.Queries, connectionID uuid.UUID) error {
	if err := q.DeleteCalendarBlocks(ctx, connectionID); err != nil {
		return err
	}
	return q.SetCalendarRead(ctx, sqlc.SetCalendarReadParams{ID: connectionID, UnreadableCalendarIds: []string{}})
}

// forgetReadings empties what was read through every connection of a studio that has no calendar
// any more: nothing would replace it, and it would close public hours for as long as they were read
// ahead (ruling R91). Where there is nothing to empty it writes nothing.
func forgetReadings(ctx context.Context, q *sqlc.Queries) error {
	read, err := q.ListReadCalendarConnections(ctx)
	if err != nil {
		return err
	}
	for _, id := range read {
		if err := forgetReading(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

// storeRead runs fn in a transaction, with the connection as it is now, if it still has the
// token and the choice of calendars it had when on was opened.
func (s *Service) storeRead(ctx context.Context, on access, fn func(*sqlc.Queries, *sqlc.CalendarConnection) error) error {
	return s.db.WithTenant(ctx, rls.System(on.conn.TenantID), func(q *sqlc.Queries) error {
		c, err := current(ctx, q, on)
		if err != nil {
			return err
		}
		if !slices.Equal(c.BusyCalendarIds, on.conn.BusyCalendarIds) {
			return errChanged
		}
		return fn(q, &c)
	})
}

// within is the part of busy between from and to, sorted, without the spans of no length.
func within(busy []Busy, from, to time.Time) []Busy {
	out := make([]Busy, 0, len(busy))
	for _, b := range busy {
		if b.Start.Before(from) {
			b.Start = from
		}
		if b.End.After(to) {
			b.End = to
		}
		if b.Start.Before(b.End) {
			out = append(out, b)
		}
	}
	slices.SortFunc(out, func(a, b Busy) int { return cmp.Or(a.Start.Compare(b.Start), a.End.Compare(b.End)) })
	return out
}

// replaceBlocks makes busy the blocks of connection c. Most readings find what the last one did,
// and then nothing is written.
func replaceBlocks(ctx context.Context, q *sqlc.Queries, c *sqlc.CalendarConnection, busy []Busy) error {
	before, err := q.ListCalendarBlocks(ctx, c.ID)
	if err != nil {
		return err
	}
	if slices.EqualFunc(before, busy, func(a sqlc.ListCalendarBlocksRow, b Busy) bool {
		return a.StartsAt.Equal(b.Start) && a.EndsAt.Equal(b.End)
	}) {
		return nil
	}
	if err := q.DeleteCalendarBlocks(ctx, c.ID); err != nil {
		return err
	}
	blocks := sqlc.CreateCalendarBlocksParams{TenantID: c.TenantID, ArtistUserID: c.UserID, ConnectionID: c.ID}
	for _, b := range busy {
		blocks.StartsAt, blocks.EndsAt = append(blocks.StartsAt, b.Start), append(blocks.EndsAt, b.End)
	}
	return q.CreateCalendarBlocks(ctx, blocks)
}
