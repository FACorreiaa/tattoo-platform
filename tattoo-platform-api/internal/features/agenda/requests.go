package agenda

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

// The studio's answer to a visitor's request.

const (
	// maxDeclineMessage is in runes, as the CHECK of the column.
	maxDeclineMessage = 500
	// sourceWebsite is where a client who booked online comes from, of the sources a client
	// can have.
	sourceWebsite = "website"
)

// ErrInvalidMessage means a message to the client over 500 runes or with a control character.
var ErrInvalidMessage = errors.New("agenda: invalid message")

// ConfirmedBooking is a request that became a session, and whose it is.
type ConfirmedBooking struct {
	Appointment Appointment
	Client      *ClientRef // whose it is; nil for a guest artist
	NewClient   bool       // the studio had none with these contacts
}

// ConfirmBooking makes a request a confirmed session, at the time it holds already. One made
// through a personal link is that client's; any other is matched with a client by what the
// visitor typed, or makes a new one, in the same transaction. ErrInvalidTransition when it was
// answered, called off or has expired.
//
// A guest artist is not told whose it is. They are given a client that was made just then, as any
// artist is, and not one the studio had.
func (s *Service) ConfirmBooking(ctx context.Context, p tenancy.Principal, id uuid.UUID) (ConfirmedBooking, error) {
	var out ConfirmedBooking
	err := s.changeOwn(ctx, p, id, func(q *sqlc.Queries, enq rls.Enqueuer, row *sqlc.Appointment) error {
		if row.Status != statusRequested {
			return ErrInvalidTransition
		}
		out.NewClient = false // change may run this again
		if row.ClientID == nil {
			// Two requests of one new person, for two artists, are confirmed one after the
			// other: only the email of a client is unique.
			if err := q.LockBookingRequests(ctx, p.TenantID); err != nil {
				return err
			}
			who := Contact{Name: orEmpty(row.Name), Phone: row.PhoneE164, Email: row.Email, Instagram: row.InstagramHandle}
			clientID, created, err := clientOf(ctx, q, p.TenantID, row.ArtistUserID, who, orEmpty(row.Locale), sourceWebsite)
			if err != nil {
				return err
			}
			row.ClientID, out.NewClient = &clientID, created
		}
		confirmed, err := q.ConfirmAppointment(ctx, sqlc.ConfirmAppointmentParams{ID: id, ClientID: *row.ClientID, Now: s.now()})
		if errors.Is(err, pgx.ErrNoRows) {
			return errJustExpired // since change looked
		}
		if err != nil {
			return err
		}
		if err := tellIn(ctx, q, enq, &confirmed, KindConfirmed); err != nil {
			return err
		}
		out.Appointment, err = view(ctx, q, id)
		out.Client = out.Appointment.Client
		return err
	})
	if err == nil && p.Role == roleGuest {
		out.Client, out.NewClient = nil, false
		err = s.answer(ctx, p, &out.Appointment)
	}
	if err != nil {
		return ConfirmedBooking{}, wrap("confirm booking", err)
	}
	return out, nil
}

// DeclineBooking turns a request down and frees its time. message is the studio's own words to
// the client, nil or blank for none. They are stored with the request, not in the mail's job,
// whose arguments anyone with the database can read, and are read again when staff open the
// text by hand. ErrInvalidTransition as ConfirmBooking.
func (s *Service) DeclineBooking(ctx context.Context, p tenancy.Principal, id uuid.UUID, message *string) (Appointment, error) {
	var words *string
	if text, ok := lines(orEmpty(message), maxDeclineMessage); !ok {
		return Appointment{}, ErrInvalidMessage
	} else if text != "" {
		words = &text
	}
	var out Appointment
	err := s.change(ctx, p.Scope(), id, nil, func(q *sqlc.Queries, enq rls.Enqueuer, row *sqlc.Appointment) error {
		if row.Status != statusRequested {
			return ErrInvalidTransition
		}
		declined, err := q.DeclineAppointment(ctx, sqlc.DeclineAppointmentParams{ID: id, DeclineMessage: words, Now: s.now()})
		if errors.Is(err, pgx.ErrNoRows) {
			return errJustExpired // since change looked
		}
		if err != nil {
			return err
		}
		if err := tellIn(ctx, q, enq, &declined, KindDeclined); err != nil {
			return err
		}
		out, err = view(ctx, q, id)
		return err
	})
	if err == nil {
		err = s.forGuest(ctx, p, &out)
	}
	return out, wrap("decline booking", err)
}
