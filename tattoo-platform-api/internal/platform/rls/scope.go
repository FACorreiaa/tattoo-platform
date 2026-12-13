package rls

import (
	"errors"

	"github.com/google/uuid"
)

// Role is the value of app.role inside WithTenant. The guest policies read it through
// app_current_role() and app_is_staff() (db/migrations/00005_guest_roles.sql): staff
// roles see every row of the tenant, guest sees only the rows assigned to them, and
// guest_inactive sees almost nothing. Any other value, including none, sees nothing.
type Role string

// The roles, exactly as the SQL functions compare them.
const (
	RoleOwner     Role = "owner"
	RoleArtist    Role = "artist"
	RoleAssistant Role = "assistant"
	// RoleSystem is for work that no signed-in user does: the seed, jobs, and tests.
	RoleSystem Role = "system"
	// RoleGuest is a guest artist while one of their spots grants access.
	RoleGuest Role = "guest"
	// RoleGuestInactive is a guest artist outside every access window. It is a role of
	// its own so that a missed window check in Go still reads nothing.
	RoleGuestInactive Role = "guest_inactive"
)

var (
	// ErrBadRole is returned by WithTenant for a role not listed above, before the
	// database is reached.
	ErrBadRole = errors.New("rls: unknown role")
	// ErrNoUser is returned by WithTenant for a guest scope without a user, before the
	// database is reached. A guest's rows are found by user id, so a guest without one
	// would be a scope that can never be right.
	ErrNoUser = errors.New("rls: guest scope without a user id")
)

// Scope is who a WithTenant transaction runs as. Build it with tenancy.Principal.Scope
// or System, never from request input.
type Scope struct {
	TenantID uuid.UUID
	UserID   uuid.UUID // uuid.Nil for System
	Role     Role
}

// System returns the scope for work that no signed-in user does: it sees every row of
// tenantID, with no user.
func System(tenantID uuid.UUID) Scope {
	return Scope{TenantID: tenantID, Role: RoleSystem}
}

// validate returns the error WithTenant reports for s, or nil.
func (s Scope) validate() error {
	if s.TenantID == uuid.Nil {
		return ErrNoTenant
	}
	switch s.Role {
	case RoleOwner, RoleArtist, RoleAssistant, RoleSystem:
		return nil
	case RoleGuest, RoleGuestInactive:
		if s.UserID == uuid.Nil {
			return ErrNoUser
		}
		return nil
	default:
		return ErrBadRole
	}
}

// userSetting is the value of app.user_id: the empty string for uuid.Nil, which
// app_current_user_id() reads as NULL.
func (s Scope) userSetting() string {
	if s.UserID == uuid.Nil {
		return ""
	}
	return s.UserID.String()
}
