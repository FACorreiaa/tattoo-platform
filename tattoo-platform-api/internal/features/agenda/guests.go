package agenda

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

// What is different for a guest artist. Row-level security already limits them to their own
// sessions, time off and hours, so all else runs in their own scope as it does for staff. Two
// writes cannot: a yes to a request matches or makes a client, and an outcome writes that client's
// ledger, and the client may be one the guest must not know of. Those run as the studio (own, changeOwn).

const roleGuest = string(rls.RoleGuest)

// Days are calendar days of the studio, both included, as dates at 00:00 UTC.
type Days struct{ First, Last time.Time }

// Occupied is when an artist has a session, for a guest: whose public name, if any, and no more.
type Occupied struct {
	ArtistName       *string
	StartsAt, EndsAt time.Time
}

// artists is who has an agenda, as p may know it: a guest is told of themselves alone, since the
// members of a studio are in no table that row-level security guards.
func (s *Service) artists(ctx context.Context, q *sqlc.Queries, p tenancy.Principal) ([]Artist, error) {
	list, err := listArtists(ctx, q, p.TenantID, s.now())
	if p.Role == roleGuest {
		list = slices.DeleteFunc(list, func(a Artist) bool { return a.UserID != p.UserID })
	}
	return list, err
}

// hereOn says a visitor may ask for a on the studio's date day: an artist on any, a guest while the
// studio announces them.
func (a *Artist) hereOn(day time.Time) bool {
	return !a.Guest || slices.ContainsFunc(a.Days, func(d Days) bool { return !day.Before(d.First) && !day.After(d.Last) })
}

// daysWithin are the first and the last day from first to last on which a guest is announced and has
// hours, nil when there is none.
func (a *Artist) daysWithin(first, last time.Time) *Days {
	var out *Days
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		if !a.hereOn(day) || len(openingsOn(a.Rules, day.Weekday())) == 0 {
			continue
		}
		if out == nil {
			out = &Days{First: day}
		}
		out.Last = day
	}
	return out
}

// changeOwn is change for the two writes a guest makes as the studio. The guest's own scope is asked
// first whether the session is theirs, which it is not once their access is over, and it is looked
// at again under the lock. Staff change it in their scope, as everything.
func (s *Service) changeOwn(ctx context.Context, p tenancy.Principal, id uuid.UUID, fn func(q *sqlc.Queries, enq rls.Enqueuer, row *sqlc.Appointment) error) error {
	if p.Role != roleGuest {
		return s.change(ctx, p.Scope(), id, nil, fn)
	}
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		_, err := q.GetAppointment(ctx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAppointmentNotFound
	}
	if err != nil {
		return err
	}
	return s.change(ctx, rls.System(p.TenantID), id, nil, func(q *sqlc.Queries, enq rls.Enqueuer, row *sqlc.Appointment) error {
		if row.ArtistUserID != p.UserID {
			return ErrAppointmentNotFound
		}
		return fn(q, enq, row)
	})
}

// answer is the session a write of p has just left, given what the write read of it. A guest's is
// read again: a write that ran as the studio read more than they may see.
func (s *Service) answer(ctx context.Context, p tenancy.Principal, written *Appointment) error {
	if p.Role != roleGuest {
		return nil
	}
	seen, err := s.Appointment(ctx, p, written.ID)
	if err != nil {
		return err
	}
	seen.WhatsAppURL = "" // only Appointment gives it
	*written = seen
	return nil
}

// forGuest makes of sessions p's scope has read what p, a guest, is told; staff are told all of it.
//
// What is left out is what staff wrote for themselves, a lead that is not the guest's, and the client
// of a session whose contact was typed: a new one is the guest's and a known one is not, so the
// answer would say that the studio knew the contact. (Their own client list still lets a guest work
// that out; it says nothing of who the client is.) Where nothing was typed the guest
// would not know who comes, so they are told the name of a client they do not see, and no more.
func (s *Service) forGuest(ctx context.Context, p tenancy.Principal, sessions ...*Appointment) error {
	if p.Role != roleGuest || len(sessions) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(sessions))
	for i, a := range sessions {
		ids[i] = a.ID
	}
	facts := map[uuid.UUID]sqlc.ListGuestSessionFactsRow{}
	err := s.db.WithTenant(ctx, rls.System(p.TenantID), func(q *sqlc.Queries) error {
		rows, err := q.ListGuestSessionFacts(ctx, sqlc.ListGuestSessionFactsParams{Ids: ids, ArtistUserID: p.UserID})
		for _, r := range rows {
			facts[r.ID] = r
		}
		return err
	})
	if err != nil {
		return err
	}
	for _, a := range sessions {
		fact := facts[a.ID]
		a.InternalNote = nil
		if !fact.OwnLead {
			a.IntakeID = nil
		}
		switch {
		case a.Contact != nil:
			a.Client = nil
		case a.Client == nil && fact.ClientName != nil:
			a.Contact, a.ContactByHand = &Contact{Name: *fact.ClientName}, !fact.ClientHasEmail
		}
	}
	return nil
}

// occupied is when the artists other than p, a guest, have a session between from and to. It runs as
// the studio, and its query selects nothing else of them.
func (s *Service) occupied(ctx context.Context, p tenancy.Principal, from, to time.Time) ([]Occupied, error) {
	out := []Occupied{}
	err := s.db.WithTenant(ctx, rls.System(p.TenantID), func(q *sqlc.Queries) error {
		rows, err := q.ListOccupiedTimes(ctx, sqlc.ListOccupiedTimesParams{ArtistUserID: p.UserID, FromAt: from, ToAt: to, Now: s.now()})
		for _, r := range rows {
			out = append(out, Occupied(r))
		}
		return err
	})
	return out, err
}
