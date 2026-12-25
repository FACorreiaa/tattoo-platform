package calendars_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/secretbox"
	"tt-platform-api/internal/platform/testdb"
)

const (
	principalID = "principal@example.com"
	pessoalID   = "pessoal@example.com"
	familiaID   = "familia@example.com"
	otherID     = "other@example.com"
)

// hooked is the fake with something that happens while a call is under way, once.
type hooked struct {
	*calendars.Fake
	mu    sync.Mutex
	hooks map[string]func()
	// limited says whether the last ListCalendars had a limit on its time.
	limited atomic.Bool
	// asked is what the last FreeBusy was for. busy, when set, is what it answers instead.
	asked struct {
		ids      []string
		from, to time.Time
	}
	busy []calendars.Busy
	// lost, when set, is what the next CreateCalendar or PutEvent answers though it was done.
	lost error
	// puts are the ids of the events written, in order.
	puts []string
}

// answer is what a call that came to err answers: err, or that the answer was lost.
func (h *hooked) answer(err error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err == nil && h.lost != nil {
		err, h.lost = h.lost, nil
	}
	return err
}

func (h *hooked) during(call string, fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hooks[call] = fn
}

func (h *hooked) run(call string) {
	h.mu.Lock()
	fn := h.hooks[call]
	delete(h.hooks, call)
	h.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (h *hooked) Exchange(ctx context.Context, code, redirectURL string) (calendars.Token, error) {
	h.run("exchange")
	return h.Fake.Exchange(ctx, code, redirectURL)
}

func (h *hooked) Refresh(ctx context.Context, t calendars.Token) (calendars.Token, error) {
	h.run("refresh")
	return h.Fake.Refresh(ctx, t)
}

func (h *hooked) Revoke(ctx context.Context, t calendars.Token) error {
	h.run("revoke")
	if _, ok := ctx.Deadline(); !ok {
		return errors.New("no limit on the wait")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return h.Fake.Revoke(ctx, t)
}

func (h *hooked) ListCalendars(ctx context.Context, t calendars.Token) ([]calendars.Info, error) {
	_, ok := ctx.Deadline()
	h.limited.Store(ok)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	list, err := h.Fake.ListCalendars(ctx, t)
	h.run("list")
	return list, err
}

func (h *hooked) CreateCalendar(ctx context.Context, t calendars.Token, name, timeZone string) (string, error) {
	id, err := h.Fake.CreateCalendar(ctx, t, name, timeZone)
	h.run("create")
	if err := h.answer(err); err != nil {
		return "", err
	}
	return id, nil
}

func (h *hooked) PutEvent(ctx context.Context, t calendars.Token, calendarID string, e calendars.Event) error {
	h.run("put")
	err := h.Fake.PutEvent(ctx, t, calendarID, e)
	h.mu.Lock()
	h.puts = append(h.puts, e.ID)
	h.mu.Unlock()
	h.run("after put")
	return h.answer(err)
}

func (h *hooked) DeleteEvent(ctx context.Context, t calendars.Token, calendarID, eventID string) error {
	h.run("delete")
	return h.Fake.DeleteEvent(ctx, t, calendarID, eventID)
}

func (h *hooked) FreeBusy(ctx context.Context, t calendars.Token, ids []string, from, to time.Time) ([]calendars.Busy, []string, error) {
	busy, failed, err := h.Fake.FreeBusy(ctx, t, ids, from, to)
	h.mu.Lock()
	h.asked.ids, h.asked.from, h.asked.to = ids, from, to
	if h.busy != nil && err == nil {
		busy = h.busy
	}
	h.mu.Unlock()
	h.run("free busy")
	return busy, failed, err
}

// member is a signed-in member of a studio.
type member struct {
	id      uuid.UUID
	session string
	studio  uuid.UUID
}

type site struct {
	d      testdb.DB
	db     *rls.Runner
	server *echo.Echo
	fake   *hooked
	box    *secretbox.Box
	// offset moves the clock forward from fakeNow.
	offset *atomic.Int64
	a, b   sqlc.Tenant
	// Of studio alpha. owner is an artist of beta too.
	owner, artist, assistant, guest member

	idSvc  *identity.Service
	outbox *mailer.Outbox // the sign-in links
	mail   *mailer.Outbox // the calendars' and the agenda's
	tenSvc *tenancy.Service
}

func newBox(t *testing.T, key string) *secretbox.Box {
	t.Helper()
	box, err := secretbox.New([]byte(strings.Repeat(key, secretbox.KeySize)))
	if err != nil {
		t.Fatal(err)
	}
	return box
}

// newSite is two studios whose calendar is the fake, as in dev.
func newSite(t *testing.T) *site {
	t.Helper()
	ctx := context.Background()
	d := testdb.New(t)
	s := &site{
		d: d, box: newBox(t, "k"), offset: &atomic.Int64{}, outbox: mailer.NewOutbox(), mail: mailer.NewOutbox(),
		fake: &hooked{Fake: newFake(), hooks: map[string]func(){}},
	}
	// One connection: a call to the vendor from inside a transaction would leave none for what
	// a hook does meanwhile, and hang.
	s.db = jobstest.Runner(t, d.RuntimePool(t, 1))
	runtime := jobstest.Runner(t, d.Runtime)
	s.idSvc = identity.NewService(runtime, s.outbox, identity.Config{PublicBaseURL: "http://app.test"}, time.Now)
	s.tenSvc = tenancy.NewService(runtime)
	s.server = s.serve(s.config())
	q := sqlc.New(d.Owner)
	studio := func(slug string) sqlc.Tenant {
		tn, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "en"})
		if err != nil {
			t.Fatal(err)
		}
		return tn
	}
	s.a, s.b = studio("alpha"), studio("beta")
	join := func(email, role string, more ...sqlc.CreateMembershipParams) member {
		id, err := q.EnsureUserByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range append([]sqlc.CreateMembershipParams{{TenantID: s.a.ID, Role: role}}, more...) {
			m.UserID = id
			if _, err := q.CreateMembership(ctx, m); err != nil {
				t.Fatal(err)
			}
		}
		return member{id: id, studio: s.a.ID, session: identitytest.SignIn(t, d, s.idSvc, s.outbox, email)}
	}
	s.owner = join("a-owner@alpha.test", "owner", sqlc.CreateMembershipParams{TenantID: s.b.ID, Role: "artist"})
	s.artist = join("b-artist@alpha.test", "artist")
	s.assistant = join("c-assistant@alpha.test", "assistant")
	s.guest = join("d-guest@alpha.test", "guest")
	s.switchTo(t, &s.owner, s.a)
	return s
}

func (s *site) config() calendars.Config {
	return calendars.Config{PublicBaseURL: "http://app.test/", Box: s.box, Fake: s.fake, FakeAll: true}
}

func (s *site) now() time.Time { return fakeNow.Add(time.Duration(s.offset.Load())) }

func (s *site) service(cfg calendars.Config) *calendars.Service {
	return calendars.NewService(s.db, s.now, s.mail, cfg)
}

// serve is the whole API with the calendars as cfg says.
func (s *site) serve(cfg calendars.Config) *echo.Echo {
	return httpx.NewServer(httpx.Deps{
		Env: "dev", Tenancy: s.tenSvc, Identity: s.idSvc, Outbox: s.outbox, Calendars: calendars.NewHandler(s.service(cfg)),
	})
}

func (s *site) switchTo(t *testing.T, m *member, studio sqlc.Tenant) {
	t.Helper()
	rec := s.call(t, *m, http.MethodPut, "/me/active-tenant", map[string]any{"slug": studio.Slug})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("switch studio: %d %s", rec.Code, rec.Body)
	}
	m.studio = studio.ID
}

func (s *site) call(t *testing.T, m member, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequestWithContext(context.Background(), method, path, &buf)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("Cookie", "tp_session="+m.session)
	r.Header.Set("X-Tp-Tenant", m.studio.String())
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

func want[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var out T
	if rec.Code != status {
		t.Fatalf("got %d %s; want %d", rec.Code, rec.Body, status)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%v in %s", err, rec.Body)
	}
	return out
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var b struct{ Code, Message string }
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Code != code || b.Message == "" {
		t.Fatalf("got %d %s; want %d %q", rec.Code, rec.Body, status, code)
	}
}

// start asks for the address to connect at, and returns the query the vendor sends the browser
// back with: the fake's address is the callback itself.
func (s *site) start(t *testing.T, m member) url.Values {
	t.Helper()
	got := want[struct{ URL string }](t, s.call(t, m, http.MethodPost, "/agenda/calendar/connect", nil), http.StatusOK)
	u, err := url.Parse(got.URL)
	if err != nil || !strings.HasPrefix(got.URL, "http://app.test/api/oauth/google/callback?") || u.Query().Get("state") == "" {
		t.Fatalf("url = %q (%v)", got.URL, err)
	}
	return u.Query()
}

// back is the browser coming back with query and a session's cookie, and nothing else. It
// returns the outcome in the address it is sent to.
func (s *site) back(t *testing.T, session string, query url.Values) string {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/oauth/google/callback?"+query.Encode(), http.NoBody)
	if session != "" {
		r.Header.Set("Cookie", "tp_session="+session)
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	outcome, ok := strings.CutPrefix(rec.Header().Get("Location"), "http://app.test/app/agenda/settings?calendar=")
	if rec.Code != http.StatusSeeOther || !ok || rec.Header().Get("Referrer-Policy") != "no-referrer" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("callback answered %d %v", rec.Code, rec.Header())
	}
	return outcome
}

func (s *site) connect(t *testing.T, m member) {
	t.Helper()
	if got := s.back(t, m.session, s.start(t, m)); got != "connected" {
		t.Fatalf("connecting ended as %q", got)
	}
}

type status struct {
	Status                string
	CanWrite, CanReadBusy bool
	CalendarReady         bool
	AccountLabel          *string
	LastReadAt            *time.Time
	Unreadable            []string
}

func (s *site) status(t *testing.T, m member) status {
	t.Helper()
	return want[status](t, s.call(t, m, http.MethodGet, "/agenda/calendar", nil), http.StatusOK)
}

type choice struct {
	ID, Name string
	Selected bool
}

func (s *site) list(t *testing.T, m member) []choice {
	t.Helper()
	return want[struct{ Items []choice }](t, s.call(t, m, http.MethodGet, "/agenda/calendar/calendars", nil), http.StatusOK).Items
}

func (s *site) choose(t *testing.T, m member, ids ...string) *httptest.ResponseRecorder {
	t.Helper()
	return s.call(t, m, http.MethodPatch, "/agenda/calendar", map[string]any{"busyCalendarIds": append([]string{}, ids...)})
}

// row is m's connection as it is stored, or nil.
func (s *site) row(t *testing.T, m member) *sqlc.CalendarConnection {
	t.Helper()
	var out *sqlc.CalendarConnection
	err := rls.New(s.d.Runtime).WithTenant(context.Background(), rls.System(m.studio), func(q *sqlc.Queries) error {
		c, err := q.GetUserCalendarConnection(context.Background(), m.id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		out = &c
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// token is the token stored for m, opened.
func (s *site) token(t *testing.T, m member) calendars.Token {
	t.Helper()
	c := s.row(t, m)
	if c == nil {
		t.Fatal("no connection")
	}
	raw, err := s.box.Open(c.TokenSealed, secretbox.AAD("calendar_token", c.TenantID, c.ID))
	if err != nil {
		t.Fatal(err)
	}
	var tok struct {
		Access  string `json:"access"`
		Refresh string `json:"refresh"`
	}
	if err := json.Unmarshal(raw, &tok); err != nil || tok.Access == "" || tok.Refresh == "" {
		t.Fatalf("the stored token does not read (%v)", err)
	}
	return calendars.Token{Access: tok.Access, Refresh: tok.Refresh}
}

// exec runs sql in m's studio, as the system.
func (s *site) exec(t *testing.T, m member, sql string, args ...any) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Runtime.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, m.studio.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// count is how many rows sql counts in m's studio.
func (s *site) count(t *testing.T, m member, sql string, args ...any) int {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Runtime.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, m.studio.String()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
