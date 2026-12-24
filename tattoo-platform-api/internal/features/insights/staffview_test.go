package insights_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// signedIn sends an open request as someone signed in to the console (session), on a browser
// that may also hold a client's personal link (cookie).
func (s site) signedIn(t *testing.T, method, path, session, cookie string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Cookie", "tp_session="+session+"; tp_c="+cookie)
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

// Whoever has an account runs a studio, or tests one: what they look at is not a visitor's
// interest, whatever their role, and even through a client's link they opened to try it.
func TestSignedInViewsAreNotCounted(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	want204(t, s.consent(t, "alpha", raw, true))
	opens := s.signalRows(t, s.a, "link_open") // the grant's
	style := s.style(t, s.a, "Fine line")
	post := s.post(t, s.a, "published", "Rosa", style)

	total := func() int {
		return s.views(t, s.a) + s.postViews(t, s.a) + s.signalRows(t, s.a, "style_view") + s.signalRows(t, s.a, "post_view")
	}
	const path = "/public/studios/alpha/signals"
	for name, session := range map[string]string{"owner": s.owner, "artist": s.artist, "guest": s.guest} {
		for _, cookie := range []string{"", raw} {
			want204(t, s.signedIn(t, http.MethodPost, path, session, cookie, map[string]any{"kind": "style_view", "styleId": style}))
			want204(t, s.signedIn(t, http.MethodPost, path, session, cookie, map[string]any{"kind": "post_view", "postId": post}))
		}
		if n := total(); n != 0 {
			t.Fatalf("%s: %d views counted, want none", name, n)
		}
	}

	// The same browser, signed out, counts again: the style's own view, then the post's and its tag's.
	want204(t, s.view(t, "alpha", "", style))
	want204(t, s.postView(t, "alpha", "", post))
	if n := total(); n != 3 {
		t.Errorf("%d views signed out, want 3", n)
	}
	if n := s.signalRows(t, s.a, "link_open"); n != opens {
		t.Errorf("link_open = %d, want still %d", n, opens)
	}
}

// Staff who open a client's link to try it are sent on as anyone, but it is not the client's visit.
func TestSignedInFollowRecordsNoOpen(t *testing.T) {
	now := time.Now()
	s := newSiteAt(t, func() time.Time { return now })
	raw := s.mint(t, s.clientA)
	want204(t, s.consent(t, "alpha", raw, true)) // records that day's open
	now = now.AddDate(0, 0, 1)

	rec := s.signedIn(t, http.MethodGet, "/c/"+raw, s.owner, "", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/alpha" {
		t.Fatalf("follow: %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	if c := rec.Header().Get("Set-Cookie"); strings.Contains(c, "tp_c=") {
		t.Error("the owner's browser kept the client's link: signed out, it would pass for the client")
	}
	if n := s.signalRows(t, s.a, "link_open"); n != 1 {
		t.Errorf("link_open = %d after the owner's visit, want the grant's alone", n)
	}
	s.call(t, http.MethodGet, "/c/"+raw, "")
	if n := s.signalRows(t, s.a, "link_open"); n != 2 {
		t.Errorf("link_open = %d after the client's visit, want 2", n)
	}
}

// Nobody consents for a client but the client: staff who hold a client's link are not the client,
// so the page neither greets them as one nor takes their answer to the notice.
func TestSignedInStandsForNoClient(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	const visitor, consent = "/public/studios/alpha/visitor", "/public/studios/alpha/visitor/consent"

	known := func(rec *httptest.ResponseRecorder) bool {
		t.Helper()
		var got struct{ Known bool }
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("visitor: %d %s", rec.Code, rec.Body)
		}
		return got.Known
	}
	for name, session := range map[string]string{"owner": s.owner, "artist": s.artist, "guest": s.guest} {
		if known(s.signedIn(t, http.MethodGet, visitor, session, raw, nil)) {
			t.Errorf("%s passes for the client", name)
		}
		for _, granted := range []bool{true, false} {
			rec := s.signedIn(t, http.MethodPost, consent, session, raw, map[string]any{"granted": granted})
			if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "visitor_unknown") {
				t.Errorf("%s, granted %t: %d %s, want 404 visitor_unknown", name, granted, rec.Code, rec.Body)
			}
		}
	}
	if n := s.signalRows(t, s.a, "link_open"); n != 0 {
		t.Errorf("link_open = %d, want none", n)
	}
	if !known(s.public(t, http.MethodGet, visitor, raw, nil)) {
		t.Error("the client is not known by the same link")
	}
}
