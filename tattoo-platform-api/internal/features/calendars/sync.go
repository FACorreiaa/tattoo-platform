package calendars

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/vendorapi"
)

// newCalendarEvery is how long after the app made a calendar in an account it may make another
// there (ruling R66), so that one that keeps vanishing does not fill the account.
const newCalendarEvery = 24 * time.Hour

// askAgainAfter is how long after the app asked for a calendar it may ask again, when nobody
// knows whether the first was made (ruling R81).
const askAgainAfter = time.Hour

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

// RemoveIn queues taking the events of some sessions out of their calendars, in the caller's
// transaction, which holds the sessions' rows and is about to delete them. It returns how many of
// the sessions may keep an event, in a calendar that the app cannot write to any more.
func (s *Service) RemoveIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID uuid.UUID, appointmentIDs []uuid.UUID) (left int, err error) {
	events, err := q.ListCalendarEventsOf(ctx, appointmentIDs)
	if err != nil || len(events) == 0 {
		return 0, err
	}
	cal, err := s.calendarOf(ctx, q, tenantID)
	if err != nil {
		return 0, err
	}
	stay := map[uuid.UUID]bool{}
	for _, e := range events {
		if cal == nil || e.Status != statusActive || !(Token{Scopes: e.Scopes}).CanWrite() {
			stay[e.AppointmentID] = true
			continue
		}
		if err := enq.Enqueue(ctx, RemoveEventArgs{TenantID: tenantID, ConnectionID: e.ConnectionID, AppointmentID: e.AppointmentID}, nil); err != nil {
			return 0, err
		}
	}
	return len(stay), nil
}

// removeEvent deletes the event of a session that is gone. One that is not there is done.
func (s *Service) removeEvent(ctx context.Context, a RemoveEventArgs) error {
	return wrap("remove event", s.withToken(ctx, a.TenantID, a.ConnectionID, func(on access) error {
		calendar := appCalendar(&on.conn)
		switch {
		case calendar == "":
			return nil
		case !on.tok.CanWrite():
			return ErrNeedsReauth // the event stays, as with a broken connection
		}
		return on.cal.DeleteEvent(ctx, on.tok, calendar, eventID(a.AppointmentID))
	}))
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
// revision comes after, if all is still as it was before the call (settle).
func (s *Service) syncIn(ctx context.Context, on access, appointmentID uuid.UUID) error {
	if !on.tok.CanWrite() {
		return nil
	}
	var todo *eventWrite
	err := s.db.WithTenant(ctx, rls.System(on.conn.TenantID), func(q *sqlc.Queries) error {
		c, err := current(ctx, q, on)
		if err != nil {
			return err
		}
		if todo, err = plan(ctx, q, &c, appointmentID); err != nil || todo == nil {
			return err
		}
		return claim(ctx, q, &c, appointmentID)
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
	switch {
	case errors.Is(err, ErrCalendarGone):
		return s.calendarGone(ctx, on, todo.calendar)
	case err == nil:
		return s.settle(ctx, on.conn, appointmentID, todo)
	case !todo.remove && !didNothing(err):
		// The event may be there. If another job took it out meanwhile, its row went too.
		if noteErr := s.noteEvent(ctx, on.conn, appointmentID, todo.calendar); noteErr != nil {
			return noteErr
		}
	}
	return err
}

// claim says that nobody knows what c's calendar has of a session.
func claim(ctx context.Context, q *sqlc.Queries, c *sqlc.CalendarConnection, appointmentID uuid.UUID) error {
	return q.ClaimCalendarEvent(ctx, sqlc.ClaimCalendarEventParams{
		TenantID: c.TenantID, AppointmentID: appointmentID, ConnectionID: c.ID,
	})
}

// settle notes what was done, over the 0 of the claim. When the session has changed since, the
// app has another calendar, or another job has put something else there, nobody knows whose call
// the vendor took last: then it stays, or goes back to, 0 and the job runs again.
//
// What counts is the calendar, not the token: one renewed during the call is the same account's,
// and another account has another calendar.
//
// A session that was erased meanwhile took its row with it, so nothing would know of the event
// that was just written. It is taken out again. The session is locked, so that an erase is either
// done before this looks or finds the row.
func (s *Service) settle(ctx context.Context, conn sqlc.CalendarConnection, appointmentID uuid.UUID, done *eventWrite) error {
	var settled bool
	err := s.db.WithTenantJobs(ctx, rls.System(conn.TenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		c, err := q.GetCalendarConnectionForUpdate(ctx, conn.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotConnected
		}
		if err != nil {
			return err
		}
		a, err := q.LockAppointment(ctx, appointmentID)
		if errors.Is(err, pgx.ErrNoRows) {
			settled = true // the row went with the session
			if done.remove {
				return nil
			}
			return enq.Enqueue(ctx, RemoveEventArgs{TenantID: conn.TenantID, ConnectionID: conn.ID, AppointmentID: appointmentID}, nil)
		}
		if err != nil {
			return err
		}
		if appCalendar(&c) == done.calendar && a.Revision == done.revision && belongs(&a, &c) != done.remove {
			var n int64
			if done.remove {
				n, err = q.DeleteCalendarEvent(ctx, sqlc.DeleteCalendarEventParams{AppointmentID: appointmentID, ConnectionID: c.ID})
			} else {
				n, err = q.SettleCalendarEvent(ctx, sqlc.SettleCalendarEventParams{
					AppointmentID: appointmentID, ConnectionID: c.ID, Revision: done.revision,
				})
			}
			if settled = n == 1; err != nil || settled {
				return err
			}
		}
		return claim(ctx, q, &c, appointmentID)
	})
	if err == nil && !settled {
		return errChanged
	}
	return err
}

// noteEvent makes sure that a session has a row for an event that may be in calendar, so that a
// later removal knows of it. A calendar that is no longer the connection's needs none. When the
// session was erased meanwhile there is no later removal, so it is queued here, as settle does.
func (s *Service) noteEvent(ctx context.Context, conn sqlc.CalendarConnection, appointmentID uuid.UUID, calendar string) error {
	return s.db.WithTenantJobs(ctx, rls.System(conn.TenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		c, err := q.GetCalendarConnectionForUpdate(ctx, conn.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || appCalendar(&c) != calendar {
			return err
		}
		if _, err := q.LockAppointment(ctx, appointmentID); errors.Is(err, pgx.ErrNoRows) {
			return enq.Enqueue(ctx, RemoveEventArgs{TenantID: conn.TenantID, ConnectionID: conn.ID, AppointmentID: appointmentID}, nil)
		} else if err != nil {
			return err
		}
		return claim(ctx, q, &c, appointmentID)
	})
}

// didNothing says that err is the vendor's clear answer that it did not do what was asked.
func didNothing(err error) bool {
	return errors.Is(err, vendorapi.ErrRefused) || errors.Is(err, vendorapi.ErrReconnect) || errors.Is(err, ErrTokenExpired)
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
	out := &eventWrite{calendar: appCalendar(c), event: Event{ID: eventID(a.ID)}, revision: a.Revision, remove: !belongs(a, c)}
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
// belongs in it or has an event in it, whatever was written before. The two are apart, so that a
// calendar that was made is stored whatever becomes of the rest. When the rest fails the job runs
// again as a whole, finds the calendar, and does the rest.
func (s *Service) catchUp(ctx context.Context, a CatchUpArgs) error {
	err := s.withToken(ctx, a.TenantID, a.ConnectionID, func(on access) error {
		if !on.tok.CanWrite() || on.conn.AppCalendarID != nil {
			return nil
		}
		return s.makeCalendar(ctx, on)
	})
	if err == nil {
		err = s.queueSessions(ctx, a)
	}
	return wrap("catch up", err)
}

// calendarWait is why the app may not ask for a calendar for c yet, as a code, "" when it may:
// it made one today (ruling R66), or it asked for one within the hour and nobody knows whether
// it was made (ruling R81).
func calendarWait(c *sqlc.CalendarConnection, now time.Time) string {
	switch {
	case c.AppCalendarCreatedAt != nil && now.Sub(*c.AppCalendarCreatedAt) < newCalendarEvery:
		return "calendar_made_today"
	case c.AppCalendarAskedAt != nil && now.Sub(*c.AppCalendarAskedAt) < askAgainAfter:
		return "calendar_asked_for"
	}
	return ""
}

// makeCalendar makes the app's calendar in on's account, under the studio's name, and stores it.
//
// The vendor gives no way to ask twice for the same one. So the app notes that it asks before it
// does, and only a clear no takes the note away. Whatever else happens, no answer, half a one, a
// process that dies or a save that fails, the note stays and holds off the next try.
func (s *Service) makeCalendar(ctx context.Context, on access) error {
	var (
		studio  sqlc.GetTenantGuestSettingsRow
		askedAt time.Time
		ready   bool
	)
	system := rls.System(on.conn.TenantID)
	err := s.db.WithTenant(ctx, system, func(q *sqlc.Queries) error {
		c, err := current(ctx, q, on)
		if err != nil {
			return err
		}
		if ready = c.AppCalendarID != nil; ready {
			return nil // another job was first
		}
		if code := calendarWait(&c, s.now()); code != "" {
			return &vendorapi.PermanentError{Code: code}
		}
		if studio, err = q.GetTenantGuestSettings(ctx, c.TenantID); err != nil {
			return err
		}
		askedAt, err = q.AskAppCalendar(ctx, sqlc.AskAppCalendarParams{ID: c.ID, AskedAt: s.now()})
		return err
	})
	if err != nil || ready {
		return err
	}
	id, err := on.cal.CreateCalendar(ctx, on.tok, studio.Name, studio.TimeZone)
	if err != nil && !didNothing(err) {
		return err
	}
	if storeErr := s.db.WithTenant(ctx, system, func(q *sqlc.Queries) error {
		if err != nil {
			return q.ForgetAskedCalendar(ctx, sqlc.ForgetAskedCalendarParams{ID: on.conn.ID, AskedAt: askedAt})
		}
		// Whatever token the connection has by now: the note is there only while the account is known to be the same.
		return q.SaveAppCalendar(ctx, sqlc.SaveAppCalendarParams{ID: on.conn.ID, AskedAt: askedAt, AppCalendarID: id, CreatedAt: s.now()})
	}); storeErr != nil {
		return storeErr
	}
	return err
}

// queueSessions has every session of a connection's calendar written again. Without a calendar
// there is nothing to queue: whatever left the connection so has queued a catch-up of its own.
func (s *Service) queueSessions(ctx context.Context, a CatchUpArgs) error {
	return s.db.WithTenantJobs(ctx, rls.System(a.TenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		c, err := q.GetCalendarConnectionForUpdate(ctx, a.ConnectionID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || c.Status != statusActive || c.AppCalendarID == nil || !(Token{Scopes: c.Scopes}).CanWrite() {
			return err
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
			if err := enq.Enqueue(ctx, SyncEventArgs{TenantID: a.TenantID, AppointmentID: id}, &river.InsertOpts{Priority: priorityLater}); err != nil {
				return err
			}
		}
		return nil
	})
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
