package tenancy

import (
	"context"

	"github.com/google/uuid"

	"tt-platform-api/internal/platform/rls"
)

// Principal is the authenticated caller. Authentication (Task 8) sets it; handlers
// read the tenant from here, never from the client.
type Principal struct {
	UserID   uuid.UUID
	TenantID uuid.UUID
	Role     string // the membership role: owner, artist, assistant or guest
	// GuestActive is true when Role is guest and one of the guest's spots at TenantID
	// grants access now. It means nothing for other roles.
	GuestActive bool
}

// Scope is the database scope for p: the one value to hand rls.WithTenant on behalf of
// a signed-in user. A guest runs as guest only while GuestActive, and as guest_inactive
// otherwise, so a guest whose window has closed reads nothing even if a handler forgets
// to check. Other roles map one to one; an unknown or empty role makes WithTenant
// return rls.ErrBadRole.
func (p Principal) Scope() rls.Scope {
	role := rls.Role(p.Role)
	if role == rls.RoleGuest && !p.GuestActive {
		role = rls.RoleGuestInactive
	}
	return rls.Scope{TenantID: p.TenantID, UserID: p.UserID, Role: role}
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
