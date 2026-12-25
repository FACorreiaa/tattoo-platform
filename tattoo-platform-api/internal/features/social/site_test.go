package social_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/social"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/secretbox"
	"tt-platform-api/internal/platform/testdb"

	"tt-platform-api/internal/features/tenancy"
)

// hooked is the fake with something that happens while a call is under way, once, and answers
// that get lost.
type hooked struct {
	*social.Fake
	mu    sync.Mutex
	hooks map[string]func()
	// lost, when set, is what the next call of that name answers though it was done.
	lost map[string]error
}

func (h *hooked) during(call string, fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hooks[call] = fn
}

func (h *hooked) lose(call string, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lost[call] = err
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

func (h *hooked) answer(call string, err error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if lost := h.lost[call]; err == nil && lost != nil {
		delete(h.lost, call)
		return lost
	}
	return err
}

func (h *hooked) Exchange(ctx context.Context, code, redirectURL string) (social.Account, error) {
	h.run("exchange")
	return h.Fake.Exchange(ctx, code, redirectURL)
}

func (h *hooked) Refresh(ctx context.Context, t social.Token) (social.Token, error) {
	h.run("refresh")
	return h.Fake.Refresh(ctx, t)
}

func (h *hooked) CreateContainer(ctx context.Context, a social.Account, p social.Post) (string, error) {
	id, err := h.Fake.CreateContainer(ctx, a, p)
	h.run("create")
	if err := h.answer("create", err); err != nil {
		return "", err
	}
	return id, nil
}

func (h *hooked) Publish(ctx context.Context, a social.Account, id string) (string, error) {
	h.run("publish")
	media, err := h.Fake.Publish(ctx, a, id)
	if err := h.answer("publish", err); err != nil {
		return "", err
	}
	return media, nil
}

// copies makes the Instagram copy of a photo at once, or not while hold is set.
type copies struct{ hold atomic.Bool }

func (c *copies) AskForRenditions(ctx context.Context, q *sqlc.Queries, _ rls.Enqueuer, _ uuid.UUID, ids []uuid.UUID) error {
	if c.hold.Load() {
		return nil
	}
	for _, id := range ids {
		if _, err := q.MarkRenditionReady(ctx, sqlc.MarkRenditionReadyParams{Width: 1080, Height: 1350, ID: id}); err != nil {
			return err
		}
	}
	return nil
}

type member struct {
	id      uuid.UUID
	session string
	studio  uuid.UUID
}

type site struct {
	d       testdb.DB
	server  *echo.Echo
	fake    *hooked
	copies  *copies
	box     *secretbox.Box
	offset  *atomic.Int64 // moves the clock forward from fakeNow
	a, b    sqlc.Tenant
	workers *river.Workers
	// Of studio alpha. owner is beta's owner too.
	owner, artist, second member

	db     *rls.Runner
	idSvc  *identity.Service
	outbox *mailer.Outbox // the sign-in links
	mail   *mailer.Outbox
	tenSvc *tenancy.Service
}

func newSite(t *testing.T) *site {
	t.Helper()
	ctx := context.Background()
	d := testdb.New(t)
	box, err := secretbox.New([]byte(strings.Repeat("k", secretbox.KeySize)))
	if err != nil {
		t.Fatal(err)
	}
	s := &site{d: d, box: box, copies: &copies{}, offset: &atomic.Int64{}, outbox: mailer.NewOutbox(), mail: mailer.NewOutbox()}
	s.fake = &hooked{Fake: social.NewFake(s.now), hooks: map[string]func(){}, lost: map[string]error{}}
	// One connection: a call to the platform from inside a transaction would leave none for what
	// a hook does meanwhile, and hang.
	s.db = jobstest.Runner(t, d.RuntimePool(t, 1))
	runtime := jobstest.Runner(t, d.Runtime)
	s.idSvc = identity.NewService(runtime, s.outbox, identity.Config{PublicBaseURL: "http://app.test"}, time.Now)
	s.tenSvc = tenancy.NewService(runtime)
	s.use(s.config())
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
	s.owner = join("a-owner@alpha.test", "owner", sqlc.CreateMembershipParams{TenantID: s.b.ID, Role: "owner"})
	s.second = join("b-owner@alpha.test", "owner")
	s.artist = join("c-artist@alpha.test", "artist")
	s.switchTo(t, &s.owner, s.a)
	s.sql(t, `DELETE FROM river_job`) // the sign-ins'
	return s
}

func (s *site) config() social.Config {
	return social.Config{PublicBaseURL: "http://app.test/", Box: s.box, Fake: s.fake, FakeAll: true}
}

// use is the whole API and the workers with Instagram as cfg says.
func (s *site) use(cfg social.Config) *social.Service {
	svc := social.NewService(s.db, s.now, s.mail, s.copies, cfg)
	s.server = httpx.NewServer(httpx.Deps{Env: "dev", Tenancy: s.tenSvc, Identity: s.idSvc, Outbox: s.outbox, Social: social.NewHandler(svc)})
	s.workers = river.NewWorkers()
	svc.AddWorkers(s.workers)
	return svc
}

func (s *site) now() time.Time { return fakeNow.Add(time.Duration(s.offset.Load())) }

func (s *site) later(d time.Duration) { s.offset.Add(int64(d)) }

func (s *site) switchTo(t *testing.T, m *member, studio sqlc.Tenant) {
	t.Helper()
	if rec := s.call(t, *m, http.MethodPut, "/me/active-tenant", map[string]any{"slug": studio.Slug}); rec.Code != http.StatusNoContent {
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

// start asks for the address to connect at, and returns the query the browser comes back with:
// the fake's address is the callback itself.
func (s *site) start(t *testing.T, m member) url.Values {
	t.Helper()
	got := want[struct{ URL string }](t, s.call(t, m, http.MethodPost, "/studio/instagram/connect", nil), http.StatusOK)
	u, err := url.Parse(got.URL)
	if err != nil || !strings.HasPrefix(got.URL, "http://app.test/api/oauth/instagram/callback?") || u.Query().Get("state") == "" {
		t.Fatalf("url = %q (%v)", got.URL, err)
	}
	return u.Query()
}

// back is the browser coming back with query and a session's cookie, and nothing else. It
// returns the outcome in the address it is sent to.
func (s *site) back(t *testing.T, session string, query url.Values) string {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/oauth/instagram/callback?"+query.Encode(), http.NoBody)
	if session != "" {
		r.Header.Set("Cookie", "tp_session="+session)
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	outcome, ok := strings.CutPrefix(rec.Header().Get("Location"), "http://app.test/app/studio?instagram=")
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

func (s *site) disconnect(t *testing.T) {
	t.Helper()
	if rec := s.call(t, s.owner, http.MethodDelete, "/studio/instagram", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("disconnect: %d %s", rec.Code, rec.Body)
	}
}

type connection struct {
	Status   string
	Username *string
}

func (s *site) status(t *testing.T, m member) connection {
	t.Helper()
	return want[connection](t, s.call(t, m, http.MethodGet, "/studio/instagram", nil), http.StatusOK)
}

type view struct {
	Connection connection
	Shape      *struct{ Width, Height int }
	Problem    *struct {
		Code    string
		MediaID uuid.UUID
	}
	Crosspost *struct {
		State       string
		Permalink   *string
		ErrorCode   *string
		RequestedAt time.Time
	}
}

func path(post uuid.UUID) string { return "/posts/" + post.String() + "/instagram" }

func (s *site) view(t *testing.T, post uuid.UUID) view {
	t.Helper()
	return want[view](t, s.call(t, s.owner, http.MethodGet, path(post), nil), http.StatusOK)
}

func (s *site) send(t *testing.T, post uuid.UUID, caption string) *httptest.ResponseRecorder {
	t.Helper()
	return s.call(t, s.owner, http.MethodPost, path(post), map[string]string{"caption": caption})
}

func (s *site) sent(t *testing.T, post uuid.UUID) {
	t.Helper()
	if v := want[view](t, s.send(t, post, "Fineline"), http.StatusAccepted); v.Crosspost == nil || v.Crosspost.State != "sending" {
		t.Fatalf("after sending: %+v", v.Crosspost)
	}
}

// ends says how the post's cross-post ended: its state, and the error if it failed.
func (s *site) ends(t *testing.T, post uuid.UUID, state, code string) {
	t.Helper()
	c := s.view(t, post).Crosspost
	got := ""
	if c != nil && c.ErrorCode != nil {
		got = *c.ErrorCode
	}
	if c == nil || c.State != state || got != code {
		t.Fatalf("crosspost = %+v (%s), want %s %s", c, got, state, code)
	}
}

// size is a photo's.
type size struct{ w, h int32 }

var portrait = size{1080, 1440} // 3:4, as a phone's

// post is a published post of alpha with photos of these sizes. It returns their ids too.
func (s *site) post(t *testing.T, sizes ...size) (uuid.UUID, []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	var (
		id  uuid.UUID
		ids []uuid.UUID
	)
	s.tx(t, s.a.ID, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		p, err := q.CreatePost(ctx, sqlc.CreatePostParams{TenantID: s.a.ID, ArtistUserID: s.artist.id, Caption: "Fineline"})
		if err != nil {
			return err
		}
		id = p.ID
		for i, z := range sizes {
			m, err := q.CreateMedia(ctx, sqlc.CreateMediaParams{TenantID: s.a.ID, Kind: "post", ContentType: "image/jpeg", Bytes: 1000, CreatedBy: &s.artist.id})
			if err != nil {
				return err
			}
			ids = append(ids, m.ID)
			// The original is another size: what counts is the largest variant's.
			if _, err := tx.Exec(ctx, `UPDATE media SET state = 'ready', width = 4000, height = 4000, widths = '{480,1080}',
				variant_widths = ARRAY[$2, $3]::int[], variant_heights = ARRAY[$4, $5]::int[], variant_format = 'jpg' WHERE id = $1`,
				m.ID, z.w/2, z.w, z.h/2, z.h); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO post_media (tenant_id, post_id, media_id, position, alt) VALUES ($1, $2, $3, $4, $5)`,
				s.a.ID, id, m.ID, i, "Foto "+string(rune('A'+i))); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE posts SET state = 'published', published_at = now() WHERE id = $1`, id)
		return err
	})
	return id, ids
}

func (s *site) tx(t *testing.T, tenant uuid.UUID, fn func(pgx.Tx) error) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Runtime.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, tenant.String()); err != nil {
		t.Fatal(err)
	}
	if err := fn(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func (s *site) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	s.tx(t, s.a.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), sql, args...)
		return err
	})
}

func (s *site) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	s.tx(t, s.a.ID, func(tx pgx.Tx) error { return tx.QueryRow(context.Background(), sql, args...).Scan(&n) })
	return n
}

// row is a studio's connection as it is stored, or nil.
func (s *site) row(t *testing.T, tenant uuid.UUID) *sqlc.SocialConnection {
	t.Helper()
	var out *sqlc.SocialConnection
	s.tx(t, tenant, func(tx pgx.Tx) error {
		c, err := sqlc.New(tx).GetSocialConnection(context.Background(), "instagram")
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		out = &c
		return err
	})
	return out
}

func (s *site) crosspost(t *testing.T, post uuid.UUID) sqlc.Crosspost {
	t.Helper()
	var out sqlc.Crosspost
	s.tx(t, s.a.ID, func(tx pgx.Tx) error {
		var err error
		out, err = sqlc.New(tx).GetPostCrosspost(context.Background(), sqlc.GetPostCrosspostParams{PostID: post, ExternalID: *s.row(t, s.a.ID).ExternalID})
		return err
	})
	return out
}

func (s *site) sql(t *testing.T, query string) {
	t.Helper()
	if _, err := s.d.Runtime.Exec(context.Background(), query); err != nil {
		t.Fatal(err)
	}
}

func (s *site) queue(t *testing.T, args river.JobArgs) {
	t.Helper()
	if err := jobstest.Runner(t, s.d.Runtime).GlobalJobs(context.Background(), func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(context.Background(), args, nil)
	}); err != nil {
		t.Fatal(err)
	}
}

// works works every job that is ready, which must be n.
func (s *site) works(t *testing.T, n int) {
	t.Helper()
	if got := jobstest.WorkAvailable(t, s.d.Runtime, s.workers); got != n {
		t.Fatalf("worked %d jobs, want %d", got, n)
	}
}

// wake makes the one job that waits for a time ready, and works it.
func (s *site) wake(t *testing.T) {
	t.Helper()
	s.sql(t, `UPDATE river_job SET state = 'available', scheduled_at = now() WHERE state IN ('scheduled', 'retryable')`)
	s.works(t, 1)
}

// waiting is how long the one job that waits still does, to the second, and how many attempts
// it spent.
func (s *site) waiting(t *testing.T) (wait time.Duration, attempts int) {
	t.Helper()
	var secs float64
	if err := s.d.Runtime.QueryRow(context.Background(), `SELECT extract(epoch FROM scheduled_at - finalized_or_now)::float8, attempt FROM (
		SELECT scheduled_at, now() AS finalized_or_now, attempt FROM river_job WHERE state = 'scheduled') j`).Scan(&secs, &attempts); err != nil {
		t.Fatal(err)
	}
	return time.Duration(secs * float64(time.Second)).Round(time.Minute), attempts
}

func captured(t *testing.T) *bytes.Buffer {
	t.Helper()
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &log
}

func (s *site) profile() []string {
	var out []string
	for _, p := range s.fake.Published() {
		out = append(out, p.Post.Caption)
	}
	return slices.Clip(out)
}
