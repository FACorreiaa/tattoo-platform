package clients_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/clients"
	"tt-platform-api/internal/platform/rls"
)

func TestMatchOrCreate(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	runner := rls.New(w.d.Runtime)
	match := func(tenant uuid.UUID, c clients.Contact) (id uuid.UUID, created bool) {
		t.Helper()
		if err := runner.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
			var err error
			id, created, err = clients.MatchOrCreateIn(ctx, q, tenant, c)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return id, created
	}
	const email, phone, handle = "ana@example.pt", "+351912345678", "ana.ink"
	all := clients.Contact{Name: "Ana", Email: email, Phone: phone, Instagram: handle, Locale: "es", Source: "website"}

	// The other studio has someone with all three.
	theirs, created := match(w.b, all)
	if !created {
		t.Fatal("bravo's client was not created")
	}
	byHandle, _ := match(w.a, clients.Contact{Name: "Handle", Instagram: handle})
	byPhone, _ := match(w.a, clients.Contact{Name: "Phone", Phone: phone})
	byEmail, _ := match(w.a, clients.Contact{Name: "Email", Email: email})
	for name, c := range map[string]struct {
		in   clients.Contact
		want uuid.UUID
	}{
		"email first":     {all, byEmail},
		"then phone":      {clients.Contact{Name: "Ana", Email: "new@example.pt", Phone: phone, Instagram: handle}, byPhone},
		"then the handle": {clients.Contact{Name: "Ana", Phone: "+351900000000", Instagram: handle}, byHandle},
	} {
		if got, created := match(w.a, c.in); got != c.want || created || got == theirs {
			t.Errorf("%s: %s, created %t; want %s", name, got, created, c.want)
		}
	}

	// A new one has what was given and nobody assigned; two with no contact in common, and
	// two that both lack one, are not each other.
	fresh, created := match(w.a, clients.Contact{Name: "New", Email: "fresh@example.pt", Locale: "es", Source: "website"})
	bare, bareCreated := match(w.a, clients.Contact{Name: "Bare", Phone: "+351933333333"})
	if !created || !bareCreated || fresh == bare {
		t.Fatalf("created %t and %t", created, bareCreated)
	}
	for id, want := range map[uuid.UUID][2]string{fresh: {"es", "website"}, bare: {"", ""}} {
		got, err := w.svc.Get(ctx, w.owner, id)
		if err != nil {
			t.Fatal(err)
		}
		text := func(s *string) string {
			if s == nil {
				return ""
			}
			return *s
		}
		if text(got.Locale) != want[0] || text(got.Source) != want[1] || len(got.Artists) != 0 {
			t.Errorf("%s: locale %q, source %q, %d artists", got.Name, text(got.Locale), text(got.Source), len(got.Artists))
		}
	}
}
