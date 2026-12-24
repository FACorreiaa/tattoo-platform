package agenda

import (
	"context"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// expireDue marks a studio's old requests expired, before a write that sets a slot or changes
// a session, and when the agenda ticks (AgendaTickArgs). It is a transaction of its own, which ends before the write's begins.
//
// It cannot be part of the write's, because it changes sessions of artists whose agenda the
// write does not hold. If it took no agenda, it would hold those rows while the write waits
// for its own artist's, and whoever has that one may be waiting for the rows: to change such a
// session, or to book over it, which appointments_no_overlap makes wait until its change is
// committed. If it took their agendas, the write's own would come after them and out of id
// order. On its own it is one more write in the order of all the others (change): every agenda
// it needs, at once and in id order, then the rows. And the write that follows starts with
// nothing held. So any two writes, of whatever kind, meet at an agenda before either has
// something the other needs.
//
// A request that is past its expiry is so whether or not the write goes through, so nothing is
// lost when it does not. One that expires between the two still has its time: a booking is then
// ErrSlotTaken, and the next try gets it. A change of that very request starts over (change).
func (s *Service) expireDue(ctx context.Context, tenantID uuid.UUID) error {
	return s.db.WithTenantJobs(ctx, rls.System(tenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		return s.expireDueIn(ctx, q, enq, tenantID)
	})
}

// expireDueIn marks the studio's requests past their expiry expired, and queues the mail that
// tells each client, in the caller's transaction, which must hold no agenda and no session yet (expireDue says why). A request
// that another transaction moves away or answers meanwhile is left to it.
func (s *Service) expireDueIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID uuid.UUID) error {
	now := s.now()
	artists, err := q.ListArtistsWithExpiredRequests(ctx, now)
	if err != nil || len(artists) == 0 {
		return err
	}
	if err := lockArtists(ctx, q, tenantID, artists...); err != nil {
		return err
	}
	expired, err := q.ExpireRequests(ctx, sqlc.ExpireRequestsParams{Now: now, ArtistUserIds: artists})
	if err != nil {
		return err
	}
	for i := range expired {
		if err := tellIn(ctx, q, enq, &expired[i], KindExpired); err != nil {
			return err
		}
	}
	return nil
}
