// Package consent owns a client's consent records (planning decision 9) and one-click
// unsubscribe.
//
// consents is append-only: a decision is a new row, and a client's current consent for a
// channel is its latest row. Staff, and guests on the clients assigned to them, record
// decisions with free-text proof; an unsubscribe link records a withdrawal with the proof
// "unsubscribe_link". Like clients, every member read and write runs in the caller's
// scope and Postgres decides what exists: "not found" also means "not yours".
//
// Campaigns must not import this package (features do not import each other). They read
// current consent and mint unsubscribe tokens through the shared queries in
// db/queries/consent.sql (CurrentClientConsents, CurrentClientConsent,
// InsertUnsubscribeToken) with token.New.
package consent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

// WordingVersion is the version of the consent wording the console shows when consent is
// recorded. Every record carries the version current when it was made.
const WordingVersion = "consent-v1"

// ProofUnsubscribeLink is the proof of a withdrawal made through an unsubscribe link.
const ProofUnsubscribeLink = "unsubscribe_link"

// The limits of proof, in characters after trimming, as the CHECK in 00012_consent.sql.
const (
	minProof = 3
	maxProof = 500
)

// Channel is a way a studio reaches a client.
type Channel string

// The channels, as the CHECK in 00012_consent.sql.
const (
	ChannelEmail    Channel = "email"
	ChannelWhatsApp Channel = "whatsapp"
)

// Status is a consent decision.
type Status string

// The decisions, as the CHECK in 00012_consent.sql.
const (
	StatusGranted   Status = "granted"
	StatusWithdrawn Status = "withdrawn"
)

var (
	// ErrNotFound means the caller's scope sees no such client.
	ErrNotFound = errors.New("consent: client not found")
	// ErrBadChannel means a channel that is not email or whatsapp.
	ErrBadChannel = errors.New("consent: bad channel")
	// ErrBadStatus means a status that is not granted or withdrawn.
	ErrBadStatus = errors.New("consent: bad status")
	// ErrBadProof means proof that is not 3 to 500 characters after trimming, or not UTF-8.
	ErrBadProof = errors.New("consent: bad proof")
)

// Record is one consent decision. RecordedBy is nil for a withdrawal through an
// unsubscribe link.
type Record struct {
	ID             uuid.UUID
	Channel        Channel
	Status         Status
	Proof          string
	WordingVersion string
	RecordedBy     *uuid.UUID
	CreatedAt      time.Time
}

// Service records and reads consent through an rls.Runner, never a pool.
type Service struct {
	db *rls.Runner
}

// NewService returns a Service on db.
func NewService(db *rls.Runner) *Service {
	return &Service{db: db}
}

// Record appends a consent decision for a client's channel in p's scope, with the
// current WordingVersion and p's user as the recorder. proof is trimmed. A guest records
// only for clients assigned to them; any other client is ErrNotFound.
func (s *Service) Record(ctx context.Context, p tenancy.Principal, clientID uuid.UUID, channel, status, proof string) (Record, error) {
	ch, st, proof, err := validate(channel, status, proof)
	if err != nil {
		return Record{}, err
	}
	var out Record
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if err := requireClient(ctx, q, clientID); err != nil {
			return err
		}
		row, err := q.InsertConsent(ctx, sqlc.InsertConsentParams{
			TenantID: p.TenantID, ClientID: clientID, Channel: string(ch), Status: string(st),
			Proof: proof, WordingVersion: WordingVersion, RecordedBy: userOf(p),
		})
		out = fromRow(&row)
		return err
	})
	if err != nil {
		return Record{}, wrap("record", err)
	}
	return out, nil
}

// Current returns a client's current consent per channel, in p's scope: the latest record
// of each channel that has one. A channel missing from the map has no consent.
func (s *Service) Current(ctx context.Context, p tenancy.Principal, clientID uuid.UUID) (map[Channel]Record, error) {
	var out map[Channel]Record
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		out, err = current(ctx, q, clientID)
		return err
	})
	if err != nil {
		return nil, wrap("current", err)
	}
	return out, nil
}

// History returns a client's consent records, newest first, in p's scope.
func (s *Service) History(ctx context.Context, p tenancy.Principal, clientID uuid.UUID) ([]Record, error) {
	var out []Record
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		out, err = history(ctx, q, clientID)
		return err
	})
	if err != nil {
		return nil, wrap("history", err)
	}
	return out, nil
}

// CurrentAndHistory is Current and History read in one transaction, so the two agree.
func (s *Service) CurrentAndHistory(ctx context.Context, p tenancy.Principal, clientID uuid.UUID) (map[Channel]Record, []Record, error) {
	var cur map[Channel]Record
	var hist []Record
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		if cur, err = current(ctx, q, clientID); err != nil {
			return err
		}
		hist, err = history(ctx, q, clientID)
		return err
	})
	if err != nil {
		return nil, nil, wrap("current and history", err)
	}
	return cur, hist, nil
}

func current(ctx context.Context, q *sqlc.Queries, clientID uuid.UUID) (map[Channel]Record, error) {
	if err := requireClient(ctx, q, clientID); err != nil {
		return nil, err
	}
	rows, err := q.CurrentClientConsents(ctx, clientID)
	if err != nil {
		return nil, err
	}
	out := make(map[Channel]Record, len(rows))
	for i := range rows {
		out[Channel(rows[i].Channel)] = fromRow(&rows[i])
	}
	return out, nil
}

func history(ctx context.Context, q *sqlc.Queries, clientID uuid.UUID) ([]Record, error) {
	if err := requireClient(ctx, q, clientID); err != nil {
		return nil, err
	}
	rows, err := q.ListClientConsents(ctx, clientID)
	if err != nil {
		return nil, err
	}
	out := make([]Record, 0, len(rows))
	for i := range rows {
		out = append(out, fromRow(&rows[i]))
	}
	return out, nil
}

// validate checks a decision as a member enters it and returns proof trimmed.
func validate(channel, status, proof string) (Channel, Status, string, error) {
	ch := Channel(channel)
	if !ch.valid() {
		return "", "", "", ErrBadChannel
	}
	st := Status(status)
	if st != StatusGranted && st != StatusWithdrawn {
		return "", "", "", ErrBadStatus
	}
	proof = strings.TrimSpace(proof)
	// Characters, as Postgres length() counts them.
	if n := utf8.RuneCountInString(proof); !utf8.ValidString(proof) || n < minProof || n > maxProof {
		return "", "", "", ErrBadProof
	}
	return ch, st, proof, nil
}

func (c Channel) valid() bool {
	return c == ChannelEmail || c == ChannelWhatsApp
}

// requireClient returns ErrNotFound when the scope does not see the client. Checking first
// also turns what would be a policy refusal (a guest) or a foreign key error (an unknown
// id) on insert into ErrNotFound.
func requireClient(ctx context.Context, q *sqlc.Queries, clientID uuid.UUID) error {
	visible, err := q.ClientVisible(ctx, clientID)
	if err != nil {
		return err
	}
	if !visible {
		return ErrNotFound
	}
	return nil
}

func fromRow(r *sqlc.Consent) Record {
	return Record{
		ID: r.ID, Channel: Channel(r.Channel), Status: Status(r.Status), Proof: r.Proof,
		WordingVersion: r.WordingVersion, RecordedBy: r.RecordedBy, CreatedAt: r.CreatedAt,
	}
}

func userOf(p tenancy.Principal) *uuid.UUID {
	if p.UserID == uuid.Nil {
		return nil
	}
	return &p.UserID
}

// isNoRows reports pgx.ErrNoRows.
func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// wrap prefixes err with the operation; errors.Is still finds the sentinels. nil stays
// nil.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("consent: %s: %w", op, err)
}
