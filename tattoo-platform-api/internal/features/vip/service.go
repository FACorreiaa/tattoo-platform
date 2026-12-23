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
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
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
	// maxValueCents is the largest value an event may carry, €10M: no tattoo costs more,
	// and the spend points of many such events still fit a score.
	maxValueCents = 1_000_000_000
	// maxTiers is how many tiers a studio may have (00011_vip_tier_cap.sql): DESIGN.md
	// has a token for each of four ranks.
	maxTiers = 4
	// The limits of a tier's fields, as the CHECKs in 00010_vip.sql.
	maxTierName     = 30
	maxTierPerks    = 200
	maxTierDiscount = 50
	// oneVoidIndex is the unique index allowing one void per event.
	oneVoidIndex = "client_events_one_void"
)

var (
	// ErrNotFound means the caller's scope sees no such client, or no such event of it.
	ErrNotFound = errors.New("vip: not found")
	// ErrEventNotFound is the ErrNotFound for an event: the client is visible, but it
	// has no such event, or the event is one the caller may not void (another author's,
	// for a guest). errors.Is(err, ErrNotFound) holds for it too.
	ErrEventNotFound = fmt.Errorf("%w: event", ErrNotFound)
	// ErrBadKind means the kind is not one a member records. A void is not recorded
	// with RecordEvent: use VoidEvent.
	ErrBadKind = errors.New("vip: bad event kind")
	// ErrBadValue means a negative value, one over €10M, or a value on a kind that has
	// none (booking_kept, reply).
	ErrBadValue = errors.New("vip: bad event value")
	// ErrFuture means occurred_at is more than a day ahead.
	ErrFuture = errors.New("vip: event too far in the future")
	// ErrBadNote means a note longer than 200 characters, or not UTF-8.
	ErrBadNote = errors.New("vip: bad event note")
	// ErrAlreadyVoided means the event has been voided already.
	ErrAlreadyVoided = errors.New("vip: event already voided")
	// ErrBadTiers means tiers that ReplaceTiers refuses: see validateTiers.
	ErrBadTiers = errors.New("vip: bad tiers")
	// ErrStaffOnly means a guest asked for scores, the ranking or tiers. The HTTP access
	// guard refuses these first; the policies would show a guest nothing anyway.
	ErrStaffOnly = errors.New("vip: staff only")
	// ErrOwnerOnly means someone other than the owner tried to replace the tiers. The
	// HTTP access guard refuses this first; the policies alone would let any staff.
	ErrOwnerOnly = errors.New("vip: owner only")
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

// TierRef names a tier by rank and name.
type TierRef struct {
	Rank int
	Name string
}

// ClientScore is a client's score as last computed, its components and its tier. A
// client not scored yet has zero components, no tier and a nil ComputedAt.
type ClientScore struct {
	Components Components
	Tier       *TierRef
	ComputedAt *time.Time
}

// RankEntry is one client of the ranking. Rank counts from 1.
type RankEntry struct {
	Rank         int
	ClientID     uuid.UUID
	Name         string
	Score        int
	Tier         *TierRef
	LastActivity *time.Time
}

// TierCount is how many clients hold a tier.
type TierCount struct {
	Tier  TierRef
	Count int
}

// Distribution is how many clients hold each tier, by rank, and how many hold none.
type Distribution struct {
	Tiers    []TierCount
	Untiered int
}

// TierInput is a tier as the owner enters it. Name and Perks are trimmed.
type TierInput struct {
	Rank        int
	Name        string
	MinScore    int
	DiscountPct int
	Perks       string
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
func (s *Service) RecordEvent(ctx context.Context, p tenancy.Principal, clientID uuid.UUID, in EventInput) (LedgerEntry, error) {
	note, err := validate(&in, s.now())
	if err != nil {
		return LedgerEntry{}, err
	}
	var out LedgerEntry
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
		out = LedgerEntry{ID: row.ID, Kind: row.Kind, ValueCents: row.ValueCents, OccurredAt: row.OccurredAt}
		if row.Note != nil {
			out.Note = *row.Note
		}
		return enqueueRecomputes(ctx, enq, p.TenantID, clientID, referrer, row.Kind)
	})
	if err != nil {
		return LedgerEntry{}, wrap("record event", err)
	}
	return out, nil
}

// VoidEvent cancels an event of a client by appending a void row that names it, and
// enqueues the recomputes RecordEvent would. A client the scope does not see is
// ErrNotFound. An event that is not this client's, is itself a void, or, for a guest, was
// recorded by someone else, is ErrEventNotFound: a guest is not told that another
// author's event exists. One voided already is ErrAlreadyVoided.
//
// Staff void any event. A guest voids only the events they recorded: a void is
// irreversible and lowers the client's score, and RLS cannot see who wrote a row.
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
			return ErrEventNotFound
		case err != nil:
			return err
		case !isStaff(p) && (ev.CreatedBy == nil || *ev.CreatedBy != p.UserID):
			return ErrEventNotFound
		case ev.Kind == KindVoid:
			return ErrEventNotFound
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

// Score returns a client's score, components and tier, as last computed, in p's scope.
// Staff only.
func (s *Service) Score(ctx context.Context, p tenancy.Principal, clientID uuid.UUID) (ClientScore, error) {
	if !isStaff(p) {
		return ClientScore{}, ErrStaffOnly
	}
	var out ClientScore
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if _, err := clientReferrer(ctx, q, clientID); err != nil {
			return err
		}
		row, err := q.GetClientScoreWithTier(ctx, clientID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // not scored yet
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(row.Components, &out.Components); err != nil {
			return err
		}
		out.Tier = tierRef(row.TierRank, row.TierName)
		out.ComputedAt = &row.ComputedAt
		return nil
	})
	if err != nil {
		return ClientScore{}, wrap("score", err)
	}
	return out, nil
}

// Ranking returns the studio's top 20 clients by score, ties by name then id; a client
// not scored yet counts as 0. With tattooed, only clients with a counted session. Staff
// only.
func (s *Service) Ranking(ctx context.Context, p tenancy.Principal, tattooed bool) ([]RankEntry, error) {
	if !isStaff(p) {
		return nil, ErrStaffOnly
	}
	var out []RankEntry
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		rows, err := q.VipRanking(ctx, tattooed)
		if err != nil {
			return err
		}
		out = make([]RankEntry, 0, len(rows))
		for i, r := range rows {
			e := RankEntry{Rank: i + 1, ClientID: r.ID, Name: r.Name, Score: int(r.Score), Tier: tierRef(r.TierRank, r.TierName)}
			if r.Components != nil {
				var c Components
				if err := json.Unmarshal(r.Components, &c); err != nil {
					return err
				}
				e.LastActivity = c.LastActivity
			}
			out = append(out, e)
		}
		return nil
	})
	if err != nil {
		return nil, wrap("ranking", err)
	}
	return out, nil
}

// Distribution counts the clients holding each tier, every tier included, and those
// holding none. Staff only.
func (s *Service) Distribution(ctx context.Context, p tenancy.Principal) (Distribution, error) {
	if !isStaff(p) {
		return Distribution{}, ErrStaffOnly
	}
	var out Distribution
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		rows, err := q.VipTierCounts(ctx)
		if err != nil {
			return err
		}
		out.Tiers = make([]TierCount, 0, len(rows))
		for _, r := range rows {
			out.Tiers = append(out.Tiers, TierCount{Tier: TierRef{Rank: int(r.Rank), Name: r.Name}, Count: int(r.Clients)})
		}
		n, err := q.CountUntieredClients(ctx)
		out.Untiered = int(n)
		return err
	})
	if err != nil {
		return Distribution{}, wrap("distribution", err)
	}
	return out, nil
}

// Tiers returns the studio's tiers by rank. Staff only.
func (s *Service) Tiers(ctx context.Context, p tenancy.Principal) ([]Tier, error) {
	if !isStaff(p) {
		return nil, ErrStaffOnly
	}
	var out []Tier
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		out, err = listTiers(ctx, q)
		return err
	})
	if err != nil {
		return nil, wrap("tiers", err)
	}
	return out, nil
}

// ReplaceTiers makes in the studio's tiers and enqueues a recompute of every client's
// score in the same transaction. Owner only.
//
// A rank that exists keeps its id, since campaign drafts name tiers by id; ranks above
// len(in) are deleted, and a client holding one has no tier until the recompute. The
// upserts are ordered so that no intermediate state repeats a minimum, which
// UNIQUE (tenant_id, min_score) would refuse: see upsertOrder.
func (s *Service) ReplaceTiers(ctx context.Context, p tenancy.Principal, in []TierInput) ([]Tier, error) {
	if p.Role != "owner" {
		return nil, ErrOwnerOnly
	}
	tiers, err := validateTiers(in)
	if err != nil {
		return nil, err
	}
	var out []Tier
	err = s.db.WithTenantJobs(ctx, p.Scope(), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		if err := q.LockVipTiers(ctx, p.TenantID); err != nil {
			return err
		}
		existing, err := q.ListVipTiers(ctx)
		if err != nil {
			return err
		}
		if err := q.DeleteVipTiersAbove(ctx, int16(len(tiers))); err != nil { //nolint:gosec // G115: at most maxTiers
			return err
		}
		old := map[int]int{}
		for _, e := range existing {
			if int(e.Rank) <= len(tiers) {
				old[int(e.Rank)] = int(e.MinScore)
			}
		}
		for _, i := range upsertOrder(tiers, old) {
			t := tiers[i]
			if _, err := q.UpsertVipTier(ctx, sqlc.UpsertVipTierParams{
				TenantID: p.TenantID, Rank: int16(t.Rank), Name: t.Name, MinScore: int32(t.MinScore), //nolint:gosec // G115: validateTiers bounds them
				DiscountPct: int16(t.DiscountPct), Perks: t.Perks, //nolint:gosec // G115: validateTiers bounds it
			}); err != nil {
				return err
			}
		}
		if err := enq.Enqueue(ctx, RecomputeTenantScoresArgs{TenantID: p.TenantID}, nil); err != nil {
			return err
		}
		out, err = listTiers(ctx, q)
		return err
	})
	if err != nil {
		return nil, wrap("replace tiers", err)
	}
	return out, nil
}

// validateTiers returns in sorted by rank, trimmed, or ErrBadTiers. There are 1 to 4
// tiers, ranked exactly 1 to n; minScore is above 0, fits an int, and rises strictly with
// rank; a name is 1 to 30 characters and perks at most 200, neither with a control
// character (Postgres refuses a NUL); discountPct is 0 to 50.
func validateTiers(in []TierInput) ([]TierInput, error) {
	if len(in) < 1 || len(in) > maxTiers {
		return nil, ErrBadTiers
	}
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b TierInput) int { return a.Rank - b.Rank })
	for i := range out {
		t := &out[i]
		t.Name, t.Perks = strings.TrimSpace(t.Name), strings.TrimSpace(t.Perks)
		switch {
		case t.Rank != i+1,
			t.MinScore < 1, t.MinScore > math.MaxInt32,
			i > 0 && t.MinScore <= out[i-1].MinScore,
			t.DiscountPct < 0, t.DiscountPct > maxTierDiscount,
			!plainText(t.Name, 1, maxTierName),
			!plainText(t.Perks, 0, maxTierPerks):
			return nil, ErrBadTiers
		}
	}
	return out, nil
}

// plainText says whether s is valid UTF-8 of min to max characters with no control
// character.
func plainText(s string, minLen, maxLen int) bool {
	n := utf8.RuneCountInString(s)
	return utf8.ValidString(s) && n >= minLen && n <= maxLen && !strings.ContainsFunc(s, unicode.IsControl)
}

// upsertOrder is the order in which to write tiers (sorted by rank) over old, the
// minimum of each existing rank that survives, so that no write repeats a minimum
// another row holds at that moment. First the ranks whose minimum does not change; then
// those that fall, lowest rank first; then those that rise, highest rank first; then the
// new ranks. A falling rank can only collide with a lower rank that falls too, and a
// rising one with a higher rank that rises too, both of which go first; new ranks come
// once every surviving row holds its new, distinct, minimum.
func upsertOrder(tiers []TierInput, old map[int]int) []int {
	var same, falling, rising, added []int
	for i, t := range tiers {
		prev, ok := old[t.Rank]
		switch {
		case !ok:
			added = append(added, i)
		case t.MinScore == prev:
			same = append(same, i)
		case t.MinScore < prev:
			falling = append(falling, i)
		default:
			rising = append(rising, i)
		}
	}
	slices.Reverse(rising)
	return slices.Concat(same, falling, rising, added)
}

func listTiers(ctx context.Context, q *sqlc.Queries) ([]Tier, error) {
	rows, err := q.ListVipTiers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Tier, 0, len(rows))
	for _, t := range rows {
		out = append(out, Tier{
			ID: t.ID, Rank: int(t.Rank), Name: t.Name, MinScore: int(t.MinScore),
			DiscountPct: int(t.DiscountPct), Perks: t.Perks,
		})
	}
	return out, nil
}

func tierRef(rank *int16, name *string) *TierRef {
	if rank == nil || name == nil {
		return nil
	}
	return &TierRef{Rank: int(*rank), Name: *name}
}

func isStaff(p tenancy.Principal) bool {
	switch p.Role {
	case "owner", "artist", "assistant":
		return true
	}
	return false
}

// EnsureDefaultTiers gives a studio the default tiers, with perks in locale, if it has
// no tiers at all. A studio that has tiers, its own or the defaults, is left alone, so
// calling it again changes nothing. It runs as the system scope, not as a member.
// cmd/create-studio and cmd/seed call it. The API creates no studios, and the VIP page's
// tier editor starts a studio with no tiers from one blank row, not from these defaults,
// so any other path that creates studios must call it too.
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
		if in.ValueCents < 0 || in.ValueCents > maxValueCents {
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

func userOf(p tenancy.Principal) *uuid.UUID { return author(p.UserID) }

// author is who an event is recorded by, nil for no one.
func author(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// wrap prefixes err with the operation; errors.Is still finds the sentinels. nil stays
// nil.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("vip: %s: %w", op, err)
}
