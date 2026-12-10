package tenancy

import (
	"context"

	"github.com/google/uuid"
)

// Principal is the authenticated caller. Authentication (Task 8) sets it; handlers
// read the tenant from here, never from the client.
type Principal struct {
	UserID   uuid.UUID
	TenantID uuid.UUID
	Role     string
}

type principalKey struct{}

// WithPrincipal returns ctx carrying p.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the principal on ctx, if any.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}
