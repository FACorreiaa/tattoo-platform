package intake_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/features/styles"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
	"tt-platform-api/internal/platform/testdb"
)

type site struct {
	server        *echo.Echo
	svc           *intake.Service
	styles        *styles.Service
	a, b          sqlc.Tenant
	owner, artist string
	d             testdb.DB
	sys           *rls.Runner // the owner pool, for checks as the system scope
	store         storage.Store
	workers       *river.Workers
	// offset moves the intake's and the portfolio's clock forward.
	offset   *atomic.Int64
	outbox   *mailer.Outbox
	visitors *visitors
}

// newSite is two studios with the ten default styles, and the first one's owner and artist
// signed in.
func newSite(t *testing.T) site {
	t.Helper()
	return newSiteOn(t, nil)
}

// newSiteOn is newSite on store, or on a disk store in a temporary directory when store is
// nil.
func newSiteOn(t *testing.T, store storage.Store) site {
	t.Helper()
	ctx := context.Background()
	d := testdb.New(t)
	runtime := jobstest.Runner(t, d.Runtime)
	outbox := mailer.NewOutbox()
	idSvc := identity.NewService(runtime, outbox, identity.Config{PublicBaseURL: baseURL}, time.Now)
	tenSvc := tenancy.NewService(runtime)
	if store == nil {
		var err error
		store, _, err = storage.New(storage.Settings{Dir: t.TempDir()}, "dev", baseURL)
		if err != nil {
			t.Fatal(err)
		}
	}
	offset := &atomic.Int64{}
	clock := func() time.Time { return time.Now().Add(time.Duration(offset.Load())) }
	media := portfolio.NewService(runtime, store, tenSvc, clock)
	s := site{
		styles: styles.NewService(runtime), outbox: outbox,
		visitors: &visitors{Service: insights.NewService(runtime, clock, baseURL)},
		d:        d, sys: rls.New(d.Owner), store: store, workers: river.NewWorkers(), offset: offset,
	}
	s.svc = intake.NewService(runtime, uploads{media}, s.visitors, outbox, intake.Config{PublicBaseURL: baseURL}, clock)
	media.AddWorkers(s.workers)
	s.svc.AddWorkers(s.workers)
	s.server = httpx.NewServer(httpx.Deps{
		Env: "dev", Tenancy: tenSvc, Identity: idSvc, Outbox: outbox,
		Styles: styles.NewHandler(s.styles, tenSvc), Intake: intake.NewHandler(s.svc, tenSvc),
		Portfolio: portfolio.NewHandler(media), Blobs: store, DevBlobs: storage.DevHandler(store),
	})
	q := sqlc.New(d.Owner)
	studio := func(slug, name string) sqlc.Tenant {
		tn, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{Slug: slug, Name: name, DefaultLocale: "en"})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.styles.EnsureDefaultStyles(ctx, tn.ID, "en"); err != nil {
			t.Fatal(err)
		}
		return tn
	}
	s.a, s.b = studio("alpha", "Alpha Ink"), studio("bravo", "Bravo Ink")
	for email, role := range map[string]string{"owner@alpha.test": "owner", "artist@alpha.test": "artist"} {
		id, err := q.EnsureUserByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: s.a.ID, Role: role}); err != nil {
			t.Fatal(err)
		}
	}
	s.owner = identitytest.SignIn(t, d, idSvc, outbox, "owner@alpha.test")
	s.artist = identitytest.SignIn(t, d, idSvc, outbox, "artist@alpha.test")
	return s
}

func (s site) call(t *testing.T, method, path, session string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader(b))
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if session != "" {
		r.Header.Set("Cookie", "tp_session="+session)
		r.Header.Set("X-Tp-Tenant", s.a.ID.String())
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

// catalogue is a studio's active styles as the public sees them, in order.
func (s site) catalogue(t *testing.T, studio sqlc.Tenant) []styles.Style {
	t.Helper()
	list, err := s.styles.ListActive(context.Background(), studio.ID)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func (s site) archive(t *testing.T, id uuid.UUID) {
	t.Helper()
	if _, err := s.styles.Archive(context.Background(), tenancy.Principal{TenantID: s.a.ID, Role: "owner"}, id); err != nil {
		t.Fatal(err)
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &v) != nil {
		t.Fatalf("got %d %s; want 200", rec.Code, rec.Body)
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

type rulesBody struct {
	ExcludedStyleIDs []uuid.UUID `json:"excludedStyleIds"`
	ExcludedZones    []string    `json:"excludedZones"`
	AcceptsCoverUps  bool        `json:"acceptsCoverUps"`
	MinSessionCents  int         `json:"minSessionCents"`
	ReplyDays        *int        `json:"replyDays"`
	BudgetOptions    []int       `json:"budgetOptionsCents"`
	PrivacyText      *string     `json:"privacyText"`
}

type publicBody struct {
	StudioName string `json:"studioName"`
	Locale     string `json:"locale"`
	Styles     []struct {
		ID   uuid.UUID `json:"id"`
		Name string    `json:"name"`
	} `json:"styles"`
	ExcludedZones   []string `json:"excludedZones"`
	AcceptsCoverUps bool     `json:"acceptsCoverUps"`
	MinSessionCents int      `json:"minSessionCents"`
	Currency        string   `json:"currency"`
	ReplyDays       *int     `json:"replyDays"`
	Chat            bool     `json:"chat"`
	BudgetOptions   []int    `json:"budgetOptionsCents"`
	PrivacyText     *string  `json:"privacyText"`
}

func offered(p publicBody) []uuid.UUID {
	ids := []uuid.UUID{}
	for _, s := range p.Styles {
		ids = append(ids, s.ID)
	}
	return ids
}

// valid is a body updateIntakeRules accepts, with the given fields replaced; a nil value
// leaves the field out.
func valid(fields map[string]any) map[string]any {
	body := map[string]any{
		"excludedStyleIds": []uuid.UUID{}, "excludedZones": []string{}, "acceptsCoverUps": true, "minSessionCents": 0,
		"budgetOptionsCents": []int{},
	}
	for k, v := range fields {
		if v == nil {
			delete(body, k)
		} else {
			body[k] = v
		}
	}
	return body
}

func TestRulesDefaultsWithoutRow(t *testing.T) {
	s := newSite(t)
	rec := s.call(t, http.MethodGet, "/intake/rules", s.artist, nil)
	want := `{"acceptsCoverUps":true,"budgetOptionsCents":[],"excludedStyleIds":[],"excludedZones":[],"minSessionCents":0}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Fatalf("got %d %s; want %s", rec.Code, got, want)
	}

	rec = s.call(t, http.MethodGet, "/public/studios/alpha/intake", "", nil)
	if body := rec.Body.String(); !strings.Contains(body, `"budgetOptionsCents":[]`) || strings.Contains(body, "privacyText") {
		t.Errorf("public intake = %s; want no amounts, as a list, and no privacy text", body)
	}
	p := decode[publicBody](t, rec)
	if p.StudioName != "Alpha Ink" || p.Locale != "en" || p.Currency != "EUR" || p.Chat || !p.AcceptsCoverUps ||
		p.MinSessionCents != 0 || p.ReplyDays != nil || p.ExcludedZones == nil || len(p.ExcludedZones) != 0 || len(p.Styles) != 10 {
		t.Fatalf("public intake = %+v", p)
	}
}

func TestUpdateRules(t *testing.T) {
	s := newSite(t)
	mine := s.catalogue(t, s.a)
	put := func(session string, body any) *httptest.ResponseRecorder {
		return s.call(t, http.MethodPut, "/intake/rules", session, body)
	}

	wantError(t, put(s.artist, valid(nil)), http.StatusForbidden, "owner_only")
	wantError(t, put("", valid(nil)), http.StatusUnauthorized, "unauthenticated")

	s.archive(t, mine[0].ID)
	for name, c := range map[string]struct {
		fields map[string]any
		status int
		code   string
	}{
		"archived style":         {map[string]any{"excludedStyleIds": []uuid.UUID{mine[0].ID}}, 422, "invalid_style"},
		"another studio's style": {map[string]any{"excludedStyleIds": []uuid.UUID{s.catalogue(t, s.b)[1].ID}}, 422, "invalid_style"},
		"unknown zone":           {map[string]any{"excludedZones": []string{"knee"}}, 400, "invalid_request"},
		"negative minimum":       {map[string]any{"minSessionCents": -1}, 422, "invalid_minimum"},
		"minimum too large":      {map[string]any{"minSessionCents": 1_000_001}, 422, "invalid_minimum"},
		"no minimum":             {map[string]any{"minSessionCents": nil}, 422, "invalid_minimum"},
		"reply days 0":           {map[string]any{"replyDays": 0}, 422, "invalid_reply_days"},
		"reply days 31":          {map[string]any{"replyDays": 31}, 422, "invalid_reply_days"},
		"reply days past int16":  {map[string]any{"replyDays": 65537}, 400, "invalid_request"},
		"no style list":          {map[string]any{"excludedStyleIds": nil}, 400, "invalid_request"},
		"no zone list":           {map[string]any{"excludedZones": nil}, 400, "invalid_request"},
		"no cover-up answer":     {map[string]any{"acceptsCoverUps": nil}, 400, "invalid_request"},
		"no amounts list":        {map[string]any{"budgetOptionsCents": nil}, 400, "invalid_request"},
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, put(s.owner, valid(c.fields)), c.status, c.code)
		})
	}
	// Nothing refused was saved.
	if r := decode[rulesBody](t, s.call(t, http.MethodGet, "/intake/rules", s.owner, nil)); !r.AcceptsCoverUps || r.MinSessionCents != 0 {
		t.Fatalf("rules after refusals = %+v, want the defaults", r)
	}

	body := valid(map[string]any{
		"excludedStyleIds": []uuid.UUID{mine[2].ID, mine[1].ID, mine[2].ID}, "excludedZones": []string{"fingers", "fingers", "hand"},
		"acceptsCoverUps": false, "minSessionCents": 1_000_000, "replyDays": 30,
	})
	saved := decode[rulesBody](t, put(s.owner, body))
	read := decode[rulesBody](t, s.call(t, http.MethodGet, "/intake/rules", s.artist, nil))
	for _, r := range []rulesBody{saved, read} {
		if !slices.Equal(r.ExcludedStyleIDs, []uuid.UUID{mine[2].ID, mine[1].ID}) || !slices.Equal(r.ExcludedZones, []string{"fingers", "hand"}) ||
			r.AcceptsCoverUps || r.MinSessionCents != 1_000_000 || r.ReplyDays == nil || *r.ReplyDays != 30 {
			t.Fatalf("rules = %+v", r)
		}
	}
	p := decode[publicBody](t, s.call(t, http.MethodGet, "/public/studios/alpha/intake", "", nil))
	if !slices.Equal(p.ExcludedZones, []string{"fingers", "hand"}) || p.AcceptsCoverUps || p.MinSessionCents != 1_000_000 ||
		p.ReplyDays == nil || *p.ReplyDays != 30 {
		t.Fatalf("public intake = %+v", p)
	}
	// A save without replyDays clears it, and the other studio was never touched.
	if r := decode[rulesBody](t, put(s.owner, valid(nil))); r.ReplyDays != nil || len(r.ExcludedStyleIDs) != 0 {
		t.Fatalf("rules after reset = %+v", r)
	}
	if other := decode[publicBody](t, s.call(t, http.MethodGet, "/public/studios/bravo/intake", "", nil)); len(other.Styles) != 10 || !other.AcceptsCoverUps {
		t.Fatalf("bravo's intake = %+v", other)
	}
}

// The service refuses what the handler cannot let through.
func TestUpdateRulesService(t *testing.T) {
	s := newSite(t)
	ctx := context.Background()
	_, err := s.svc.UpdateRules(ctx, tenancy.Principal{TenantID: s.a.ID, Role: "artist"}, intake.Rules{})
	if !errors.Is(err, intake.ErrOwnerOnly) {
		t.Errorf("as artist: %v, want ErrOwnerOnly", err)
	}
	_, err = s.svc.UpdateRules(ctx, tenancy.Principal{TenantID: s.a.ID, Role: "owner"}, intake.Rules{ExcludedZones: []string{"knee"}})
	if !errors.Is(err, intake.ErrInvalidZone) {
		t.Errorf("unknown zone: %v, want ErrInvalidZone", err)
	}
}

// A style excluded and then archived is dropped from what the rules say, so the owner can
// save the form again.
func TestExcludedStyleArchivedLater(t *testing.T) {
	s := newSite(t)
	mine := s.catalogue(t, s.a)
	decode[rulesBody](t, s.call(t, http.MethodPut, "/intake/rules", s.owner,
		valid(map[string]any{"excludedStyleIds": []uuid.UUID{mine[0].ID, mine[1].ID}})))
	s.archive(t, mine[0].ID)

	read := decode[rulesBody](t, s.call(t, http.MethodGet, "/intake/rules", s.owner, nil))
	if !slices.Equal(read.ExcludedStyleIDs, []uuid.UUID{mine[1].ID}) {
		t.Fatalf("excluded = %v, want only the active %v", read.ExcludedStyleIDs, mine[1].ID)
	}
	if p := decode[publicBody](t, s.call(t, http.MethodGet, "/public/studios/alpha/intake", "", nil)); len(p.Styles) != 8 {
		t.Fatalf("offered %d styles, want 8", len(p.Styles))
	}
	decode[rulesBody](t, s.call(t, http.MethodPut, "/intake/rules", s.owner, read))
	wantError(t, s.call(t, http.MethodPut, "/intake/rules", s.owner,
		valid(map[string]any{"excludedStyleIds": []uuid.UUID{mine[0].ID}})), http.StatusUnprocessableEntity, "invalid_style")
}

func TestPublicIntakeOffersStyles(t *testing.T) {
	s := newSite(t)
	mine := s.catalogue(t, s.a)
	decode[rulesBody](t, s.call(t, http.MethodPut, "/intake/rules", s.owner,
		valid(map[string]any{"excludedStyleIds": []uuid.UUID{mine[7].ID, mine[2].ID}})))

	want := []uuid.UUID{}
	for i, st := range mine {
		if i != 2 && i != 7 {
			want = append(want, st.ID)
		}
	}
	// The slug is matched as the other public routes match it.
	p := decode[publicBody](t, s.call(t, http.MethodGet, "/public/studios/ALPHA/intake", "", nil))
	if got := offered(p); len(want) != 8 || !slices.Equal(got, want) {
		t.Fatalf("offered %v, want %v", got, want)
	}
	if p.Styles[0].Name != mine[0].Name {
		t.Errorf("first style is named %q, want %q", p.Styles[0].Name, mine[0].Name)
	}
	wantError(t, s.call(t, http.MethodGet, "/public/studios/nobody/intake", "", nil), http.StatusNotFound, "studio_not_found")
}

// The form shows the styles under their groups' names, so each says its group; an ungrouped one
// says none. They come in the catalogue's order, an excluded one left out.
func TestPublicIntakeNamesGroups(t *testing.T) {
	s := newSite(t)
	ctx := context.Background()
	owner := tenancy.Principal{TenantID: s.a.ID, Role: "owner"}
	loose := s.catalogue(t, s.a)
	for _, st := range loose[1:] {
		s.archive(t, st.ID)
	}
	group := func(name string, values ...string) []uuid.UUID {
		g, err := s.styles.CreateGroup(ctx, owner, name)
		if err != nil {
			t.Fatal(err)
		}
		ids := []uuid.UUID{}
		for _, v := range values {
			st, err := s.styles.Create(ctx, owner, v, &g.ID)
			if err != nil {
				t.Fatal(err)
			}
			ids = append(ids, st.ID)
		}
		return ids
	}
	group("Estilo", "Dotwork", "Tribal")
	subjects := group("Assunto", "Animais", "Flores")
	decode[rulesBody](t, s.call(t, http.MethodPut, "/intake/rules", s.owner,
		valid(map[string]any{"excludedStyleIds": []uuid.UUID{subjects[0]}})))

	rec := s.call(t, http.MethodGet, "/public/studios/alpha/intake", "", nil)
	p := decode[struct{ Styles []map[string]any }](t, rec)
	got := []string{}
	for _, st := range p.Styles {
		name, grouped := st["groupName"]
		got = append(got, fmt.Sprint(name, "/", st["name"], " ", grouped))
	}
	want := []string{
		"Estilo/Dotwork true", "Estilo/Tribal true", "Assunto/Flores true", "<nil>/" + loose[0].Name + " false",
	}
	if !slices.Equal(got, want) {
		t.Errorf("offered %q, want %q", got, want)
	}
}

func TestUpdateBudgetOptions(t *testing.T) {
	s := newSite(t)
	put := func(minimum int, options ...int) *httptest.ResponseRecorder {
		return s.call(t, http.MethodPut, "/intake/rules", s.owner,
			valid(map[string]any{"minSessionCents": minimum, "budgetOptionsCents": append([]int{}, options...)}))
	}
	read := func() rulesBody {
		return decode[rulesBody](t, s.call(t, http.MethodGet, "/intake/rules", s.owner, nil))
	}

	for name, options := range map[string][]int{
		"two, the first at the minimum": {60_00, 60_01},
		"four, up to the most":          {80_00, 150_00, 300_00, 10_000_000},
	} {
		t.Run(name, func(t *testing.T) {
			if saved := decode[rulesBody](t, put(60_00, options...)); !slices.Equal(saved.BudgetOptions, options) {
				t.Errorf("saved %v, want %v", saved.BudgetOptions, options)
			}
			if got := read().BudgetOptions; !slices.Equal(got, options) {
				t.Errorf("read %v, want %v", got, options)
			}
		})
	}

	kept := []int{80_00, 150_00}
	decode[rulesBody](t, put(60_00, kept...))
	for name, c := range map[string]struct {
		minimum int
		options []int
	}{
		"one":                       {0, []int{80_00}},
		"five":                      {0, []int{1, 2, 3, 4, 5}},
		"not ascending":             {0, []int{80_00, 300_00, 150_00}},
		"the same twice":            {0, []int{80_00, 80_00}},
		"zero":                      {0, []int{0, 80_00}},
		"negative":                  {0, []int{-1, 80_00}},
		"over the most":             {0, []int{80_00, 10_000_001}},
		"under the minimum":         {60_00, []int{59_99, 80_00}},
		"the minimum raised past 1": {100_00, kept},
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, put(c.minimum, c.options...), http.StatusUnprocessableEntity, "invalid_budget_options")
		})
	}
	// Nothing refused was saved, and a save with no amounts takes them away.
	if r := read(); !slices.Equal(r.BudgetOptions, kept) || r.MinSessionCents != 60_00 {
		t.Fatalf("rules after refusals = %+v, want the amounts %v and the minimum 6000", r, kept)
	}
	if r := decode[rulesBody](t, put(100_00)); r.BudgetOptions == nil || len(r.BudgetOptions) != 0 || r.MinSessionCents != 100_00 {
		t.Fatalf("rules after a save without amounts = %+v", r)
	}
}

func TestUpdatePrivacyText(t *testing.T) {
	s := newSite(t)
	put := func(text any) *httptest.ResponseRecorder {
		return s.call(t, http.MethodPut, "/intake/rules", s.owner, valid(map[string]any{"privacyText": text}))
	}
	read := func() *string {
		return decode[rulesBody](t, s.call(t, http.MethodGet, "/intake/rules", s.artist, nil)).PrivacyText
	}
	longest := strings.Repeat("ã", 5000) // 10 000 bytes: the limit counts characters

	for name, c := range map[string]struct{ sent, want string }{
		"every line break as LF":  {"Um.\r\nDois.\rTrês.\n\nQuatro.", "Um.\nDois.\nTrês.\n\nQuatro."},
		"no space around it":      {" \r\n Um. \n", "Um."},
		"markup, as it was typed": {"<b>Um</b> & dois", "<b>Um</b> & dois"},
		"5000 characters":         {longest, longest},
		"5000 with CRLF as one":   {longest[2:4998] + "\r\n" + longest[4998:], longest[2:4998] + "\n" + longest[4998:]},
		"a tab as a space":        {"\tUm\tdois.\n\t\tTrês.\t", "Um dois.\n  Três."},
		"zero-width among words":  {"Um\u200bdois", "Um\u200bdois"},
	} {
		t.Run(name, func(t *testing.T) {
			saved := decode[rulesBody](t, put(c.sent)).PrivacyText
			for _, got := range []*string{saved, read()} {
				if got == nil || *got != c.want {
					t.Fatalf("privacy text = %.40q, want %.40q", deref(got), c.want)
				}
			}
		})
	}

	decode[rulesBody](t, put("Fica."))
	for name, text := range map[string]string{
		"5001 characters": longest + "a", "only a null": "\x00", "a null": "Um\x00dois", "an escape": "Um\x1b[1mdois",
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, put(text), http.StatusUnprocessableEntity, "invalid_privacy_text")
		})
	}
	if got := read(); got == nil || *got != "Fica." {
		t.Fatalf("privacy text after refusals = %q, want the one before", deref(got))
	}

	// Left out, empty and nothing anyone can see all mean none.
	for name, text := range map[string]any{
		"left out": nil, "empty": "", "blank": " \r\n\t ", "zero-width": "\u200b", "a byte order mark": "\ufeff",
		"zero-width in blanks": " \u200b\r\n\t\u200d\u2060\u00a0\n", "variation selector": "\ufe0f",
		"5001 zero-width": strings.Repeat("\u200b", 5001),
	} {
		t.Run(name, func(t *testing.T) {
			decode[rulesBody](t, put("Fica."))
			if saved := decode[rulesBody](t, put(text)).PrivacyText; saved != nil || read() != nil {
				t.Errorf("privacy text = %q, want none", deref(saved))
			}
		})
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// What a studio wrote and the amounts it set are on its own form, and on no other's.
func TestPublicIntakeOwnBudgetAndPrivacy(t *testing.T) {
	s := newSite(t)
	options := []int{80_00, 150_00, 300_00}
	decode[rulesBody](t, s.call(t, http.MethodPut, "/intake/rules", s.owner,
		valid(map[string]any{"budgetOptionsCents": options, "privacyText": "Só da Alpha."})))

	p := decode[publicBody](t, s.call(t, http.MethodGet, "/public/studios/alpha/intake", "", nil))
	if !slices.Equal(p.BudgetOptions, options) || deref(p.PrivacyText) != "Só da Alpha." {
		t.Errorf("alpha's intake = %+v (%q)", p, deref(p.PrivacyText))
	}
	other := s.call(t, http.MethodGet, "/public/studios/bravo/intake", "", nil)
	if body := other.Body.String(); other.Code != http.StatusOK || !strings.Contains(body, `"budgetOptionsCents":[]`) ||
		strings.Contains(body, "privacyText") || strings.Contains(body, "Alpha") {
		t.Errorf("bravo's intake = %d %s; want neither amounts nor a text", other.Code, body)
	}
}
