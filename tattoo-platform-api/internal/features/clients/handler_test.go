package clients_test

import (
	"bytes"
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
		Clients:  clients.NewHandler(clients.NewService(runtime, time.Now)),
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
	f.client(t, a, "Bea", ptr("bea@example.test"), ptr("bea.ink"))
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
	if body.Items[1].Email == nil || *body.Items[1].Email != "bea@example.test" || *body.Items[1].InstagramHandle != "bea.ink" {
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

// member makes email a member of tn in role and returns the user id.
func (f fixture) member(t *testing.T, tn sqlc.Tenant, email, role string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(f.d.Owner)
	id, err := q.EnsureUserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: tn.ID, Role: role}); err != nil {
		t.Fatal(err)
	}
	return id
}

// activeGuest makes email a guest of tn with a confirmed spot from yesterday to
// tomorrow, so every request they make runs as an active guest.
func (f fixture) activeGuest(t *testing.T, tn sqlc.Tenant, email string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	user := f.member(t, tn, email, "guest")
	today := time.Now().UTC().Truncate(24 * time.Hour)
	var spot uuid.UUID
	if err := f.owner.WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		s, err := q.CreateGuestSpot(ctx, sqlc.CreateGuestSpotParams{
			TenantID: tn.ID, UserID: user, GuestName: "Guest", StartsOn: today.AddDate(0, 0, -1), EndsOn: today.AddDate(0, 0, 1),
		})
		spot = s.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.owner.WithTenant(ctx, rls.Scope{TenantID: tn.ID, UserID: user, Role: rls.RoleGuestInactive}, func(q *sqlc.Queries) error {
		_, err := q.AcceptGuestSpot(ctx, spot)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return user
}

// call sends method path with body as JSON, the session cookie and, unless studio is
// uuid.Nil, the X-Tp-Tenant header.
func (f fixture) call(t *testing.T, method, path, session string, studio uuid.UUID, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequestWithContext(context.Background(), method, path, nil)
	}
	r.Header.Set("Cookie", "tp_session="+session)
	if studio != uuid.Nil {
		r.Header.Set("X-Tp-Tenant", studio.String())
	}
	rec := httptest.NewRecorder()
	f.server.ServeHTTP(rec, r)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

type clientBody struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	Email           *string   `json:"email"`
	Phone           *string   `json:"phone"`
	InstagramHandle *string   `json:"instagramHandle"`
	Locale          *string   `json:"locale"`
	Source          *string   `json:"source"`
	CreatedAt       time.Time `json:"createdAt"`
	ReferredBy      *struct {
		ID   uuid.UUID `json:"id"`
		Name string    `json:"name"`
	} `json:"referredBy"`
	Artists []memberBody `json:"artists"`
}

type memberBody struct {
	UserID uuid.UUID `json:"userId"`
	Email  string    `json:"email"`
	Role   string    `json:"role"`
	Spot   *struct {
		StartsOn string `json:"startsOn"`
		EndsOn   string `json:"endsOn"`
	} `json:"spot"`
}

// crm is one studio with an owner and an active guest signed in, and a second studio.
type crm struct {
	fixture
	a, b         sqlc.Tenant
	owner, guest string // sessions
	guestID      uuid.UUID
	ownerB       string
}

func newCRM(t *testing.T) crm {
	t.Helper()
	f := newFixture(t)
	c := crm{fixture: f, a: f.tenant(t, "alpha"), b: f.tenant(t, "bravo")}
	f.user(t, "owner@alpha.test", &c.a)
	f.user(t, "owner@bravo.test", &c.b)
	c.guestID = f.activeGuest(t, c.a, "guest@elsewhere.test")
	c.owner, c.guest, c.ownerB = f.session(t, "owner@alpha.test"), f.session(t, "guest@elsewhere.test"), f.session(t, "owner@bravo.test")
	return c
}

func TestClientCRMOverHTTP(t *testing.T) {
	c := newCRM(t)
	rec := c.call(t, http.MethodPost, "/clients", c.owner, c.a.ID, map[string]any{
		"name": "Ana Sousa", "email": " Ana@Example.COM ", "phone": "+351 912 345 678",
		"instagramHandle": "@Ana.Tattoo", "locale": "pt-PT", "source": "instagram",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	ana := decode[clientBody](t, rec)
	if str(ana.Email) != "ana@example.com" || str(ana.Phone) != "+351912345678" || str(ana.InstagramHandle) != "ana.tattoo" ||
		str(ana.Locale) != "pt-PT" || str(ana.Source) != "instagram" || ana.CreatedAt.IsZero() {
		t.Fatalf("created %s", rec.Body)
	}

	rec = c.call(t, http.MethodPost, "/clients", c.owner, c.a.ID, map[string]any{
		"name": "Bea", "source": "referral", "referredBy": ana.ID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create Bea: %d %s", rec.Code, rec.Body)
	}
	bea := decode[clientBody](t, rec)
	rec = c.call(t, http.MethodGet, "/clients/"+bea.ID.String(), c.owner, uuid.Nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	d := decode[clientBody](t, rec)
	if d.ReferredBy == nil || d.ReferredBy.ID != ana.ID || d.ReferredBy.Name != "Ana Sousa" ||
		len(d.Artists) != 1 || d.Artists[0].Email != "owner@alpha.test" || d.Artists[0].Role != "owner" {
		t.Fatalf("detail %s", rec.Body)
	}

	rec = c.call(t, http.MethodPut, "/clients/"+bea.ID.String(), c.owner, c.a.ID, map[string]any{"name": "Bea Lima", "phone": "00447700900123"})
	if u := decode[clientBody](t, rec); rec.Code != http.StatusOK || u.Name != "Bea Lima" || str(u.Phone) != "+447700900123" || u.Source != nil {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}

	rec = c.call(t, http.MethodGet, "/clients?q=ANA.TAT", c.owner, uuid.Nil, nil)
	if l := decode[listBody](t, rec); rec.Code != http.StatusOK || l.Total != 1 || l.Items[0].ID != ana.ID {
		t.Fatalf("search: %d %s", rec.Code, rec.Body)
	}

	// Assign the guest, who then sees the client; unassign, and they do not.
	path := "/clients/" + ana.ID.String() + "/artists/" + c.guestID.String()
	if rec = c.call(t, http.MethodPut, path, c.owner, c.a.ID, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("assign: %d %s", rec.Code, rec.Body)
	}
	rec = c.call(t, http.MethodGet, "/clients/"+ana.ID.String(), c.guest, uuid.Nil, nil)
	// The owner is assigned too, but a guest sees only their own assignment.
	if g := decode[clientBody](t, rec); rec.Code != http.StatusOK || len(g.Artists) != 1 || g.Artists[0].UserID != c.guestID {
		t.Fatalf("guest get after assign: %d %s", rec.Code, rec.Body)
	}
	if rec = c.call(t, http.MethodDelete, path, c.owner, c.a.ID, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("unassign: %d %s", rec.Code, rec.Body)
	}
	assertError(t, c.call(t, http.MethodGet, "/clients/"+ana.ID.String(), c.guest, uuid.Nil, nil), http.StatusNotFound, "client_not_found")

	// A guest creates their own client and finds it in their list.
	rec = c.call(t, http.MethodPost, "/clients", c.guest, c.a.ID, map[string]any{"name": "Walk-in"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("guest create: %d %s", rec.Code, rec.Body)
	}
	rec = c.call(t, http.MethodGet, "/clients", c.guest, uuid.Nil, nil)
	if l := decode[listBody](t, rec); l.Total != 1 || l.Items[0].Name != "Walk-in" {
		t.Fatalf("guest list: %s", rec.Body)
	}
}

func TestClientErrorsOverHTTP(t *testing.T) {
	c := newCRM(t)
	rec := c.call(t, http.MethodPost, "/clients", c.owner, c.a.ID, map[string]any{"name": "Ana", "email": "ana@example.com"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	ana := decode[clientBody](t, rec)
	rec = c.call(t, http.MethodPost, "/clients", c.ownerB, c.b.ID, map[string]any{"name": "Bravo's"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create in bravo: %d %s", rec.Code, rec.Body)
	}
	bravos := decode[clientBody](t, rec)
	unknown := uuid.New().String()

	t.Run("client_not_found", func(t *testing.T) {
		assertError(t, c.call(t, http.MethodGet, "/clients/"+unknown, c.owner, uuid.Nil, nil), http.StatusNotFound, "client_not_found")
		assertError(t, c.call(t, http.MethodGet, "/clients/"+bravos.ID.String(), c.owner, uuid.Nil, nil), http.StatusNotFound, "client_not_found")
		assertError(t, c.call(t, http.MethodPut, "/clients/"+bravos.ID.String(), c.owner, c.a.ID, map[string]any{"name": "X"}), http.StatusNotFound, "client_not_found")
		// A guest gets 404 for a client not assigned to them, never 403.
		assertError(t, c.call(t, http.MethodGet, "/clients/"+ana.ID.String(), c.guest, uuid.Nil, nil), http.StatusNotFound, "client_not_found")
		assertError(t, c.call(t, http.MethodPut, "/clients/"+ana.ID.String(), c.guest, c.a.ID, map[string]any{"name": "X"}), http.StatusNotFound, "client_not_found")
		assertError(t, c.call(t, http.MethodPut, "/clients/"+unknown+"/artists/"+c.guestID.String(), c.owner, c.a.ID, nil), http.StatusNotFound, "client_not_found")
		assertError(t, c.call(t, http.MethodDelete, "/clients/"+unknown+"/artists/"+c.guestID.String(), c.owner, c.a.ID, nil), http.StatusNotFound, "client_not_found")
	})
	t.Run("client_email_taken", func(t *testing.T) {
		assertError(t, c.call(t, http.MethodPost, "/clients", c.owner, c.a.ID, map[string]any{"name": "Ana 2", "email": "ANA@example.com"}), http.StatusConflict, "client_email_taken")
		assertError(t, c.call(t, http.MethodPost, "/clients", c.guest, c.a.ID, map[string]any{"name": "Ana 3", "email": "ana@EXAMPLE.com"}), http.StatusConflict, "client_email_taken")
	})
	t.Run("invalid fields", func(t *testing.T) {
		// Each field has its own code, on create and on edit; clients switch on it, never on the message.
		for _, tc := range []struct {
			code string
			body map[string]any
		}{
			{"invalid_name", map[string]any{"name": " "}},
			{"invalid_name", map[string]any{"name": "Ana\x00Sousa"}},
			{"invalid_name", map[string]any{"name": "Ana\tSousa"}},
			{"invalid_name", map[string]any{"name": "Ana\u007fSousa"}},
			{"invalid_email", map[string]any{"name": "X", "email": "ana@localhost"}},
			{"invalid_email", map[string]any{"name": "X", "email": "ana\x00@example.com"}},
			{"invalid_phone", map[string]any{"name": "X", "phone": "912345678"}},
			{"invalid_phone", map[string]any{"name": "X", "phone": "+351\x00912345678"}},
			{"invalid_instagram", map[string]any{"name": "X", "instagramHandle": "ana tattoo"}},
			{"invalid_instagram", map[string]any{"name": "X", "instagramHandle": "ana\x00"}},
			{"invalid_locale", map[string]any{"name": "X", "locale": "fr"}},
			{"invalid_locale", map[string]any{"name": "X", "locale": "en\x00"}},
			{"invalid_source", map[string]any{"name": "X", "source": "tv"}},
		} {
			assertError(t, c.call(t, http.MethodPost, "/clients", c.owner, c.a.ID, tc.body), http.StatusUnprocessableEntity, tc.code)
			assertError(t, c.call(t, http.MethodPut, "/clients/"+ana.ID.String(), c.owner, c.a.ID, tc.body), http.StatusUnprocessableEntity, tc.code)
		}
		// A client cannot be their own referrer.
		assertError(t, c.call(t, http.MethodPut, "/clients/"+ana.ID.String(), c.owner, c.a.ID, map[string]any{"name": "Ana", "referredBy": ana.ID}),
			http.StatusUnprocessableEntity, "invalid_referrer")
	})
	t.Run("client_email_taken on edit", func(t *testing.T) {
		rec := c.call(t, http.MethodPost, "/clients", c.owner, c.a.ID, map[string]any{"name": "Bia", "email": "bia@example.com"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create Bia: %d %s", rec.Code, rec.Body)
		}
		bia := decode[clientBody](t, rec)
		assertError(t, c.call(t, http.MethodPut, "/clients/"+bia.ID.String(), c.owner, c.a.ID, map[string]any{"name": "Bia", "email": "ANA@example.com"}),
			http.StatusConflict, "client_email_taken")
		// Bia is the second client this test leaves; the count below expects her.
	})
	t.Run("search text with control characters or bad UTF-8", func(t *testing.T) {
		for _, q := range []string{"An%00a", "%00", "%FF", "An%C3"} {
			rec := c.call(t, http.MethodGet, "/clients?q="+q, c.owner, uuid.Nil, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("q=%s: %d %s", q, rec.Code, rec.Body)
			}
		}
		if l := decode[listBody](t, c.call(t, http.MethodGet, "/clients?q=An%00a", c.owner, uuid.Nil, nil)); l.Total != 1 || l.Items[0].ID != ana.ID {
			t.Fatalf("q=An\\0a should find Ana once the NUL is dropped: %+v", l)
		}
	})
	t.Run("unknown_referrer", func(t *testing.T) {
		assertError(t, c.call(t, http.MethodPost, "/clients", c.owner, c.a.ID, map[string]any{"name": "X", "referredBy": bravos.ID}), http.StatusUnprocessableEntity, "unknown_referrer")
		assertError(t, c.call(t, http.MethodPost, "/clients", c.guest, c.a.ID, map[string]any{"name": "X", "referredBy": ana.ID}), http.StatusUnprocessableEntity, "unknown_referrer")
		assertError(t, c.call(t, http.MethodPut, "/clients/"+ana.ID.String(), c.owner, c.a.ID, map[string]any{"name": "Ana", "referredBy": unknown}), http.StatusUnprocessableEntity, "unknown_referrer")
	})
	t.Run("not_a_member", func(t *testing.T) {
		var stranger uuid.UUID
		if err := c.d.Owner.QueryRow(context.Background(), `SELECT id FROM users WHERE email = 'owner@bravo.test'`).Scan(&stranger); err != nil {
			t.Fatal(err)
		}
		assertError(t, c.call(t, http.MethodPut, "/clients/"+ana.ID.String()+"/artists/"+stranger.String(), c.owner, c.a.ID, nil), http.StatusUnprocessableEntity, "not_a_member")
	})
	t.Run("staff only", func(t *testing.T) {
		path := "/clients/" + ana.ID.String() + "/artists/" + c.guestID.String()
		assertError(t, c.call(t, http.MethodPut, path, c.guest, c.a.ID, nil), http.StatusForbidden, "forbidden_for_guest")
		assertError(t, c.call(t, http.MethodDelete, path, c.guest, c.a.ID, nil), http.StatusForbidden, "forbidden_for_guest")
		assertError(t, c.call(t, http.MethodGet, "/studio/members", c.guest, uuid.Nil, nil), http.StatusForbidden, "forbidden_for_guest")
	})
	t.Run("stale tab and bad requests", func(t *testing.T) {
		assertError(t, c.call(t, http.MethodPost, "/clients", c.owner, uuid.Nil, map[string]any{"name": "X"}), http.StatusBadRequest, "studio_header_required")
		assertError(t, c.call(t, http.MethodPost, "/clients", c.owner, c.b.ID, map[string]any{"name": "X"}), http.StatusConflict, "studio_changed")
		// A read from a tab still showing another studio gets nothing of this one's.
		assertError(t, c.call(t, http.MethodGet, "/clients", c.owner, c.b.ID, nil), http.StatusConflict, "studio_changed")
		assertError(t, c.call(t, http.MethodGet, "/clients/"+ana.ID.String(), c.owner, c.b.ID, nil), http.StatusConflict, "studio_changed")
		assertError(t, c.call(t, http.MethodGet, "/studio/members", c.owner, c.b.ID, nil), http.StatusConflict, "studio_changed")
		if rec := c.call(t, http.MethodGet, "/clients", c.owner, c.a.ID, nil); rec.Code != http.StatusOK {
			t.Fatalf("read naming the active studio: %d %s", rec.Code, rec.Body)
		}
		// GET /me is how a stale tab finds its way back: it never answers 409.
		if rec := c.call(t, http.MethodGet, "/me", c.owner, c.b.ID, nil); rec.Code != http.StatusOK {
			t.Fatalf("GET /me with another studio's header: %d %s", rec.Code, rec.Body)
		}
		assertError(t, c.call(t, http.MethodGet, "/clients/not-a-uuid", c.owner, uuid.Nil, nil), http.StatusBadRequest, "invalid_request")
	})

	// None of the refused writes left a client behind.
	if l := decode[listBody](t, c.call(t, http.MethodGet, "/clients", c.owner, uuid.Nil, nil)); l.Total != 2 {
		t.Fatalf("studio A has %d clients, want 2 (Ana and Bia)", l.Total)
	}
}

func TestListStudioMembersOverHTTP(t *testing.T) {
	c := newCRM(t)
	c.member(t, c.a, "artist@alpha.test", "artist")
	rec := c.call(t, http.MethodGet, "/studio/members", c.owner, uuid.Nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	body := decode[struct {
		Items []memberBody `json:"items"`
	}](t, rec)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	if len(body.Items) != 3 {
		t.Fatalf("members %s", rec.Body)
	}
	for _, m := range body.Items {
		switch m.Email {
		case "guest@elsewhere.test":
			if m.Role != "guest" || m.UserID != c.guestID || m.Spot == nil ||
				m.Spot.StartsOn != today.AddDate(0, 0, -1).Format(time.DateOnly) || m.Spot.EndsOn != today.AddDate(0, 0, 1).Format(time.DateOnly) {
				t.Errorf("guest %+v", m)
			}
		case "owner@alpha.test", "artist@alpha.test":
			if m.Spot != nil {
				t.Errorf("staff member with a spot: %+v", m)
			}
		default:
			t.Errorf("unexpected member %+v", m)
		}
	}
	var raw map[string][]map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)
	for _, m := range raw["items"] {
		if _, has := m["spot"]; has && m["role"] != "guest" {
			t.Errorf("staff member sends spot: %v", m)
		}
	}
}

func str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}
