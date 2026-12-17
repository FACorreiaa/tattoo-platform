package insights_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type visitorBody struct {
	Known     bool    `json:"known"`
	FirstName *string `json:"firstName"`
	Consent   string  `json:"consent"`
}

func (s site) visitor(t *testing.T, slug, cookie string) visitorBody {
	t.Helper()
	rec := s.public(t, http.MethodGet, "/public/studios/"+slug+"/visitor", cookie, nil)
	var b visitorBody
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &b) != nil {
		t.Fatalf("visitor: %d %s", rec.Code, rec.Body)
	}
	return b
}

func TestVisitorStates(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	if v := s.visitor(t, "alpha", ""); v.Known || v.FirstName != nil || v.Consent != "unasked" {
		t.Errorf("no cookie: %+v", v)
	}
	if v := s.visitor(t, "alpha", "not-a-token"); v.Known {
		t.Errorf("malformed cookie: %+v", v)
	}
	if v := s.visitor(t, "alpha", raw); !v.Known || v.FirstName == nil || *v.FirstName != "Ana" || v.Consent != "unasked" {
		t.Errorf("known: %+v", v)
	}
	want204(t, s.consent(t, "alpha", raw, true))
	if v := s.visitor(t, "alpha", raw); v.Consent != "granted" {
		t.Errorf("after grant: %+v", v)
	}
	want204(t, s.consent(t, "alpha", raw, false))
	if v := s.visitor(t, "alpha", raw); v.Consent != "withdrawn" {
		t.Errorf("after withdraw: %+v", v)
	}
	wantError(t, s.public(t, http.MethodGet, "/public/studios/nowhere/visitor", raw, nil), http.StatusNotFound, "studio_not_found")
}

func TestVisitorRevokedIsUnknown(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	if rec := s.call(t, http.MethodPost, "/clients/"+s.clientA.String()+"/link/revoke", s.owner); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d", rec.Code)
	}
	if v := s.visitor(t, "alpha", raw); v.Known {
		t.Errorf("revoked: %+v", v)
	}
	wantError(t, s.consent(t, "alpha", raw, true), http.StatusNotFound, "visitor_unknown")
}

func TestVisitorOtherStudio(t *testing.T) {
	s := newSite(t)
	rawA := s.mint(t, s.clientA)
	styleB := s.style(t, s.b, "Blackwork")
	if v := s.visitor(t, "bravo", rawA); v.Known || v.FirstName != nil || v.Consent != "unasked" {
		t.Errorf("A's cookie on B: %+v", v)
	}
	wantError(t, s.consent(t, "bravo", rawA, true), http.StatusNotFound, "visitor_unknown")
	// Even with A's visitor granted at A, a signal under B is anonymous and B's alone.
	want204(t, s.consent(t, "alpha", rawA, true))
	want204(t, s.view(t, "bravo", rawA, styleB))
	if n := s.views(t, s.b); n != 1 {
		t.Errorf("B anonymous views = %d, want 1", n)
	}
	if n := s.views(t, s.a); n != 0 {
		t.Errorf("A anonymous views = %d, want 0", n)
	}
	if n := s.signalRows(t, s.b, "style_view") + s.signalRows(t, s.a, "style_view"); n != 0 {
		t.Errorf("client signals = %d, want 0", n)
	}
	if n := s.count(t, s.b, `SELECT count(*) FROM consents`); n != 0 {
		t.Errorf("B consents = %d, want 0", n)
	}
}

func TestConsentProofWording(t *testing.T) {
	clock := time.Date(2026, 12, 17, 10, 30, 0, 0, time.UTC)
	s := newSiteAt(t, func() time.Time { return clock })
	raw := s.mint(t, s.clientA)
	v, ok, err := s.svc.Resolve(context.Background(), raw)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	want204(t, s.consent(t, "alpha", raw, true))
	lisbon, _ := time.LoadLocation("Europe/Lisbon")
	want := fmt.Sprintf("personal link of %s, notice insights-v1, 2026-12-17T10:30:00Z", v.LinkCreated.In(lisbon).Format("2006-01-02"))
	row := s.row(t, s.a, `SELECT proof || '|' || wording_version || '|' || status FROM consents WHERE channel = 'insights'`)
	if wantRow := want + "|insights-v1|granted"; row != wantRow {
		t.Errorf("consent row = %q\nwant %q", row, wantRow)
	}
}

func TestGrantRecordsLinkOpenToday(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	want204(t, s.consent(t, "alpha", raw, true))
	want204(t, s.consent(t, "alpha", raw, true)) // a second grant: a second row, one link_open a day
	if n := s.signalRows(t, s.a, "link_open"); n != 1 {
		t.Errorf("link_open rows = %d, want 1", n)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM consents WHERE channel = 'insights' AND status = 'granted'`); n != 2 {
		t.Errorf("granted rows = %d, want 2 (a grant writes every time)", n)
	}
}

func TestFollowRecordsLinkOpenOnlyWhenGranted(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	s.call(t, http.MethodGet, "/c/"+raw, "")
	if n := s.signalRows(t, s.a, "link_open"); n != 0 {
		t.Fatalf("link_open before consent = %d, want 0", n)
	}
	want204(t, s.consent(t, "alpha", raw, true))
	rec := s.call(t, http.MethodGet, "/c/"+raw, "")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/alpha" {
		t.Fatalf("follow: %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	if n := s.signalRows(t, s.a, "link_open"); n != 1 {
		t.Errorf("link_open after follow = %d, want 1 (today's, deduped with the grant's)", n)
	}
	want204(t, s.consent(t, "alpha", raw, false))
	s.call(t, http.MethodGet, "/c/"+raw, "")
	if n := s.signalRows(t, s.a, "link_open"); n != 1 {
		t.Errorf("link_open after withdraw = %d, want still 1", n)
	}
}

func TestFollowHeadAndBareRoute(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	rec := s.call(t, http.MethodHead, "/c/"+raw, "")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/alpha" {
		t.Errorf("HEAD: %d to %q, want 303 to /alpha", rec.Code, rec.Header().Get("Location"))
	}
	rec = s.call(t, http.MethodGet, "/c/", "")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" || rec.Header().Get("Set-Cookie") != "" {
		t.Errorf("bare /c/: %d to %q cookie %q, want 303 to / and none", rec.Code, rec.Header().Get("Location"), rec.Header().Get("Set-Cookie"))
	}
}

// TestFollowPreviewAgentRecordsNoOpen: a messenger's link preview fetches the link as a GET
// but is not the client. It still gets the cookie and the redirect; no link_open.
func TestFollowPreviewAgentRecordsNoOpen(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	want204(t, s.consent(t, "alpha", raw, true))
	if n := s.signalRows(t, s.a, "link_open"); n != 1 {
		t.Fatalf("link_open after the grant = %d, want 1", n)
	}
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, s.a.ID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM client_signals WHERE kind = 'link_open'`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	follow := func(ua string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/c/"+raw, http.NoBody)
		r.Header.Set("User-Agent", ua)
		rec := httptest.NewRecorder()
		s.server.ServeHTTP(rec, r)
		return rec
	}
	rec := follow("WhatsApp/2.24.20.85 A")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/alpha" || rec.Header().Get("Set-Cookie") == "" {
		t.Fatalf("WhatsApp preview: %d to %q cookie %q, want 303 to /alpha with a cookie", rec.Code, rec.Header().Get("Location"), rec.Header().Get("Set-Cookie"))
	}
	if n := s.signalRows(t, s.a, "link_open"); n != 0 {
		t.Fatalf("link_open after a WhatsApp preview = %d, want 0", n)
	}
	follow("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1")
	if n := s.signalRows(t, s.a, "link_open"); n != 1 {
		t.Fatalf("link_open after a browser visit = %d, want 1", n)
	}
}
