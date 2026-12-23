package polls_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/features/polls"
	"tt-platform-api/internal/platform/rls"
)

func TestPollLifecycle(t *testing.T) {
	s := newSite(t)
	p := s.draft(t, "  Flash day?  ", "Yes", " No ", "Maybe")
	if p.State != "draft" || p.Question != "Flash day?" || len(p.Options) != 3 || p.Options[1].Label != "No" {
		t.Fatalf("created: %+v", p)
	}
	id := p.ID.String()

	// A draft can be replaced, and only a draft.
	rec := s.call(t, http.MethodPut, "/polls/"+id, s.artist, map[string]any{"question": "Walk-ins?", "options": options("A", "B")})
	if q := decode[pollBody](t, rec, http.StatusOK); q.Question != "Walk-ins?" || len(q.Options) != 2 {
		t.Fatalf("updated: %+v", q)
	}
	wantError(t, s.call(t, http.MethodPost, "/polls/"+id+"/close", s.owner, nil), http.StatusConflict, "invalid_poll_state")
	if q := decode[pollBody](t, s.call(t, http.MethodPost, "/polls/"+id+"/open", s.owner, nil), http.StatusOK); q.State != "open" {
		t.Fatalf("open: %+v", q)
	}
	wantError(t, s.call(t, http.MethodPut, "/polls/"+id, s.owner, map[string]any{"question": "x", "options": options("A", "B")}), http.StatusConflict, "poll_not_draft")
	wantError(t, s.call(t, http.MethodPost, "/polls/"+id+"/open", s.owner, nil), http.StatusConflict, "invalid_poll_state")
	if q := decode[pollBody](t, s.call(t, http.MethodPost, "/polls/"+id+"/close", s.owner, nil), http.StatusOK); q.State != "closed" {
		t.Fatalf("close: %+v", q)
	}
	list := decode[struct{ Items []pollBody }](t, s.call(t, http.MethodGet, "/polls", s.artist, nil), http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].State != "closed" || len(list.Items[0].Options) != 2 {
		t.Fatalf("list: %+v", list)
	}
	wantError(t, s.call(t, http.MethodGet, "/polls/"+uuid.NewString()+"/results", s.owner, nil), http.StatusNotFound, "poll_not_found")
	wantError(t, s.call(t, http.MethodPost, "/polls/"+uuid.NewString()+"/open", s.owner, nil), http.StatusNotFound, "poll_not_found")
}

func TestPollValidation(t *testing.T) {
	s := newSite(t)
	long := func(n int) string {
		b := make([]rune, n)
		for i := range b {
			b[i] = 'é'
		}
		return string(b)
	}
	create := func(q string, opts []map[string]any) *httptest.ResponseRecorder {
		return s.call(t, http.MethodPost, "/polls", s.owner, map[string]any{"question": q, "options": opts})
	}
	wantError(t, create("", options("A", "B")), http.StatusUnprocessableEntity, "invalid_poll_question")
	wantError(t, create("   ", options("A", "B")), http.StatusUnprocessableEntity, "invalid_poll_question")
	wantError(t, create(long(201), options("A", "B")), http.StatusUnprocessableEntity, "invalid_poll_question")
	wantError(t, create("Q", options("A")), http.StatusUnprocessableEntity, "invalid_poll_options")
	wantError(t, create("Q", options("A", "B", "C", "D", "E", "F", "G")), http.StatusUnprocessableEntity, "invalid_poll_options")
	wantError(t, create("Q", options("A", "")), http.StatusUnprocessableEntity, "invalid_poll_options")
	wantError(t, create("Q", options("A", long(81))), http.StatusUnprocessableEntity, "invalid_poll_options")
	wantError(t, create("Q", []map[string]any{{"label": "A"}, {"label": "B", "styleId": uuid.NewString()}}), http.StatusUnprocessableEntity, "invalid_style")
	// The limits themselves are fine.
	if rec := create(long(200), options(long(80), "B", "C", "D", "E", "F")); rec.Code != http.StatusCreated {
		t.Fatalf("limits: %d %s", rec.Code, rec.Body)
	}
}

func TestPublicDraftNotFound(t *testing.T) {
	s := newSite(t)
	p := s.draft(t, "Q", "A", "B")
	wantError(t, s.public(t, http.MethodGet, "/public/studios/alpha/polls/"+p.ID.String(), "", nil), http.StatusNotFound, "poll_not_found")
	wantError(t, s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "ana.silva"}), http.StatusNotFound, "poll_not_found")
	wantError(t, s.public(t, http.MethodGet, "/public/studios/nowhere/polls/"+p.ID.String(), "", nil), http.StatusNotFound, "studio_not_found")
}

func TestGetPublicPoll(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	type pub struct {
		Question string `json:"question"`
		State    string `json:"state"`
		Options  []struct{ ID, Label string }
		Visitor  struct {
			Known     bool    `json:"known"`
			FirstName *string `json:"firstName"`
		} `json:"visitor"`
	}
	got := decode[pub](t, s.public(t, http.MethodGet, "/public/studios/alpha/polls/"+p.ID.String(), "", nil), http.StatusOK)
	if got.Question != "Flash day?" || got.State != "open" || len(got.Options) != 2 || got.Visitor.Known || got.Visitor.FirstName != nil {
		t.Fatalf("anonymous: %+v", got)
	}
	raw := s.mint(t, s.clientA)
	got = decode[pub](t, s.public(t, http.MethodGet, "/public/studios/alpha/polls/"+p.ID.String(), raw, nil), http.StatusOK)
	if !got.Visitor.Known || got.Visitor.FirstName == nil || *got.Visitor.FirstName != "Ana" {
		t.Fatalf("known: %+v", got)
	}
}

// Review Focus 4: the same handle typed two ways is one voter, and matches the client.
func TestVoteHandleNormalised(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	yes, no := p.Options[0].ID, p.Options[1].ID
	r1 := decode[map[string]any](t, s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": yes, "handle": "@Ana.Silva "}), http.StatusOK)
	decode[map[string]any](t, s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": no, "handle": "ana.silva"}), http.StatusOK)
	if _, ok := r1["replaced"]; ok || r1["optionId"] != yes.String() {
		t.Errorf("vote answer: %v", r1)
	}
	res := s.results(t, p.ID)
	if len(res.Voters) != 1 {
		t.Fatalf("voters: %+v", res.Voters)
	}
	v := res.Voters[0]
	if v.ClientID == nil || *v.ClientID != s.clientA || v.Handle == nil || *v.Handle != "ana.silva" || v.OptionID != no || v.Name != "Ana Silva" {
		t.Errorf("voter: %+v", v)
	}
	if res.Options[0].Votes != 0 || res.Options[1].Votes != 1 {
		t.Errorf("counts: %+v", res.Options)
	}
	wantError(t, s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": yes, "handle": "not a handle!"}), http.StatusUnprocessableEntity, "invalid_instagram")
	wantError(t, s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": yes}), http.StatusUnprocessableEntity, "invalid_instagram")
	wantError(t, s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": uuid.New(), "handle": "ana.silva"}), http.StatusUnprocessableEntity, "invalid_option")
	wantError(t, s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": yes, "handle": "zed", "name": string(make([]byte, 81))}), http.StatusUnprocessableEntity, "invalid_voter_name")
}

// A name holds no control character (NUL, newline) and no brace, so {page} cannot be typed
// into a name that later lands in a message; an accented name is fine.
func TestVoteVoterName(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	for _, name := range []string{"Ze\x00ro", "Ana\nSilva", "{page}", "a}b", "x{"} {
		wantError(t, s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "zed", "name": name}), http.StatusUnprocessableEntity, "invalid_voter_name")
	}
	if rec := s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "zed", "name": "João Conceição"}); rec.Code != http.StatusOK {
		t.Fatalf("accented name: %d %s", rec.Code, rec.Body)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM poll_votes WHERE poll_id = $1`, p.ID); n != 1 {
		t.Errorf("stored votes: %d", n)
	}
}

// A vote typed with a client's handle never overwrites the vote that client cast through
// their own link: the answer is the same 200, and nothing changes, signal included.
func TestHandleCannotOverwriteLinkVote(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	raw := s.mint(t, s.clientA)
	s.consent(t, raw, true)
	s.vote(t, "alpha", p.ID, raw, map[string]any{"optionId": p.Options[0].ID, "name": "Ana"})
	if n := s.pollSignals(t, s.clientA, p.ID); n != 1 {
		t.Fatalf("signals after link vote: %d", n)
	}
	// A later day's signal would be new, so look at the row itself too.
	s.change(t, `UPDATE client_signals SET day = day - 1 WHERE kind = 'poll_vote'`)
	got := decode[map[string]any](t, s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[1].ID, "handle": "@ana.silva", "name": "Impostor"}), http.StatusOK)
	if got["optionId"] != p.Options[1].ID.String() {
		t.Errorf("answer: %v", got)
	}
	res := s.results(t, p.ID)
	if len(res.Voters) != 1 || res.Voters[0].OptionID != p.Options[0].ID || res.Voters[0].Name != "Ana" || res.Voters[0].Handle != nil {
		t.Fatalf("voters after handle vote: %+v", res.Voters)
	}
	if n := s.pollSignals(t, s.clientA, p.ID); n != 1 {
		t.Errorf("signals after handle vote: %d, want 1 (no new one)", n)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM poll_votes WHERE poll_id = $1 AND cast_via = 'link'`, p.ID); n != 1 {
		t.Errorf("link votes: %d", n)
	}
}

// The other way round: a link vote replaces an earlier handle vote and becomes a link vote.
func TestLinkVoteReplacesHandleVote(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "ana.silva"})
	if n := s.count(t, s.a, `SELECT count(*) FROM poll_votes WHERE poll_id = $1 AND cast_via = 'handle'`, p.ID); n != 1 {
		t.Fatalf("handle votes: %d", n)
	}
	raw := s.mint(t, s.clientA)
	s.vote(t, "alpha", p.ID, raw, map[string]any{"optionId": p.Options[1].ID})
	res := s.results(t, p.ID)
	if len(res.Voters) != 1 || res.Voters[0].OptionID != p.Options[1].ID {
		t.Fatalf("voters: %+v", res.Voters)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM poll_votes WHERE poll_id = $1 AND cast_via = 'link'`, p.ID); n != 1 {
		t.Errorf("link votes: %d", n)
	}
	// And a handle vote still replaces a handle vote.
	q := s.open(t)
	s.vote(t, "alpha", q.ID, "", map[string]any{"optionId": q.Options[0].ID, "handle": "newcomer"})
	s.vote(t, "alpha", q.ID, "", map[string]any{"optionId": q.Options[1].ID, "handle": "newcomer"})
	if v := s.results(t, q.ID).Voters; len(v) != 1 || v[0].OptionID != q.Options[1].ID {
		t.Errorf("handle repeat: %+v", v)
	}
}

func TestVoteKnownVisitorNoHandle(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	raw := s.mint(t, s.clientA)
	rec := s.vote(t, "alpha", p.ID, raw, map[string]any{"optionId": p.Options[0].ID})
	if rec.Code != http.StatusOK {
		t.Fatalf("vote: %d %s", rec.Code, rec.Body)
	}
	res := s.results(t, p.ID)
	if len(res.Voters) != 1 || res.Voters[0].ClientID == nil || *res.Voters[0].ClientID != s.clientA || res.Voters[0].Handle != nil {
		t.Fatalf("voters: %+v", res.Voters)
	}
	// The same client by handle, with no cookie, is the same voter, but a handle cannot
	// overwrite a link vote: it stays as it was.
	s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[1].ID, "handle": "ana.silva"})
	res = s.results(t, p.ID)
	if len(res.Voters) != 1 || res.Voters[0].OptionID != p.Options[0].ID {
		t.Fatalf("after handle vote: %+v", res.Voters)
	}
	// A revoked link is no longer a known visitor: a handle is needed again.
	if rec := s.call(t, http.MethodPost, "/clients/"+s.clientA.String()+"/link/revoke", s.owner, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d", rec.Code)
	}
	wantError(t, s.vote(t, "alpha", p.ID, raw, map[string]any{"optionId": p.Options[0].ID}), http.StatusUnprocessableEntity, "invalid_instagram")
}

func TestVoteReplaces(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	for i := 0; i < 3; i++ {
		opt := p.Options[i%2].ID
		if rec := s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": opt, "handle": "newcomer", "name": "Nova"}); rec.Code != http.StatusOK {
			t.Fatalf("vote %d: %d %s", i, rec.Code, rec.Body)
		}
	}
	res := s.results(t, p.ID)
	if len(res.Voters) != 1 || res.Voters[0].OptionID != p.Options[0].ID || res.Voters[0].Name != "Nova" || res.Voters[0].ClientID != nil {
		t.Fatalf("voters: %+v", res.Voters)
	}
	if res.Options[0].Votes != 1 || res.Options[1].Votes != 0 {
		t.Errorf("counts: %+v", res.Options)
	}
}

func TestVoteClosed(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	s.call(t, http.MethodPost, "/polls/"+p.ID.String()+"/close", s.owner, nil)
	wantError(t, s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "ana.silva"}), http.StatusConflict, "poll_closed")
	got := decode[struct{ State string }](t, s.public(t, http.MethodGet, "/public/studios/alpha/polls/"+p.ID.String(), "", nil), http.StatusOK)
	if got.State != "closed" {
		t.Errorf("state: %q", got.State)
	}
	// An open poll whose closing time has passed is closed too.
	q := s.open(t)
	s.setClosesAt(t, q.ID, time.Now().Add(-time.Hour))
	wantError(t, s.vote(t, "alpha", q.ID, "", map[string]any{"optionId": q.Options[0].ID, "handle": "ana.silva"}), http.StatusConflict, "poll_closed")
}

// The last day to vote is a day of the studio: the poll closes when that day ends there.
func TestPollClosingDay(t *testing.T) {
	s := newSite(t)
	if _, err := s.d.Owner.Exec(t.Context(), `UPDATE tenants SET time_zone = 'Pacific/Auckland' WHERE id = $1`, s.a.ID); err != nil {
		t.Fatal(err)
	}
	auckland, err := time.LoadLocation("Pacific/Auckland")
	if err != nil {
		t.Fatal(err)
	}
	y, m, d := time.Now().In(auckland).AddDate(0, 0, 30).Date()
	closesOn := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	body := map[string]any{"question": "Q", "options": options("A", "B"), "closesOn": closesOn}
	p := decode[pollBody](t, s.call(t, http.MethodPost, "/polls", s.owner, body), http.StatusCreated)
	if p.ClosesOn == nil || *p.ClosesOn != closesOn || p.ClosesAt == nil {
		t.Fatalf("closesOn %v, closesAt %v; want %s", p.ClosesOn, p.ClosesAt, closesOn)
	}
	if at, err := time.Parse(time.RFC3339, *p.ClosesAt); err != nil || !at.Equal(time.Date(y, m, d+1, 0, 0, 0, 0, auckland)) {
		t.Errorf("closesAt %s, want the end of %s in Auckland", *p.ClosesAt, closesOn)
	}
	list := decode[struct{ Items []pollBody }](t, s.call(t, http.MethodGet, "/polls", s.owner, nil), http.StatusOK)
	if got := list.Items[0]; got.ID != p.ID || got.ClosesOn == nil || *got.ClosesOn != closesOn {
		t.Errorf("listed: %+v", got)
	}
	path := "/polls/" + p.ID.String()
	// A tab from before closesOn sends back the closing time it read: the day stays.
	delete(body, "closesOn")
	body["closesAt"] = *p.ClosesAt
	if got := decode[pollBody](t, s.call(t, http.MethodPut, path, s.owner, body), http.StatusOK); got.ClosesOn == nil || *got.ClosesOn != closesOn {
		t.Errorf("an older tab changed the day: %+v", got)
	}
	// An update without either clears it.
	delete(body, "closesAt")
	if got := decode[pollBody](t, s.call(t, http.MethodPut, path, s.owner, body), http.StatusOK); got.ClosesOn != nil || got.ClosesAt != nil {
		t.Errorf("not cleared: %+v", got)
	}
}

func TestPollClosingDayRefused(t *testing.T) {
	s := newSite(t)
	lisbon, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	body := func(day time.Time) map[string]any {
		return map[string]any{"question": "Q", "options": options("A", "B"), "closesOn": day.In(lisbon).Format(time.DateOnly)}
	}
	yesterday := body(time.Now().AddDate(0, 0, -1))
	wantError(t, s.call(t, http.MethodPost, "/polls", s.owner, yesterday), http.StatusUnprocessableEntity, "invalid_poll_closes_on")
	// A year JSON cannot carry would break the list of polls for good.
	never := map[string]any{"question": "Q", "options": options("A", "B"), "closesOn": "9999-12-31"}
	wantError(t, s.call(t, http.MethodPost, "/polls", s.owner, never), http.StatusUnprocessableEntity, "invalid_poll_closes_on")
	// Today still takes votes until it ends.
	p := decode[pollBody](t, s.call(t, http.MethodPost, "/polls", s.owner, body(time.Now())), http.StatusCreated)
	path := "/polls/" + p.ID.String()
	wantError(t, s.call(t, http.MethodPut, path, s.owner, yesterday), http.StatusUnprocessableEntity, "invalid_poll_closes_on")
	// A draft whose day went by while it waited is not opened, and stays a draft.
	s.setClosesAt(t, p.ID, time.Now().Add(-time.Minute))
	wantError(t, s.call(t, http.MethodPost, path+"/open", s.owner, nil), http.StatusUnprocessableEntity, "invalid_poll_closes_on")
	if n := s.count(t, s.a, `SELECT count(*) FROM polls WHERE id = $1 AND state = 'draft'`, p.ID); n != 1 {
		t.Error("the poll did not stay a draft")
	}
	decode[pollBody](t, s.call(t, http.MethodPut, path, s.owner, body(time.Now().AddDate(0, 0, 1))), http.StatusOK)
	if got := decode[pollBody](t, s.call(t, http.MethodPost, path+"/open", s.owner, nil), http.StatusOK); got.State != "open" {
		t.Errorf("state %q", got.State)
	}
}

func TestVoteRateLimit(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	for i := 0; i < 20; i++ {
		if rec := s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "ana.silva"}); rec.Code != http.StatusOK {
			t.Fatalf("vote %d: %d %s", i, rec.Code, rec.Body)
		}
	}
	wantError(t, s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "ana.silva"}), http.StatusTooManyRequests, "too_many_votes")
}

func TestPollsNeverCreateClients(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	before := s.count(t, s.a, `SELECT count(*) FROM clients`)
	s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "stranger.one", "name": "Stranger"})
	if after := s.count(t, s.a, `SELECT count(*) FROM clients`); after != before {
		t.Errorf("clients: %d before, %d after", before, after)
	}
	res := s.results(t, p.ID)
	if len(res.Voters) != 1 || res.Voters[0].ClientID != nil || res.Voters[0].Name != "Stranger" {
		t.Errorf("voters: %+v", res.Voters)
	}
}

func TestAddVoterAsClient(t *testing.T) {
	s := newSite(t)
	p1, p2 := s.open(t), s.open(t)
	for _, p := range []pollBody{p1, p2} {
		s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "@Stranger.One", "name": "Stella"})
	}
	type clientBody struct {
		ID              uuid.UUID `json:"id"`
		Name            string    `json:"name"`
		InstagramHandle string    `json:"instagramHandle"`
		Source          string    `json:"source"`
	}
	path := "/polls/" + p1.ID.String() + "/voters/%40Stranger.One/client"
	c := decode[clientBody](t, s.call(t, http.MethodPost, path, s.artist, nil), http.StatusCreated)
	if c.Name != "Stella" || c.InstagramHandle != "stranger.one" || c.Source != "instagram" {
		t.Fatalf("client: %+v", c)
	}
	for _, p := range []pollBody{p1, p2} {
		res := s.results(t, p.ID)
		if len(res.Voters) != 1 || res.Voters[0].ClientID == nil || *res.Voters[0].ClientID != c.ID {
			t.Errorf("poll %s voters: %+v", p.ID, res.Voters)
		}
	}
	// Again: the client exists, so it is linked to, not duplicated.
	before := s.count(t, s.a, `SELECT count(*) FROM clients`)
	again := decode[clientBody](t, s.call(t, http.MethodPost, path, s.artist, nil), http.StatusOK)
	if again.ID != c.ID || s.count(t, s.a, `SELECT count(*) FROM clients`) != before {
		t.Errorf("second call: %+v", again)
	}
	// Refusals.
	s.vote(t, "alpha", p1.ID, "", map[string]any{"optionId": p1.Options[0].ID, "handle": "late.voter"})
	wantError(t, s.call(t, http.MethodPost, "/polls/"+p1.ID.String()+"/voters/nobody.here/client", s.owner, nil), http.StatusNotFound, "voter_not_found")
	wantError(t, s.call(t, http.MethodPost, "/polls/"+p1.ID.String()+"/voters/not%20valid!/client", s.owner, nil), http.StatusUnprocessableEntity, "invalid_instagram")
	wantError(t, s.call(t, http.MethodPost, "/polls/"+uuid.NewString()+"/voters/late.voter/client", s.owner, nil), http.StatusNotFound, "poll_not_found")
}

// The creator is assigned to the client a voter becomes, unless an assistant; an existing
// client that is only linked gets no new assignment.
func TestAddVoterAsClientAssignsCreator(t *testing.T) {
	s := newSite(t)
	for _, c := range []struct {
		session, handle string
		assigned        int
	}{{s.artist, "from.artist", 1}, {s.owner, "from.owner", 1}, {s.assistant, "from.assistant", 0}} {
		p := s.open(t)
		s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": c.handle})
		made := decode[struct{ ID uuid.UUID }](t, s.call(t, http.MethodPost, "/polls/"+p.ID.String()+"/voters/"+c.handle+"/client", c.session, nil), http.StatusCreated)
		if n := s.count(t, s.a, `SELECT count(*) FROM client_artists WHERE client_id = $1`, made.ID); n != c.assigned {
			t.Errorf("%s: %d assignments, want %d", c.handle, n, c.assigned)
		}
	}
	// Linking to an existing client assigns no one.
	p := s.open(t)
	s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "ana.silva"})
	s.change(t, `UPDATE poll_votes SET client_id = NULL WHERE poll_id = $1`, p.ID)
	decode[struct{ ID uuid.UUID }](t, s.call(t, http.MethodPost, "/polls/"+p.ID.String()+"/voters/ana.silva/client", s.artist, nil), http.StatusOK)
	if n := s.count(t, s.a, `SELECT count(*) FROM client_artists WHERE client_id = $1`, s.clientA); n != 0 {
		t.Errorf("existing client got %d assignments", n)
	}
	// Linking keeps how the vote was cast.
	if n := s.count(t, s.a, `SELECT count(*) FROM poll_votes WHERE cast_via = 'handle'`); n < 1 {
		t.Errorf("handle votes: %d", n)
	}
}

// A voter who gave only a handle that a client of the studio now has is linked to that
// client, not to a copy.
func TestAddVoterAsExistingClient(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "ana.silva"})
	// The vote matched Ana at vote time. Unlink it, as if the client was added later.
	s.change(t, `UPDATE poll_votes SET client_id = NULL WHERE poll_id = $1`, p.ID)
	before := s.count(t, s.a, `SELECT count(*) FROM clients`)
	c := decode[struct{ ID uuid.UUID }](t, s.call(t, http.MethodPost, "/polls/"+p.ID.String()+"/voters/ana.silva/client", s.owner, nil), http.StatusOK)
	if c.ID != s.clientA || s.count(t, s.a, `SELECT count(*) FROM clients`) != before {
		t.Errorf("client %v, want %v", c.ID, s.clientA)
	}
	if v := s.results(t, p.ID).Voters; len(v) != 1 || v[0].ClientID == nil || *v[0].ClientID != s.clientA {
		t.Errorf("voters: %+v", v)
	}
}

// A voter who already is a client keeps being that client after the client's handle changed.
func TestAddVoterWhoseClientChangedHandle(t *testing.T) {
	s := newSite(t)
	p, other := s.open(t), s.open(t)
	s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "ana.silva"})
	s.change(t, `UPDATE clients SET instagram_handle = 'ana.new' WHERE id = $1`, s.clientA)
	// Whoever votes as @ana.silva now may be someone else.
	s.vote(t, "alpha", other.ID, "", map[string]any{"optionId": other.Options[0].ID, "handle": "ana.silva"})
	before := s.count(t, s.a, `SELECT count(*) FROM clients`)
	c := decode[struct{ ID uuid.UUID }](t, s.call(t, http.MethodPost, "/polls/"+p.ID.String()+"/voters/ana.silva/client", s.owner, nil), http.StatusOK)
	if after := s.count(t, s.a, `SELECT count(*) FROM clients`); c.ID != s.clientA || after != before {
		t.Errorf("client %v, want %v; %d clients, want %d", c.ID, s.clientA, after, before)
	}
	if v := s.results(t, other.ID).Voters; len(v) != 1 || v[0].ClientID != nil {
		t.Errorf("the other poll's voter was linked: %+v", v)
	}
}

func TestGuestForbidden(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	id := p.ID.String()
	body := map[string]any{"question": "Q", "options": options("A", "B")}
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/polls", nil},
		{http.MethodPost, "/polls", body},
		{http.MethodPut, "/polls/" + id, body},
		{http.MethodPost, "/polls/" + id + "/open", nil},
		{http.MethodPost, "/polls/" + id + "/close", nil},
		{http.MethodGet, "/polls/" + id + "/results", nil},
		{http.MethodPost, "/polls/" + id + "/voters/ana.silva/client", nil},
	} {
		wantError(t, s.call(t, c.method, c.path, s.guest, c.body), http.StatusForbidden, "forbidden_for_guest")
	}
}

// signals counts the poll_vote signals of alpha for client, and the subjects they name.
func (s site) pollSignals(t *testing.T, client, poll uuid.UUID) int {
	t.Helper()
	return s.count(t, s.a, `SELECT count(*) FROM client_signals WHERE kind = 'poll_vote' AND client_id = $1 AND subject_id = $2`, client, poll)
}

func TestVoteSignals(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	raw := s.mint(t, s.clientA)

	// A known visitor with no consent: the vote is stored with the client, no signal.
	s.vote(t, "alpha", p.ID, raw, map[string]any{"optionId": p.Options[0].ID})
	if n := s.count(t, s.a, `SELECT count(*) FROM poll_votes WHERE client_id = $1`, s.clientA); n != 1 {
		t.Fatalf("stored votes: %d", n)
	}
	if n := s.pollSignals(t, s.clientA, p.ID); n != 0 {
		t.Fatalf("signals without consent: %d", n)
	}
	// Consent granted: the vote records one signal, naming the poll; a repeat the same day
	// is the same signal.
	s.consent(t, raw, true)
	s.vote(t, "alpha", p.ID, raw, map[string]any{"optionId": p.Options[1].ID})
	s.vote(t, "alpha", p.ID, raw, map[string]any{"optionId": p.Options[0].ID})
	if n := s.pollSignals(t, s.clientA, p.ID); n != 1 {
		t.Fatalf("signals with consent: %d", n)
	}
	// Withdrawn: no new signal for a second poll.
	s.consent(t, raw, false)
	q := s.open(t)
	s.vote(t, "alpha", q.ID, raw, map[string]any{"optionId": q.Options[0].ID})
	if n := s.pollSignals(t, s.clientA, q.ID); n != 0 {
		t.Fatalf("signals after withdrawal: %d", n)
	}
}

// A voter who names a client's handle, with no link, identified themselves: a signal,
// whatever the consent. A handle that matches no client has no one to signal for.
func TestVoteSignalByHandle(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "@Ana.Silva"})
	if n := s.pollSignals(t, s.clientA, p.ID); n != 1 {
		t.Fatalf("handle-matched signals: %d", n)
	}
	s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[1].ID, "handle": "ana.silva"})
	if n := s.pollSignals(t, s.clientA, p.ID); n != 1 {
		t.Fatalf("signals after repeat: %d", n)
	}
	s.vote(t, "alpha", p.ID, "", map[string]any{"optionId": p.Options[0].ID, "handle": "stranger"})
	if n := s.count(t, s.a, `SELECT count(*) FROM client_signals WHERE kind = 'poll_vote'`); n != 1 {
		t.Fatalf("all poll signals: %d", n)
	}
	// Unasked consent (above) still signals. Withdrawn does not: the vote is stored, no signal.
	raw := s.mint(t, s.clientA)
	s.consent(t, raw, true)
	s.consent(t, raw, false)
	q := s.open(t)
	if rec := s.vote(t, "alpha", q.ID, "", map[string]any{"optionId": q.Options[0].ID, "handle": "ana.silva"}); rec.Code != http.StatusOK {
		t.Fatalf("vote: %d %s", rec.Code, rec.Body)
	}
	if v := s.results(t, q.ID).Voters; len(v) != 1 || v[0].ClientID == nil || *v[0].ClientID != s.clientA {
		t.Fatalf("withdrawn voters: %+v", v)
	}
	if n := s.pollSignals(t, s.clientA, q.ID); n != 0 {
		t.Fatalf("signals for a withdrawn client: %d", n)
	}
}

// bravoPoll makes an open poll in studio bravo.
func (s site) bravoPoll(t *testing.T) (poll uuid.UUID, options []uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	user, err := sqlc.New(s.d.Owner).EnsureUserByEmail(ctx, "owner@bravo.test")
	if err != nil {
		t.Fatal(err)
	}
	if err := rls.New(s.d.Owner).WithTenant(ctx, rls.System(s.b.ID), func(q *sqlc.Queries) error {
		p, err := q.InsertPoll(ctx, sqlc.InsertPollParams{TenantID: s.b.ID, Question: "Bravo?", CreatedBy: user})
		if err != nil {
			return err
		}
		for i, l := range []string{"X", "Y"} {
			if err := q.InsertPollOption(ctx, sqlc.InsertPollOptionParams{TenantID: s.b.ID, PollID: p.ID, Label: l, Position: int16(i)}); err != nil {
				return err
			}
		}
		if _, err := q.SetPollState(ctx, sqlc.SetPollStateParams{ID: p.ID, FromState: "draft", ToState: "open"}); err != nil {
			return err
		}
		opts, err := q.ListPollOptions(ctx, p.ID)
		if err != nil {
			return err
		}
		poll = p.ID
		for _, o := range opts {
			options = append(options, o.ID)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return poll, options
}

// Studio alpha's tp_c cookie, presented at studio bravo's open poll, stands for no one.
func TestCrossStudioCookieKnowsNoOne(t *testing.T) {
	s := newSite(t)
	raw := s.mint(t, s.clientA)
	s.consent(t, raw, true)
	poll, opts := s.bravoPoll(t)

	got := decode[struct {
		Visitor struct {
			Known     bool    `json:"known"`
			FirstName *string `json:"firstName"`
		} `json:"visitor"`
	}](t, s.public(t, http.MethodGet, "/public/studios/bravo/polls/"+poll.String(), raw, nil), http.StatusOK)
	if got.Visitor.Known || got.Visitor.FirstName != nil {
		t.Fatalf("alpha's cookie known at bravo: %+v", got.Visitor)
	}
	wantError(t, s.vote(t, "bravo", poll, raw, map[string]any{"optionId": opts[0]}), http.StatusUnprocessableEntity, "invalid_instagram")
	if rec := s.vote(t, "bravo", poll, raw, map[string]any{"optionId": opts[0], "handle": "ana.silva", "name": "Ana"}); rec.Code != http.StatusOK {
		t.Fatalf("vote: %d %s", rec.Code, rec.Body)
	}
	if n := s.count(t, s.b, `SELECT count(*) FROM poll_votes WHERE poll_id = $1 AND client_id IS NULL AND voter_handle = 'ana.silva' AND cast_via = 'handle'`, poll); n != 1 {
		t.Errorf("bravo votes with no client: %d", n)
	}
	if n := s.count(t, s.b, `SELECT count(*) FROM poll_votes`); n != 1 {
		t.Errorf("bravo votes: %d", n)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM poll_votes`); n != 0 {
		t.Errorf("alpha votes: %d", n)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM client_signals WHERE kind = 'poll_vote'`); n != 0 {
		t.Errorf("alpha poll signals: %d", n)
	}
	if n := s.count(t, s.b, `SELECT count(*) FROM client_signals WHERE kind = 'poll_vote'`); n != 0 {
		t.Errorf("bravo poll signals: %d", n)
	}
}

// A poll of studio A is neither readable nor votable under studio B's slug, and a link of
// studio A attributes nothing there.
func TestPollIsolation(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	raw := s.mint(t, s.clientA)
	wantError(t, s.public(t, http.MethodGet, "/public/studios/bravo/polls/"+p.ID.String(), raw, nil), http.StatusNotFound, "poll_not_found")
	wantError(t, s.vote(t, "bravo", p.ID, raw, map[string]any{"optionId": p.Options[0].ID, "handle": "ana.silva"}), http.StatusNotFound, "poll_not_found")
	if n := s.count(t, s.a, `SELECT count(*) FROM poll_votes`); n != 0 {
		t.Errorf("votes stored: %d", n)
	}
	if n := s.count(t, s.b, `SELECT count(*) FROM poll_votes`); n != 0 {
		t.Errorf("votes stored in bravo: %d", n)
	}
}

// A vote matched by handle holds one pooled connection: with a pool of one, it still
// completes, consent check included (ARCHITECTURE.md, Known issues).
// TestOneConnection runs the public poll paths on a pool of one connection: none may hold
// its connection while it waits for a second (a nested transaction would wait until the
// context expires).
func TestOneConnection(t *testing.T) {
	s := newSite(t)
	p := s.open(t)
	raw := s.mint(t, s.clientA)
	s.consent(t, raw, true)
	small := rls.New(s.d.RuntimePool(t, 1))
	svc := polls.NewService(small, time.Now, insights.NewService(small, time.Now, baseURL))
	run := func(t *testing.T, f func(ctx context.Context) error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := f(ctx); err != nil {
			t.Fatalf("on a one-connection pool: %v", err)
		}
	}

	t.Run("handle vote", func(t *testing.T) {
		run(t, func(ctx context.Context) error {
			return svc.Vote(ctx, "alpha", "", "bucket", p.ID, polls.VoteInput{OptionID: p.Options[0].ID, Handle: "ana.silva"})
		})
		if n := s.count(t, s.a, `SELECT count(*) FROM poll_votes WHERE poll_id = $1 AND client_id = $2`, p.ID, s.clientA); n != 1 {
			t.Errorf("stored votes for the matched client: %d", n)
		}
		if n := s.count(t, s.a, `SELECT count(*) FROM client_signals WHERE client_id = $1 AND kind = 'poll_vote'`, s.clientA); n != 1 {
			t.Errorf("poll_vote signals: %d", n)
		}
	})
	t.Run("link vote", func(t *testing.T) {
		run(t, func(ctx context.Context) error {
			return svc.Vote(ctx, "alpha", raw, "bucket", p.ID, polls.VoteInput{OptionID: p.Options[1].ID})
		})
		// The link vote replaces Ana's handle vote: still one vote, now for the second option.
		if n := s.count(t, s.a, `SELECT count(*) FROM poll_votes WHERE poll_id = $1 AND client_id = $2 AND option_id = $3`, p.ID, s.clientA, p.Options[1].ID); n != 1 {
			t.Errorf("stored link votes for the client: %d", n)
		}
	})
	t.Run("public poll", func(t *testing.T) {
		run(t, func(ctx context.Context) error {
			_, err := svc.Public(ctx, "alpha", raw, p.ID)
			return err
		})
	})
}
