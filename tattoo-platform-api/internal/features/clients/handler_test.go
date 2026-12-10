package clients_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/clients"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

var tokenInLink = regexp.MustCompile(`/auth/verify\?token=([A-Za-z0-9_-]+)`)

type fixture struct {
	d      testdb.DB
	owner  *rls.Runner
	server *echo.Echo
	outbox *mailer.Outbox
	idSvc  *identity.Service
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	d := testdb.New(t)
	outbox := mailer.NewOutbox()
	runtime := rls.New(d.Runtime)
	idSvc := identity.NewService(runtime, outbox, identity.Config{
		PublicBaseURL: "http://app.test",
		Dispatch:      func(f func()) { f() }, // synchronous: the outbox is filled when RequestLink returns
	}, time.Now)
	e := httpx.NewServer(httpx.Deps{
		Env:      "dev",
		Tenancy:  tenancy.NewService(runtime),
		Identity: idSvc,
		Clients:  clients.NewHandler(clients.NewService(runtime)),
		Outbox:   outbox,
	})
	return fixture{d: d, owner: rls.New(d.Owner), server: e, outbox: outbox, idSvc: idSvc}
}

func (f fixture) tenant(t *testing.T, slug string) sqlc.Tenant {
	t.Helper()
	tn, err := sqlc.New(f.d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "pt-PT"})
	if err != nil {
		t.Fatal(err)
	}
	return tn
}

func (f fixture) user(t *testing.T, email string, tn *sqlc.Tenant) {
	t.Helper()
	u, err := sqlc.New(f.d.Owner).CreateUser(context.Background(), sqlc.CreateUserParams{Email: email})
	if err != nil {
		t.Fatal(err)
	}
	if tn == nil {
		return
	}
	if _, err := sqlc.New(f.d.Owner).CreateMembership(context.Background(), sqlc.CreateMembershipParams{UserID: u.ID, TenantID: tn.ID, Role: "owner"}); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) client(t *testing.T, tn sqlc.Tenant, name string, email, ig *string) {
	t.Helper()
	err := f.owner.WithTenant(context.Background(), rls.System(tn.ID), func(q *sqlc.Queries) error {
		_, err := q.CreateClient(context.Background(), sqlc.CreateClientParams{TenantID: tn.ID, Name: name, Email: email, InstagramHandle: ig})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// session signs email in through the service and returns the raw session token.
func (f fixture) session(t *testing.T, email string) string {
	t.Helper()
	ctx := context.Background()
	if err := f.idSvc.RequestLink(ctx, email, "", ""); err != nil {
		t.Fatal(err)
	}
	m, ok := f.outbox.Latest(email)
	if !ok {
		t.Fatalf("no message to %s", email)
	}
	match := tokenInLink.FindStringSubmatch(m.Text)
	if match == nil {
		t.Fatalf("no link in %q", m.Text)
	}
	raw, err := f.idSvc.VerifyLink(ctx, match[1])
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (f fixture) getClients(session string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/clients", nil)
	if session != "" {
		r.Header.Set("Cookie", "tp_session="+session)
	}
	rec := httptest.NewRecorder()
	f.server.ServeHTTP(rec, r)
	return rec
}

func ptr(s string) *string { return &s }

type listBody struct {
	Items []struct {
		ID              uuid.UUID `json:"id"`
		Name            string    `json:"name"`
		Email           *string   `json:"email"`
		InstagramHandle *string   `json:"instagramHandle"`
	} `json:"items"`
	Total int `json:"total"`
}

func TestListClientsScopedToActiveTenant(t *testing.T) {
	f := newFixture(t)
	a, b := f.tenant(t, "alpha"), f.tenant(t, "bravo")
	f.user(t, "owner@alpha.test", &a)
	for _, n := range []string{"Zoe", "Ana", "Mia"} {
		f.client(t, a, n, nil, nil)
	}
	f.client(t, a, "Bea", ptr("bea@example.test"), ptr("@bea.ink"))
	f.client(t, b, "Cliente do Bravo", nil, nil)
	f.client(t, b, "Outro do Bravo", nil, nil)

	rec := f.getClients(f.session(t, "owner@alpha.test"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var body listBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != 4 || len(body.Items) != 4 {
		t.Fatalf("total %d, items %d; want 4 and 4: %s", body.Total, len(body.Items), rec.Body)
	}
	var names []string
	for _, it := range body.Items {
		names = append(names, it.Name)
		if it.ID == uuid.Nil {
			t.Errorf("%s has no id", it.Name)
		}
	}
	want := []string{"Ana", "Bea", "Mia", "Zoe"}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names %v, want %v (ordered, none from bravo)", names, want)
		}
	}
	if body.Items[1].Email == nil || *body.Items[1].Email != "bea@example.test" || *body.Items[1].InstagramHandle != "@bea.ink" {
		t.Errorf("Bea: %+v", body.Items[1])
	}
	var raw map[string][]map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)
	if _, has := raw["items"][0]["email"]; has {
		t.Errorf("a null email is sent as a value, want it omitted: %v", raw["items"][0])
	}
}

func TestListClientsEmptyIsArray(t *testing.T) {
	f := newFixture(t)
	a := f.tenant(t, "alpha")
	f.user(t, "owner@alpha.test", &a)
	rec := f.getClients(f.session(t, "owner@alpha.test"))
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"items\":[],\"total\":0}\n" {
		t.Fatalf("%d %q", rec.Code, rec.Body)
	}
}

func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var b struct{ Code, Message string }
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Code != code || b.Message == "" {
		t.Fatalf("got %d %s; want %d %q", rec.Code, rec.Body, status, code)
	}
}

func TestListClientsUnauthenticated(t *testing.T) {
	f := newFixture(t)
	assertError(t, f.getClients(""), http.StatusUnauthorized, "unauthenticated")
	assertError(t, f.getClients("not-a-session"), http.StatusUnauthorized, "unauthenticated")
}

func TestListClientsNoActiveStudio(t *testing.T) {
	f := newFixture(t)
	f.user(t, "lonely@example.test", nil)
	assertError(t, f.getClients(f.session(t, "lonely@example.test")), http.StatusForbidden, "no_active_studio")
}
