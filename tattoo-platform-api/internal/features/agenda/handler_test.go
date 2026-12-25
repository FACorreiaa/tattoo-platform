package agenda_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// member is a signed-in member of a studio.
type member struct {
	id      uuid.UUID
	session string
	studio  uuid.UUID
}

// testNow is the agenda's and the ledger's clock until a test moves it (site.offset): noon in
// Lisbon on a Tuesday.
var testNow = time.Date(2027, 1, 12, 12, 0, 0, 0, time.UTC)

type site struct {
	server   *echo.Echo
	svc      *agenda.Service
	visitors *insights.Service
	jobs     *river.Workers // the ledger's and the agenda's
	mail     *mailer.Outbox // the agenda's; the sign-in links are not in it
	// offset moves the clock forward from testNow.
	offset *atomic.Int64
	d      testdb.DB
	a, b   sqlc.Tenant
	// Of studio alpha.
	owner, artist, other, assistant, guest member
	// The owner and an artist of studio beta.
	bOwner, bArtist member
}

func newSite(t *testing.T) site {
	t.Helper()
	ctx := context.Background()
	d := testdb.New(t)
	runtime := jobstest.Runner(t, d.Runtime)
	outbox, mail := mailer.NewOutbox(), mailer.NewOutbox()
	idSvc := identity.NewService(runtime, outbox, identity.Config{PublicBaseURL: "http://app.test"}, time.Now)
	offset := &atomic.Int64{}
	clock := func() time.Time { return testNow.Add(time.Duration(offset.Load())) }
	ledger := vip.NewService(runtime, clock)
	tenSvc := tenancy.NewService(runtime)
	visitors := insights.NewService(runtime, clock, "http://app.test")
	leads := intake.NewService(runtime, nil, nil, outbox, intake.Config{PublicBaseURL: "http://app.test"}, clock)
	svc, workers := agenda.NewService(runtime, clock, ledger, leads, visitors, nil, mail, agenda.Config{PublicBaseURL: "http://app.test/"}), river.NewWorkers()
	ledger.AddWorkers(workers)
	svc.AddWorkers(workers)
	s := site{d: d, svc: svc, mail: mail, visitors: visitors, offset: offset, jobs: workers, server: httpx.NewServer(httpx.Deps{
		Env: "dev", Tenancy: tenSvc, Identity: idSvc, Outbox: outbox, Agenda: agenda.NewHandler(svc, tenSvc),
		Intake: intake.NewHandler(leads, tenSvc),
	})}
	q := sqlc.New(d.Owner)
	studio := func(slug string) sqlc.Tenant {
		tn, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "en"})
		if err != nil {
			t.Fatal(err)
		}
		return tn
	}
	s.a, s.b = studio("alpha"), studio("beta")
	join := func(tn sqlc.Tenant, email, role string) member {
		id, err := q.EnsureUserByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: tn.ID, Role: role}); err != nil {
			t.Fatal(err)
		}
		return member{id: id, studio: tn.ID, session: identitytest.SignIn(t, d, idSvc, outbox, email)}
	}
	s.owner = join(s.a, "a-owner@alpha.test", "owner")
	s.artist = join(s.a, "b-artist@alpha.test", "artist")
	s.other = join(s.a, "c-other@alpha.test", "artist")
	s.assistant = join(s.a, "d-assistant@alpha.test", "assistant")
	s.guest = join(s.a, "e-guest@alpha.test", "guest")
	s.bOwner = join(s.b, "owner@beta.test", "owner")
	s.bArtist = join(s.b, "artist@beta.test", "artist")
	return s
}

func (s site) call(t *testing.T, m member, method, path string, body any) *httptest.ResponseRecorder {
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

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var b struct{ Code, Message string }
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Code != code || b.Message == "" {
		t.Fatalf("got %d %s; want %d %q", rec.Code, rec.Body, status, code)
	}
}

// want decodes the body of an answer with the given status.
func want[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var v T
	if rec.Code != status {
		t.Fatalf("got %d %s; want %d", rec.Code, rec.Body, status)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

// rows runs a count on alpha or beta, as the system scope would see it.
func (s site) rows(t *testing.T, tenant uuid.UUID, count func(*sqlc.Queries) (int, error)) int {
	t.Helper()
	var n int
	err := rls.New(s.d.Runtime).WithTenant(context.Background(), rls.System(tenant), func(q *sqlc.Queries) error {
		var err error
		n, err = count(q)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// hold runs query as alpha's system scope in a transaction of its own, which keeps its
// locks until release commits it.
func (s site) hold(t *testing.T, query string, args ...any) (release func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, s.a.ID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// blocked waits until n database sessions wait for another's lock.
func (s site) blocked(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var got int
		if err := s.d.Owner.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND cardinality(pg_blocking_pids(pid)) > 0`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d sessions are blocked, want %d", got, n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// later runs request in its own goroutine.
func later(request func() *httptest.ResponseRecorder) <-chan *httptest.ResponseRecorder {
	out := make(chan *httptest.ResponseRecorder, 1)
	go func() { out <- request() }()
	return out
}

func answer(t *testing.T, ch <-chan *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	select {
	case rec := <-ch:
		return rec
	case <-time.After(30 * time.Second):
		t.Fatal("no answer")
		return nil
	}
}
