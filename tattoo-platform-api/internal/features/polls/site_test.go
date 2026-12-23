package polls_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/features/polls"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

const baseURL = "http://app.test"

type site struct {
	server                          *echo.Echo
	d                               testdb.DB
	a, b                            sqlc.Tenant
	clientA, clientB                uuid.UUID // Ana Silva (@ana.silva) of alpha, and a client of bravo
	owner, artist, assistant, guest string
}

func newSite(t *testing.T) site {
	t.Helper()
	ctx := context.Background()
	d := testdb.New(t)
	runtime := jobstest.Runner(t, d.Runtime)
	outbox := mailer.NewOutbox()
	idSvc := identity.NewService(runtime, outbox, identity.Config{PublicBaseURL: baseURL}, time.Now)
	insSvc := insights.NewService(runtime, time.Now, baseURL)
	pollSvc := polls.NewService(runtime, time.Now, insSvc)
	s := site{d: d, server: httpx.NewServer(httpx.Deps{
		Env: "dev", Tenancy: tenancy.NewService(runtime), Identity: idSvc, Outbox: outbox,
		Insights: insights.NewHandler(insSvc, false),
		Polls:    polls.NewHandler(pollSvc),
	})}
	q := sqlc.New(d.Owner)
	mk := func(slug string) sqlc.Tenant {
		tn, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "pt-PT"})
		if err != nil {
			t.Fatal(err)
		}
		return tn
	}
	s.a, s.b = mk("alpha"), mk("bravo")
	client := func(tn sqlc.Tenant, name string, handle *string) uuid.UUID {
		var id uuid.UUID
		if err := rls.New(d.Owner).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
			c, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tn.ID, Name: name, InstagramHandle: handle})
			id = c.ID
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	ana := "ana.silva"
	s.clientA, s.clientB = client(s.a, "Ana Silva", &ana), client(s.b, "Bruno", nil)
	member := func(email, role string) uuid.UUID {
		id, err := q.EnsureUserByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: s.a.ID, Role: role}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	member("owner@alpha.test", "owner")
	member("artist@alpha.test", "artist")
	member("assistant@alpha.test", "assistant")
	activeGuest(t, d, s.a, member("guest@alpha.test", "guest"))
	s.owner = identitytest.SignIn(t, d, idSvc, outbox, "owner@alpha.test")
	s.artist = identitytest.SignIn(t, d, idSvc, outbox, "artist@alpha.test")
	s.assistant = identitytest.SignIn(t, d, idSvc, outbox, "assistant@alpha.test")
	s.guest = identitytest.SignIn(t, d, idSvc, outbox, "guest@alpha.test")
	return s
}

func activeGuest(t *testing.T, d testdb.DB, tn sqlc.Tenant, user uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	sys := rls.New(d.Owner)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	var spot uuid.UUID
	if err := sys.WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		sp, err := q.CreateGuestSpot(ctx, sqlc.CreateGuestSpotParams{
			TenantID: tn.ID, UserID: user, GuestName: "Guest", StartsOn: today.AddDate(0, 0, -1), EndsOn: today.AddDate(0, 0, 1),
		})
		spot = sp.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := sys.WithTenant(ctx, rls.Scope{TenantID: tn.ID, UserID: user, Role: rls.RoleGuestInactive}, func(q *sqlc.Queries) error {
		_, err := q.AcceptGuestSpot(ctx, spot)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// call sends a console request as session, in studio alpha.
func (s site) call(t *testing.T, method, path, session string, body any) *httptest.ResponseRecorder {
	t.Helper()
	r := request(t, method, path, "", body)
	if session != "" {
		r.Header.Set("Cookie", "tp_session="+session)
		r.Header.Set("X-Tp-Tenant", s.a.ID.String())
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

// public sends an open request: cookie is the tp_c value (none when empty).
func (s site) public(t *testing.T, method, path, cookie string, body any) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, request(t, method, path, cookie, body))
	return rec
}

func request(t *testing.T, method, path, cookie string, body any) *http.Request {
	t.Helper()
	var b []byte
	if body != nil {
		var err error
		if b, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader(b))
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		r.Header.Set("Cookie", "tp_c="+cookie)
	}
	return r
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var b struct{ Code, Message string }
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Code != code || b.Message == "" {
		t.Fatalf("got %d %s; want %d %q", rec.Code, rec.Body, status, code)
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var v T
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &v) != nil {
		t.Fatalf("got %d %s; want %d", rec.Code, rec.Body, status)
	}
	return v
}

type pollBody struct {
	ID       uuid.UUID `json:"id"`
	Question string    `json:"question"`
	State    string    `json:"state"`
	ClosesOn *string   `json:"closesOn"`
	ClosesAt *string   `json:"closesAt"`
	Options  []struct {
		ID      uuid.UUID  `json:"id"`
		Label   string     `json:"label"`
		StyleID *uuid.UUID `json:"styleId"`
	} `json:"options"`
}

type resultsBody struct {
	Options []struct {
		ID    uuid.UUID `json:"id"`
		Label string    `json:"label"`
		Votes int       `json:"votes"`
	} `json:"options"`
	Voters []struct {
		Name     string     `json:"name"`
		Handle   *string    `json:"handle"`
		ClientID *uuid.UUID `json:"clientId"`
		OptionID uuid.UUID  `json:"optionId"`
	} `json:"voters"`
}

func options(labels ...string) []map[string]any {
	out := make([]map[string]any, 0, len(labels))
	for _, l := range labels {
		out = append(out, map[string]any{"label": l})
	}
	return out
}

// draft creates a draft poll in alpha as the owner.
func (s site) draft(t *testing.T, question string, labels ...string) pollBody {
	t.Helper()
	return decode[pollBody](t, s.call(t, http.MethodPost, "/polls", s.owner, map[string]any{"question": question, "options": options(labels...)}), http.StatusCreated)
}

// open creates and opens a poll with options "Yes" and "No".
func (s site) open(t *testing.T) pollBody {
	t.Helper()
	p := s.draft(t, "Flash day?", "Yes", "No")
	return decode[pollBody](t, s.call(t, http.MethodPost, "/polls/"+p.ID.String()+"/open", s.owner, nil), http.StatusOK)
}

// setClosesAt gives a poll of alpha a closing time the API would refuse, such as one that passed.
func (s site) setClosesAt(t *testing.T, poll uuid.UUID, at time.Time) {
	t.Helper()
	s.change(t, `UPDATE polls SET closes_at = $1 WHERE id = $2`, at, poll)
}

// change runs a write on alpha's rows, as its system scope, and fails unless it changed one:
// without the scope, row-level security hides every row from the owner too, and nothing happens.
func (s site) change(t *testing.T, query string, args ...any) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, s.a.ID.String()); err != nil {
		t.Fatal(err)
	}
	tag, err := tx.Exec(ctx, query, args...)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("changed %d rows, want 1: %v", tag.RowsAffected(), err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func (s site) vote(t *testing.T, slug string, poll uuid.UUID, cookie string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return s.public(t, http.MethodPost, "/public/studios/"+slug+"/polls/"+poll.String()+"/vote", cookie, body)
}

func (s site) results(t *testing.T, poll uuid.UUID) resultsBody {
	t.Helper()
	return decode[resultsBody](t, s.call(t, http.MethodGet, "/polls/"+poll.String()+"/results", s.owner, nil), http.StatusOK)
}

// mint returns the raw token of a new personal link for client of alpha.
func (s site) mint(t *testing.T, client uuid.UUID) string {
	t.Helper()
	rec := s.call(t, http.MethodPost, "/clients/"+client.String()+"/link", s.owner, nil)
	var b struct{ URL string }
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &b) != nil || !strings.HasPrefix(b.URL, baseURL+"/c/") {
		t.Fatalf("mint: %d %s", rec.Code, rec.Body)
	}
	return strings.TrimPrefix(b.URL, baseURL+"/c/")
}

// count runs a "select count(*)" query as the system scope of tn.
func (s site) count(t *testing.T, tn sqlc.Tenant, query string, args ...any) int {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, tn.ID.String()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (s site) consent(t *testing.T, cookie string, granted bool) {
	t.Helper()
	rec := s.public(t, http.MethodPost, "/public/studios/alpha/visitor/consent", cookie, map[string]any{"granted": granted})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("consent: %d %s", rec.Code, rec.Body)
	}
}
