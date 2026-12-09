package tenancy_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/features/tenancy"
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
