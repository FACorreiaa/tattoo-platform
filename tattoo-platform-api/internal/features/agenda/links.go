package agenda

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/token"
)

const (
	// linkLife is how long after a session's end its private links still open (planning ruling 8).
	linkLife = 30 * 24 * time.Hour
	// cancelsPerMinute is how often one address (clientip.Caller) may call a session off by its
	// link. Each waits for the artist's agenda.
	cancelsPerMinute = 10
)

// MintLinkIn gives a session of the studio one more private link, in the caller's
// transaction, and returns its token. The raw one goes to the client and is never stored or
// logged; the row has only hash.
func (s *Service) MintLinkIn(ctx context.Context, q *sqlc.Queries, tenantID, appointmentID uuid.UUID) (raw string, hash []byte, err error) {
	raw, hash = token.New()
	if err := q.CreateAppointmentLink(ctx, sqlc.CreateAppointmentLinkParams{
		TenantID: tenantID, TokenHash: hash, AppointmentID: appointmentID,
	}); err != nil {
		return "", nil, wrap("mint link", err)
	}
	return raw, hash, nil
}

// resolveLinkIn is the session a private link opens, in the transaction of the studio its
// slug names. A malformed or unknown token, one whose session ended over 30 days ago, and
// another studio's are all ErrAppointmentNotFound.
func (s *Service) resolveLinkIn(ctx context.Context, q *sqlc.Queries, raw string) (sqlc.Appointment, error) {
	if !token.WellFormed(raw) {
		return sqlc.Appointment{}, ErrAppointmentNotFound
	}
	row, err := q.GetAppointmentByLink(ctx, sqlc.GetAppointmentByLinkParams{
		TokenHash: token.Hash(raw), EndedAfter: s.now().Add(-linkLife),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Appointment{}, ErrAppointmentNotFound
	}
	return row, err
}

// PublicAppointment is a session as its private link shows it. It never says whose it is.
type PublicAppointment struct {
	Status       string
	ServiceName  string
	ArtistName   *string // nil when the artist has no public name
	StartsAt     time.Time
	EndsAt       time.Time
	TimeZone     string
	DepositCents int
	DepositPaid  bool
	Policies     *Policies // nil when there is nothing to show
	CanCancel    bool
	Form         string // how the form before the session stands
}

// PublicAppointment returns the session the private link raw opens. It writes nothing: a
// request past its expiry is shown expired whether or not its row says so yet.
func (s *Service) PublicAppointment(ctx context.Context, studioID uuid.UUID, raw string) (PublicAppointment, error) {
	var out PublicAppointment
	err := s.db.WithTenant(ctx, rls.System(studioID), func(q *sqlc.Queries) error {
		row, err := s.resolveLinkIn(ctx, q, raw)
		if err != nil {
			return err
		}
		out, err = publicView(ctx, q, s.now(), &row)
		return err
	})
	return out, wrap("public appointment", err)
}

// CancelByLink calls off a requested or confirmed session for its client, before it starts,
// through the private link raw. One that is cancelled already stays as it is, whoever did it.
func (s *Service) CancelByLink(ctx context.Context, studioID uuid.UUID, raw string) (PublicAppointment, error) {
	system := rls.System(studioID)
	var id uuid.UUID
	var out PublicAppointment
	already := false
	err := s.db.WithTenant(ctx, system, func(q *sqlc.Queries) error {
		row, err := s.resolveLinkIn(ctx, q, raw)
		if err != nil {
			return err
		}
		id = row.ID
		if already = row.Status == statusCancelled; already {
			out, err = publicView(ctx, q, s.now(), &row)
		}
		return err
	})
	if err != nil || already {
		return out, wrap("cancel by link", err)
	}
	err = s.change(ctx, system, id, nil, func(q *sqlc.Queries, enq rls.Enqueuer, row *sqlc.Appointment) error {
		now, current := s.now(), *row
		if row.Status != statusCancelled {
			if !now.Before(row.StartsAt) {
				return ErrInvalidTransition
			}
			var err error
			if current, err = cancelIn(ctx, q, id, cancelledClient); err != nil {
				return err
			}
			if err := tellIn(ctx, q, enq, &current, KindCancelledByClient); err != nil {
				return err
			}
		}
		var err error
		out, err = publicView(ctx, q, now, &current)
		return err
	})
	return out, wrap("cancel by link", err)
}

// publicView is the session row as its link shows it at now.
func publicView(ctx context.Context, q *sqlc.Queries, now time.Time, row *sqlc.Appointment) (PublicAppointment, error) {
	out := PublicAppointment{
		Status: row.Status, ServiceName: row.ServiceName, StartsAt: row.StartsAt, EndsAt: row.EndsAt,
		DepositCents: int(row.DepositCents), DepositPaid: row.DepositPaidAt != nil,
	}
	if row.Status == statusRequested && !row.ExpiresAt.After(now) {
		out.Status = statusExpired
	}
	out.CanCancel = (out.Status == statusRequested || out.Status == statusConfirmed) && now.Before(row.StartsAt)
	var err error
	if out.TimeZone, err = q.GetTenantTimeZone(ctx, row.TenantID); err != nil {
		return PublicAppointment{}, err
	}
	// Staff can book with an artist who has no public name. The answer then has none: their
	// email is never public, and any other name would be untrue.
	artist, err := q.GetAgendaArtist(ctx, row.ArtistUserID)
	switch {
	case err == nil:
		out.ArtistName = &artist.DisplayName
	case !errors.Is(err, pgx.ErrNoRows):
		return PublicAppointment{}, err
	}
	form, err := formIn(ctx, q, row.ID)
	if err != nil {
		return PublicAppointment{}, err
	}
	out.Form = formState(row, form, now)
	policies, err := policiesIn(ctx, q)
	if err != nil {
		return PublicAppointment{}, err
	}
	if !policies.empty() {
		out.Policies = &policies
	}
	return out, nil
}
