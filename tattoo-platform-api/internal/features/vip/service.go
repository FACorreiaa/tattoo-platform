// Package vip owns a client's activity ledger, the studio's VIP tiers and each client's
// computed score (planning decision 5): they change together.
//
// The ledger, client_events, is append-only. Recording an event or voiding one enqueues a
// recompute in the same transaction; the job reads the whole ledger again and writes
// client_scores as the system scope, so a guest who records a session on their client
// never needs, or gets, access to scores. Referrals are derived when a score is computed,
// never written to the referrer's ledger.
//
// Like clients, every read and write runs in the caller's scope and Postgres decides what
// exists: "not found" also means "not yours".
package vip

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

const (
	// maxAhead is how far in the future an event may be dated: a booking kept tonight
	// recorded this morning in another time zone, not next month's session.
	maxAhead = day
	// maxNote is the longest note, in characters, as the CHECK in 00010_vip.sql.
	maxNote = 200
	// oneVoidIndex is the unique index allowing one void per event.
	oneVoidIndex = "client_events_one_void"
)

var (
	// ErrNotFound means the caller's scope sees no such client, or no such event of it.
	ErrNotFound = errors.New("vip: not found")
	// ErrBadKind means the kind is not one a member records. A void is not recorded
	// with RecordEvent: use VoidEvent.
	ErrBadKind = errors.New("vip: bad event kind")
	// ErrBadValue means a negative value, or a value on a kind that has none
	// (booking_kept, reply).
	ErrBadValue = errors.New("vip: bad event value")
	// ErrFuture means occurred_at is more than a day ahead.
	ErrFuture = errors.New("vip: event too far in the future")
	// ErrBadNote means a note longer than 200 characters, or not UTF-8.
	ErrBadNote = errors.New("vip: bad event note")
	// ErrAlreadyVoided means the event has been voided already.
	ErrAlreadyVoided = errors.New("vip: event already voided")
)

// EventInput is an event as a member records it. A zero OccurredAt means now. Note is
// trimmed; blank is none.
type EventInput struct {
	Kind       string
	ValueCents int64
	OccurredAt time.Time
	Note       string
}

// LedgerEntry is one event of a client's ledger as the API shows it. Void rows are not
// entries; the event they cancel is marked Voided.
type LedgerEntry struct {
	ID         uuid.UUID
	Kind       string
	ValueCents int64
	OccurredAt time.Time
	Note       string
	Voided     bool
}

// Service manages the ledger, tiers and scores through an rls.Runner, never a pool. The
// runner must have a job inserter (rls.Runner.WithJobs).
type Service struct {
	db  *rls.Runner
	now func() time.Time
}

// NewService returns a Service on db. now is the clock for scoring and for the future
// check; production passes time.Now.
func NewService(db *rls.Runner, now func() time.Time) *Service {
	return &Service{db: db, now: now}
}

// RecordEvent appends an event to a client's ledger in p's scope and enqueues the
// client's recompute, and the referrer's when the event is a session of a referred
// client. A guest records only on clients assigned to them; any other client is
// ErrNotFound.
func (s *Service) RecordEvent(ctx context.Context, p tenancy.Principal, clientID uuid.UUID, in EventInput) (Event, error) {
	note, err := validate(&in, s.now())
	if err != nil {
		return Event{}, err
	}
	var out Event
	err = s.db.WithTenantJobs(ctx, p.Scope(), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		referrer, err := clientReferrer(ctx, q, clientID)
		if err != nil {
			return err
		}
		row, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{
			TenantID: p.TenantID, ClientID: clientID, Kind: in.Kind, ValueCents: in.ValueCents,
			OccurredAt: in.OccurredAt, Note: note, CreatedBy: userOf(p),
		})
		if err != nil {
			return err
		}
		out = Event{ID: row.ID, Kind: row.Kind, ValueCents: row.ValueCents, OccurredAt: row.OccurredAt}
		return enqueueRecomputes(ctx, enq, p.TenantID, clientID, referrer, row.Kind)
	})
	if err != nil {
		return Event{}, wrap("record event", err)
	}
	return out, nil
}

// VoidEvent cancels an event of a client by appending a void row that names it, and
// enqueues the recomputes RecordEvent would. An event that is not this client's, or is
// itself a void, is ErrNotFound; one voided already is ErrAlreadyVoided.
func (s *Service) VoidEvent(ctx context.Context, p tenancy.Principal, clientID, eventID uuid.UUID) error {
	now := s.now()
	err := s.db.WithTenantJobs(ctx, p.Scope(), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		referrer, err := clientReferrer(ctx, q, clientID)
		if err != nil {
			return err
		}
		ev, err := q.GetClientEvent(ctx, sqlc.GetClientEventParams{ClientID: clientID, ID: eventID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return err
		case ev.Kind == KindVoid:
			return ErrNotFound
		case ev.Voided:
			return ErrAlreadyVoided
		}
		if _, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{
			TenantID: p.TenantID, ClientID: clientID, Kind: KindVoid, OccurredAt: now,
			VoidsEventID: &eventID, CreatedBy: userOf(p),
		}); err != nil {
			// A concurrent void got there first.
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == oneVoidIndex {
				return ErrAlreadyVoided
			}
			return err
		}
		return enqueueRecomputes(ctx, enq, p.TenantID, clientID, referrer, ev.Kind)
	})
	return wrap("void event", err)
}

// ListEvents returns a client's ledger, newest first, in p's scope.
func (s *Service) ListEvents(ctx context.Context, p tenancy.Principal, clientID uuid.UUID) ([]LedgerEntry, error) {
	var out []LedgerEntry
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if _, err := clientReferrer(ctx, q, clientID); err != nil {
			return err
		}
		rows, err := q.ListClientEvents(ctx, clientID)
		if err != nil {
			return err
		}
		out = make([]LedgerEntry, 0, len(rows))
		for _, r := range rows {
			e := LedgerEntry{ID: r.ID, Kind: r.Kind, ValueCents: r.ValueCents, OccurredAt: r.OccurredAt, Voided: r.Voided}
			if r.Note != nil {
				e.Note = *r.Note
			}
			out = append(out, e)
		}
		return nil
	})
	if err != nil {
		return nil, wrap("list events", err)
	}
	return out, nil
}

// EnsureDefaultTiers gives a studio the default tiers, with perks in locale, if it has
// no tiers at all. A studio that has tiers, its own or the defaults, is left alone, so
// calling it again changes nothing. It runs as the system scope: the seed and studio
// creation call it, not a member.
func (s *Service) EnsureDefaultTiers(ctx context.Context, tenantID uuid.UUID, locale string) error {
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		existing, err := q.ListVipTiers(ctx)
		if err != nil || len(existing) > 0 {
			return err
		}
		for _, t := range DefaultTiers(locale) {
			rank, minScore, pct := int16(t.Rank), int32(t.MinScore), int16(t.DiscountPct) //nolint:gosec // G115: DefaultTiers holds small constants
			if err := q.InsertVipTier(ctx, sqlc.InsertVipTierParams{
				TenantID: tenantID, Rank: rank, Name: t.Name, MinScore: minScore, DiscountPct: pct, Perks: t.Perks,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return wrap("ensure default tiers", err)
}

// validate checks in against now, fills in a zero OccurredAt, and returns the note as
// stored.
func validate(in *EventInput, now time.Time) (*string, error) {
	switch in.Kind {
	case KindSession, KindShopPurchase:
		if in.ValueCents < 0 {
			return nil, ErrBadValue
		}
	case KindBookingKept, KindReply:
		if in.ValueCents != 0 {
			return nil, ErrBadValue
		}
	default:
		return nil, ErrBadKind
	}
	if in.OccurredAt.IsZero() {
		in.OccurredAt = now
	}
	if in.OccurredAt.After(now.Add(maxAhead)) {
		return nil, ErrFuture
	}
	note := strings.TrimSpace(in.Note)
	if !utf8.ValidString(note) || utf8.RuneCountInString(note) > maxNote {
		return nil, ErrBadNote
	}
	if note == "" {
		return nil, nil
	}
	return &note, nil
}

// clientReferrer returns the client's referrer, or ErrNotFound when the scope does not
// see the client. Reading it first also turns what would be a policy refusal (a guest)
// or a foreign key error (an unknown id) on insert into ErrNotFound.
func clientReferrer(ctx context.Context, q *sqlc.Queries, clientID uuid.UUID) (*uuid.UUID, error) {
	ref, err := q.ClientReferrer(ctx, clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return ref, err
}

// enqueueRecomputes enqueues the client's recompute and, for a session of a referred
// client, the referrer's: a session is what converts a referral. The referrer may be a
// client the caller cannot see; the job runs as the system scope.
func enqueueRecomputes(ctx context.Context, enq rls.Enqueuer, tenantID, clientID uuid.UUID, referrer *uuid.UUID, kind string) error {
	if err := enq.Enqueue(ctx, RecomputeClientScoreArgs{TenantID: tenantID, ClientID: clientID}, nil); err != nil {
		return err
	}
	if referrer == nil || kind != KindSession {
		return nil
	}
	return enq.Enqueue(ctx, RecomputeClientScoreArgs{TenantID: tenantID, ClientID: *referrer}, nil)
}

func userOf(p tenancy.Principal) *uuid.UUID {
	if p.UserID == uuid.Nil {
		return nil
	}
	return &p.UserID
}

// wrap prefixes err with the operation; errors.Is still finds the sentinels. nil stays
// nil.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("vip: %s: %w", op, err)
}
