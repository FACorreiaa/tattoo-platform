package vip_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/rls"
)

func TestRecordKeptAndVoid(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "studio-a")
	owner := f.member(t, a, "owner")
	referrer := f.client(t, a, uuid.Nil, nil)
	client, other := f.client(t, a, uuid.Nil, &referrer), f.client(t, a, uuid.Nil, nil)
	at := testNow.Add(-3 * time.Hour)
	in := func(fn func(q *sqlc.Queries, enq rls.Enqueuer) error) error {
		return f.runner.WithTenantJobs(ctx, owner.Scope(), fn)
	}
	record := func(value int64) (ids []uuid.UUID, err error) {
		err = in(func(q *sqlc.Queries, enq rls.Enqueuer) error {
			var err error
			ids, err = f.svc.RecordKeptIn(ctx, q, enq, a, client, value, at, owner.UserID)
			return err
		})
		return ids, err
	}
	void := func(client uuid.UUID, ids []uuid.UUID) error {
		return in(func(q *sqlc.Queries, enq rls.Enqueuer) error {
			if err := f.svc.VoidIn(ctx, q, enq, a, client, ids, owner.UserID); err != nil {
				return err
			}
			// The caller's transaction still works.
			_, err := q.ClientVisible(ctx, client)
			return err
		})
	}
	open := func() (kinds map[string]int64) {
		t.Helper()
		entries, err := f.svc.ListEvents(ctx, owner, client)
		if err != nil {
			t.Fatal(err)
		}
		kinds = map[string]int64{}
		for _, e := range entries {
			if !e.Voided {
				kinds[e.Kind] = e.ValueCents
				if !e.OccurredAt.Equal(at) {
					t.Errorf("%s dated %v, want %v", e.Kind, e.OccurredAt, at)
				}
			}
		}
		return kinds
	}

	ids, err := record(12000)
	if err != nil || len(ids) != 2 {
		t.Fatalf("recorded %d events, err = %v", len(ids), err)
	}
	if got := open(); len(got) != 2 || got[vip.KindSession] != 12000 || got[vip.KindBookingKept] != 0 {
		t.Fatalf("ledger %v", got)
	}
	f.requireWorked(t, 2) // the client's, and the referrer's

	// Another client's events are not voided under this one's name.
	if err := void(other, ids); err != nil {
		t.Fatal(err)
	}
	if len(open()) != 2 {
		t.Fatal("voided through another client")
	}
	f.requireWorked(t, 0)

	// One of the two is void already.
	if err := f.svc.VoidEvent(ctx, owner, client, ids[0]); err != nil {
		t.Fatal(err)
	}
	f.requireWorked(t, 1)
	if err := void(client, ids); err != nil {
		t.Fatalf("with one voided by hand: %v", err)
	}
	if got := open(); len(got) != 0 {
		t.Fatalf("still counted: %v", got)
	}
	f.requireWorked(t, 2)
	if err := void(client, ids); err != nil {
		t.Fatalf("with both voided: %v", err)
	}
	f.requireWorked(t, 0)

	for _, value := range []int64{-1, 1_000_000_001} {
		if _, err := record(value); !errors.Is(err, vip.ErrBadValue) {
			t.Errorf("a value of %d: err = %v, want ErrBadValue", value, err)
		}
	}
	if got := open(); len(got) != 0 {
		t.Errorf("a refused value left %v", got)
	}
	if _, err := record(1_000_000_000); err != nil {
		t.Errorf("the highest value: %v", err)
	}
}
