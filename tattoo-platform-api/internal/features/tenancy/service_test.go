package tenancy_test

import (
	"context"
	"errors"
	"testing"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

func TestPublicStudioCaseInsensitive(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	tn, err := sqlc.New(d.Owner).CreateTenant(ctx, sqlc.CreateTenantParams{Slug: "demo", Name: "Demo Ink", DefaultLocale: "pt-PT"})
	if err != nil {
		t.Fatal(err)
	}
	svc := tenancy.NewService(rls.New(d.Runtime))

	got, err := svc.PublicStudio(ctx, "DEMO")
	if err != nil {
		t.Fatal(err)
	}
	want := tenancy.Studio{ID: tn.ID, Slug: "demo", Name: "Demo Ink", DefaultLocale: "pt-PT"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestPublicStudioNotFound(t *testing.T) {
	d := testdb.New(t)
	svc := tenancy.NewService(rls.New(d.Runtime))
	if _, err := svc.PublicStudio(context.Background(), "ghost"); !errors.Is(err, tenancy.ErrStudioNotFound) {
		t.Fatalf("err = %v, want ErrStudioNotFound", err)
	}
}
