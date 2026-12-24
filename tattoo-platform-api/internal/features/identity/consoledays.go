package identity

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/requestid"
	"tt-platform-api/internal/platform/rls"
)

// consoleDaysKept is how long console_days keeps a day. It says when a named person worked, so
// it outlives the pilot's questions by little.
const consoleDaysKept = 180

// consoleDays remembers the last day written for each person at each studio, so that a day
// costs one write and not one per request. Another process, or a restart, writes it again,
// which the table ignores. It holds one entry per member of staff.
type consoleDays struct {
	mu   sync.Mutex
	last map[consoleKey]consoleDay
}

type consoleKey struct{ tenant, user uuid.UUID }

type consoleDay struct {
	day time.Time
	loc *time.Location
}

func (c *consoleDays) written(k consoleKey, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.last[k]
	return ok && dateIn(d.loc, now).Equal(d.day)
}

func (c *consoleDays) remember(k consoleKey, d consoleDay) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last = map[consoleKey]consoleDay{}
	}
	c.last[k] = d
}

// dateIn is the calendar day at t in loc, as a date at midnight UTC (a Postgres date).
func dateIn(loc *time.Location, t time.Time) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// RecordConsoleDay notes that p used the console today, in the studio's calendar, for the
// pilot's numbers. A guest artist's use is not the studio's and is not noted. A failure is
// logged and nothing else: it must not cost anybody their request.
func (s *Service) RecordConsoleDay(ctx context.Context, p tenancy.Principal) {
	switch p.Role {
	case "owner", "artist", "assistant":
	default:
		return
	}
	k, now := consoleKey{p.TenantID, p.UserID}, s.now()
	if s.days.written(k, now) {
		return
	}
	var d consoleDay
	err := s.db.WithTenant(ctx, rls.System(p.TenantID), func(q *sqlc.Queries) error {
		zone, err := q.GetTenantTimeZone(ctx, p.TenantID)
		if err != nil {
			return err
		}
		if d.loc, err = time.LoadLocation(zone); err != nil {
			return err
		}
		d.day = dateIn(d.loc, now)
		return q.InsertConsoleDay(ctx, sqlc.InsertConsoleDayParams{TenantID: p.TenantID, UserID: p.UserID, Day: d.day})
	})
	if err != nil {
		slog.WarnContext(ctx, "console day not recorded", "request_id", requestid.From(ctx), "tenant_id", p.TenantID, "err", err)
		return
	}
	s.days.remember(k, d)
}

// purgeConsoleDays deletes every studio's days older than consoleDaysKept, each in its own scope.
func (s *Service) purgeConsoleDays(ctx context.Context) (int64, error) {
	var ids []uuid.UUID
	if err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		ids, err = q.ListTenantIDs(ctx)
		return err
	}); err != nil {
		return 0, err
	}
	before := dateIn(time.UTC, s.now()).AddDate(0, 0, -consoleDaysKept)
	var total int64
	for _, id := range ids {
		if err := s.db.WithTenant(ctx, rls.System(id), func(q *sqlc.Queries) error {
			n, err := q.PurgeConsoleDays(ctx, before)
			total += n
			return err
		}); err != nil {
			return total, err
		}
	}
	return total, nil
}
