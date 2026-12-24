package googlecalendar_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"tt-platform-api/internal/adapters/googlecalendar"
	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/features/calendars/calendartest"
	"tt-platform-api/internal/platform/vendorapi"
)

const allScopes = calendars.ScopeAppCalendars + " " + calendars.ScopeCalendarList + " " + calendars.ScopeFreeBusy

// roundTrip is a transport that never leaves the process.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newClient(rt http.RoundTripper) *googlecalendar.Client {
	return googlecalendar.New(googlecalendar.Config{ClientID: "client-id", ClientSecret: "SECRET-client", Transport: rt})
}

// serve answers with h, as a server would.
func serve(h http.HandlerFunc) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		h(rec, r)
		return rec.Result(), nil
	}
}

func answer(status int, body string) roundTrip {
	return serve(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
}

func reason(r string) string {
	return `{"error":{"code":403,"message":"words of Google's","errors":[{"domain":"global","reason":"` + r + `"}]}}`
}

// google is a stand-in for the parts of Google the adapter uses. It keeps a deleted event as
// cancelled: its id stays taken, and an update brings it back. Google's docs do not say
// either, nor what a second revoke answers, nor whether a calendar the app made is in the
// list: those are the answers we expect.
type google struct {
	t          *testing.T
	mux        *http.ServeMux
	n          int
	access     string // the one that works now
	revoked    bool
	calendars  map[string]map[string]*stored // the app's, by id
	made       []map[string]string           // the app's, as the list shows them
	unreadable map[string]bool
	busy       map[string][]calendars.Busy
	listPages  int
}

type stored struct {
	event     calendars.Event
	cancelled bool
}

func newGoogle(t *testing.T) *google {
	g := &google{
		t: t, mux: http.NewServeMux(), calendars: map[string]map[string]*stored{}, unreadable: map[string]bool{},
		busy: map[string][]calendars.Busy{
			"ana@example.com":            nil,
			"pessoal#1@group.google.com": calendartest.PessoalBusy(),
			"familia#2@group.google.com": calendartest.FamiliaBusy(),
		},
	}
	const v3 = " www.googleapis.com/calendar/v3"
	g.mux.HandleFunc("/", func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("a request Google has no answer for: %s %s", r.Method, r.URL)
	})
	g.mux.HandleFunc("POST oauth2.googleapis.com/token", g.token)
	g.mux.HandleFunc("POST oauth2.googleapis.com/revoke", g.revoke)
	g.mux.HandleFunc("GET"+v3+"/users/me/calendarList", g.signedIn(g.list))
	g.mux.HandleFunc("POST"+v3+"/calendars", g.signedIn(g.create))
	g.mux.HandleFunc("POST"+v3+"/calendars/{calendar}/events", g.signedIn(g.insert))
	g.mux.HandleFunc("PUT"+v3+"/calendars/{calendar}/events/{event}", g.signedIn(g.update))
	g.mux.HandleFunc("DELETE"+v3+"/calendars/{calendar}/events/{event}", g.signedIn(g.remove))
	g.mux.HandleFunc("POST"+v3+"/freeBusy", g.signedIn(g.freeBusy))
	return g
}

func (g *google) token(w http.ResponseWriter, r *http.Request) {
	ok := r.PostFormValue("client_id") == "client-id" && r.PostFormValue("client_secret") == "SECRET-client"
	if !ok || (r.PostFormValue("grant_type") == "refresh_token" && g.revoked) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
		return
	}
	g.n++
	g.access = fmt.Sprintf("access-%d", g.n)
	out := map[string]any{"access_token": g.access, "expires_in": 3599, "scope": allScopes, "token_type": "Bearer"}
	if r.PostFormValue("grant_type") == "authorization_code" {
		out["refresh_token"] = "refresh-1"
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (g *google) revoke(w http.ResponseWriter, r *http.Request) {
	if g.revoked || r.PostFormValue("token") != "refresh-1" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	g.revoked, g.access = true, ""
}

func (g *google) signedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.access == "" || r.Header.Get("Authorization") != "Bearer "+g.access {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (g *google) list(w http.ResponseWriter, r *http.Request) {
	g.listPages++
	if r.URL.Query().Get("pageToken") == "" {
		_, _ = io.WriteString(w, `{"nextPageToken":"page&2","items":[
			{"id":"ana@example.com","summary":"ana@example.com","summaryOverride":"Principal","primary":true,"accessRole":"owner"},
			{"id":"pessoal#1@group.google.com","summary":"Pessoal","accessRole":"owner"}]}`)
		return
	}
	if got := r.URL.Query().Get("pageToken"); got != "page&2" {
		g.t.Errorf("pageToken = %q", got)
	}
	items := append([]map[string]string{{"id": "familia#2@group.google.com", "summary": "Família", "accessRole": "reader"}}, g.made...)
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
}

func (g *google) create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Summary string `json:"summary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		g.t.Errorf("calendar: %v", err)
	}
	g.n++
	id := fmt.Sprintf("app/%d#x@group.calendar.google.com", g.n)
	g.calendars[id] = map[string]*stored{}
	g.made = append(g.made, map[string]string{"id": id, "summary": in.Summary, "accessRole": "owner"})
	_ = json.NewEncoder(w).Encode(map[string]string{"id": id})
}

func (g *google) insert(w http.ResponseWriter, r *http.Request) {
	events, ok := g.calendars[r.PathValue("calendar")]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	e := g.decode(r)
	if events[e.event.ID] != nil {
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, reason("duplicate"))
		return
	}
	events[e.event.ID] = e
}

func (g *google) update(w http.ResponseWriter, r *http.Request) {
	events := g.calendars[r.PathValue("calendar")]
	e := g.decode(r)
	if events[r.PathValue("event")] == nil || e.event.ID != r.PathValue("event") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	events[e.event.ID] = e
}

func (g *google) remove(w http.ResponseWriter, r *http.Request) {
	e := g.calendars[r.PathValue("calendar")][r.PathValue("event")]
	switch {
	case e == nil:
		w.WriteHeader(http.StatusNotFound)
	case e.cancelled:
		w.WriteHeader(http.StatusGone)
	default:
		e.cancelled = true
		w.WriteHeader(http.StatusNoContent)
	}
}

type when struct {
	DateTime time.Time `json:"dateTime"`
	TimeZone string    `json:"timeZone"`
}

func (g *google) decode(r *http.Request) *stored {
	var in struct {
		ID      string `json:"id"`
		Summary string `json:"summary"`
		Status  string `json:"status"`
		Start   when   `json:"start"`
		End     when   `json:"end"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		g.t.Errorf("event: %v", err)
	}
	return &stored{
		event:     calendars.Event{ID: in.ID, Title: in.Summary, Start: in.Start.DateTime, End: in.End.DateTime, TimeZone: in.Start.TimeZone},
		cancelled: in.Status != "confirmed",
	}
}

type freeBusyRequest struct {
	TimeMin time.Time `json:"timeMin"`
	TimeMax time.Time `json:"timeMax"`
	Items   []struct {
		ID string `json:"id"`
	} `json:"items"`
}

type freeBusyCalendar struct {
	Errors []map[string]string    `json:"errors,omitempty"`
	Busy   []map[string]time.Time `json:"busy"`
}

func (g *google) freeBusy(w http.ResponseWriter, r *http.Request) {
	var in freeBusyRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		g.t.Errorf("freeBusy: %v", err)
	}
	out := map[string]freeBusyCalendar{}
	for _, item := range in.Items {
		spans, ok := g.busy[item.ID]
		if !ok || g.unreadable[item.ID] {
			out[item.ID] = freeBusyCalendar{Errors: []map[string]string{{"domain": "global", "reason": "notFound"}}}
			continue
		}
		var c freeBusyCalendar
		for _, b := range spans {
			if b.End.After(in.TimeMin) && b.Start.Before(in.TimeMax) {
				c.Busy = append(c.Busy, map[string]time.Time{"start": b.Start, "end": b.End})
			}
		}
		out[item.ID] = c
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"calendars": out})
}

func (g *google) events(calendarID string) []calendars.Event {
	var out []calendars.Event
	for _, e := range g.calendars[calendarID] {
		if !e.cancelled {
			out = append(out, e.event)
		}
	}
	return out
}

func TestContract(t *testing.T) {
	calendartest.Run(t, func(t *testing.T) calendartest.Subject {
		g := newGoogle(t)
		return calendartest.Subject{
			Calendar: newClient(serve(g.mux.ServeHTTP)),
			Events:   g.events, MarkUnreadable: func(id string) { g.unreadable[id] = true },
		}
	})
}

func TestListCalendarsReadsEveryPage(t *testing.T) {
	g := newGoogle(t)
	g.access = "a"
	var queries []string
	c := newClient(serve(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.Query().Get("maxResults"))
		g.mux.ServeHTTP(w, r)
	}))
	list, err := c.ListCalendars(t.Context(), calendars.Token{Access: "a"})
	if err != nil {
		t.Fatal(err)
	}
	want := []calendars.Info{
		{ID: "ana@example.com", Name: "Principal", Primary: true},
		{ID: "pessoal#1@group.google.com", Name: "Pessoal"},
		{ID: "familia#2@group.google.com", Name: "Família"},
	}
	if !slices.Equal(list, want) || g.listPages != 2 || !slices.Equal(queries, []string{"250", "250"}) {
		t.Errorf("list = %+v after %d pages with maxResults %v", list, g.listPages, queries)
	}
}

// A list that does not end is given up: after 20 pages, or on a page token seen before.
func TestListCalendarsEnds(t *testing.T) {
	for _, tc := range []struct {
		name string
		next func(page int) string // the token page number page gives, "" on the last
		want string
		read int
	}{
		{"20 pages", func(page int) string { return strings.TrimPrefix(strconv.Itoa(page), "20") }, "ok", 20},
		{"21 pages", func(page int) string { return strings.TrimPrefix(strconv.Itoa(page), "21") }, "permanent bad_answer", 20},
		{"one token again and again", func(int) string { return "same" }, "permanent bad_answer", 2},
		{"two tokens in turn", func(page int) string { return strconv.Itoa(page % 2) }, "permanent bad_answer", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read := 0
			list, err := newClient(serve(func(w http.ResponseWriter, _ *http.Request) {
				if read++; read > 100 {
					w.WriteHeader(http.StatusTeapot) // so that a list without an end fails the test
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"nextPageToken": tc.next(read), "items": []map[string]string{{"id": "c"}}})
			})).ListCalendars(t.Context(), calendars.Token{Access: "a"})
			if got := kind(err); got != tc.want || read != tc.read {
				t.Errorf("%s after %d pages, want %s after %d", got, read, tc.want, tc.read)
			}
			if err != nil && list != nil {
				t.Errorf("half a list came with the error: %v", list)
			}
		})
	}
}

func TestAuthorizeURL(t *testing.T) {
	u, err := url.Parse(newClient(nil).AuthorizeURL("st&te", calendartest.RedirectURL))
	if err != nil {
		t.Fatal(err)
	}
	got := u.Query()
	want := url.Values{
		"client_id":     {"client-id"},
		"redirect_uri":  {calendartest.RedirectURL},
		"response_type": {"code"},
		"scope":         {allScopes},
		"state":         {"st&te"},
		"access_type":   {"offline"},
		"prompt":        {"consent"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("query = %v, want %v", got, want)
	}
	if u.RawQuery = ""; u.String() != "https://accounts.google.com/o/oauth2/v2/auth" {
		t.Errorf("address = %s", u)
	}
}

// sent is a request as the stub saw it.
type sent struct {
	method, address, contentType, auth, body string
}

// record keeps every request and passes it on to next.
func record(t *testing.T, into *[]sent, next roundTrip) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		var body []byte
		if r.Body != nil {
			var err error
			if body, err = io.ReadAll(r.Body); err != nil {
				t.Errorf("read the request: %v", err)
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		*into = append(*into, sent{r.Method, r.URL.String(), r.Header.Get("Content-Type"), r.Header.Get("Authorization"), string(body)})
		return next(r)
	}
}

func TestExchange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var got []sent
		c := newClient(record(t, &got, answer(200, `{"access_token":"a","refresh_token":"r","expires_in":3599,"scope":"one two","token_type":"Bearer"}`)))
		tok, err := c.Exchange(t.Context(), "co&de", calendartest.RedirectURL)
		if err != nil {
			t.Fatal(err)
		}
		if tok.Access != "a" || tok.Refresh != "r" || !slices.Equal(tok.Scopes, []string{"one", "two"}) || !tok.ExpiresAt.Equal(time.Now().Add(3599*time.Second)) {
			t.Errorf("token = %+v", tok)
		}
		want := sent{"POST", "https://oauth2.googleapis.com/token", "application/x-www-form-urlencoded", "", url.Values{
			"grant_type": {"authorization_code"}, "code": {"co&de"}, "redirect_uri": {calendartest.RedirectURL},
			"client_id": {"client-id"}, "client_secret": {"SECRET-client"},
		}.Encode()}
		if len(got) != 1 || got[0] != want {
			t.Errorf("sent %+v, want %+v", got, want)
		}
	})
}

func TestExchangeWithoutRefreshToken(t *testing.T) {
	c := newClient(answer(200, `{"access_token":"a","expires_in":3599,"scope":"one"}`))
	if _, err := c.Exchange(t.Context(), "code", calendartest.RedirectURL); !errors.Is(err, vendorapi.ErrReconnect) {
		t.Errorf("err = %v, want ErrReconnect", err)
	}
}

func TestRefresh(t *testing.T) {
	old := calendars.Token{Access: "old", Refresh: "r1", ExpiresAt: time.Unix(1, 0), Scopes: []string{"one", "two"}}
	for _, tc := range []struct {
		name, body, refresh string
		scopes              []string
	}{
		{"the answer has neither", `{"access_token":"new","expires_in":3599}`, "r1", []string{"one", "two"}},
		{"the answer has both", `{"access_token":"new","expires_in":3599,"refresh_token":"r2","scope":"one"}`, "r2", []string{"one"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var got []sent
				tok, err := newClient(record(t, &got, answer(200, tc.body))).Refresh(t.Context(), old)
				if err != nil {
					t.Fatal(err)
				}
				if tok.Access != "new" || tok.Refresh != tc.refresh || !slices.Equal(tok.Scopes, tc.scopes) || !tok.ExpiresAt.Equal(time.Now().Add(3599*time.Second)) {
					t.Errorf("token = %+v", tok)
				}
				want := sent{"POST", "https://oauth2.googleapis.com/token", "application/x-www-form-urlencoded", "", url.Values{
					"grant_type": {"refresh_token"}, "refresh_token": {"r1"}, "client_id": {"client-id"}, "client_secret": {"SECRET-client"},
				}.Encode()}
				if len(got) != 1 || got[0] != want {
					t.Errorf("sent %+v, want %+v", got, want)
				}
			})
		})
	}
}

func TestRefreshWithoutExpiry(t *testing.T) {
	tok, err := newClient(answer(200, `{"access_token":"new"}`)).Refresh(t.Context(), calendars.Token{Refresh: "r", ExpiresAt: time.Unix(1, 0)})
	if err != nil || !tok.ExpiresAt.IsZero() {
		t.Errorf("ExpiresAt = %v, %v; want zero", tok.ExpiresAt, err)
	}
}

func TestRevoke(t *testing.T) {
	var got []sent
	if err := newClient(record(t, &got, answer(200, ""))).Revoke(t.Context(), calendars.Token{Access: "a", Refresh: "r"}); err != nil {
		t.Fatal(err)
	}
	want := sent{"POST", "https://oauth2.googleapis.com/revoke", "application/x-www-form-urlencoded", "", "token=r"}
	if len(got) != 1 || got[0] != want {
		t.Errorf("sent %+v, want %+v", got, want)
	}
}

const oddID = "a/b?c#d e@group.calendar.google.com"

func TestCreateCalendarSends(t *testing.T) {
	var got []sent
	id, err := newClient(record(t, &got, answer(200, `{"id":"new@example.com"}`))).CreateCalendar(t.Context(), calendars.Token{Access: "a"}, `Estúdio "Demo"`, "Europe/Lisbon")
	if err != nil || id != "new@example.com" {
		t.Fatalf("CreateCalendar = %q, %v", id, err)
	}
	want := sent{"POST", "https://www.googleapis.com/calendar/v3/calendars", "application/json", "Bearer a", `{"summary":"Estúdio \"Demo\"","timeZone":"Europe/Lisbon"}`}
	if len(got) != 1 || got[0] != want {
		t.Errorf("sent %+v, want %+v", got, want)
	}
}

// Only the id, the title, the times and the status leave the app, and an id holding a
// slash, a question mark or a hash stays one part of the path.
func TestEventRequests(t *testing.T) {
	lisbon, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	e := calendars.Event{
		ID: "abcde", Title: "Fineline · Ana", TimeZone: "Europe/Lisbon",
		Start: time.Date(2027, 3, 30, 10, 0, 0, 0, lisbon), End: time.Date(2027, 3, 30, 12, 0, 0, 0, lisbon),
	}
	var got []sent
	c := newClient(record(t, &got, func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			return answer(409, reason("duplicate"))(r)
		}
		return answer(200, "{}")(r)
	}))
	tok := calendars.Token{Access: "a", Refresh: "r"}
	if err := c.PutEvent(t.Context(), tok, oddID, e); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteEvent(t.Context(), tok, oddID, e.ID); err != nil {
		t.Fatal(err)
	}
	const events = "https://www.googleapis.com/calendar/v3/calendars/a%2Fb%3Fc%23d%20e@group.calendar.google.com/events"
	const body = `{"id":"abcde","summary":"Fineline · Ana","start":{"dateTime":"2027-03-30T09:00:00Z","timeZone":"Europe/Lisbon"},"end":{"dateTime":"2027-03-30T11:00:00Z","timeZone":"Europe/Lisbon"},"status":"confirmed"}`
	want := []sent{
		{"POST", events, "application/json", "Bearer a", body},
		{"PUT", events + "/abcde", "application/json", "Bearer a", body},
		{"DELETE", events + "/abcde", "", "Bearer a", ""},
	}
	if !slices.Equal(got, want) {
		t.Errorf("sent\n%+v\nwant\n%+v", got, want)
	}
}

// The adapter's own limits: 50 calendars a call and 30 days a call.
func TestFreeBusySplits(t *testing.T) {
	ids := make([]string, 51)
	for i := range ids {
		ids[i] = fmt.Sprintf("c%d@example.com", i)
	}
	from := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 75)
	// c0 is busy across the end of the first piece, c50 touches it, and c1 overlaps c0. c2
	// fails in the last piece only; c3 is not in the answer at all.
	cut := from.AddDate(0, 0, 30)
	busy := map[string]calendars.Busy{
		ids[0]:  {Start: cut.Add(-2 * time.Hour), End: cut.Add(time.Hour)},
		ids[1]:  {Start: cut.Add(-3 * time.Hour), End: cut.Add(-time.Hour)},
		ids[50]: {Start: cut.Add(time.Hour), End: cut.Add(4 * time.Hour)},
		ids[2]:  {Start: from, End: from.Add(time.Hour)},
		ids[4]:  {Start: from.Add(5 * time.Hour), End: from.Add(6 * time.Hour)},
	}
	var calls []string
	c := newClient(serve(func(w http.ResponseWriter, r *http.Request) {
		var in freeBusyRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		calls = append(calls, fmt.Sprintf("%d %s %s", len(in.Items), in.TimeMin.Format("01-02"), in.TimeMax.Format("01-02")))
		out := map[string]freeBusyCalendar{}
		for _, item := range in.Items {
			var fb freeBusyCalendar
			if b, ok := busy[item.ID]; ok && b.End.After(in.TimeMin) && b.Start.Before(in.TimeMax) {
				start, end := b.Start, b.End // cut at the piece, so the parts must be joined
				if start.Before(in.TimeMin) {
					start = in.TimeMin
				}
				if end.After(in.TimeMax) {
					end = in.TimeMax
				}
				fb.Busy = []map[string]time.Time{{"start": start, "end": end}}
			}
			switch {
			case item.ID == ids[3]:
				continue
			case item.ID == ids[2] && in.TimeMax.Equal(to):
				fb = freeBusyCalendar{Errors: []map[string]string{{"reason": "internalError"}}}
			}
			out[item.ID] = fb
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"calendars": out})
	}))
	got, failed, err := c.FreeBusy(t.Context(), calendars.Token{Access: "a"}, append(ids, ids[4], "primary"), from, to)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(calls)
	wantCalls := []string{
		"1 03-01 03-31", "1 03-31 04-30", "1 04-30 05-15",
		"50 03-01 03-31", "50 03-31 04-30", "50 04-30 05-15",
	}
	if !slices.Equal(calls, wantCalls) {
		t.Errorf("calls = %q, want %q", calls, wantCalls)
	}
	want := []calendars.Busy{busy[ids[4]], {Start: cut.Add(-3 * time.Hour), End: cut.Add(4 * time.Hour)}}
	if !slices.EqualFunc(got, want, func(a, b calendars.Busy) bool { return a.Start.Equal(b.Start) && a.End.Equal(b.End) }) {
		t.Errorf("busy = %v, want %v", got, want)
	}
	if want := []string{ids[2], ids[3], "primary"}; !slices.Equal(failed, want) {
		t.Errorf("failed = %q, want %q", failed, want)
	}
}

func TestFreeBusyAsksNothingForNothing(t *testing.T) {
	c := newClient(roundTrip(func(*http.Request) (*http.Response, error) {
		t.Error("a request was sent")
		return nil, errors.New("no")
	}))
	now := time.Now()
	if busy, failed, err := c.FreeBusy(t.Context(), calendars.Token{Access: "a"}, nil, now, now.Add(time.Hour)); busy != nil || failed != nil || err != nil {
		t.Errorf("no calendars: %v, %v, %v", busy, failed, err)
	}
	if busy, failed, err := c.FreeBusy(t.Context(), calendars.Token{Access: "a"}, []string{"c@example.com"}, now, now); busy != nil || failed != nil || err != nil {
		t.Errorf("an empty range: %v, %v, %v", busy, failed, err)
	}
}

// One failing piece fails the whole read: half an answer would free times that are busy.
func TestFreeBusyFailsWhole(t *testing.T) {
	n := 0
	c := newClient(roundTrip(func(r *http.Request) (*http.Response, error) {
		if n++; n == 2 {
			return answer(503, "")(r)
		}
		return answer(200, `{"calendars":{"c@example.com":{"busy":[{"start":"2027-03-01T10:00:00Z","end":"2027-03-01T11:00:00Z"}]}}}`)(r)
	}))
	from := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	busy, failed, err := c.FreeBusy(t.Context(), calendars.Token{Access: "a"}, []string{"c@example.com"}, from, from.AddDate(0, 0, 60))
	if busy != nil || failed != nil || kind(err) != "retry 1m0s" {
		t.Errorf("FreeBusy = %v, %v, %v", busy, failed, err)
	}
}

// secret is in everything the calls below send and everything the stubs answer.
const secret = "SECRET"

var secretToken = calendars.Token{Access: "SECRET-access", Refresh: "SECRET-refresh"}

type call struct {
	name string
	do   func(context.Context, *googlecalendar.Client) error
}

func calls() []call {
	e := calendars.Event{ID: "SECRET-event", Title: "SECRET-title", Start: time.Unix(0, 0), End: time.Unix(3600, 0), TimeZone: "Europe/Lisbon"}
	const id = "SECRET-calendar@example.com"
	return []call{
		{"Exchange", func(ctx context.Context, c *googlecalendar.Client) error {
			_, err := c.Exchange(ctx, "SECRET-code", calendartest.RedirectURL)
			return err
		}},
		{"Refresh", func(ctx context.Context, c *googlecalendar.Client) error {
			_, err := c.Refresh(ctx, secretToken)
			return err
		}},
		{"Revoke", func(ctx context.Context, c *googlecalendar.Client) error { return c.Revoke(ctx, secretToken) }},
		{"ListCalendars", func(ctx context.Context, c *googlecalendar.Client) error {
			_, err := c.ListCalendars(ctx, secretToken)
			return err
		}},
		{"CreateCalendar", func(ctx context.Context, c *googlecalendar.Client) error {
			_, err := c.CreateCalendar(ctx, secretToken, "SECRET-name", "Europe/Lisbon")
			return err
		}},
		{"PutEvent", func(ctx context.Context, c *googlecalendar.Client) error { return c.PutEvent(ctx, secretToken, id, e) }},
		{"DeleteEvent", func(ctx context.Context, c *googlecalendar.Client) error {
			return c.DeleteEvent(ctx, secretToken, id, e.ID)
		}},
		{"FreeBusy", func(ctx context.Context, c *googlecalendar.Client) error {
			_, _, err := c.FreeBusy(ctx, secretToken, []string{id}, time.Unix(0, 0), time.Unix(3600, 0))
			return err
		}},
	}
}

// kind names what the caller can tell from err.
func kind(err error) string {
	var retry *vendorapi.RetryAfterError
	var permanent *vendorapi.PermanentError
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, calendars.ErrTokenExpired):
		return "expired"
	case errors.Is(err, calendars.ErrCalendarGone):
		return "gone"
	case errors.Is(err, vendorapi.ErrReconnect):
		return "reconnect"
	case errors.As(err, &retry):
		return "retry " + retry.After.String()
	case errors.As(err, &permanent):
		return "permanent " + permanent.Code
	}
	return "unknown: " + err.Error()
}

func TestErrorMapping(t *testing.T) {
	const (
		oauth  = "Exchange Refresh Revoke"
		api    = "ListCalendars CreateCalendar PutEvent DeleteEvent FreeBusy"
		others = "ListCalendars CreateCalendar FreeBusy"
	)
	for _, tc := range []struct {
		calls  string
		status int
		body   string
		want   string
	}{
		{api, 401, "", "expired"},
		{"Exchange Refresh", 401, `{"error":"invalid_client"}`, "permanent oauth_refused"},
		{"Exchange Refresh", 400, `{"error":"invalid_grant"}`, "reconnect"},
		{"Exchange Refresh", 400, `{"error":"invalid_request"}`, "permanent oauth_refused"},
		{"Exchange Refresh", 400, `not json`, "permanent oauth_refused"},
		{"Exchange Refresh", 200, `{}`, "permanent bad_answer"},
		{"Exchange Refresh", 200, `not json`, "permanent bad_answer"},
		{"Revoke", 400, `{"error":"invalid_token"}`, "ok"},
		{"Revoke", 403, "", "permanent oauth_refused"},

		{oauth + " " + api, 429, "", "retry 1m0s"},
		{api, 429, reason("rateLimitExceeded"), "retry 1m0s"},
		{api, 403, reason("rateLimitExceeded"), "retry 1m0s"},
		{api, 403, reason("userRateLimitExceeded"), "retry 1m0s"},
		{api, 403, reason("quotaExceeded"), "retry 1m0s"},
		{oauth + " " + api, 500, "", "retry 1m0s"},
		{oauth + " " + api, 503, "<html>", "retry 1m0s"},
		{oauth + " " + api, 408, "", "retry 1m0s"},

		{"PutEvent", 404, reason("notFound"), "gone"},
		{"PutEvent", 403, reason("forbidden"), "gone"},
		{"PutEvent", 403, reason("a reason nobody knows"), "gone"},
		{"DeleteEvent", 404, reason("notFound"), "ok"},
		{"DeleteEvent", 410, reason("deleted"), "ok"},
		{"DeleteEvent", 403, reason("forbidden"), "ok"},
		// Without a reason it is neither a calendar gone nor a refusal for good.
		{api, 403, "", "retry 15m0s"},
		{api, 403, "<html>", "retry 15m0s"},
		{api, 403, `{"error":{"errors":[]}}`, "retry 15m0s"},
		{api, 403, reason(""), "retry 15m0s"},
		// These are about the grant and the project, not about the calendar.
		{api, 403, reason("insufficientPermissions"), "permanent insufficient_permissions"},
		{api, 403, reason("accessNotConfigured"), "permanent api_not_enabled"},
		{"PutEvent", 409, reason("duplicate"), "permanent request_refused"}, // the update is refused too
		{"PutEvent", 410, "", "permanent request_refused"},

		{api, 400, reason("invalid"), "permanent bad_request"},
		{others, 403, reason("forbidden"), "permanent forbidden"},
		{others, 404, reason("notFound"), "permanent not_found"},
		{others, 410, "", "permanent request_refused"},
		{oauth, 307, "", "permanent oauth_refused"},
		{api, 307, "", "permanent request_refused"},
		{others, 200, "not json", "permanent bad_answer"},
		{"CreateCalendar", 200, "{}", "permanent bad_answer"},
		{"FreeBusy", 200, `{"calendars":{"SECRET-calendar@example.com":{"busy":[{"start":"soon"}]}}}`, "permanent bad_answer"},
		{"PutEvent DeleteEvent Revoke", 200, "not json", "ok"},
	} {
		for _, c := range calls() {
			if !slices.Contains(strings.Fields(tc.calls), c.name) {
				continue
			}
			t.Run(fmt.Sprintf("%s %d %s", c.name, tc.status, tc.body), func(t *testing.T) {
				err := c.do(t.Context(), newClient(serve(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Host == "elsewhere.example.com" {
						t.Error("a redirect was followed")
						return
					}
					w.Header().Set("Location", "https://elsewhere.example.com/")
					w.WriteHeader(tc.status)
					_, _ = io.WriteString(w, tc.body)
				})))
				if got := kind(err); got != tc.want {
					t.Errorf("got %s (%v), want %s", got, err, tc.want)
				}
			})
		}
	}
}

// The update after a 409 has the same answers as the insert, but for a 404: the 409 has just
// shown that the calendar is there, so it is the event that is not.
func TestUpdateErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{401, "", "expired"},
		{404, reason("notFound"), "permanent event_gone"},
		{403, reason("forbidden"), "gone"},
		{403, reason("insufficientPermissions"), "permanent insufficient_permissions"},
		{403, "", "retry 15m0s"},
		{403, reason("rateLimitExceeded"), "retry 1m0s"},
		{500, "", "retry 1m0s"},
	} {
		c := newClient(roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodPost {
				return answer(409, reason("duplicate"))(r)
			}
			return answer(tc.status, tc.body)(r)
		}))
		err := c.PutEvent(t.Context(), calendars.Token{Access: "a"}, "c", calendars.Event{ID: "abcde"})
		if got := kind(err); got != tc.want {
			t.Errorf("%d: got %s, want %s", tc.status, got, tc.want)
		}
	}
}

// Only a clear answer says that nothing was made: after any other the app has to wait before it
// asks for a calendar again, and must remember that an event may be there.
func TestRefused(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   bool
	}{
		{429, "", true},
		{403, reason("rateLimitExceeded"), true},
		{403, "", true},
		{403, reason("insufficientPermissions"), true},
		{400, reason("invalid"), true},
		{404, reason("notFound"), true},
		{408, "", false},
		{500, "", false},
		{503, "<html>", false},
		{307, "", false},
		{200, "not json", false},
		{200, "{}", false},
	} {
		_, err := newClient(answer(tc.status, tc.body)).CreateCalendar(t.Context(), secretToken, "n", "Europe/Lisbon")
		if got := errors.Is(err, vendorapi.ErrRefused); err == nil || got != tc.want {
			t.Errorf("%d %s: refused = %t (%v), want %t", tc.status, tc.body, got, err, tc.want)
		}
	}
	lost := newClient(roundTrip(func(*http.Request) (*http.Response, error) { return nil, errors.New("lost") }))
	if _, err := lost.CreateCalendar(t.Context(), secretToken, "n", "Europe/Lisbon"); err == nil || errors.Is(err, vendorapi.ErrRefused) {
		t.Errorf("no answer: %v, want an error that leaves it open", err)
	}
}

func TestRetryAfter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { // so that now stands still
		date := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(http.TimeFormat) }
		for _, tc := range []struct{ header, want string }{
			{"", "1m0s"},
			{"soon", "1m0s"},
			{"-5", "1m0s"},
			{"0", "1s"},
			{"7", "7s"},
			{" 90 ", "1m30s"},
			{"900", "15m0s"},
			{"901", "15m0s"},
			{strconv.FormatInt(1<<62, 10), "15m0s"},
			{date(90 * time.Second), "1m30s"},
			{date(-time.Hour), "1s"},
			{date(24 * time.Hour), "15m0s"},
		} {
			for _, status := range []int{429, 403, 503} {
				err := newClient(serve(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Retry-After", tc.header)
					w.WriteHeader(status)
					_, _ = io.WriteString(w, reason("rateLimitExceeded"))
				})).PutEvent(t.Context(), calendars.Token{Access: "a"}, "c", calendars.Event{ID: "abcde"})
				if got := kind(err); got != "retry "+tc.want {
					t.Errorf("%d with Retry-After %q: %s, want retry %s", status, tc.header, got, tc.want)
				}
			}
		}
	})
}

// broken is an answer whose body stops halfway.
func broken(status int) roundTrip {
	return func(*http.Request) (*http.Response, error) {
		body := io.MultiReader(strings.NewReader(`{"SECRET`), iotest.ErrReader(errors.New("SECRET reset")))
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(body)}, nil
	}
}

func TestNoAnswerIsTriedAgain(t *testing.T) {
	for _, c := range calls() {
		t.Run(c.name, func(t *testing.T) {
			lost := roundTrip(func(*http.Request) (*http.Response, error) { return nil, errors.New("connection refused") })
			if got := kind(c.do(t.Context(), newClient(lost))); got != "retry 1m0s" {
				t.Errorf("no connection: %s", got)
			}
			// A 403 cut short may be a rate limit: it must not count as a calendar gone.
			if got := kind(c.do(t.Context(), newClient(broken(403)))); got != "retry 1m0s" {
				t.Errorf("a cut answer: %s", got)
			}
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				silent := roundTrip(func(r *http.Request) (*http.Response, error) {
					<-r.Context().Done()
					return nil, r.Context().Err()
				})
				got := kind(c.do(t.Context(), newClient(silent)))
				if waited := time.Since(start); got != "retry 1m0s" || waited != 10*time.Second {
					t.Errorf("a silent server: %s after %v, want retry 1m0s after 10s", got, waited)
				}
			})
		})
	}
}

// An insert Google took stands, also when its answer is cut short.
func TestPutEventIgnoresTheAnswersBody(t *testing.T) {
	if err := newClient(broken(200)).PutEvent(t.Context(), calendars.Token{Access: "a"}, "c", calendars.Event{ID: "abcde"}); err != nil {
		t.Errorf("PutEvent = %v", err)
	}
}

type endless struct{ read int }

func (e *endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	e.read += len(p)
	return len(p), nil
}

func TestAnswerIsBounded(t *testing.T) {
	body := &endless{}
	_, err := newClient(roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(body)}, nil
	})).ListCalendars(t.Context(), calendars.Token{Access: "a"})
	if got := kind(err); got != "permanent bad_answer" || body.read > 16<<20 {
		t.Errorf("%s after %d bytes", got, body.read)
	}
}

func TestErrorsHoldNoSecrets(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	// http.Client puts the address, and so the calendar's id, in the error of a lost request.
	faults := map[string]roundTrip{
		"lost":     func(r *http.Request) (*http.Response, error) { return nil, fmt.Errorf("SECRET dial %s", r.URL) },
		"cut":      broken(200),
		"not json": answer(200, `SECRET`),
		"odd json": answer(200, `{"access_token":{"SECRET":1},"id":["SECRET"],"items":"SECRET","calendars":"SECRET"}`),
	}
	for _, status := range []int{307, 400, 401, 403, 404, 409, 410, 429, 500} {
		faults[strconv.Itoa(status)] = answer(status, reason("SECRET"))
		faults[strconv.Itoa(status)+" oauth"] = answer(status, `{"error":"SECRET","error_description":"SECRET"}`)
	}
	seen := map[string]bool{}
	for name, rt := range faults {
		for _, c := range calls() {
			err := c.do(t.Context(), newClient(rt))
			for ; err != nil; err = errors.Unwrap(err) {
				seen[c.name] = true
				if text := fmt.Sprintf("%v %+v %#v", err, err, err); strings.Contains(text, secret) {
					t.Errorf("%s, %s: %s", c.name, name, text)
				}
			}
		}
	}
	if len(seen) != len(calls()) {
		t.Errorf("only %v failed: the others prove nothing", slices.Sorted(maps.Keys(seen)))
	}
	if strings.Contains(logs.String(), secret) {
		t.Errorf("logs: %s", logs.String())
	}
}
