package agenda

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/clients"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

// The statuses of a session (planning ruling 1).
const (
	statusRequested = "requested"
	statusConfirmed = "confirmed"
	statusDeclined  = "declined"
	statusExpired   = "expired"
	statusCancelled = "cancelled"
	statusCompleted = "completed"
	statusNoShow    = "no_show"
)

// The warnings of a booking or a move. They never stop it (planning ruling 3).
const (
	warnOutsideHours = "outside_hours"
	warnOverBusy     = "over_busy"
)

const (
	maxContactName = 80 // runes
	// A session starts at most yearsAway from now, before or after: further is a typing
	// mistake.
	yearsAway = 2
	// A request holds its slot for requestLife, and never past requestNotice before it.
	requestLife   = 48 * time.Hour
	requestNotice = 2 * time.Hour
	// maxRangeDays is the longest agenda asked for at once: a month of six whole weeks.
	maxRangeDays = 42
	// Who called a session off.
	cancelledStudio = "studio"
	cancelledClient = "client"
	// noOverlap is the exclusion constraint that stops double bookings (planning ruling 2).
	noOverlap = "appointments_no_overlap"
)

var (
	// ErrAppointmentNotFound means the studio has no session with this id.
	ErrAppointmentNotFound = errors.New("agenda: appointment not found")
	// ErrClientNotFound means the studio has no client with this id.
	ErrClientNotFound = errors.New("agenda: client not found")
	// ErrSlotTaken means the artist has a request or a confirmed session in that time.
	ErrSlotTaken = errors.New("agenda: slot taken")
	// ErrInvalidTransition means a change the session's status does not allow.
	ErrInvalidTransition = errors.New("agenda: invalid transition")
	// ErrTooEarly means an outcome for a session that has not started.
	ErrTooEarly = errors.New("agenda: outcome before the start")
	// ErrInvalidOutcome means an outcome that is not completed or no_show.
	ErrInvalidOutcome = errors.New("agenda: invalid outcome")
	// ErrInvalidValue means a value paid for a session that did not happen.
	ErrInvalidValue = errors.New("agenda: value without a session")
	// ErrInvalidStart means a start over two years from now, or too soon for a request.
	ErrInvalidStart = errors.New("agenda: invalid start")
	// ErrInvalidRange means a range that does not end after it starts, or over 42 days.
	ErrInvalidRange = errors.New("agenda: invalid range")
	// ErrServiceRequired means a booking with neither a service nor the name of one.
	ErrServiceRequired = errors.New("agenda: service required")
	// ErrContactRequired means a booking for none or several of a client, a contact and a
	// lead, or for a contact with no phone, email or Instagram handle.
	ErrContactRequired = errors.New("agenda: contact required")
	// ErrInvalidContactName means a contact's name that is empty, over 80 runes or with a
	// control character.
	ErrInvalidContactName = errors.New("agenda: invalid contact name")
	// ErrInvalidPhone means a contact's phone that is not a number with a country code.
	ErrInvalidPhone = errors.New("agenda: invalid phone")
	// ErrInvalidEmail means a contact's email that is not an address.
	ErrInvalidEmail = errors.New("agenda: invalid email")
	// ErrInvalidInstagram means a contact's Instagram handle that cannot be one.
	ErrInvalidInstagram = errors.New("agenda: invalid instagram handle")

	// errArtistChanged means someone gave the session to another artist while this
	// transaction waited for the first one's agenda.
	errArtistChanged = errors.New("agenda: the session changed artist")
	// errJustExpired means a request whose time to be answered ended after this transaction's
	// expireDue, as far as can be told: an UPDATE of an open one found no row.
	errJustExpired = errors.New("agenda: the request has just expired")
)

// Ledger is a client's activity ledger, which a finished session adds to (planning ruling
// 14); vip.Service implements it. Both work in the caller's transaction, which rolls back
// on an error.
type Ledger interface {
	// RecordKeptIn records a kept booking and a session worth valueCents, dated at and
	// written by the member by, and returns the ids of both events.
	RecordKeptIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID, clientID uuid.UUID, valueCents int64, at time.Time, by uuid.UUID) ([]uuid.UUID, error)
	// VoidIn takes those events back. One that is void already is left as it is.
	VoidIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID, clientID uuid.UUID, eventIDs []uuid.UUID, by uuid.UUID) error
}

// Leads are the intake's leads; intake.Service implements it. A lead it does not have is
// intake.ErrIntakeNotFound.
type Leads interface {
	// BookIn returns the lead's client, matched or created, and sets the lead to booked.
	// Archived is intake.ErrLeadArchived. A new client is assigned to artistID. A lead
	// already booked stays booked, so a second session is allowed. It works in the caller's
	// transaction, which holds the lead until it ends and rolls back on an error.
	BookIn(ctx context.Context, q *sqlc.Queries, tenantID, intakeID, artistID uuid.UUID) (clientID uuid.UUID, err error)
}

// CalendarSync keeps the sessions in their artists' own calendars; calendars.Service implements
// it.
type CalendarSync interface {
	// EnqueueIn queues writing the session to its artist's calendar as it is by then, or taking
	// it out, in the caller's transaction, which has changed it. That transaction may be a
	// guest's. A studio with no calendars queues nothing.
	EnqueueIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID, appointmentID uuid.UUID) error
}

// ClientRef names the client of a session.
type ClientRef struct {
	ID   uuid.UUID
	Name string
}

// Contact is who a session is for as they were typed in. A nil field was not given.
type Contact struct {
	Name                    string
	Phone, Email, Instagram *string
}

// Appointment is a session as the console shows it. Money is EUR cents.
type Appointment struct {
	ID           uuid.UUID
	ArtistID     uuid.UUID
	Client       *ClientRef
	Contact      *Contact // nil when it was booked for a client
	ServiceID    *uuid.UUID
	ServiceName  string
	PriceCents   *int // nil: not agreed yet
	PriceFrom    bool // PriceCents is a starting price.
	DepositCents int
	DepositPaid  bool
	StartsAt     time.Time
	EndsAt       time.Time
	Status       string
	Conflict     bool // open, over a busy block of its artist
	ClientNote   *string
	InternalNote *string
	IntakeID     *uuid.UUID
	Revision     int
	ExpiresAt    *time.Time // of a request
	// ContactByHand says that neither the session nor its client has an email.
	ContactByHand bool
	WhatsAppURL   string // only from Appointment; "" when there is no phone
}

// Saved is a session that was booked or moved, with the warnings about its new time.
type Saved struct {
	Appointment Appointment
	Warnings    []string
}

// AppointmentInput is a session as staff book it, for exactly one of ClientID, Contact and
// IntakeID. A nil field was left out. A price given here is an agreed one; only a service's
// own can be a starting price.
type AppointmentInput struct {
	ArtistID        uuid.UUID
	ServiceID       *uuid.UUID
	ServiceName     *string
	StartsAt        time.Time
	DurationMinutes int
	PriceCents      *int
	DepositCents    *int
	ClientID        *uuid.UUID
	Contact         *Contact
	IntakeID        *uuid.UUID
	InternalNote    *string
	Quiet           bool // the client gets no mail
}

// AppointmentUpdate changes a session's note and money; a nil field stays as it is. A price
// given here is an agreed one.
type AppointmentUpdate struct {
	InternalNote *string // blank removes it
	PriceCents   *int
	DepositCents *int
	DepositPaid  *bool
}

// MoveInput is a session's new time, and its new artist unless nil.
type MoveInput struct {
	StartsAt        time.Time
	DurationMinutes int
	ArtistID        *uuid.UUID
	Quiet           bool // the client gets no mail
}

// Agenda is what happens between two instants. Requests is every request still open, whatever
// the range, the first to expire first, and NeedsOutcome every confirmed session that is over,
// the 50 oldest. BookingPause is why the studio, whichever artist was asked for, takes no more
// requests; "" when it does, and when it takes no bookings online.
type Agenda struct {
	TimeZone     string
	Artists      []Artist
	Appointments []Appointment
	Busy         []BusyBlock

	Requests     []Appointment
	BookingPause pauseReason
	NeedsOutcome []Appointment
	// RemindersToSend is how long the studio's ReminderQueue is, whichever artist was asked for.
	RemindersToSend int
	// Occupied is when the other artists have a session. Only a guest gets it, staff nil: they get the sessions.
	Occupied []Occupied
}

func pointers(list []Appointment) []*Appointment {
	out := make([]*Appointment, len(list))
	for i := range list {
		out[i] = &list[i]
	}
	return out
}

// Agenda returns what overlaps the range from to to, of one artist or, with nil, of all.
func (s *Service) Agenda(ctx context.Context, p tenancy.Principal, from, to time.Time, artistID *uuid.UUID) (Agenda, error) {
	var out Agenda
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		studio, err := q.GetTenantGuestSettings(ctx, p.TenantID)
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(studio.TimeZone)
		if err != nil {
			return err
		}
		// Six weeks of a calendar are an hour longer when they hold the end of summer time.
		longest := from.In(loc).AddDate(0, 0, maxRangeDays)
		if day := from.Add(maxRangeDays * 24 * time.Hour); day.After(longest) {
			longest = day
		}
		if !to.After(from) || to.After(longest) {
			return ErrInvalidRange
		}
		out.TimeZone = studio.TimeZone
		if out.Artists, err = s.artists(ctx, q, p); err != nil {
			return err
		}
		if artistID != nil && !slices.ContainsFunc(out.Artists, func(a Artist) bool { return a.UserID == *artistID }) {
			return ErrArtistNotFound
		}
		now := s.now()
		sessions, err := q.ListAppointmentViews(ctx, sqlc.ListAppointmentViewsParams{FromAt: from, ToAt: to, ArtistUserID: artistID})
		if err != nil {
			return err
		}
		for i := range sessions {
			out.Appointments = append(out.Appointments, seenAt(sqlc.GetAppointmentViewRow(sessions[i]), now))
		}
		blocks, err := q.ListBusyBlocks(ctx, sqlc.ListBusyBlocksParams{FromAt: from, ToAt: to, ArtistUserID: artistID})
		if err != nil {
			return err
		}
		for i := range blocks {
			out.Busy = append(out.Busy, toBusyBlock(blocks[i]))
		}
		requests, err := q.ListOpenRequests(ctx, sqlc.ListOpenRequestsParams{Now: now, ArtistUserID: artistID})
		if err != nil {
			return err
		}
		for i := range requests {
			out.Requests = append(out.Requests, toAppointment(sqlc.GetAppointmentViewRow(requests[i])))
		}
		settings, err := settingsIn(ctx, q, p.TenantID)
		if err != nil {
			return err
		}
		if settings.BookingEnabled {
			counts, err := q.CountOpenRequests(ctx, sqlc.CountOpenRequestsParams{Now: now, Since: now.Add(-requestWindow)})
			if err != nil {
				return err
			}
			out.BookingPause = pauseOf(counts)
		}
		if out.RemindersToSend, err = remindersToSend(ctx, q, now); err != nil {
			return err
		}
		over, err := q.ListAppointmentsWithoutOutcome(ctx, sqlc.ListAppointmentsWithoutOutcomeParams{Now: now, ArtistUserID: artistID})
		for i := range over {
			out.NeedsOutcome = append(out.NeedsOutcome, toAppointment(sqlc.GetAppointmentViewRow(over[i])))
		}
		return err
	})
	if err == nil && p.Role == roleGuest {
		if out.Occupied, err = s.occupied(ctx, p, from, to); err == nil {
			err = s.forGuest(ctx, p, slices.Concat(pointers(out.Appointments), pointers(out.Requests), pointers(out.NeedsOutcome))...)
		}
	}
	if err != nil {
		return Agenda{}, wrap("agenda", err)
	}
	return out, nil
}

// Appointment returns one session, with the WhatsApp link to its client or contact.
func (s *Service) Appointment(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Appointment, error) {
	var out Appointment
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.GetAppointmentView(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAppointmentNotFound
		}
		if err != nil {
			return err
		}
		studio, err := q.GetTenantGuestSettings(ctx, p.TenantID)
		if err != nil {
			return err
		}
		out = seenAt(row, s.now())
		out.WhatsAppURL, err = whatsApp(&row, studio.DefaultLocale)
		return err
	})
	if err == nil {
		err = s.forGuest(ctx, p, &out)
	}
	if err != nil {
		return Appointment{}, wrap("appointment", err)
	}
	return out, nil
}

// CreateAppointment books a confirmed session. A contact, or the sender of a lead, becomes
// the studio's client and the lead is booked, in the same transaction: when the slot is
// taken there is no new client either, and the lead is as it was.
func (s *Service) CreateAppointment(ctx context.Context, p tenancy.Principal, in AppointmentInput) (Saved, error) {
	if in.ServiceID == nil && in.ServiceName == nil {
		return Saved{}, ErrServiceRequired
	}
	var name string
	if in.ServiceName != nil {
		var ok bool
		if name, ok = line(*in.ServiceName, maxServiceName); !ok {
			return Saved{}, ErrInvalidName
		}
	}
	when, err := s.sessionTime(in.StartsAt, in.DurationMinutes)
	if err != nil {
		return Saved{}, err
	}
	given := 0
	for _, is := range []bool{in.ClientID != nil, in.Contact != nil, in.IntakeID != nil} {
		if is {
			given++
		}
	}
	if given != 1 {
		return Saved{}, ErrContactRequired
	}
	var who Contact
	if in.Contact != nil {
		country, err := s.country(ctx, p.TenantID)
		if err != nil {
			return Saved{}, wrap("create appointment", err)
		}
		if who, err = cleanContact(*in.Contact, country); err != nil {
			return Saved{}, err
		}
	}
	note, err := cleanNote(in.InternalNote)
	if err != nil {
		return Saved{}, err
	}

	if err := s.expireDue(ctx, p.TenantID); err != nil {
		return Saved{}, wrap("create appointment", err)
	}
	var out Saved
	err = s.db.WithTenantJobs(ctx, p.Scope(), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		if err := LockArtists(ctx, q, p.TenantID, in.ArtistID); err != nil {
			return err
		}
		if _, err := artistMember(ctx, q, p.TenantID, in.ArtistID, s.now()); err != nil {
			return err
		}
		now := s.now()
		row := sqlc.CreateAppointmentParams{
			TenantID: p.TenantID, ArtistUserID: in.ArtistID, ClientID: in.ClientID, ServiceID: in.ServiceID, ServiceName: name,
			StartsAt: when.Start, EndsAt: when.End, Status: statusConfirmed, ConfirmedAt: &now, TimeSetAt: now, InternalNote: note,
		}
		price, deposit := in.PriceCents, in.DepositCents
		if in.ServiceID != nil {
			service, err := q.GetService(ctx, *in.ServiceID)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && service.ArchivedAt != nil) {
				return ErrServiceNotFound
			}
			if err != nil {
				return err
			}
			if in.ServiceName == nil {
				row.ServiceName = service.Name
			}
			row.PriceFrom = service.PriceFrom && in.PriceCents == nil
			price, deposit = orElse(price, service.PriceCents), orElse(deposit, service.DepositCents)
		}
		var err error
		if row.PriceCents, row.DepositCents, err = money(price, deposit); err != nil {
			return err
		}
		switch {
		case in.ClientID != nil:
			// The foreign key would take a client the caller cannot see, and answer for one
			// that does not exist with an error of its own.
			visible, err := q.ClientVisible(ctx, *in.ClientID)
			if err != nil {
				return err
			}
			if !visible {
				return ErrClientNotFound
			}
		case in.IntakeID != nil:
			// The lead is locked after the artist's agenda, and nothing that holds a lead waits
			// for an agenda, so no two writes can wait for each other.
			clientID, err := s.leads.BookIn(ctx, q, p.TenantID, *in.IntakeID, in.ArtistID)
			if err != nil {
				return err
			}
			stored, err := q.GetIntake(ctx, *in.IntakeID)
			if err != nil {
				return err
			}
			// A lead sent as a known client has no name or contacts of its own.
			lead := &stored.Intake
			row.ClientID, row.IntakeID, row.Locale = &clientID, in.IntakeID, &lead.Locale
			row.Name, row.PhoneE164, row.Email, row.InstagramHandle = lead.Name, lead.PhoneE164, lead.Email, lead.InstagramHandle
		default:
			row.Name, row.PhoneE164, row.Email, row.InstagramHandle = &who.Name, who.Phone, who.Email, who.Instagram
			clientID, _, err := clientOf(ctx, q, p.TenantID, in.ArtistID, who, "", "")
			if err != nil {
				return err
			}
			row.ClientID = &clientID
		}
		created, err := q.CreateAppointment(ctx, row)
		if err != nil {
			return slotError(err)
		}
		if err := s.tellClientIn(ctx, q, enq, &created, KindConfirmed, in.Quiet); err != nil {
			return err
		}
		if err := s.syncIn(ctx, q, enq, &created); err != nil {
			return err
		}
		out, err = saved(ctx, q, p.TenantID, created.ID)
		return err
	})
	if err != nil {
		return Saved{}, wrap("create appointment", err)
	}
	return out, nil
}

// UpdateAppointment changes a session's note and money, whatever its status.
func (s *Service) UpdateAppointment(ctx context.Context, p tenancy.Principal, id uuid.UUID, in AppointmentUpdate) (Appointment, error) {
	note, err := cleanNote(in.InternalNote)
	if err != nil {
		return Appointment{}, err
	}
	var out Appointment
	err = s.change(ctx, p.Scope(), id, nil, func(q *sqlc.Queries, _ rls.Enqueuer, row *sqlc.Appointment) error {
		next := sqlc.UpdateAppointmentDetailsParams{ID: id, InternalNote: row.InternalNote, DepositPaidAt: row.DepositPaidAt, PriceFrom: row.PriceFrom && in.PriceCents == nil}
		if in.InternalNote != nil {
			next.InternalNote = note
		}
		price := in.PriceCents
		if row.PriceCents != nil {
			price = orElse(price, *row.PriceCents)
		}
		var err error
		if next.PriceCents, next.DepositCents, err = money(price, orElse(in.DepositCents, row.DepositCents)); err != nil {
			return err
		}
		switch {
		case in.DepositPaid == nil:
		case !*in.DepositPaid:
			next.DepositPaidAt = nil
		case row.DepositPaidAt == nil:
			now := s.now()
			next.DepositPaidAt = &now
		}
		if _, err := q.UpdateAppointmentDetails(ctx, next); err != nil {
			return err
		}
		out, err = view(ctx, q, id)
		return err
	})
	return out, wrap("update appointment", err)
}

// MoveAppointment gives a requested or confirmed session a new time and maybe another
// artist. A move to the time, length and artist it has changes nothing. For a guest there is no
// other artist.
func (s *Service) MoveAppointment(ctx context.Context, p tenancy.Principal, id uuid.UUID, in MoveInput) (Saved, error) {
	if p.Role == roleGuest && in.ArtistID != nil && *in.ArtistID != p.UserID {
		return Saved{}, ErrArtistNotFound
	}
	when, err := s.sessionTime(in.StartsAt, in.DurationMinutes)
	if err != nil {
		return Saved{}, err
	}
	var out Saved
	err = s.change(ctx, p.Scope(), id, in.ArtistID, func(q *sqlc.Queries, enq rls.Enqueuer, row *sqlc.Appointment) error {
		if row.Status != statusRequested && row.Status != statusConfirmed {
			return ErrInvalidTransition
		}
		artist := row.ArtistUserID
		if in.ArtistID != nil {
			artist = *in.ArtistID
		}
		if artist == row.ArtistUserID && when.Start.Equal(row.StartsAt) && when.End.Equal(row.EndsAt) {
			var err error
			out, err = saved(ctx, q, p.TenantID, id)
			return err
		}
		// Its own artist may have left, or be a guest whose visit is over or called off: it still moves.
		if artist != row.ArtistUserID {
			if _, err := artistMember(ctx, q, p.TenantID, artist, s.now()); err != nil {
				return err
			}
		}
		now := s.now()
		var expires *time.Time
		if row.Status == statusRequested {
			at, err := requestExpiry(now, when.Start)
			if err != nil {
				return err
			}
			expires = &at
		}
		moved, err := q.MoveAppointment(ctx, sqlc.MoveAppointmentParams{
			ID: id, ArtistUserID: artist, StartsAt: when.Start, EndsAt: when.End, ExpiresAt: expires, TimeSetAt: now,
		})
		if err != nil {
			return slotError(err)
		}
		if err := s.tellClientIn(ctx, q, enq, &moved, KindMoved, in.Quiet); err != nil {
			return err
		}
		out, err = saved(ctx, q, p.TenantID, id)
		return err
	})
	if err == nil {
		err = s.forGuest(ctx, p, &out.Appointment)
	}
	if err != nil {
		return Saved{}, wrap("move appointment", err)
	}
	return out, nil
}

// CancelAppointment calls off a requested or confirmed session for the studio. With quiet the
// client gets no mail.
func (s *Service) CancelAppointment(ctx context.Context, p tenancy.Principal, id uuid.UUID, quiet bool) (Appointment, error) {
	var out Appointment
	err := s.change(ctx, p.Scope(), id, nil, func(q *sqlc.Queries, enq rls.Enqueuer, _ *sqlc.Appointment) error {
		cancelled, err := cancelIn(ctx, q, id, cancelledStudio)
		if err != nil {
			return err
		}
		if err := s.tellClientIn(ctx, q, enq, &cancelled, KindCancelledByStudio, quiet); err != nil {
			return err
		}
		out, err = view(ctx, q, id)
		return err
	})
	if err == nil {
		err = s.forGuest(ctx, p, &out)
	}
	return out, wrap("cancel appointment", err)
}

// cancelIn calls off a session that change has found and locked, for cancelledStudio or
// cancelledClient, and returns its new row. ErrInvalidTransition when it is not open.
func cancelIn(ctx context.Context, q *sqlc.Queries, id uuid.UUID, by string) (sqlc.Appointment, error) {
	row, err := q.CancelAppointment(ctx, sqlc.CancelAppointmentParams{ID: id, CancelledBy: by})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Appointment{}, ErrInvalidTransition
	}
	return row, err
}

// SetOutcome closes a session as completed or no_show, or corrects one into the other.
// completed adds the session to the client's ledger, worth valueCents, else its price, else
// nothing; no_show takes back what completed added. The outcome it has already changes
// nothing, whatever valueCents is.
func (s *Service) SetOutcome(ctx context.Context, p tenancy.Principal, id uuid.UUID, outcome string, valueCents *int64) (Appointment, error) {
	if outcome != statusCompleted && outcome != statusNoShow {
		return Appointment{}, ErrInvalidOutcome
	}
	var out Appointment
	err := s.changeOwn(ctx, p, id, func(q *sqlc.Queries, enq rls.Enqueuer, row *sqlc.Appointment) error {
		switch row.Status {
		case outcome:
			var err error
			out, err = view(ctx, q, id)
			return err
		case statusConfirmed, statusCompleted, statusNoShow:
		default:
			return ErrInvalidTransition
		}
		if s.now().Before(row.StartsAt) {
			return ErrTooEarly
		}
		var events []uuid.UUID
		var err error
		if outcome == statusCompleted {
			var value int64
			if row.PriceCents != nil {
				value = int64(*row.PriceCents)
			}
			if valueCents != nil {
				value = *valueCents
			}
			// A confirmed session has a client (appointments_confirmed_client).
			events, err = s.ledger.RecordKeptIn(ctx, q, enq, p.TenantID, *row.ClientID, value, row.StartsAt, p.UserID)
		} else {
			if valueCents != nil {
				return ErrInvalidValue
			}
			if len(row.LedgerEventIds) > 0 {
				err = s.ledger.VoidIn(ctx, q, enq, p.TenantID, *row.ClientID, row.LedgerEventIds, p.UserID)
			}
		}
		if err != nil {
			return err
		}
		if _, err := q.SetAppointmentOutcome(ctx, sqlc.SetAppointmentOutcomeParams{ID: id, ToStatus: outcome, LedgerEventIds: events}); err != nil {
			return err
		}
		out, err = view(ctx, q, id)
		return err
	})
	if err == nil {
		err = s.answer(ctx, p, &out)
	}
	return out, wrap("set outcome", err)
}

// change runs fn on one session in a transaction that holds, in this order, the agendas of
// its artist and of the artist to, if any, and then the session's row. The studio's old
// requests are marked expired first, so fn never sees one of them as open: a request that
// expires after that, while this waits for an agenda, starts it over, and is marked then.
//
// The order is the same for every write, so no two of them can wait for each other: a write
// that sets a slot meets the others at the agenda, before it holds a row. It is taken even
// when no time changes, because Postgres may check appointments_no_overlap again for any
// UPDATE of an open session, and would then wait for a booking that waits for this row.
//
// The artist comes from the row, so it is read first without a lock. If the session was
// given to another artist before the row was locked, the agenda held is the wrong one.
// Taking the right one now would break the order, so the transaction is given up and a new
// one starts over. Each time that happens another move was committed, so this ends. A request
// that has just expired starts it over once: if nothing marks it expired then either, it is
// ErrInvalidTransition, and if it is still open, but not for this caller to change,
// ErrAppointmentNotFound, as any session they cannot see.
//
// A change of a session that was or is now confirmed also goes to its artist's calendar. This,
// and the booking staff make, are the only places that queue it (ruling R67), so what fn does
// needs no thought of it but to raise the revision.
func (s *Service) change(ctx context.Context, scope rls.Scope, id uuid.UUID, to *uuid.UUID, fn func(q *sqlc.Queries, enq rls.Enqueuer, row *sqlc.Appointment) error) error {
	for again := false; ; {
		if err := s.expireDue(ctx, scope.TenantID); err != nil {
			return err
		}
		var expires time.Time // when the request ends, for one that starts this over
		err := s.db.WithTenantJobs(ctx, scope, func(q *sqlc.Queries, enq rls.Enqueuer) error {
			seen, err := q.GetAppointment(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrAppointmentNotFound
			}
			if err != nil {
				return err
			}
			artists := []uuid.UUID{seen.ArtistUserID}
			if to != nil {
				artists = append(artists, *to)
			}
			if err := LockArtists(ctx, q, scope.TenantID, artists...); err != nil {
				return err
			}
			row, err := q.LockAppointment(ctx, id)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrAppointmentNotFound
			}
			if err != nil {
				return err
			}
			if row.ArtistUserID != seen.ArtistUserID {
				return errArtistChanged
			}
			if row.Status == statusRequested {
				if expires = *row.ExpiresAt; !expires.After(s.now()) {
					return errJustExpired
				}
			}
			before := row // fn may change row
			if err := fn(q, enq, &row); err != nil {
				return err
			}
			after, err := q.GetAppointment(ctx, id)
			if err != nil {
				return err
			}
			if after.Revision == before.Revision || (before.Status != statusConfirmed && after.Status != statusConfirmed) {
				return nil
			}
			return s.syncIn(ctx, q, enq, &after)
		})
		switch {
		case errors.Is(err, errArtistChanged):
		case !errors.Is(err, errJustExpired):
			return err
		case !again:
			again = true
		case expires.After(s.now()):
			return ErrAppointmentNotFound
		default:
			return ErrInvalidTransition
		}
	}
}

// syncIn queues writing the session row to its artist's own calendar, in the transaction that
// changed it.
func (s *Service) syncIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, row *sqlc.Appointment) error {
	if s.calendar == nil {
		return nil
	}
	return s.calendar.EnqueueIn(ctx, q, enq, row.TenantID, row.ID)
}

// LockArtists holds the agendas of the artists ids until the transaction ends. Every write
// that sets a slot calls it, once and before it locks a row (planning ruling 2): two
// writes at once under appointments_no_overlap can deadlock instead of one failing. They
// are taken in id order, so two moves in opposite directions do not wait for each other.
func LockArtists(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, ids ...uuid.UUID) error {
	ids = slices.Clone(ids)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	for _, id := range slices.Compact(ids) {
		if err := q.LockArtistAgenda(ctx, sqlc.LockArtistAgendaParams{TenantID: tenantID, ArtistUserID: id}); err != nil {
			return err
		}
	}
	return nil
}

// slotError is ErrSlotTaken for a write that appointments_no_overlap refused.
func slotError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23P01" && pgErr.ConstraintName == noOverlap {
		return ErrSlotTaken
	}
	return err
}

// clientOf is the studio's client a contact belongs to, or a new one: created then, with the
// artist of the session, where they come from ("" is not known) and their language, or the
// studio's when locale is "".
func clientOf(ctx context.Context, q *sqlc.Queries, tenantID, artistID uuid.UUID, who Contact, locale, source string) (id uuid.UUID, created bool, err error) {
	if locale == "" {
		studio, err := q.GetTenantGuestSettings(ctx, tenantID)
		if err != nil {
			return uuid.Nil, false, err
		}
		locale = studio.DefaultLocale
	}
	id, created, err = clients.MatchOrCreateIn(ctx, q, tenantID, clients.Contact{
		Name: who.Name, Email: orEmpty(who.Email), Phone: orEmpty(who.Phone), Instagram: orEmpty(who.Instagram), Locale: locale, Source: source,
	})
	if err != nil || !created {
		return id, false, err
	}
	return id, true, q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: tenantID, ClientID: id, UserID: artistID})
}

// saved is a session just booked or moved, with the warnings about its time.
func saved(ctx context.Context, q *sqlc.Queries, tenantID, id uuid.UUID) (Saved, error) {
	out := Saved{Warnings: []string{}}
	var err error
	if out.Appointment, err = view(ctx, q, id); err != nil {
		return Saved{}, err
	}
	when, artist := Span{out.Appointment.StartsAt, out.Appointment.EndsAt}, out.Appointment.ArtistID
	loc, err := studioZone(ctx, q, tenantID)
	if err != nil {
		return Saved{}, err
	}
	rules, err := q.ListAvailabilityRules(ctx)
	if err != nil {
		return Saved{}, err
	}
	var week []Range
	for _, r := range rules {
		if r.ArtistUserID == artist {
			week = append(week, toRange(r))
		}
	}
	if len(week) > 0 && !when.inOpening(week, loc) {
		out.Warnings = append(out.Warnings, warnOutsideHours)
	}
	if out.Appointment.Conflict { // it is open, so Conflict says just this
		out.Warnings = append(out.Warnings, warnOverBusy)
	}
	return out, nil
}

// view is a session the transaction has just written, as the console shows it.
func view(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (Appointment, error) {
	row, err := q.GetAppointmentView(ctx, id)
	return toAppointment(row), err
}
