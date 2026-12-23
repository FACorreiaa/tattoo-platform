package vip

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// RecordKeptIn records what a finished session adds to a client's ledger, a kept booking
// and a session worth valueCents, both dated at and by the member by, in the caller's
// transaction. It returns their ids, for VoidIn. The limits are RecordEvent's: a refused
// value (ErrBadValue) or date is an error, and the caller must roll back. One recompute is
// enqueued for the client, and one for their referrer.
func (s *Service) RecordKeptIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID, clientID uuid.UUID, valueCents int64, at time.Time, by uuid.UUID) ([]uuid.UUID, error) {
	referrer, err := clientReferrer(ctx, q, clientID)
	if err != nil {
		return nil, wrap("record kept", err)
	}
	var ids []uuid.UUID
	for _, in := range []EventInput{
		{Kind: KindBookingKept, OccurredAt: at},
		{Kind: KindSession, ValueCents: valueCents, OccurredAt: at},
	} {
		if _, err := validate(&in, s.now()); err != nil {
			return nil, wrap("record kept", err)
		}
		row, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{
			TenantID: tenantID, ClientID: clientID, Kind: in.Kind, ValueCents: in.ValueCents, OccurredAt: in.OccurredAt, CreatedBy: author(by),
		})
		if err != nil {
			return nil, wrap("record kept", err)
		}
		ids = append(ids, row.ID)
	}
	return ids, wrap("record kept", enqueueRecomputes(ctx, enq, tenantID, clientID, referrer, KindSession))
}

// VoidIn voids events RecordKeptIn recorded for a client, by the member by, in the caller's
// transaction, and enqueues the same recomputes. One already voided, by hand or by a
// transaction that commits first, is left as it is; with nothing left to void nothing is
// enqueued, since whoever voided them did it.
func (s *Service) VoidIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID, clientID uuid.UUID, eventIDs []uuid.UUID, by uuid.UUID) error {
	referrer, err := clientReferrer(ctx, q, clientID)
	if err != nil {
		return wrap("void", err)
	}
	n, err := q.VoidClientEvents(ctx, sqlc.VoidClientEventsParams{
		OccurredAt: s.now(), CreatedBy: author(by), ClientID: clientID, EventIds: eventIDs,
	})
	if err != nil || n == 0 {
		return wrap("void", err)
	}
	return wrap("void", enqueueRecomputes(ctx, enq, tenantID, clientID, referrer, KindSession))
}
