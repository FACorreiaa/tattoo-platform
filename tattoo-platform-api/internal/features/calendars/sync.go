package calendars

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/vendorapi"
)

// newCalendarEvery is how long after the app made a calendar in an account it may make another
// there (ruling R66), so that one that keeps vanishing does not fill the account.
const newCalendarEvery = 24 * time.Hour

var _ agenda.CalendarSync = (*Service)(nil)

// EnqueueIn implements agenda.CalendarSync. Whether the artist has connected anything is for the
// job to find out: a guest who changes their session cannot see the connections.
func (s *Service) EnqueueIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID, appointmentID uuid.UUID) error {
	cal, err := s.calendarOf(ctx, q, tenantID)
	if err != nil || cal == nil {
		return err
	}
	return enq.Enqueue(ctx, SyncEventArgs{TenantID: tenantID, AppointmentID: appointmentID}, nil)
}

// syncEvent makes the calendars a session concerns match it: its artist's, and any its event is
// still in after a change of artist. One that fails does not stop the others.
func (s *Service) syncEvent(ctx context.Context, a SyncEventArgs) []error {
	var connections []uuid.UUID
	err := s.db.WithTenant(ctx, rls.System(a.TenantID), func(q *sqlc.Queries) error {
		var err error
		connections, err = q.ListCalendarsOfAppointment(ctx, a.AppointmentID)
		return err
	})
	if err != nil {
		return []error{wrap("calendars of a session", err)}
	}
	errs := make([]error, len(connections))
	for i, id := range connections {
		errs[i] = wrap("sync event", s.withToken(ctx, a.TenantID, id, func(on access) error {
			return s.syncIn(ctx, on, a.AppointmentID)
		}))
	}
	return errs
}

// eventWrite is what one calendar needs so that it matches a session.
type eventWrite struct {
	calendar string // the app's; "" when there is none, and so no event to delete either
	event    Event
	revision int32 // of the session that event was made from
	remove   bool
}

// syncIn writes a session's event to on's calendar, or deletes it (ruling R56).
//
// The row of calendar_events is what makes this safe to interrupt and to run beside another job
// for the same session. It is there, with revision 0, before the vendor is asked: so a write
// whose answer never came is written again, and an event that may exist is deleted. The real
// revision comes after, and only over that 0. When another job has put something else there,
// nobody knows whose call the vendor took last, and so the event is written once more.
func (s *Service) syncIn(ctx context.Context, on access, appointmentID uuid.UUID) error {
	if !on.tok.CanWrite() {
		return nil
	}
	key := sqlc.ClaimCalendarEventParams{TenantID: on.conn.TenantID, AppointmentID: appointmentID, ConnectionID: on.conn.ID}
	var todo *eventWrite
	err := s.db.WithTenant(ctx, rls.System(on.conn.TenantID), func(q *sqlc.Queries) error {
		c, err := current(ctx, q, on)
		if err != nil {
			return err
		}
		if todo, err = plan(ctx, q, &c, appointmentID); err != nil || todo == nil {
			return err
		}
		return q.ClaimCalendarEvent(ctx, key)
	})
	if err != nil || todo == nil {
		return err
	}

	switch {
	case !todo.remove:
		err = on.cal.PutEvent(ctx, on.tok, todo.calendar, todo.event)
	case todo.calendar != "":
		err = on.cal.DeleteEvent(ctx, on.tok, todo.calendar, todo.event.ID)
	}
	if errors.Is(err, ErrCalendarGone) {
		return s.calendarGone(ctx, on, todo.calendar)
	}
	if err != nil {
		return err
	}

	settled := true
	err = s.db.WithTenant(ctx, rls.System(on.conn.TenantID), func(q *sqlc.Queries) error {
		if _, err := current(ctx, q, on); err != nil {
			return err
		}
		var (
			n   int64
			err error
		)
		if todo.remove {
			n, err = q.DeleteCalendarEvent(ctx, sqlc.DeleteCalendarEventParams{AppointmentID: appointmentID, ConnectionID: on.conn.ID})
		} else {
			n, err = q.SettleCalendarEvent(ctx, sqlc.SettleCalendarEventParams{
				AppointmentID: appointmentID, ConnectionID: on.conn.ID, Revision: todo.revision,
			})
		}
		if err != nil {
			return err
		}
		if settled = n == 1; settled {
			return nil
		}
		return q.ClaimCalendarEvent(ctx, key)
	})
	if err == nil && !settled {
		return errChanged
	}
	return err
}

// plan is what the calendar of connection c needs for a session, nil for nothing: it matches,
// there is no calendar to write to yet, or there is no such session.
func plan(ctx context.Context, q *sqlc.Queries, c *sqlc.CalendarConnection, appointmentID uuid.UUID) (*eventWrite, error) {
	row, err := q.GetAppointmentView(ctx, appointmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	written, err := q.GetCalendarEvent(ctx, sqlc.GetCalendarEventParams{AppointmentID: appointmentID, ConnectionID: c.ID})
	known := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	a := &row.Appointment
	out := &eventWrite{event: Event{ID: eventID(a.ID)}, revision: a.Revision, remove: !belongs(a, c)}
	if c.AppCalendarID != nil {
		out.calendar = *c.AppCalendarID
	}
	switch {
	case out.remove && !known, !out.remove && (out.calendar == "" || known && written.SyncedRevision == a.Revision):
		return nil, nil
	case out.remove:
		return out, nil
	}
	if out.event.TimeZone, err = q.GetTenantTimeZone(ctx, a.TenantID); err != nil {
		return nil, err
	}
	out.event.Title, out.event.Start, out.event.End = title(&row), a.StartsAt, a.EndsAt
	return out, nil
}

// belongs says that a session is in the calendar of connection c: it is its artist's, and is
// confirmed or over. A request is not.
func belongs(a *sqlc.Appointment, c *sqlc.CalendarConnection) bool {
	return a.ArtistUserID == c.UserID && slices.Contains([]string{"confirmed", "completed", "no_show"}, a.Status)
}

// title is all an event says about a session: the service, and the client's first name when they
// gave something that looks like one. It is on a server that is not ours.
func title(row *sqlc.GetAppointmentViewRow) string {
	name := row.Appointment.Name
	if name == nil {
		name = row.ClientName
	}
	if name != nil {
		if first := contact.FirstName(*name); first != "" {
			return row.Appointment.ServiceName + " · " + first
		}
	}
	return row.Appointment.ServiceName
}

// eventID is the id of a session's event, the same in every calendar and at every try.
func eventID(id uuid.UUID) string { return hex.EncodeToString(id[:]) }

// calendarGone forgets the app's calendar after a write found it gone, and queues the job that
// makes another. When the connection has another by now, a sync or a catch-up is on its way.
func (s *Service) calendarGone(ctx context.Context, on access, used string) error {
	return s.db.WithTenantJobs(ctx, rls.System(on.conn.TenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		if _, err := current(ctx, q, on); err != nil {
			return err
		}
		n, err := q.ClearAppCalendar(ctx, sqlc.ClearAppCalendarParams{ID: on.conn.ID, Used: used})
		if err != nil {
			return err
		}
		if n == 0 {
			return errChanged
		}
		return enq.Enqueue(ctx, CatchUpArgs{TenantID: on.conn.TenantID, ConnectionID: on.conn.ID}, nil)
	})
}

// catchUp makes the app's calendar if the connection has none, and queues every session that
// belongs in it or has an event in it, whatever was written before.
func (s *Service) catchUp(ctx context.Context, a CatchUpArgs) error {
	return wrap("catch up", s.withToken(ctx, a.TenantID, a.ConnectionID, func(on access) error {
		if !on.tok.CanWrite() {
			return nil
		}
		var made *string
		if on.conn.AppCalendarID == nil {
			id, err := s.makeCalendar(ctx, on)
			if err != nil {
				return err
			}
			made = &id
		}
		return s.db.WithTenantJobs(ctx, rls.System(a.TenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
			c, err := current(ctx, q, on)
			if err != nil {
				return err
			}
			switch {
			case c.AppCalendarID != nil: // another job was first, and the one made here stays empty
			case made == nil:
				return errChanged // gone since the connection was read
			default:
				if err := q.SaveAppCalendar(ctx, sqlc.SaveAppCalendarParams{ID: c.ID, AppCalendarID: *made, CreatedAt: s.now()}); err != nil {
					return err
				}
			}
			if err := q.ForgetCalendarEvents(ctx, c.ID); err != nil {
				return err
			}
			sessions, err := q.ListAppointmentsToSync(ctx, sqlc.ListAppointmentsToSyncParams{
				ArtistUserID: c.UserID, Now: s.now(), ConnectionID: c.ID,
			})
			if err != nil {
				return err
			}
			for _, id := range sessions {
				if err := enq.Enqueue(ctx, SyncEventArgs{TenantID: a.TenantID, AppointmentID: id}, nil); err != nil {
					return err
				}
			}
			return nil
		})
	}))
}

// makeCalendar makes the app's calendar in on's account, under the studio's name.
func (s *Service) makeCalendar(ctx context.Context, on access) (string, error) {
	if at := on.conn.AppCalendarCreatedAt; at != nil && s.now().Sub(*at) < newCalendarEvery {
		return "", &vendorapi.PermanentError{Code: "calendar_made_today"}
	}
	var studio sqlc.GetTenantGuestSettingsRow
	err := s.db.WithTenant(ctx, rls.System(on.conn.TenantID), func(q *sqlc.Queries) error {
		var err error
		studio, err = q.GetTenantGuestSettings(ctx, on.conn.TenantID)
		return err
	})
	if err != nil {
		return "", err
	}
	return on.cal.CreateCalendar(ctx, on.tok, studio.Name, studio.TimeZone)
}

// learnAccount finds out whose account a connection is when its sign-in could not, because the
// list failed. Until then nothing of it is chosen, and so nothing is read.
func (s *Service) learnAccount(ctx context.Context, a CatchUpArgs) error {
	return wrap("learn account", s.withToken(ctx, a.TenantID, a.ConnectionID, func(on access) error {
		if on.conn.AccountLabel != nil || !canList(on.tok) {
			return nil
		}
		list, err := on.cal.ListCalendars(ctx, on.tok)
		if err != nil {
			return err
		}
		account := accountOf(list)
		if account == nil {
			return nil
		}
		return s.db.WithTenantJobs(ctx, rls.System(a.TenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
			c, err := current(ctx, q, on)
			if err != nil || c.AccountLabel != nil {
				return err
			}
			busy := firstChoice(c.BusyCalendarIds, list, *account)
			if err := q.SetCalendarAccount(ctx, sqlc.SetCalendarAccountParams{
				ID: c.ID, AccountLabel: *account, BusyCalendarIds: busy, UnreadableCalendarIds: keep(c.UnreadableCalendarIds, busy),
			}); err != nil {
				return err
			}
			return enq.Enqueue(ctx, ReadBusyArgs{TenantID: a.TenantID, ConnectionID: c.ID}, nil)
		})
	}))
}
