package clients

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
)

// Contact is someone who may be a client already, as a lead or a booking names them. The
// contacts are normalised (internal/platform/contact); "" is none.
type Contact struct{ Name, Email, Phone, Instagram, Locale, Source string }

// MatchOrCreateIn finds a client by email, phone, then Instagram, or creates one, in the
// caller's transaction. A client that is found stays as it is. One that is created is
// assigned to nobody: that is the caller's to do.
//
// Only the email is unique, so two transactions at once with one new phone or handle and
// no email make two clients; what else serialises them is the caller's.
func MatchOrCreateIn(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, c Contact) (id uuid.UUID, created bool, err error) {
	contacts := sqlc.FindClientByContactParams{
		Email: optional(c.Email), PhoneE164: optional(c.Phone), InstagramHandle: optional(c.Instagram),
	}
	client, err := q.FindClientByContact(ctx, contacts)
	if !errors.Is(err, pgx.ErrNoRows) {
		return client.ID, false, err
	}
	client, err = q.CreateClientFromIntake(ctx, sqlc.CreateClientFromIntakeParams{
		TenantID: tenantID, Name: c.Name, Email: contacts.Email, PhoneE164: contacts.PhoneE164,
		InstagramHandle: contacts.InstagramHandle, Locale: optional(c.Locale), Source: optional(c.Source),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// The email was taken since we looked: that client is the match.
		client, err = q.FindClientByContact(ctx, contacts)
		return client.ID, false, err
	}
	return client.ID, err == nil, err
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
