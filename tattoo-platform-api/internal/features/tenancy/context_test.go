package tenancy_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

func TestPrincipalContext(t *testing.T) {
	if _, ok := tenancy.PrincipalFrom(context.Background()); ok {
		t.Fatal("empty context has a principal")
	}
	want := tenancy.Principal{UserID: uuid.New(), TenantID: uuid.New(), Role: "owner"}
	got, ok := tenancy.PrincipalFrom(tenancy.WithPrincipal(context.Background(), want))
	if !ok || got != want {
		t.Fatalf("PrincipalFrom = %+v, %v; want %+v", got, ok, want)
	}
}

// TestPrincipalScope: a guest runs as guest only while a spot grants access, and as
// guest_inactive otherwise. Staff roles map one to one.
func TestPrincipalScope(t *testing.T) {
	user, tenant := uuid.New(), uuid.New()
	for _, tc := range []struct {
		name        string
		role        string
		guestActive bool
		want        rls.Role
	}{
		{"active guest", "guest", true, rls.RoleGuest},
		{"inactive guest", "guest", false, rls.RoleGuestInactive},
		{"owner", "owner", false, rls.RoleOwner},
		{"artist", "artist", false, rls.RoleArtist},
		{"assistant", "assistant", false, rls.RoleAssistant},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tenancy.Principal{UserID: user, TenantID: tenant, Role: tc.role, GuestActive: tc.guestActive}
			want := rls.Scope{TenantID: tenant, UserID: user, Role: tc.want}
			if got := p.Scope(); got != want {
				t.Fatalf("Scope() = %+v, want %+v", got, want)
			}
		})
	}
}
