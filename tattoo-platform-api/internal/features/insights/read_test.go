package insights_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/platform/rls"
)

// readNow is the clock of the read tests: 2026-12-17, in Lisbon (UTC+0 in winter).
var readNow = time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

// owned runs fn as the system scope of tn on the owner pool.
func (s site) owned(t *testing.T, tn sqlc.Tenant, fn func(ctx context.Context, q *sqlc.Queries) error) {
	t.Helper()
	ctx := context.Background()
	if err := rls.New(s.d.Owner).WithTenant(ctx, rls.System(tn.ID), func(q *sqlc.Queries) error { return fn(ctx, q) }); err != nil {
		t.Fatal(err)
	}
}

func (s site) client(t *testing.T, tn sqlc.Tenant, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	s.owned(t, tn, func(ctx context.Context, q *sqlc.Queries) error {
		c, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tn.ID, Name: name})
		id = c.ID
		return err
	})
	return id
}

func (s site) signal(t *testing.T, tn sqlc.Tenant, c uuid.UUID, kind string, style *uuid.UUID, on string) {
	t.Helper()
	s.owned(t, tn, func(ctx context.Context, q *sqlc.Queries) error {
		_, err := q.InsertSignal(ctx, sqlc.InsertSignalParams{TenantID: tn.ID, ClientID: c, Kind: kind, StyleID: style, Day: day(on)})
		return err
	})
}

func (s site) event(t *testing.T, tn sqlc.Tenant, c uuid.UUID, kind string, at time.Time, voids *uuid.UUID) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	s.owned(t, tn, func(ctx context.Context, q *sqlc.Queries) error {
		e, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{TenantID: tn.ID, ClientID: c, Kind: kind, OccurredAt: at, VoidsEventID: voids})
		id = e.ID
		return err
	})
	return id
}

func (s site) anonymousViews(t *testing.T, tn sqlc.Tenant, style uuid.UUID, on string, n int32) {
	t.Helper()
	s.owned(t, tn, func(ctx context.Context, q *sqlc.Queries) error {
		for range n {
			if err := q.IncrementStyleView(ctx, sqlc.IncrementStyleViewParams{TenantID: tn.ID, StyleID: style, Day: day(on)}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s site) recompute(t *testing.T) {
	t.Helper()
	if err := s.svc.RecomputeTenant(context.Background(), s.a.ID); err != nil {
		t.Fatal(err)
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &v) != nil {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	return v
}

// readSite is studio alpha on the read clock with its clients and activity:
//
//	Ana   style_view X Dec 12 and 13, intake Dec 15                new
//	Bia   link_open Oct 10                                         new in Oct, fading since Nov
//	Caio  session Jun 20 (ledger), and a session Dec 10 voided     new in Jun, fading, lost from Sep
//	Dani  link_open 2025-11-01, style_view X Dec 1                 lost Jan to Nov, active in Dec
//	Eva   nothing                                                  never
//	Fabio link_open Nov 1                                          new in Nov, fading in Dec
//
// and in studio bravo, a client with a signal on Dec 10 that no alpha number may count.
type readSite struct {
	site
	ana, bia, caio, dani, eva, fabio uuid.UUID
	x, y                             uuid.UUID
}

func newReadSite(t *testing.T) readSite {
	t.Helper()
	s := newSiteAt(t, func() time.Time { return readNow })
	r := readSite{site: s, ana: s.clientA}
	r.bia, r.caio, r.dani = s.client(t, s.a, "Bia"), s.client(t, s.a, "Caio"), s.client(t, s.a, "Dani")
	r.eva, r.fabio = s.client(t, s.a, "Eva"), s.client(t, s.a, "Fabio")
	r.x, r.y = s.style(t, s.a, "Blackwork"), s.style(t, s.a, "Fine line")
	s.signal(t, s.a, r.ana, "style_view", &r.x, "2026-12-12")
	s.signal(t, s.a, r.ana, "style_view", &r.x, "2026-12-13")
	s.signal(t, s.a, r.ana, "intake", nil, "2026-12-15")
	s.signal(t, s.a, r.bia, "link_open", nil, "2026-10-10")
	s.event(t, s.a, r.caio, "session", time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC), nil)
	voided := s.event(t, s.a, r.caio, "session", time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC), nil)
	s.event(t, s.a, r.caio, "void", time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC), &voided)
	s.signal(t, s.a, r.dani, "link_open", nil, "2025-11-01")
	s.signal(t, s.a, r.dani, "style_view", &r.x, "2026-12-01")
	s.signal(t, s.a, r.fabio, "link_open", nil, "2026-11-01")
	// Anonymous views: 7 on Blackwork inside the 90 days, 2 on Fine line, and 5 on Blackwork
	// before them (Sep 19, today less 89 days, is the first day).
	s.anonymousViews(t, s.a, r.x, "2026-12-05", 7)
	s.anonymousViews(t, s.a, r.y, "2026-12-06", 2)
	s.anonymousViews(t, s.a, r.x, "2026-09-18", 5)
	other := s.client(t, s.b, "Outra")
	s.signal(t, s.b, other, "link_open", nil, "2026-12-10")
	return r
}

type overviewBody struct {
	ComputedAt *time.Time `json:"computedAt"`
	Months     []struct {
		Month                     string
		New, Active, Fading, Lost int
	} `json:"months"`
	TopStyles []struct {
		StyleID         string `json:"styleId"`
		Name            string
		Clients         int
		AttributedViews int
		AnonymousViews  int
	} `json:"topStyles"`
}

func TestOverviewMonths(t *testing.T) {
	r := newReadSite(t)
	before := decode[overviewBody](t, r.call(t, http.MethodGet, "/insights/overview", r.owner))
	if rec := r.call(t, http.MethodGet, "/insights/overview", r.owner); !strings.Contains(rec.Body.String(), `"computedAt":null`) {
		t.Errorf("computedAt must be present as null before any recompute: %s", rec.Body.String())
	}
	if before.ComputedAt != nil {
		t.Errorf("computedAt before any recompute = %v, want null", before.ComputedAt)
	}
	r.recompute(t)
	got := decode[overviewBody](t, r.call(t, http.MethodGet, "/insights/overview", r.owner))
	if got.ComputedAt == nil || !got.ComputedAt.Equal(readNow) {
		t.Errorf("computedAt = %v, want %v", got.ComputedAt, readNow)
	}
	type counts struct{ New, Active, Fading, Lost int }
	want := []struct {
		month string
		c     counts
	}{
		{"2026-01", counts{0, 0, 0, 1}},
		{"2026-02", counts{0, 0, 0, 1}},
		{"2026-03", counts{0, 0, 0, 1}},
		{"2026-04", counts{0, 0, 0, 1}},
		{"2026-05", counts{0, 0, 0, 1}},
		{"2026-06", counts{1, 0, 0, 1}},
		{"2026-07", counts{0, 0, 1, 1}},
		{"2026-08", counts{0, 0, 1, 1}},
		{"2026-09", counts{0, 0, 0, 2}},
		{"2026-10", counts{1, 0, 0, 2}},
		{"2026-11", counts{1, 0, 1, 2}},
		{"2026-12", counts{1, 1, 2, 1}},
	}
	if len(got.Months) != len(want) {
		t.Fatalf("%d months, want %d: %+v", len(got.Months), len(want), got.Months)
	}
	for i, w := range want {
		m := got.Months[i]
		if m.Month != w.month || (counts{m.New, m.Active, m.Fading, m.Lost}) != w.c {
			t.Errorf("month %d = %+v, want %s %+v", i, m, w.month, w.c)
		}
	}
}

// The months say what Engagement says of each client on each month's last day, also for what was done in the last
// or the first minutes of a month in Lisbon, an hour ahead of UTC in summer, today, and not before tomorrow.
func TestOverviewMonthsAtTheEdges(t *testing.T) {
	s := newSiteAt(t, func() time.Time { return readNow })
	lisbon, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	var edges []time.Time
	for _, first := range []time.Time{
		time.Date(2024, 3, 1, 0, 0, 0, 0, lisbon), time.Date(2026, 1, 1, 0, 0, 0, 0, lisbon), time.Date(2026, 4, 1, 0, 0, 0, 0, lisbon),
		time.Date(2026, 7, 1, 0, 0, 0, 0, lisbon), time.Date(2026, 11, 1, 0, 0, 0, 0, lisbon), time.Date(2026, 12, 18, 0, 0, 0, 0, lisbon),
	} {
		edges = append(edges, first.Add(-time.Minute), first, first.AddDate(0, 0, 12))
	}
	today := day("2026-12-17")
	want := make([]insights.MonthCounts, 12)
	rnd := rand.New(rand.NewPCG(3, 4)) // the same clients on every run
	for n := range 40 {
		client := s.client(t, s.a, fmt.Sprintf("Client %d", n))
		var acts []insights.Activity
		at := make([]time.Time, rnd.IntN(4))
		for i := range at {
			at[i] = edges[rnd.IntN(len(edges))]
		}
		if n == 0 {
			// Active at the end of March by its last evening alone. April's first minute is still March in UTC, and
			// months cut there would give the 1st and that minute as March's first and last.
			at = []time.Time{
				time.Date(2024, 3, 1, 12, 0, 0, 0, lisbon), time.Date(2026, 3, 1, 12, 0, 0, 0, lisbon),
				time.Date(2026, 3, 31, 20, 0, 0, 0, lisbon), time.Date(2026, 4, 1, 0, 1, 0, 0, lisbon),
			}
		}
		for _, at := range at {
			on := day(at.Format(time.DateOnly))
			if n == 0 || rnd.IntN(2) == 0 {
				s.event(t, s.a, client, "session", at, nil)
			} else {
				s.signal(t, s.a, client, "link_open", nil, at.Format(time.DateOnly))
			}
			acts = append(acts, insights.Activity{Kind: "session", Day: on})
		}
		for i := range want {
			asOf := time.Date(2026, time.Month(i+2), 0, 0, 0, 0, 0, time.UTC)
			if asOf.After(today) {
				asOf = today
			}
			want[i].Month = asOf.Format("2006-01")
			_, status, _, _ := insights.Engagement(slices.DeleteFunc(slices.Clone(acts), func(a insights.Activity) bool { return a.Day.After(asOf) }), asOf)
			switch status {
			case insights.StatusNew:
				want[i].New++
			case insights.StatusActive:
				want[i].Active++
			case insights.StatusFading:
				want[i].Fading++
			case insights.StatusLost:
				want[i].Lost++
			case insights.StatusNever:
			}
		}
	}
	got, err := s.svc.Overview(t.Context(), rls.System(s.a.ID))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Months, want) {
		t.Errorf("months\n got %+v\nwant %+v", got.Months, want)
	}
}

func TestOverviewTopStyles(t *testing.T) {
	r := newReadSite(t)
	got := decode[overviewBody](t, r.call(t, http.MethodGet, "/insights/overview", r.owner))
	if len(got.TopStyles) != 2 {
		t.Fatalf("topStyles = %+v", got.TopStyles)
	}
	x, y := got.TopStyles[0], got.TopStyles[1]
	if x.Name != "Blackwork" || x.Clients != 2 || x.AttributedViews != 3 || x.AnonymousViews != 7 {
		t.Errorf("first = %+v, want Blackwork with 2 clients, 3 attributed days, 7 anonymous", x)
	}
	if y.Name != "Fine line" || y.Clients != 0 || y.AttributedViews != 0 || y.AnonymousViews != 2 {
		t.Errorf("second = %+v, want Fine line with 0, 0, 2", y)
	}
}

// An archived value, a value of an archived group and a Tipo value are not listed, views or
// not (ruling 20).
func TestOverviewTopStylesHidesWhatIsNotAPostTag(t *testing.T) {
	r := newReadSite(t)
	archived := r.style(t, r.a, "Antigo")
	r.archive(t, r.a, archived)
	inGone, group := r.styleIn(t, r.a, "post", "Tinta")
	r.owned(t, r.a, func(ctx context.Context, q *sqlc.Queries) error {
		_, err := q.ArchiveStyleGroup(ctx, sqlc.ArchiveStyleGroupParams{ID: group, Archived: true})
		return err
	})
	tipo, _ := r.styleIn(t, r.a, "photo", "Cicatrizada")
	grouped, _ := r.styleIn(t, r.a, "post", "Realismo")
	for _, id := range []uuid.UUID{archived, inGone, tipo} {
		r.anonymousViews(t, r.a, id, "2026-12-07", 20)
	}
	r.anonymousViews(t, r.a, grouped, "2026-12-07", 1)
	got := decode[overviewBody](t, r.call(t, http.MethodGet, "/insights/overview", r.owner))
	var names []string
	for _, s := range got.TopStyles {
		names = append(names, s.Name)
	}
	if want := []string{"Blackwork", "Fine line", "Realismo"}; !slices.Equal(names, want) {
		t.Errorf("topStyles = %v, want %v (no archived value, archived group's value or Tipo)", names, want)
	}
}

type engagementBody struct {
	Items []struct {
		ClientID string `json:"clientId"`
		Name     string
		Score    int
		Status   string
		LastAt   *time.Time `json:"lastAt"`
		Tier     *string
	}
}

func (b engagementBody) names() []string {
	out := []string{}
	for _, i := range b.Items {
		out = append(out, i.Name)
	}
	return out
}

func TestListEngagementOrders(t *testing.T) {
	r := newReadSite(t)
	r.recompute(t)
	// Ana is Gold.
	ctx := context.Background()
	tx, err := r.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, r.a.ID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO vip_tiers (tenant_id, rank, name, min_score) VALUES ($1, 1, 'Gold', 10)`, r.a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO client_scores (tenant_id, client_id, score, tier_id, components, computed_at)
		SELECT $1, $2, 22, id, '{}', now() FROM vip_tiers WHERE tenant_id = $1`, r.a.ID, r.ana); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	list := func(q string) engagementBody {
		return decode[engagementBody](t, r.call(t, http.MethodGet, "/insights/engagement?"+q, r.owner))
	}
	most := list("order=most")
	if want := []string{"Ana", "Bia", "Fabio", "Dani", "Caio", "Eva"}; !reflect.DeepEqual(most.names(), want) {
		t.Errorf("most = %v, want %v", most.names(), want)
	}
	if a := most.Items[0]; a.Score != 22 || a.Status != "new" || a.Tier == nil || *a.Tier != "Gold" || a.LastAt == nil {
		t.Errorf("Ana = %+v, want score 22, new, Gold, a last day", a)
	}
	if e := most.Items[5]; e.Status != "never" || e.LastAt != nil || e.Tier != nil {
		t.Errorf("Eva = %+v, want never with no last day and no tier", e)
	}
	if got, want := list("order=least").names(), []string{"Caio", "Dani", "Bia", "Fabio", "Ana"}; !reflect.DeepEqual(got, want) {
		t.Errorf("least = %v, want %v (never excluded)", got, want)
	}
	if got, want := list("order=fading").names(), []string{"Fabio", "Bia"}; !reflect.DeepEqual(got, want) {
		t.Errorf("fading = %v, want %v (latest activity first)", got, want)
	}
	if got := list("order=most&limit=2").names(); len(got) != 2 {
		t.Errorf("limit=2 gave %v", got)
	}
	if got := list("order=most").names(); len(got) != 6 {
		t.Errorf("default limit gave %v", got)
	}
}

func TestListEngagementBadParams(t *testing.T) {
	r := newReadSite(t)
	wantError(t, r.call(t, http.MethodGet, "/insights/engagement?order=bogus", r.owner), http.StatusUnprocessableEntity, "invalid_order")
	for _, l := range []string{"0", "-1", "101"} {
		wantError(t, r.call(t, http.MethodGet, "/insights/engagement?order=most&limit="+l, r.owner), http.StatusUnprocessableEntity, "invalid_limit")
	}
	if rec := r.call(t, http.MethodGet, "/insights/engagement?order=most&limit=100", r.owner); rec.Code != http.StatusOK {
		t.Errorf("limit=100: %d %s", rec.Code, rec.Body)
	}
}

type clientInsightsBody struct {
	Score   int
	Status  string
	LastAt  *time.Time `json:"lastAt"`
	Consent string
	Styles  []struct {
		StyleID string `json:"styleId"`
		Name    string
		Views   int
	}
	Recent []struct {
		Kind      string
		StyleName *string `json:"styleName"`
		Day       string
	}
}

func TestClientInsightsStyles(t *testing.T) {
	r := newReadSite(t)
	url := func(c uuid.UUID) string { return "/clients/" + c.String() + "/insights" }
	// Before any recompute: no engagement row reads as never.
	if g := decode[clientInsightsBody](t, r.call(t, http.MethodGet, url(r.eva), r.owner)); g.Score != 0 || g.Status != "never" || g.LastAt != nil || g.Consent != "unasked" ||
		len(g.Styles) != 0 || len(g.Recent) != 0 {
		t.Errorf("no engagement: %+v", g)
	}
	// One more, later view of Fine line, so the recent list has a fourth entry.
	r.signal(t, r.a, r.ana, "style_view", &r.y, "2026-12-14")
	r.recompute(t)
	g := decode[clientInsightsBody](t, r.call(t, http.MethodGet, url(r.ana), r.owner))
	if g.Score != 23 || g.Status != "new" || g.LastAt == nil {
		t.Errorf("Ana = %+v, want score 23 (3 views and an intake), new", g)
	}
	if len(g.Styles) != 2 || g.Styles[0].Name != "Blackwork" || g.Styles[0].Views != 2 || g.Styles[1].Name != "Fine line" || g.Styles[1].Views != 1 {
		t.Errorf("styles = %+v, want Blackwork 2 days then Fine line 1", g.Styles)
	}
	if len(g.Recent) != 4 {
		t.Fatalf("recent = %+v", g.Recent)
	}
	// Latest day first, whatever the order the rows were written in.
	if r0 := g.Recent[0]; r0.Kind != "intake" || r0.StyleName != nil || r0.Day != "2026-12-15" {
		t.Errorf("recent[0] = %+v", r0)
	}
	if r1 := g.Recent[1]; r1.Kind != "style_view" || r1.StyleName == nil || *r1.StyleName != "Fine line" || r1.Day != "2026-12-14" {
		t.Errorf("recent[1] = %+v", r1)
	}
	if !sort.SliceIsSorted(g.Recent, func(i, j int) bool { return g.Recent[i].Day > g.Recent[j].Day }) {
		t.Errorf("recent is not sorted by day, newest first: %+v", g.Recent)
	}
	// Thirty at most.
	for i := range 31 {
		r.signal(t, r.a, r.dani, "link_open", nil, day("2026-01-01").AddDate(0, 0, i).Format("2006-01-02"))
	}
	if g := decode[clientInsightsBody](t, r.call(t, http.MethodGet, url(r.dani), r.owner)); len(g.Recent) != 30 {
		t.Errorf("recent has %d, want 30", len(g.Recent))
	}

	// Consent: granted, then withdrawn.
	setConsent := func(c uuid.UUID, status string) {
		r.owned(t, r.a, func(ctx context.Context, q *sqlc.Queries) error {
			_, err := q.InsertConsent(ctx, sqlc.InsertConsentParams{TenantID: r.a.ID, ClientID: c, Channel: "insights", Status: status, Proof: "test", WordingVersion: "insights-v1"})
			return err
		})
	}
	setConsent(r.ana, "granted")
	setConsent(r.bia, "granted")
	setConsent(r.bia, "withdrawn")
	for c, want := range map[uuid.UUID]string{r.ana: "granted", r.bia: "withdrawn", r.caio: "unasked"} {
		if got := decode[clientInsightsBody](t, r.call(t, http.MethodGet, url(c), r.owner)).Consent; got != want {
			t.Errorf("consent of %s = %s, want %s", c, got, want)
		}
	}
}

func TestGuestForbidden(t *testing.T) {
	r := newReadSite(t)
	for _, p := range []string{"/insights/overview", "/insights/engagement?order=most", "/clients/" + r.ana.String() + "/insights"} {
		wantError(t, r.call(t, http.MethodGet, p, r.guest), http.StatusForbidden, "forbidden_for_guest")
		if rec := r.call(t, http.MethodGet, p, r.artist); rec.Code != http.StatusOK {
			t.Errorf("artist %s: %d %s", p, rec.Code, rec.Body)
		}
	}
}

func TestOtherStudiosClient(t *testing.T) {
	r := newReadSite(t)
	wantError(t, r.call(t, http.MethodGet, "/clients/"+r.clientB.String()+"/insights", r.owner), http.StatusNotFound, "client_not_found")
	wantError(t, r.call(t, http.MethodGet, "/clients/"+uuid.NewString()+"/insights", r.owner), http.StatusNotFound, "client_not_found")
}
