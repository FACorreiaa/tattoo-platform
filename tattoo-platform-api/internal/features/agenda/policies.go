package agenda

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
)

// The limits of a studio's policies, as the CHECKs of studio_policies.
const (
	maxPolicyText = 2000 // runes, each text
	maxMinAge     = 99
)

// ErrInvalidPolicy means a text over 2000 runes or with a control character, or an age
// outside 0 to 99.
var ErrInvalidPolicy = errors.New("agenda: invalid policy")

// Policies are what a client should know before a session, in the studio's own words. An
// empty text, and a MinAge of 0, say nothing. Version 0 is a studio that never saved any.
type Policies struct {
	Version      int
	Deposit      string
	Cancellation string
	MinAge       int
	PreCare      string
	Aftercare    string
}

// empty says there is nothing in p to show.
func (p Policies) empty() bool {
	p.Version = 0
	return p == Policies{}
}

// Policies returns the studio's policies in force, as staff.
func (s *Service) Policies(ctx context.Context, p tenancy.Principal) (Policies, error) {
	var out Policies
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		out, err = policiesIn(ctx, q)
		return err
	})
	return out, wrap("policies", err)
}

// PutPolicies saves in as the studio's next version, as the owner; in's Version is ignored.
// The earlier versions stay: a form names the text a client accepted.
func (s *Service) PutPolicies(ctx context.Context, p tenancy.Principal, in Policies) (Policies, error) {
	if p.Role != "owner" {
		return Policies{}, ErrOwnerOnly
	}
	for _, text := range []*string{&in.Deposit, &in.Cancellation, &in.PreCare, &in.Aftercare} {
		var ok bool
		if *text, ok = lines(*text, maxPolicyText); !ok {
			return Policies{}, ErrInvalidPolicy
		}
	}
	if in.MinAge < 0 || in.MinAge > maxMinAge {
		return Policies{}, ErrInvalidPolicy
	}
	var out Policies
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if err := q.LockStudioPolicies(ctx, p.TenantID); err != nil {
			return err
		}
		row, err := q.CreateStudioPolicies(ctx, sqlc.CreateStudioPoliciesParams{
			TenantID: p.TenantID, Deposit: in.Deposit, Cancellation: in.Cancellation, MinAge: int16(in.MinAge), //nolint:gosec // bounded above
			PreCare: in.PreCare, Aftercare: in.Aftercare, CreatedBy: p.UserID,
		})
		out = toPolicies(row)
		return err
	})
	return out, wrap("put policies", err)
}

// policiesIn are the policies in force of the studio of q's transaction.
func policiesIn(ctx context.Context, q *sqlc.Queries) (Policies, error) {
	row, err := q.GetStudioPolicies(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return Policies{}, nil
	}
	return toPolicies(row), err
}

func toPolicies(r sqlc.StudioPolicy) Policies {
	return Policies{
		Version: int(r.Version), Deposit: r.Deposit, Cancellation: r.Cancellation, MinAge: int(r.MinAge),
		PreCare: r.PreCare, Aftercare: r.Aftercare,
	}
}
