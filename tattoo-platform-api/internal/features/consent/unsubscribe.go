package consent

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/token"
)

// ErrTokenNotFound means no unsubscribe link has this token, or the token is malformed.
var ErrTokenNotFound = errors.New("consent: unsubscribe token not found")

// Unsubscribe is what an unsubscribe link is for, as the public page shows it: the studio
// and the channel, never the client. Done is true when the client's current consent for
// the channel is withdrawn.
type Unsubscribe struct {
	StudioName string
	Channel    Channel
	Done       bool
}

// MintUnsubscribe stores a new unsubscribe token for a client's channel on q and returns
// the raw token for the link. It is InsertUnsubscribeToken with token.New; campaigns,
// which cannot import this package, make the same two calls inside their send job's
// transaction.
func MintUnsubscribe(ctx context.Context, q *sqlc.Queries, studioID, clientID uuid.UUID, channel Channel) (string, error) {
	raw, hash := token.New()
	err := q.InsertUnsubscribeToken(ctx, sqlc.InsertUnsubscribeTokenParams{
		TokenHash: hash, StudioID: studioID, ClientID: clientID, Channel: string(channel),
	})
	if err != nil {
		return "", wrap("mint unsubscribe", err)
	}
	return raw, nil
}

// LookupUnsubscribe says what the link raw is for, and whether the client has already
// withdrawn consent for its channel. It never writes, and never stamps used_at: a mail
// scanner following the link must unsubscribe no one.
func (s *Service) LookupUnsubscribe(ctx context.Context, raw string) (Unsubscribe, error) {
	tok, err := s.resolve(ctx, raw)
	if err != nil {
		return Unsubscribe{}, err
	}
	out := Unsubscribe{StudioName: tok.StudioName, Channel: Channel(tok.Channel)}
	err = s.db.WithTenant(ctx, rls.System(tok.StudioID), func(q *sqlc.Queries) error {
		var err error
		out.Done, err = withdrawn(ctx, q, tok.ClientID, tok.Channel)
		return err
	})
	if err != nil {
		return Unsubscribe{}, wrap("lookup unsubscribe", err)
	}
	return out, nil
}

// Unsubscribe withdraws the consent of the link's client for the link's channel, unless
// it is withdrawn already, and returns Done: true.
//
// A Global read resolves the token to its studio; everything else is one transaction in
// that studio's system scope. It first stamps used_at, which locks the token row, so
// concurrent requests through one link run one after the other and the second reads the
// first one's withdrawal. The withdrawal carries the proof "unsubscribe_link" and no
// recorder.
func (s *Service) Unsubscribe(ctx context.Context, raw string) (Unsubscribe, error) {
	tok, err := s.resolve(ctx, raw)
	if err != nil {
		return Unsubscribe{}, err
	}
	out := Unsubscribe{StudioName: tok.StudioName, Channel: Channel(tok.Channel)}
	err = s.db.WithTenant(ctx, rls.System(tok.StudioID), func(q *sqlc.Queries) error {
		used, err := q.UseUnsubscribeToken(ctx, sqlc.UseUnsubscribeTokenParams{TokenHash: token.Hash(raw), StudioID: tok.StudioID})
		if isNoRows(err) {
			return ErrTokenNotFound // the client was deleted since the Global read
		}
		if err != nil {
			return err
		}
		done, err := withdrawn(ctx, q, used.ClientID, used.Channel)
		if err != nil || done {
			return err
		}
		_, err = q.InsertConsent(ctx, sqlc.InsertConsentParams{
			TenantID: tok.StudioID, ClientID: used.ClientID, Channel: used.Channel, Status: string(StatusWithdrawn),
			Proof: ProofUnsubscribeLink, WordingVersion: WordingVersion,
		})
		return err
	})
	if err != nil {
		return Unsubscribe{}, wrap("unsubscribe", err)
	}
	out.Done = true
	return out, nil
}

// resolve reads the token's studio, client and channel before the tenant is known. A
// malformed token is ErrTokenNotFound without a lookup.
func (s *Service) resolve(ctx context.Context, raw string) (sqlc.GetUnsubscribeTokenRow, error) {
	if !token.WellFormed(raw) {
		return sqlc.GetUnsubscribeTokenRow{}, ErrTokenNotFound
	}
	var tok sqlc.GetUnsubscribeTokenRow
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		tok, err = q.GetUnsubscribeToken(ctx, token.Hash(raw))
		if isNoRows(err) {
			return ErrTokenNotFound
		}
		return err
	})
	if err != nil {
		return sqlc.GetUnsubscribeTokenRow{}, wrap("resolve unsubscribe", err)
	}
	return tok, nil
}

// withdrawn reports whether the client's current consent for channel is withdrawn.
func withdrawn(ctx context.Context, q *sqlc.Queries, clientID uuid.UUID, channel string) (bool, error) {
	cur, err := q.CurrentClientConsent(ctx, sqlc.CurrentClientConsentParams{ClientID: clientID, Channel: channel})
	if isNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return cur.Status == string(StatusWithdrawn), nil
}
