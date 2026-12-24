package intake

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/clients"
)

// ErrLeadArchived is a session for a lead that is archived.
var ErrLeadArchived = errors.New("intake: the lead is archived")

// BookIn is the lead's half of booking a session for it: it makes the sender a client,
// matched or created, a new one assigned to the session's artist, and sets the lead to
// booked. A lead already booked stays as it is, so it may have a second session. It works
// in the caller's transaction, which rolls back on an error and holds the lead until it
// ends.
func (*Service) BookIn(ctx context.Context, q *sqlc.Queries, tenantID, intakeID, artistID uuid.UUID) (uuid.UUID, error) {
	lead, err := lockLead(ctx, q, intakeID)
	if err != nil {
		return uuid.Nil, err
	}
	if lead.Status == statusArchived {
		return uuid.Nil, ErrLeadArchived
	}
	// A lead can be booked by hand and have no client yet.
	clientID, _, err := leadClient(ctx, q, tenantID, &lead, &artistID)
	if err != nil || lead.Status == statusBooked {
		return clientID, err
	}
	_, err = q.SetIntakeStatus(ctx, sqlc.SetIntakeStatusParams{ID: intakeID, FromStatus: lead.Status, ToStatus: statusBooked})
	return clientID, err
}

// lockLead is the lead's row, held until the transaction ends, or ErrIntakeNotFound.
func lockLead(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (sqlc.Intake, error) {
	lead, err := q.LockIntake(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return lead, ErrIntakeNotFound
	}
	return lead, err
}

// leadClient is the client of a lead the transaction holds (lockLead). A lead with none is
// linked to the client with its email, else phone, else handle, who stays as they are;
// failing that one is created, assigned to assignee unless nil.
func leadClient(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, lead *sqlc.Intake, assignee *uuid.UUID) (id uuid.UUID, created bool, err error) {
	if lead.ClientID != nil {
		return *lead.ClientID, false, nil
	}
	id, created, err = clients.MatchOrCreateIn(ctx, q, tenantID, clients.Contact{
		Name: firstSet(lead.Name, nil), Email: firstSet(lead.Email, nil), Phone: firstSet(lead.PhoneE164, nil),
		Instagram: firstSet(lead.InstagramHandle, nil), Locale: lead.Locale, Source: firstSet(lead.Source, nil),
	})
	if err != nil {
		return uuid.Nil, false, err
	}
	if created && assignee != nil {
		if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: tenantID, ClientID: id, UserID: *assignee}); err != nil {
			return uuid.Nil, false, err
		}
	}
	_, err = q.SetIntakeClient(ctx, sqlc.SetIntakeClientParams{ClientID: id, ID: lead.ID})
	return id, created, err
}

// lastSession is the lead's session with the latest start, one called off (cancelled, declined
// or expired) only when all are, or nil.
func lastSession(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (*api.IntakeAppointment, error) {
	row, err := q.GetIntakeAppointment(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &api.IntakeAppointment{Id: row.ID, StartsAt: row.StartsAt, Status: api.AppointmentStatus(row.Status)}, nil
}
