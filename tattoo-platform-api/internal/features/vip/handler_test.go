package vip_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/clients"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// studio is a server with two studios, alpha and bravo, each with the default tiers. In
// alpha an owner, an artist and an active guest are signed in; in bravo an owner. Every
// session exists before any event, because signing in works every pending job with the
// identity workers alone.
type studio struct {
	d       testdb.DB
	sys     *rls.Runner // the owner pool, for setup as the system scope
	server  *echo.Echo
	workers *river.Workers
	a, b    sqlc.Tenant
	// sessions
	owner, artist, guest, ownerB string
	guestID                      uuid.UUID
}

func newStudio(t *testing.T) studio {
	t.Helper()
	ctx := context.Background()
	d := testdb.New(t)
	outbox := mailer.NewOutbox()
	runtime := jobstest.Runner(t, d.Runtime)
	idSvc := identity.NewService(runtime, outbox, identity.Config{PublicBaseURL: "http://app.test"}, time.Now)
	vipSvc := vip.NewService(runtime, time.Now)
	w := river.NewWorkers()
	vipSvc.AddWorkers(w)
	s := studio{
		d:   d,
		sys: rls.New(d.Owner),
		server: httpx.NewServer(httpx.Deps{
			Env:      "dev",
			Tenancy:  tenancy.NewService(runtime),
			Identity: idSvc,
			Clients:  clients.NewHandler(clients.NewService(runtime, time.Now)),
			VIP:      vip.NewHandler(vipSvc),
			Outbox:   outbox,
		}),
		workers: w,
	}
	q := sqlc.New(d.Owner)
	for _, slug := range []string{"alpha", "bravo"} {
		tn, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "pt-PT"})
		if err != nil {
			t.Fatal(err)
		}
		if err := vipSvc.EnsureDefaultTiers(ctx, tn.ID, "en"); err != nil {
			t.Fatal(err)
		}
		if slug == "alpha" {
			s.a = tn
		} else {
			s.b = tn
		}
	}
	s.member(t, s.a, "owner@alpha.test", "owner")
	s.member(t, s.a, "artist@alpha.test", "artist")
	s.member(t, s.b, "owner@bravo.test", "owner")
	s.guestID = s.activeGuest(t, s.a, "guest@elsewhere.test")
	signIn := func(email string) string { return identitytest.SignIn(t, d, idSvc, outbox, email) }
	s.owner, s.artist, s.guest, s.ownerB = signIn("owner@alpha.test"), signIn("artist@alpha.test"), signIn("guest@elsewhere.test"), signIn("owner@bravo.test")
	return s
}

func (s studio) member(t *testing.T, tn sqlc.Tenant, email, role string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(s.d.Owner)
	id, err := q.EnsureUserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: tn.ID, Role: role}); err != nil {
		t.Fatal(err)
	}
	return id
}

// activeGuest makes email a guest of tn with a confirmed spot from yesterday to tomorrow.
func (s studio) activeGuest(t *testing.T, tn sqlc.Tenant, email string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	user := s.member(t, tn, email, "guest")
	today := time.Now().UTC().Truncate(24 * time.Hour)
	var spot uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		sp, err := q.CreateGuestSpot(ctx, sqlc.CreateGuestSpotParams{
			TenantID: tn.ID, UserID: user, GuestName: "Guest", StartsOn: today.AddDate(0, 0, -1), EndsOn: today.AddDate(0, 0, 1),
		})
		spot = sp.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.sys.WithTenant(ctx, rls.Scope{TenantID: tn.ID, UserID: user, Role: rls.RoleGuestInactive}, func(q *sqlc.Queries) error {
		_, err := q.AcceptGuestSpot(ctx, spot)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return user
}

// client creates a client of tn named name, assigned to assignee unless it is uuid.Nil.
func (s studio) client(t *testing.T, tn sqlc.Tenant, name string, assignee uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id := uuid.New()
	if err := s.sys.WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error {
		if assignee != uuid.Nil {
			if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: tn.ID, ClientID: id, UserID: assignee}); err != nil {
				return err
			}
		}
		_, err := q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{TenantID: tn.ID, ID: id, Name: name})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// call sends method path with body as JSON, the session cookie and, unless studio is
// uuid.Nil, the X-Tp-Tenant header.
func (s studio) call(t *testing.T, method, path, session string, tenant uuid.UUID, body any) *httptest.ResponseRecorder {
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
	if session != "" {
		r.Header.Set("Cookie", "tp_session="+session)
	}
	if tenant != uuid.Nil {
		r.Header.Set("X-Tp-Tenant", tenant.String())
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

// record records an event on client as session, in alpha, and returns it; it must be 201.
func (s studio) record(t *testing.T, session string, client uuid.UUID, body map[string]any) eventBody {
	t.Helper()
	rec := s.call(t, http.MethodPost, "/clients/"+client.String()+"/events", session, s.a.ID, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("record %v: %d %s", body, rec.Code, rec.Body)
	}
	return decodeJSON[eventBody](t, rec)
}

// session100 is a €100 session an hour ago: 40 + 10 points, recency 1.0, so a score of
// 50, the default Bronze minimum.
func session100() map[string]any {
	return map[string]any{"kind": "session", "valueCents": 10000, "occurredAt": time.Now().Add(-time.Hour)}
}

// work works the enqueued jobs and fails unless there were exactly want.
func (s studio) work(t *testing.T, want int) {
	t.Helper()
	if n := jobstest.WorkAvailable(t, s.d.Runtime, s.workers); n != want {
		t.Fatalf("worked %d jobs, want %d", n, want)
	}
}

// countRows runs a count on the owner pool outside any studio: for River's tables.
func (s studio) countRows(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := s.d.Owner.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// voids counts the void rows naming eventID, as alpha's system scope: FORCE row-level
// security hides every row from a transaction with no studio, the owner's included.
func (s studio) voids(t *testing.T, eventID uuid.UUID) int {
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
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM client_events WHERE voids_event_id = $1`, eventID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var b struct{ Code, Message string }
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Code != code || b.Message == "" {
		t.Fatalf("got %d %s; want %d %q", rec.Code, rec.Body, status, code)
	}
}

// requireKeys fails unless the JSON object in raw has every key.
func requireKeys(t *testing.T, raw []byte, keys ...string) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			t.Errorf("no %q in %s", k, raw)
		}
	}
}

// tierOf returns the "tier" member of a JSON object as "null" or "<rank> <name>". It
// fails if the key is missing: a missing tier is not a null one.
func tierOf(t *testing.T, raw []byte) string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	v, ok := m["tier"]
	if !ok {
		t.Fatalf("no tier in %s", raw)
	}
	if string(v) == "null" {
		return "null"
	}
	var tr tierRef
	if err := json.Unmarshal(v, &tr); err != nil || tr.Name == "" {
		t.Fatalf("tier %s: %v", v, err)
	}
	return strconv.Itoa(tr.Rank) + " " + tr.Name
}

type tierRef struct {
	Rank int    `json:"rank"`
	Name string `json:"name"`
}

type eventBody struct {
	ID         uuid.UUID `json:"id"`
	Kind       string    `json:"kind"`
	ValueCents int64     `json:"valueCents"`
	OccurredAt time.Time `json:"occurredAt"`
	Note       *string   `json:"note"`
	Voided     bool      `json:"voided"`
}

type scoreBody struct {
	Components struct {
		Sessions     int        `json:"sessions"`
		SpendPoints  int        `json:"spendPoints"`
		Raw          int        `json:"raw"`
		Recency      float64    `json:"recency"`
		LastActivity *time.Time `json:"lastActivity"`
		Score        int        `json:"score"`
	} `json:"components"`
	Tier       *tierRef   `json:"tier"`
	ComputedAt *time.Time `json:"computedAt"`
}

type rankingBody struct {
	Items []struct {
		Rank   int `json:"rank"`
		Client struct {
			ID   uuid.UUID `json:"id"`
			Name string    `json:"name"`
		} `json:"client"`
		Score        int        `json:"score"`
		Tier         *tierRef   `json:"tier"`
		LastActivity *time.Time `json:"lastActivity"`
	} `json:"items"`
	Total int `json:"total"`
}

type tierBody struct {
	ID          uuid.UUID `json:"id"`
	Rank        int       `json:"rank"`
	Name        string    `json:"name"`
	MinScore    int       `json:"minScore"`
	DiscountPct int       `json:"discountPct"`
	Perks       string    `json:"perks"`
}

type tiersBody struct {
	Items []tierBody `json:"items"`
	Total int        `json:"total"`
}

type distributionBody struct {
	Tiers []struct {
		Tier  tierRef `json:"tier"`
		Count int     `json:"count"`
	} `json:"tiers"`
	Untiered int `json:"untiered"`
}

// TestEventsOverHTTP records, lists and voids events, reads the score they make, and
// covers every error code of the event and score operations.
func TestEventsOverHTTP(t *testing.T) {
	s := newStudio(t)
	ana := s.client(t, s.a, "Ana", uuid.Nil)
	unscored := s.client(t, s.a, "Bia", uuid.Nil)
	events := "/clients/" + ana.String() + "/events"

	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	rec := s.call(t, http.MethodPost, events, s.owner, s.a.ID, map[string]any{
		"kind": "session", "valueCents": 12000, "occurredAt": at, "note": "  first piece ",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("record: %d %s", rec.Code, rec.Body)
	}
	requireKeys(t, rec.Body.Bytes(), "id", "kind", "valueCents", "occurredAt", "note", "voided")
	ev := decodeJSON[eventBody](t, rec)
	if ev.ID == uuid.Nil || ev.Kind != "session" || ev.ValueCents != 12000 || !ev.OccurredAt.Equal(at) ||
		ev.Note == nil || *ev.Note != "first piece" || ev.Voided {
		t.Fatalf("recorded event %+v", ev)
	}
	// A reply with no value, date or note: now, 0, and no note key.
	rec = s.call(t, http.MethodPost, events, s.artist, s.a.ID, map[string]any{"kind": "reply"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("record reply: %d %s", rec.Code, rec.Body)
	}
	reply := decodeJSON[eventBody](t, rec)
	if reply.ValueCents != 0 || reply.Note != nil || time.Since(reply.OccurredAt) > time.Minute {
		t.Fatalf("reply %+v", reply)
	}
	s.work(t, 2)

	rec = s.call(t, http.MethodGet, events, s.owner, uuid.Nil, nil)
	list := decodeJSON[struct {
		Items []eventBody `json:"items"`
		Total int         `json:"total"`
	}](t, rec)
	if rec.Code != http.StatusOK || list.Total != 2 || len(list.Items) != 2 || list.Items[0].ID != reply.ID || list.Items[1].ID != ev.ID {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}

	rec = s.call(t, http.MethodGet, "/clients/"+ana.String()+"/score", s.owner, uuid.Nil, nil)
	requireKeys(t, rec.Body.Bytes(), "components", "tier", "computedAt")
	sc := decodeJSON[scoreBody](t, rec)
	// 40 for the session, 12 spend points, 2 for the reply.
	if rec.Code != http.StatusOK || sc.Components.Sessions != 1 || sc.Components.SpendPoints != 12 || sc.Components.Raw != 54 ||
		sc.Components.Score != 54 || sc.Components.Recency != 1 || sc.Components.LastActivity == nil ||
		sc.Tier == nil || *sc.Tier != (tierRef{1, "Bronze"}) || sc.ComputedAt == nil {
		t.Fatalf("score: %d %s", rec.Code, rec.Body)
	}
	var raw struct {
		Components map[string]json.RawMessage `json:"components"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)
	for _, k := range []string{"sessions", "spendPoints", "bookingsKept", "shopPurchases", "referralsConverted", "replies", "raw", "recency", "lastActivity", "score"} {
		if _, ok := raw.Components[k]; !ok {
			t.Errorf("components has no %q: %s", k, rec.Body)
		}
	}

	// A client not scored yet: zeros, no tier, computedAt null.
	rec = s.call(t, http.MethodGet, "/clients/"+unscored.String()+"/score", s.owner, uuid.Nil, nil)
	if sc := decodeJSON[scoreBody](t, rec); rec.Code != http.StatusOK || sc.Components.Score != 0 || sc.Tier != nil || sc.ComputedAt != nil {
		t.Fatalf("unscored: %d %s", rec.Code, rec.Body)
	}
	if tierOf(t, rec.Body.Bytes()) != "null" {
		t.Fatalf("unscored tier: %s", rec.Body)
	}

	// Void the session: 204, the score drops below Bronze, and a second void is a 409.
	void := events + "/" + ev.ID.String() + "/void"
	if rec := s.call(t, http.MethodPost, void, s.owner, s.a.ID, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("void: %d %s", rec.Code, rec.Body)
	}
	s.work(t, 1)
	rec = s.call(t, http.MethodGet, "/clients/"+ana.String()+"/score", s.owner, uuid.Nil, nil)
	if sc := decodeJSON[scoreBody](t, rec); sc.Components.Score != 2 || sc.Tier != nil {
		t.Fatalf("score after void: %s", rec.Body)
	}
	rec = s.call(t, http.MethodGet, events, s.owner, uuid.Nil, nil)
	if l := decodeJSON[struct {
		Items []eventBody `json:"items"`
	}](t, rec); len(l.Items) != 2 || !l.Items[1].Voided || l.Items[0].Voided {
		t.Fatalf("list after void: %s", rec.Body)
	}

	unknown := uuid.NewString()
	for _, tc := range []struct {
		name         string
		method, path string
		session      string
		tenant       uuid.UUID
		body         any
		status       int
		code         string
	}{
		{"void kind", http.MethodPost, events, s.owner, s.a.ID, map[string]any{"kind": "void"}, 422, "invalid_event_kind"},
		{"unknown kind", http.MethodPost, events, s.owner, s.a.ID, map[string]any{"kind": "tip"}, 422, "invalid_event_kind"},
		{"no kind", http.MethodPost, events, s.owner, s.a.ID, map[string]any{}, 422, "invalid_event_kind"},
		{"value on booking", http.MethodPost, events, s.owner, s.a.ID, map[string]any{"kind": "booking_kept", "valueCents": 100}, 422, "invalid_event_value"},
		{"negative value", http.MethodPost, events, s.owner, s.a.ID, map[string]any{"kind": "session", "valueCents": -1}, 422, "invalid_event_value"},
		{"value over the cap", http.MethodPost, events, s.owner, s.a.ID, map[string]any{"kind": "shop_purchase", "valueCents": 1_000_000_001}, 422, "invalid_event_value"},
		{"in the future", http.MethodPost, events, s.owner, s.a.ID, map[string]any{"kind": "reply", "occurredAt": time.Now().Add(48 * time.Hour)}, 422, "event_in_future"},
		{"long note", http.MethodPost, events, s.owner, s.a.ID, map[string]any{"kind": "reply", "note": strings.Repeat("x", 201)}, 422, "invalid_event_note"},
		{"bad date", http.MethodPost, events, s.owner, s.a.ID, map[string]any{"kind": "reply", "occurredAt": "yesterday"}, 400, "invalid_request"},
		{"no header", http.MethodPost, events, s.owner, uuid.Nil, map[string]any{"kind": "reply"}, 400, "studio_header_required"},
		{"signed out", http.MethodGet, events, "", uuid.Nil, nil, 401, "unauthenticated"},
		{"record, unknown client", http.MethodPost, "/clients/" + unknown + "/events", s.owner, s.a.ID, map[string]any{"kind": "reply"}, 404, "client_not_found"},
		{"list, unknown client", http.MethodGet, "/clients/" + unknown + "/events", s.owner, uuid.Nil, nil, 404, "client_not_found"},
		{"void, unknown client", http.MethodPost, "/clients/" + unknown + "/events/" + reply.ID.String() + "/void", s.owner, s.a.ID, nil, 404, "client_not_found"},
		{"score, unknown client", http.MethodGet, "/clients/" + unknown + "/score", s.owner, uuid.Nil, nil, 404, "client_not_found"},
		{"another studio's client", http.MethodPost, events, s.ownerB, s.b.ID, map[string]any{"kind": "reply"}, 404, "client_not_found"},
		{"another studio's score", http.MethodGet, "/clients/" + ana.String() + "/score", s.ownerB, uuid.Nil, nil, 404, "client_not_found"},
		{"unknown event", http.MethodPost, events + "/" + unknown + "/void", s.owner, s.a.ID, nil, 404, "event_not_found"},
		{"another client's event", http.MethodPost, "/clients/" + unscored.String() + "/events/" + reply.ID.String() + "/void", s.owner, s.a.ID, nil, 404, "event_not_found"},
		{"voided already", http.MethodPost, void, s.artist, s.a.ID, nil, 409, "already_voided"},
		{"guest score", http.MethodGet, "/clients/" + ana.String() + "/score", s.guest, uuid.Nil, nil, 403, "forbidden_for_guest"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, s.call(t, tc.method, tc.path, tc.session, tc.tenant, tc.body), tc.status, tc.code)
		})
	}
	s.work(t, 0)
}

// TestValueAtTheCap: exactly €10M is accepted.
func TestValueAtTheCap(t *testing.T) {
	s := newStudio(t)
	ana := s.client(t, s.a, "Ana", uuid.Nil)
	if ev := s.record(t, s.owner, ana, map[string]any{"kind": "session", "valueCents": 1_000_000_000}); ev.ValueCents != 1_000_000_000 {
		t.Fatalf("event %+v", ev)
	}
	s.work(t, 1)
}

// TestGuestVoids: a guest voids the events they recorded, and gets 404 for anyone
// else's, even on a client assigned to them, without voiding it.
func TestGuestVoids(t *testing.T) {
	s := newStudio(t)
	shared := s.client(t, s.a, "Ana", s.guestID)
	other := s.client(t, s.a, "Bia", uuid.Nil)
	events := "/clients/" + shared.String() + "/events"

	mine := s.record(t, s.guest, shared, map[string]any{"kind": "reply"})
	staffs := s.record(t, s.owner, shared, session100())
	s.work(t, 2)

	rec := s.call(t, http.MethodGet, events, s.guest, uuid.Nil, nil)
	if l := decodeJSON[struct {
		Total int `json:"total"`
	}](t, rec); rec.Code != http.StatusOK || l.Total != 2 {
		t.Fatalf("guest list: %d %s", rec.Code, rec.Body)
	}

	wantError(t, s.call(t, http.MethodPost, events+"/"+staffs.ID.String()+"/void", s.guest, s.a.ID, nil), http.StatusNotFound, "event_not_found")
	if n := s.voids(t, staffs.ID); n != 0 {
		t.Fatalf("%d void rows for the staff event after the guest's refused void, want 0", n)
	}
	if rec := s.call(t, http.MethodPost, events+"/"+mine.ID.String()+"/void", s.guest, s.a.ID, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("guest voids own: %d %s", rec.Code, rec.Body)
	}
	if n := s.voids(t, mine.ID); n != 1 {
		t.Fatalf("%d void rows for the guest's event, want 1", n)
	}
	s.work(t, 1)

	// Staff void what a guest recorded. And a client not assigned to the guest is not
	// found at all.
	if rec := s.call(t, http.MethodPost, events+"/"+staffs.ID.String()+"/void", s.artist, s.a.ID, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("artist voids the owner's event: %d %s", rec.Code, rec.Body)
	}
	s.work(t, 1)
	wantError(t, s.call(t, http.MethodPost, "/clients/"+other.String()+"/events", s.guest, s.a.ID, map[string]any{"kind": "reply"}), http.StatusNotFound, "client_not_found")
	wantError(t, s.call(t, http.MethodGet, "/clients/"+other.String()+"/events", s.guest, uuid.Nil, nil), http.StatusNotFound, "client_not_found")
	s.work(t, 0)
}

// TestGuestGetsNoTier: staff see a client's tier on the list, the detail and the
// update; a guest sees tier null on every client, and no ranking.
func TestGuestGetsNoTier(t *testing.T) {
	s := newStudio(t)
	ana := s.client(t, s.a, "Ana", s.guestID)
	s.client(t, s.a, "Bia", s.guestID)
	s.record(t, s.owner, ana, session100())
	s.work(t, 1)

	byName := func(rec *httptest.ResponseRecorder) map[string]string {
		t.Helper()
		var body struct {
			Items []json.RawMessage `json:"items"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
			t.Fatalf("list: %d %s", rec.Code, rec.Body)
		}
		out := map[string]string{}
		for _, it := range body.Items {
			var c struct{ Name string }
			_ = json.Unmarshal(it, &c)
			out[c.Name] = tierOf(t, it)
		}
		return out
	}
	bronze := "1 Bronze"
	if got := byName(s.call(t, http.MethodGet, "/clients", s.owner, uuid.Nil, nil)); got["Ana"] != bronze || got["Bia"] != "null" {
		t.Fatalf("owner's list tiers: %v", got)
	}
	if got := byName(s.call(t, http.MethodGet, "/clients", s.guest, uuid.Nil, nil)); len(got) != 2 || got["Ana"] != "null" || got["Bia"] != "null" {
		t.Fatalf("guest's list tiers: %v, want both null", got)
	}

	detail := "/clients/" + ana.String()
	if rec := s.call(t, http.MethodGet, detail, s.owner, uuid.Nil, nil); rec.Code != http.StatusOK || tierOf(t, rec.Body.Bytes()) != bronze {
		t.Fatalf("owner's detail: %d %s", rec.Code, rec.Body)
	}
	if rec := s.call(t, http.MethodGet, detail, s.guest, uuid.Nil, nil); rec.Code != http.StatusOK || tierOf(t, rec.Body.Bytes()) != "null" {
		t.Fatalf("guest's detail: %d %s", rec.Code, rec.Body)
	}
	if rec := s.call(t, http.MethodPut, detail, s.owner, s.a.ID, map[string]any{"name": "Ana Sousa"}); rec.Code != http.StatusOK || tierOf(t, rec.Body.Bytes()) != bronze {
		t.Fatalf("owner's update: %d %s", rec.Code, rec.Body)
	}
	if rec := s.call(t, http.MethodPut, detail, s.guest, s.a.ID, map[string]any{"name": "Ana S."}); rec.Code != http.StatusOK || tierOf(t, rec.Body.Bytes()) != "null" {
		t.Fatalf("guest's update: %d %s", rec.Code, rec.Body)
	}
	if rec := s.call(t, http.MethodPost, "/clients", s.owner, s.a.ID, map[string]any{"name": "Carla"}); rec.Code != http.StatusCreated || tierOf(t, rec.Body.Bytes()) != "null" {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}

	for _, path := range []string{"/vip/ranking", "/vip/ranking?view=tattooed", "/vip/distribution", "/vip/tiers"} {
		wantError(t, s.call(t, http.MethodGet, path, s.guest, uuid.Nil, nil), http.StatusForbidden, "forbidden_for_guest")
	}
	wantError(t, s.call(t, http.MethodPut, "/vip/tiers", s.guest, s.a.ID, map[string]any{"tiers": []any{}}), http.StatusForbidden, "owner_only")
	s.work(t, 0)
}

// TestRankingViews: active ranks every client by score, tattooed only those with a
// session; equal scores are ordered by name, then id, the same way every time; at most
// 20 items; another studio's clients never appear.
func TestRankingViews(t *testing.T) {
	s := newStudio(t)
	carla := s.client(t, s.a, "Carla", uuid.Nil)
	bruno := s.client(t, s.a, "Bruno", uuid.Nil)
	ana1 := s.client(t, s.a, "Ana", uuid.Nil)
	ana2 := s.client(t, s.a, "Ana", uuid.Nil)
	duarte := s.client(t, s.a, "Duarte", uuid.Nil)
	eva := s.client(t, s.a, "Eva", uuid.Nil)
	elsewhere := s.client(t, s.b, "Zé", uuid.Nil)
	if ana2.String() < ana1.String() {
		ana1, ana2 = ana2, ana1
	}
	s.record(t, s.owner, carla, session100())
	s.record(t, s.owner, carla, session100())
	for _, c := range []uuid.UUID{bruno, ana1, ana2} {
		s.record(t, s.owner, c, session100())
	}
	s.record(t, s.owner, duarte, map[string]any{"kind": "reply"})
	if rec := s.call(t, http.MethodPost, "/clients/"+elsewhere.String()+"/events", s.ownerB, s.b.ID, session100()); rec.Code != http.StatusCreated {
		t.Fatalf("bravo record: %d %s", rec.Code, rec.Body)
	}
	s.work(t, 7)

	type row struct {
		id    uuid.UUID
		score int
		tier  string
	}
	check := func(path string, want []row) {
		t.Helper()
		for range 2 { // the same order every time
			rec := s.call(t, http.MethodGet, path, s.owner, uuid.Nil, nil)
			body := decodeJSON[rankingBody](t, rec)
			if rec.Code != http.StatusOK || body.Total != len(want) || len(body.Items) != len(want) {
				t.Fatalf("%s: %d %s; want %d items", path, rec.Code, rec.Body, len(want))
			}
			for i, w := range want {
				it := body.Items[i]
				tier := ""
				if it.Tier != nil {
					tier = it.Tier.Name
				}
				if it.Rank != i+1 || it.Client.ID != w.id || it.Score != w.score || tier != w.tier || (it.LastActivity == nil) != (w.score == 0) {
					t.Fatalf("%s item %d = %+v, want %+v", path, i, it, w)
				}
			}
		}
	}
	all := []row{{carla, 100, "Bronze"}, {ana1, 50, "Bronze"}, {ana2, 50, "Bronze"}, {bruno, 50, "Bronze"}, {duarte, 2, ""}, {eva, 0, ""}}
	check("/vip/ranking", all)
	check("/vip/ranking?view=active", all)
	check("/vip/ranking?view=tattooed", all[:4])
	rec := s.call(t, http.MethodGet, "/vip/ranking", s.owner, uuid.Nil, nil)
	var raw struct {
		Items []json.RawMessage `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)
	requireKeys(t, raw.Items[5], "rank", "client", "score", "tier", "lastActivity")
	wantError(t, s.call(t, http.MethodGet, "/vip/ranking?view=bogus", s.owner, uuid.Nil, nil), http.StatusBadRequest, "invalid_request")

	// Twenty more clients with no activity: the list stops at 20, the top unchanged.
	for i := range 20 {
		s.client(t, s.a, "Zz "+string(rune('a'+i)), uuid.Nil)
	}
	rec = s.call(t, http.MethodGet, "/vip/ranking?view=active", s.owner, uuid.Nil, nil)
	if body := decodeJSON[rankingBody](t, rec); body.Total != 20 || len(body.Items) != 20 || body.Items[0].Client.ID != carla || body.Items[5].Client.ID != eva {
		t.Fatalf("26 clients: total %d, %d items, %s", body.Total, len(body.Items), rec.Body)
	}
	check("/vip/ranking?view=tattooed", all[:4])

	// Bravo sees only its own.
	rec = s.call(t, http.MethodGet, "/vip/ranking", s.ownerB, uuid.Nil, nil)
	if body := decodeJSON[rankingBody](t, rec); body.Total != 1 || body.Items[0].Client.ID != elsewhere {
		t.Fatalf("bravo ranking: %s", rec.Body)
	}
	s.work(t, 0)
}

// TestReplaceTiersRecomputes: replacing the tiers keeps each surviving rank's id,
// removes ranks above the new count, refuses invalid tiers with invalid_tiers, and
// recomputes every client's tier in one job.
func TestReplaceTiersRecomputes(t *testing.T) {
	s := newStudio(t)
	ana := s.client(t, s.a, "Ana", uuid.Nil)
	s.client(t, s.a, "Eva", uuid.Nil)
	s.record(t, s.owner, ana, session100()) // 50: Bronze
	s.work(t, 1)

	rec := s.call(t, http.MethodGet, "/vip/tiers", s.artist, uuid.Nil, nil)
	before := decodeJSON[tiersBody](t, rec)
	if rec.Code != http.StatusOK || before.Total != 4 || len(before.Items) != 4 {
		t.Fatalf("tiers: %d %s", rec.Code, rec.Body)
	}
	requireKeys(t, mustItem(t, rec.Body.Bytes(), 0), "id", "rank", "name", "minScore", "discountPct", "perks")
	wantNames := []string{"Bronze", "Silver", "Gold", "Black"}
	wantMins := []int{50, 150, 350, 700}
	for i, tr := range before.Items {
		if tr.Rank != i+1 || tr.Name != wantNames[i] || tr.MinScore != wantMins[i] {
			t.Fatalf("default tier %d = %+v", i, tr)
		}
	}
	ids := func(b tiersBody) []uuid.UUID {
		out := make([]uuid.UUID, 0, len(b.Items))
		for _, tr := range b.Items {
			out = append(out, tr.ID)
		}
		return out
	}
	distribution := func() distributionBody {
		t.Helper()
		rec := s.call(t, http.MethodGet, "/vip/distribution", s.owner, uuid.Nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("distribution: %d %s", rec.Code, rec.Body)
		}
		return decodeJSON[distributionBody](t, rec)
	}
	if d := distribution(); len(d.Tiers) != 4 || d.Tiers[0].Tier != (tierRef{1, "Bronze"}) || d.Tiers[0].Count != 1 ||
		d.Tiers[3].Tier != (tierRef{4, "Black"}) || d.Tiers[3].Count != 0 || d.Untiered != 1 {
		t.Fatalf("distribution before: %+v", d)
	}
	if got := tierOf(t, s.call(t, http.MethodGet, "/clients/"+ana.String(), s.owner, uuid.Nil, nil).Body.Bytes()); got != "1 Bronze" {
		t.Fatalf("Ana's tier before: %s", got)
	}

	tiers := func(mins ...int) map[string]any {
		out := make([]map[string]any, 0, len(mins))
		for i, m := range mins {
			out = append(out, map[string]any{"rank": i + 1, "name": wantNames[i], "minScore": m, "discountPct": 5 * i, "perks": " perk "})
		}
		return map[string]any{"tiers": out}
	}
	put := func(body map[string]any) tiersBody {
		t.Helper()
		rec := s.call(t, http.MethodPut, "/vip/tiers", s.owner, s.a.ID, body)
		if rec.Code != http.StatusOK {
			t.Fatalf("put %v: %d %s", body, rec.Code, rec.Body)
		}
		return decodeJSON[tiersBody](t, rec)
	}
	recomputes := func() int {
		return s.countRows(t, `SELECT count(*) FROM river_job WHERE kind = 'recompute_tenant_scores' AND args->>'TenantID' = $1`, s.a.ID.String())
	}

	// Bronze's minimum above Ana's 50: one recompute job, and Ana has no tier.
	after := put(tiers(60, 150, 350, 700))
	if after.Total != 4 || after.Items[0].MinScore != 60 || after.Items[0].Perks != "perk" || after.Items[1].DiscountPct != 5 {
		t.Fatalf("put result %+v", after)
	}
	for i, id := range ids(after) {
		if id != before.Items[i].ID {
			t.Fatalf("rank %d id changed: %v -> %v", i+1, before.Items[i].ID, id)
		}
	}
	if n := recomputes(); n != 1 {
		t.Fatalf("%d recompute_tenant_scores jobs, want 1", n)
	}
	s.work(t, 1)
	if got := tierOf(t, s.call(t, http.MethodGet, "/clients/"+ana.String(), s.owner, uuid.Nil, nil).Body.Bytes()); got != "null" {
		t.Fatalf("Ana's tier after Bronze rose to 60: %s, want null", got)
	}
	if d := distribution(); d.Tiers[0].Count != 0 || d.Untiered != 2 {
		t.Fatalf("distribution after: %+v", d)
	}

	// Each new minimum is the next rank's old one, upwards and then downwards: the
	// (tenant, min_score) uniqueness must not trip, and the ids stay.
	for _, mins := range [][]int{{150, 350, 700, 900}, {10, 150, 350, 700}} {
		got := put(tiers(mins...))
		for i, id := range ids(got) {
			if id != before.Items[i].ID || got.Items[i].MinScore != mins[i] {
				t.Fatalf("put %v: tier %d = %+v, want id %v", mins, i, got.Items[i], before.Items[i].ID)
			}
		}
		s.work(t, 1)
	}
	if got := tierOf(t, s.call(t, http.MethodGet, "/clients/"+ana.String(), s.owner, uuid.Nil, nil).Body.Bytes()); got != "1 Bronze" {
		t.Fatalf("Ana's tier with Bronze at 10: %s", got)
	}

	// Two tiers: ranks 3 and 4 go, 1 and 2 keep their ids, and Ana (50) is Silver (40).
	two := put(tiers(10, 40))
	if two.Total != 2 || two.Items[0].ID != before.Items[0].ID || two.Items[1].ID != before.Items[1].ID {
		t.Fatalf("two tiers: %+v", two)
	}
	s.work(t, 1)
	if got := tierOf(t, s.call(t, http.MethodGet, "/clients/"+ana.String(), s.owner, uuid.Nil, nil).Body.Bytes()); got != "2 Silver" {
		t.Fatalf("Ana's tier with two tiers: %s", got)
	}
	// A third rank again is a new tier, with a new id.
	three := put(tiers(10, 40, 80))
	if three.Total != 3 || three.Items[2].ID == before.Items[2].ID || three.Items[2].ID == uuid.Nil {
		t.Fatalf("three tiers: %+v", three)
	}
	s.work(t, 1)

	tier := func(rank int, name string, minScore, pct int, perks string) map[string]any {
		return map[string]any{"rank": rank, "name": name, "minScore": minScore, "discountPct": pct, "perks": perks}
	}
	for _, tc := range []struct {
		name  string
		tiers []map[string]any
	}{
		{"none", nil},
		{"five", []map[string]any{tier(1, "A", 1, 0, ""), tier(2, "B", 2, 0, ""), tier(3, "C", 3, 0, ""), tier(4, "D", 4, 0, ""), tier(5, "E", 5, 0, "")}},
		{"rank gap", []map[string]any{tier(1, "A", 10, 0, ""), tier(3, "C", 20, 0, "")}},
		{"rank twice", []map[string]any{tier(1, "A", 10, 0, ""), tier(1, "B", 20, 0, "")}},
		{"rank from 0", []map[string]any{tier(0, "A", 10, 0, "")}},
		{"equal minimums", []map[string]any{tier(1, "A", 10, 0, ""), tier(2, "B", 10, 0, "")}},
		{"falling minimums", []map[string]any{tier(1, "A", 20, 0, ""), tier(2, "B", 10, 0, "")}},
		{"zero minimum", []map[string]any{tier(1, "A", 0, 0, "")}},
		{"minimum over int32", []map[string]any{tier(1, "A", 1<<40, 0, "")}},
		{"blank name", []map[string]any{tier(1, "   ", 10, 0, "")}},
		{"long name", []map[string]any{tier(1, strings.Repeat("é", 31), 10, 0, "")}},
		{"control in name", []map[string]any{tier(1, "A\nB", 10, 0, "")}},
		{"discount over 50", []map[string]any{tier(1, "A", 10, 51, "")}},
		{"negative discount", []map[string]any{tier(1, "A", 10, -1, "")}},
		{"long perks", []map[string]any{tier(1, "A", 10, 0, strings.Repeat("é", 201))}},
		{"NUL in perks", []map[string]any{tier(1, "A", 10, 0, "a\x00b")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"tiers": tc.tiers}
			if tc.tiers == nil {
				body["tiers"] = []any{}
			}
			wantError(t, s.call(t, http.MethodPut, "/vip/tiers", s.owner, s.a.ID, body), http.StatusUnprocessableEntity, "invalid_tiers")
		})
	}
	// The limits themselves are accepted, in any order.
	limits := put(map[string]any{"tiers": []map[string]any{
		tier(2, strings.Repeat("é", 30), 2_147_483_647, 50, strings.Repeat("é", 200)),
		tier(1, "Amigo", 1, 0, ""),
	}})
	if limits.Total != 2 || limits.Items[0].Name != "Amigo" || limits.Items[1].MinScore != 2_147_483_647 {
		t.Fatalf("limits: %+v", limits)
	}
	s.work(t, 1)

	wantError(t, s.call(t, http.MethodPut, "/vip/tiers", s.artist, s.a.ID, tiers(10)), http.StatusForbidden, "owner_only")
	wantError(t, s.call(t, http.MethodPut, "/vip/tiers", s.owner, uuid.Nil, tiers(10)), http.StatusBadRequest, "studio_header_required")
	s.work(t, 0)

	// Bravo's tiers are its own defaults, untouched.
	rec = s.call(t, http.MethodGet, "/vip/tiers", s.ownerB, uuid.Nil, nil)
	if b := decodeJSON[tiersBody](t, rec); b.Total != 4 || b.Items[0].MinScore != 50 || b.Items[0].ID == before.Items[0].ID {
		t.Fatalf("bravo tiers: %s", rec.Body)
	}
}

// mustItem returns items[i] of a {items} body as raw JSON.
func mustItem(t *testing.T, raw []byte, i int) []byte {
	t.Helper()
	var b struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &b); err != nil || len(b.Items) <= i {
		t.Fatalf("items[%d] of %s: %v", i, raw, err)
	}
	return b.Items[i]
}
