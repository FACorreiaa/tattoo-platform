package tenancy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// site is a server with one studio, lou, made the way create-studio makes one (no profile
// row), with its owner and an artist signed in.
type site struct {
	d       testdb.DB
	sys     *rls.Runner // the owner pool, for setup as the system scope
	server  http.Handler
	tenant  uuid.UUID
	ownerID uuid.UUID
	owner   string // sessions
	artist  string
}

func newSite(t *testing.T, now func() time.Time) site {
	t.Helper()
	ctx := context.Background()
	d := testdb.New(t)
	outbox := mailer.NewOutbox()
	runtime := jobstest.Runner(t, d.Runtime)
	idSvc := identity.NewService(runtime, outbox, identity.Config{PublicBaseURL: "http://app.test"}, time.Now)
	s := site{
		d: d, sys: rls.New(d.Owner),
		server: httpx.NewServer(httpx.Deps{
			Env: "dev", Tenancy: tenancy.NewService(runtime).WithClock(now), Identity: idSvc, Outbox: outbox,
		}),
	}
	q := sqlc.New(d.Owner)
	var err error
	// create-studio's own query: a tenant, and no studio_profiles row.
	s.tenant, err = q.CreateStudio(ctx, sqlc.CreateStudioParams{
		Slug: "loulopesbeta", Name: "Lou Lopes", DefaultLocale: "pt-PT", TimeZone: "Europe/Lisbon",
	})
	if err != nil {
		t.Fatal(err)
	}
	s.ownerID = s.member(t, "owner@lou.test", "owner")
	s.member(t, "artist@lou.test", "artist")
	s.owner = identitytest.SignIn(t, d, idSvc, outbox, "owner@lou.test")
	s.artist = identitytest.SignIn(t, d, idSvc, outbox, "artist@lou.test")
	return s
}

func (s site) member(t *testing.T, email, role string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(s.d.Owner)
	id, err := q.EnsureUserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: s.tenant, Role: role}); err != nil {
		t.Fatal(err)
	}
	return id
}

// call sends method path with body as JSON and, when session is set, the session cookie
// and X-Tp-Tenant.
func (s site) call(t *testing.T, method, path, session string, body any) *httptest.ResponseRecorder {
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
		r.Header.Set("X-Tp-Tenant", s.tenant.String())
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

// media stores a media of kind by the owner in state ready (with the 400 and 800 variants
// of a 1000 × 750 JPEG) or processing, as the system scope. No file is stored.
func (s site) media(t *testing.T, kind string, ready bool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(s.tenant), func(q *sqlc.Queries) error {
		m, err := q.CreateMedia(ctx, sqlc.CreateMediaParams{
			TenantID: s.tenant, Kind: kind, ContentType: "image/jpeg", Bytes: 1000, CreatedBy: &s.ownerID,
		})
		if err != nil {
			return err
		}
		id = m.ID
		if _, err := q.MarkMediaProcessing(ctx, id); err != nil || !ready {
			return err
		}
		w, h, ext := int32(1000), int32(750), "jpg"
		n, err := q.MarkMediaReady(ctx, sqlc.MarkMediaReadyParams{
			Width: &w, Height: &h, Widths: []int32{800, 400}, VariantWidths: []int32{800, 400},
			VariantHeights: []int32{600, 300}, VariantFormat: &ext, ID: id,
		})
		if err == nil && n != 1 {
			err = errors.New("media not processing")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
}

func wantCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	wantStatus(t, rec, status)
	if got := decode[struct{ Code string }](t, rec).Code; got != code {
		t.Fatalf("code %q, want %q: %s", got, code, rec.Body)
	}
}

// wantKeys fails unless m has exactly the keys want: the public payload says nothing
// more than the brief lists.
func wantKeys(t *testing.T, what string, m map[string]any, want ...string) {
	t.Helper()
	got := make([]string, 0, len(m))
	for k := range m {
		got = append(got, k)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("%s keys %v, want %v", what, got, want)
	}
}

// publicStudio is GET /public/studios/{slug}, which must be 200, as a generic map.
func (s site) publicStudio(t *testing.T) (map[string]any, string) {
	t.Helper()
	rec := s.call(t, http.MethodGet, "/public/studios/loulopesbeta", "", nil)
	wantStatus(t, rec, http.StatusOK)
	return decode[map[string]any](t, rec), rec.Body.String()
}

func TestPublicStudioWithoutProfileRow(t *testing.T) {
	s := newSite(t, time.Now)
	body, raw := s.publicStudio(t)
	wantKeys(t, "studio", body, "slug", "name", "defaultLocale", "profile", "guestSpots")
	profile, _ := body["profile"].(map[string]any)
	wantKeys(t, "profile", profile, "bio", "links")
	// Empty, not null: the page renders these without a guard.
	for _, want := range []string{`"bio":""`, `"links":[]`, `"guestSpots":[]`} {
		if !strings.Contains(raw, want) {
			t.Fatalf("body %s lacks %s", raw, want)
		}
	}

	// The console reads the same empty profile.
	rec := s.call(t, http.MethodGet, "/studio/profile", s.artist, nil)
	wantStatus(t, rec, http.StatusOK)
	if got := strings.TrimSpace(rec.Body.String()); got != `{"bio":"","links":[]}` {
		t.Fatalf("console profile %s", got)
	}
}

type link struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

func TestUpdateProfile(t *testing.T) {
	s := newSite(t, time.Now)
	logo := s.media(t, "logo", true)
	cover := s.media(t, "cover", true)
	body := map[string]any{
		"bio": "  Tatuagem fina em Lisboa.\r\nSó por marcação.  ",
		"links": []link{
			{"instagram", "@Tattoo.Lou"},
			{"website", "https://lou.example/portfolio"},
			{"email", " Lou@Example.PT "},
		},
		"logoMediaId": logo,
	}
	rec := s.call(t, http.MethodPut, "/studio/profile", s.owner, body)
	wantStatus(t, rec, http.StatusOK)
	saved := decode[map[string]any](t, rec)
	wantKeys(t, "saved profile", saved, "bio", "links", "logo")
	wantLinks := []link{{"instagram", "tattoo.lou"}, {"website", "https://lou.example/portfolio"}, {"email", "lou@example.pt"}}
	type console struct {
		Bio   string `json:"bio"`
		Links []link `json:"links"`
		Logo  *struct {
			MediaID uuid.UUID `json:"mediaId"`
			Width   int       `json:"width"`
			Height  int       `json:"height"`
			Sources []struct {
				Box    int    `json:"box"`
				Width  int    `json:"width"`
				Height int    `json:"height"`
				URL    string `json:"url"`
			} `json:"sources"`
		} `json:"logo"`
	}
	c := decode[console](t, rec)
	if c.Bio != "Tatuagem fina em Lisboa.\nSó por marcação." || !slices.Equal(c.Links, wantLinks) {
		t.Fatalf("saved %+v", c)
	}
	if c.Logo == nil || c.Logo.MediaID != logo || c.Logo.Width != 1000 || c.Logo.Height != 750 ||
		len(c.Logo.Sources) != 2 || c.Logo.Sources[0].URL != "/api/media/"+logo.String()+"/400.jpg" {
		t.Fatalf("saved logo %+v", c.Logo)
	}
	// The staff read it back the same.
	get := s.call(t, http.MethodGet, "/studio/profile", s.artist, nil)
	wantStatus(t, get, http.StatusOK)
	if got, want := strings.TrimSpace(get.Body.String()), strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("get %s, want %s", got, want)
	}

	// The public payload has them, the logo under the public media path.
	pub, _ := s.publicStudio(t)
	profile, _ := pub["profile"].(map[string]any)
	wantKeys(t, "profile", profile, "bio", "links", "logo")
	if profile["bio"] != c.Bio {
		t.Fatalf("public bio %v", profile["bio"])
	}
	links, _ := profile["links"].([]any)
	if len(links) != 3 {
		t.Fatalf("public links %v", links)
	}
	for i, l := range links {
		m, _ := l.(map[string]any)
		wantKeys(t, "link", m, "kind", "value")
		if m["kind"] != wantLinks[i].Kind || m["value"] != wantLinks[i].Value {
			t.Fatalf("public link %d %v", i, m)
		}
	}
	img, _ := profile["logo"].(map[string]any)
	wantKeys(t, "logo", img, "width", "height", "alt", "sources")
	if img["alt"] != "Lou Lopes" || img["width"] != 1000.0 || img["height"] != 750.0 {
		t.Fatalf("public logo %v", img)
	}
	srcs, _ := img["sources"].([]any)
	if len(srcs) != 2 {
		t.Fatalf("public logo sources %v", srcs)
	}
	for i, want := range []map[string]any{
		{"box": 400.0, "width": 400.0, "height": 300.0, "url": "/api/public/media/loulopesbeta/" + logo.String() + "/400.jpg"},
		{"box": 800.0, "width": 800.0, "height": 600.0, "url": "/api/public/media/loulopesbeta/" + logo.String() + "/800.jpg"},
	} {
		m, _ := srcs[i].(map[string]any)
		wantKeys(t, "source", m, "box", "width", "height", "url")
		for k, v := range want {
			if m[k] != v {
				t.Fatalf("public logo source %d: %s = %v, want %v", i, k, m[k], v)
			}
		}
	}

	// A cover too, then null clears the logo; the cover stays.
	body["coverMediaId"] = cover
	wantStatus(t, s.call(t, http.MethodPut, "/studio/profile", s.owner, body), http.StatusOK)
	body["logoMediaId"] = nil
	rec = s.call(t, http.MethodPut, "/studio/profile", s.owner, body)
	wantStatus(t, rec, http.StatusOK)
	wantKeys(t, "saved profile", decode[map[string]any](t, rec), "bio", "links", "cover")
	pub, _ = s.publicStudio(t)
	profile, _ = pub["profile"].(map[string]any)
	wantKeys(t, "profile", profile, "bio", "links", "cover")

	// Only the owner saves it.
	wantCode(t, s.call(t, http.MethodPut, "/studio/profile", s.artist, body), http.StatusForbidden, "owner_only")
	wantCode(t, s.call(t, http.MethodPut, "/studio/profile", "", body), http.StatusUnauthorized, "unauthenticated")

	put := func(bio string, links []link, logoID any) *httptest.ResponseRecorder {
		t.Helper()
		return s.call(t, http.MethodPut, "/studio/profile", s.owner, map[string]any{"bio": bio, "links": links, "logoMediaId": logoID})
	}
	six := []link{{"instagram", "a.b"}, {"tiktok", "@Lou.Ink"}, {"website", "https://a.example"}, {"email", "a@b.pt"}, {"instagram", "c.d"}, {"tiktok", "ef"}}
	wantStatus(t, put("", six[:5], nil), http.StatusOK)
	wantCode(t, put("", six, nil), http.StatusUnprocessableEntity, "invalid_links")
	wantCode(t, put(strings.Repeat("a", 601), nil, nil), http.StatusUnprocessableEntity, "invalid_bio")
	wantStatus(t, put(strings.Repeat("ã", 600), nil, nil), http.StatusOK)
	wantCode(t, put("a\x00b", nil, nil), http.StatusUnprocessableEntity, "invalid_bio")
	for _, bad := range []link{
		{"website", "http://x"},
		{"website", "https://"},
		{"website", "https://" + strings.Repeat("a", 190) + ".example"},
		{"website", ""},
		// Each of these passes every website check but one: https only, no user info, a
		// dotted host.
		{"website", "http://lou.example"},
		{"website", "javascript://lou.example/%0Aalert(1)"},
		{"website", "https://user:pw@lou.example"},
		{"website", "https://localhost"},
		{"instagram", "not a handle"},
		{"instagram", "javascript:alert(1)"},
		{"instagram", "https://instagram.com/lou"},
		{"tiktok", "@a"},
		{"tiktok", "@" + strings.Repeat("a", 25)},
		{"tiktok", "javascript:alert(1)"},
		{"tiktok", "https://www.tiktok.com/@lou"},
		{"email", "nobody"},
		{"facebook", "lou"},
	} {
		t.Run(bad.Kind+" "+bad.Value, func(t *testing.T) {
			rec := s.call(t, http.MethodPut, "/studio/profile", s.owner,
				map[string]any{"bio": "", "links": []link{{"instagram", "ok"}, bad}})
			wantCode(t, rec, http.StatusUnprocessableEntity, "invalid_link")
			if msg := decode[struct{ Message string }](t, rec).Message; !strings.Contains(msg, "links[1]") {
				t.Fatalf("message %q does not name the index", msg)
			}
		})
	}

	// The logo must be a ready media of kind logo of this studio.
	for name, id := range map[string]uuid.UUID{
		"a post media": s.media(t, "post", true),
		"a cover":      cover,
		"not ready":    s.media(t, "logo", false),
		"unknown":      uuid.New(),
	} {
		t.Run(name, func(t *testing.T) {
			rec := s.call(t, http.MethodPut, "/studio/profile", s.owner, map[string]any{"bio": "", "links": []link{}, "logoMediaId": id})
			wantCode(t, rec, http.StatusUnprocessableEntity, "media_not_found")
		})
	}
	rec = s.call(t, http.MethodPut, "/studio/profile", s.owner, map[string]any{"bio": "", "links": []link{}, "coverMediaId": logo})
	wantCode(t, rec, http.StatusUnprocessableEntity, "media_not_found")
	// A refused save changes nothing.
	if got := decode[console](t, s.call(t, http.MethodGet, "/studio/profile", s.owner, nil)); got.Bio != strings.Repeat("ã", 600) {
		t.Fatalf("after refused saves %+v", got)
	}
}

func TestPublicStudioGuestSpots(t *testing.T) {
	// 20:00 UTC on 15 June is already 16 June in Kiritimati (UTC+14): "today" for the
	// studio is the 16th, so a spot that ended on the 15th, today in UTC, is over.
	now := time.Date(2026, 6, 15, 20, 0, 0, 0, time.UTC)
	s := newSite(t, func() time.Time { return now })
	ctx := context.Background()
	if _, err := s.d.Owner.Exec(ctx, "UPDATE tenants SET time_zone = 'Pacific/Kiritimati' WHERE id = $1", s.tenant); err != nil {
		t.Fatal(err)
	}
	guest := s.member(t, "guest@elsewhere.test", "guest")
	day := func(d int) time.Time { return time.Date(2026, 6, d, 0, 0, 0, 0, time.UTC) }
	spot := func(name string, from, to int, announce bool, status string) {
		t.Helper()
		if err := s.sys.WithTenant(ctx, rls.System(s.tenant), func(q *sqlc.Queries) error {
			_, err := q.SeedGuestSpot(ctx, sqlc.SeedGuestSpotParams{
				TenantID: s.tenant, UserID: guest, GuestName: name, StartsOn: day(from), EndsOn: day(to), Announce: announce, Status: status,
			})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	spot("ended yesterday", 10, 15, true, "confirmed")
	spot("not announced", 16, 18, false, "confirmed")
	spot("cancelled", 16, 18, true, "cancelled")
	spot("invited", 16, 18, true, "invited")
	spot("ends today", 12, 16, true, "confirmed")
	for i, name := range []string{"A", "B", "C", "D", "E", "F"} {
		spot(name, 17+i, 18+i, true, "confirmed")
	}

	body, _ := s.publicStudio(t)
	spots, _ := body["guestSpots"].([]any)
	var names []string
	for _, sp := range spots {
		m, _ := sp.(map[string]any)
		wantKeys(t, "guest spot", m, "artistId", "name", "startsOn", "endsOn")
		names = append(names, m["name"].(string))
	}
	// Soonest first, at most six: F, the seventh, is cut.
	if want := []string{"ends today", "A", "B", "C", "D", "E"}; !slices.Equal(names, want) {
		t.Fatalf("guest spots %v, want %v", names, want)
	}
	first, _ := spots[0].(map[string]any)
	if first["startsOn"] != "2026-06-12" || first["endsOn"] != "2026-06-16" {
		t.Fatalf("first spot %v", first)
	}
}
