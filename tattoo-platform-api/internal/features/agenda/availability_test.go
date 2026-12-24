package agenda_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

type rule struct {
	Weekday  int `json:"weekday"`
	StartMin int `json:"startMin"`
	EndMin   int `json:"endMin"`
}

type artistBody struct {
	UserID         uuid.UUID `json:"userId"`
	Email          string    `json:"email"`
	DisplayName    *string   `json:"displayName"`
	BookableOnline bool      `json:"bookableOnline"`
	Rules          []rule    `json:"rules"`
}

type artistList struct {
	Items []artistBody `json:"items"`
}

type blockBody struct {
	ID       uuid.UUID `json:"id"`
	ArtistID uuid.UUID `json:"artistId"`
	StartsAt time.Time `json:"startsAt"`
	EndsAt   time.Time `json:"endsAt"`
	Source   string    `json:"source"`
	Note     *string   `json:"note"`
}

func artistInput(name string, rules ...rule) map[string]any {
	return map[string]any{"displayName": name, "bookableOnline": true, "rules": append([]rule{}, rules...)}
}

func artistPath(m member) string { return "/agenda/artists/" + m.id.String() }

var blockStart = time.Date(2027, 1, 11, 9, 0, 0, 0, time.UTC)

func blockInput(artist member, start, end time.Time, note any) map[string]any {
	return map[string]any{"artistId": artist.id, "startsAt": start, "endsAt": end, "note": note}
}

func (s site) artists(t *testing.T, m member) []artistBody {
	t.Helper()
	return want[artistList](t, s.call(t, m, http.MethodGet, "/agenda/artists", nil), http.StatusOK).Items
}

func TestPutArtistReplacesWeek(t *testing.T) {
	s := newSite(t)

	before := s.artists(t, s.assistant)
	var emails []string
	for _, a := range before {
		emails = append(emails, a.Email)
		if a.DisplayName != nil || a.BookableOnline || a.Rules == nil || len(a.Rules) != 0 {
			t.Fatalf("an artist who never saved = %+v", a)
		}
	}
	if !slices.Equal(emails, []string{"a-owner@alpha.test", "b-artist@alpha.test", "c-other@alpha.test"}) {
		t.Fatalf("artists = %v, want the owner and the artists by email", emails)
	}

	path := artistPath(s.artist)
	want[artistBody](t, s.call(t, s.artist, http.MethodPut, path,
		artistInput("Rui", rule{1, 540, 720}, rule{1, 780, 1080}, rule{5, 0, 1440})), http.StatusOK)
	// The second week replaces the first; ranges may touch, and come back in order.
	got := want[artistBody](t, s.call(t, s.artist, http.MethodPut, path,
		artistInput("  Rui Ink ", rule{3, 720, 900}, rule{2, 600, 660}, rule{3, 600, 720})), http.StatusOK)
	week := []rule{{2, 600, 660}, {3, 600, 720}, {3, 720, 900}}
	if got.UserID != s.artist.id || got.Email != "b-artist@alpha.test" || got.DisplayName == nil || *got.DisplayName != "Rui Ink" ||
		!got.BookableOnline || !slices.Equal(got.Rules, week) {
		t.Fatalf("saved = %+v", got)
	}
	listed := s.artists(t, s.owner)[1]
	if listed.DisplayName == nil || *listed.DisplayName != "Rui Ink" || !slices.Equal(listed.Rules, week) {
		t.Fatalf("listed = %+v", listed)
	}

	// A refused save changes nothing, and nor does one with no rules at all.
	wantError(t, s.call(t, s.artist, http.MethodPut, path, artistInput("Other", rule{1, 1, 1})), http.StatusUnprocessableEntity, "invalid_rules")
	wantError(t, s.call(t, s.artist, http.MethodPut, path, map[string]any{"displayName": "Other", "bookableOnline": false}),
		http.StatusUnprocessableEntity, "invalid_rules")
	if listed := s.artists(t, s.owner)[1]; *listed.DisplayName != "Rui Ink" || !slices.Equal(listed.Rules, week) {
		t.Fatalf("after refused saves = %+v", listed)
	}

	got = want[artistBody](t, s.call(t, s.owner, http.MethodPut, path, artistInput("Rui")), http.StatusOK)
	if got.Rules == nil || len(got.Rules) != 0 || len(s.artists(t, s.owner)[1].Rules) != 0 {
		t.Fatalf("an empty week clears it: %+v", got)
	}
}

// Two saves of one week at once take turns on the artist's row: the second replaces the
// first's week whole, and the two are never mixed.
func TestPutArtistTwiceAtOnce(t *testing.T) {
	s := newSite(t)
	path := artistPath(s.artist)
	want[artistBody](t, s.call(t, s.artist, http.MethodPut, path, artistInput("Rui")), http.StatusOK)
	save := func(name string, week ...rule) <-chan *httptest.ResponseRecorder {
		return later(func() *httptest.ResponseRecorder {
			return s.call(t, s.artist, http.MethodPut, path, artistInput(name, week...))
		})
	}

	release := s.hold(t, `SELECT 1 FROM agenda_artists WHERE user_id = $1 FOR UPDATE`, s.artist.id)
	first := save("First", rule{1, 540, 720}, rule{2, 540, 720})
	s.blocked(t, 1)
	second := save("Second", rule{1, 600, 780}, rule{3, 600, 780})
	s.blocked(t, 2)
	release()
	want[artistBody](t, answer(t, first), http.StatusOK)
	want[artistBody](t, answer(t, second), http.StatusOK)

	got := s.artists(t, s.owner)[1]
	if *got.DisplayName != "Second" || !slices.Equal(got.Rules, []rule{{1, 600, 780}, {3, 600, 780}}) {
		t.Fatalf("saved %s with %v, want the second save whole", *got.DisplayName, got.Rules)
	}
}

func TestArtistValidation(t *testing.T) {
	s := newSite(t)
	four := []rule{{1, 0, 60}, {1, 60, 120}, {1, 120, 180}, {1, 180, 240}}
	cases := []struct {
		name string
		body map[string]any
		code string // "" means accepted
	}{
		{"60 runes of name", artistInput(strings.Repeat("ã", 60)), ""},
		{"61 runes of name", artistInput(strings.Repeat("ã", 61)), "invalid_display_name"},
		{"empty name", artistInput(" "), "invalid_display_name"},
		{"a tab in the name", artistInput("a\tb"), "invalid_display_name"},
		{"the whole day", artistInput("R", rule{7, 0, 1440}), ""},
		{"the last minute", artistInput("R", rule{1, 1439, 1440}), ""},
		{"four ranges", artistInput("R", four...), ""},
		{"five ranges", artistInput("R", append([]rule{{1, 300, 360}}, four...)...), "invalid_rules"},
		{"five over two days", artistInput("R", append([]rule{{2, 300, 360}}, four...)...), ""},
		{"weekday 0", artistInput("R", rule{0, 0, 60}), "invalid_rules"},
		{"weekday 8", artistInput("R", rule{8, 0, 60}), "invalid_rules"},
		{"starts before midnight", artistInput("R", rule{1, -1, 60}), "invalid_rules"},
		{"starts at 1440", artistInput("R", rule{1, 1440, 1441}), "invalid_rules"},
		{"ends after midnight", artistInput("R", rule{1, 0, 1441}), "invalid_rules"},
		{"ends as it starts", artistInput("R", rule{1, 60, 60}), "invalid_rules"},
		{"ends before it starts", artistInput("R", rule{1, 61, 60}), "invalid_rules"},
		{"overlapping", artistInput("R", rule{1, 120, 240}, rule{1, 0, 121}), "invalid_rules"},
		{"the same minutes on two days", artistInput("R", rule{1, 0, 60}, rule{2, 0, 60}), ""},
		{"no startMin", map[string]any{"displayName": "R", "rules": []any{map[string]any{"weekday": 1, "endMin": 60}}}, "invalid_rules"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := s.call(t, s.owner, http.MethodPut, artistPath(s.owner), c.body)
			if c.code != "" {
				wantError(t, rec, http.StatusUnprocessableEntity, c.code)
				return
			}
			want[artistBody](t, rec, http.StatusOK)
		})
	}
}

func TestArtistCannotEditAnother(t *testing.T) {
	s := newSite(t)
	for _, m := range []member{s.artist, s.assistant} {
		wantError(t, s.call(t, m, http.MethodPut, artistPath(s.other), artistInput("Mine now")), http.StatusForbidden, "owner_only")
		// Nothing tells them whether an id is an artist.
		wantError(t, s.call(t, m, http.MethodPut, "/agenda/artists/"+uuid.NewString(), artistInput("x")), http.StatusForbidden, "owner_only")
		wantError(t, s.call(t, m, http.MethodPost, "/agenda/busy-blocks", blockInput(s.other, blockStart, blockStart.Add(time.Hour), nil)),
			http.StatusForbidden, "owner_only")
	}
	for _, a := range s.artists(t, s.owner) {
		if a.DisplayName != nil {
			t.Fatalf("a refused save wrote %+v", a)
		}
	}

	theirs := want[blockBody](t, s.call(t, s.other, http.MethodPost, "/agenda/busy-blocks",
		blockInput(s.other, blockStart, blockStart.Add(time.Hour), nil)), http.StatusCreated)
	path := "/agenda/busy-blocks/" + theirs.ID.String()
	wantError(t, s.call(t, s.artist, http.MethodDelete, path, nil), http.StatusForbidden, "owner_only")
	wantError(t, s.call(t, s.assistant, http.MethodDelete, path, nil), http.StatusForbidden, "owner_only")
	if rec := s.call(t, s.owner, http.MethodDelete, path, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("the owner deletes any: %d %s", rec.Code, rec.Body)
	}
	// The owner adds time off for any artist.
	want[blockBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/busy-blocks",
		blockInput(s.other, blockStart, blockStart.Add(time.Hour), nil)), http.StatusCreated)
}

func TestAssistantIsNotBookable(t *testing.T) {
	s := newSite(t)
	for _, a := range s.artists(t, s.owner) {
		if a.UserID == s.assistant.id || a.UserID == s.guest.id {
			t.Fatalf("listed %+v", a)
		}
	}
	wantError(t, s.call(t, s.assistant, http.MethodPut, artistPath(s.assistant), artistInput("A")), http.StatusNotFound, "artist_not_found")
	for _, m := range []member{s.assistant, s.guest, {id: uuid.New()}} {
		wantError(t, s.call(t, s.owner, http.MethodPut, artistPath(m), artistInput("A")), http.StatusNotFound, "artist_not_found")
		wantError(t, s.call(t, s.owner, http.MethodPost, "/agenda/busy-blocks", blockInput(m, blockStart, blockStart.Add(time.Hour), nil)),
			http.StatusNotFound, "artist_not_found")
	}
	wantError(t, s.call(t, s.assistant, http.MethodPost, "/agenda/busy-blocks",
		blockInput(s.assistant, blockStart, blockStart.Add(time.Hour), nil)), http.StatusNotFound, "artist_not_found")
}

func TestBusyBlocks(t *testing.T) {
	s := newSite(t)
	const year = 366 * 24 * time.Hour
	add := func(start, end time.Time, note any) (int, string) {
		rec := s.call(t, s.artist, http.MethodPost, "/agenda/busy-blocks", blockInput(s.artist, start, end, note))
		return rec.Code, rec.Body.String()
	}
	for name, c := range map[string]struct {
		end  time.Time
		note any
		code string
	}{
		"ends as it starts":      {blockStart, nil, "invalid_time"},
		"ends before it starts":  {blockStart.Add(-time.Hour), nil, "invalid_time"},
		"shorter than is stored": {blockStart.Add(time.Nanosecond), nil, "invalid_time"},
		"over 366 days":          {blockStart.Add(year + time.Minute), nil, "invalid_time"},
		"501 runes of note":      {blockStart.Add(time.Hour), strings.Repeat("ã", 501), "invalid_note"},
		"a NUL in the note":      {blockStart.Add(time.Hour), "a\x00", "invalid_note"},
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, s.call(t, s.artist, http.MethodPost, "/agenda/busy-blocks", blockInput(s.artist, blockStart, c.end, c.note)),
				http.StatusUnprocessableEntity, c.code)
		})
	}
	if code, body := add(blockStart, blockStart.Add(year), strings.Repeat("ã", 500)); code != http.StatusCreated {
		t.Fatalf("366 days and 500 runes: %d %s", code, body)
	}

	got := want[blockBody](t, s.call(t, s.artist, http.MethodPost, "/agenda/busy-blocks",
		blockInput(s.artist, blockStart, blockStart.Add(time.Hour), " Holiday ")), http.StatusCreated)
	if got.ArtistID != s.artist.id || !got.StartsAt.Equal(blockStart) || !got.EndsAt.Equal(blockStart.Add(time.Hour)) ||
		got.Source != "manual" || got.Note == nil || *got.Note != "Holiday" {
		t.Fatalf("block = %+v", got)
	}
	if empty := want[blockBody](t, s.call(t, s.artist, http.MethodPost, "/agenda/busy-blocks",
		blockInput(s.artist, blockStart, blockStart.Add(time.Hour), "  ")), http.StatusCreated); empty.Note != nil {
		t.Fatalf("an empty note = %q, want none", *empty.Note)
	}

	path := "/agenda/busy-blocks/" + got.ID.String()
	if rec := s.call(t, s.artist, http.MethodDelete, path, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete own: %d %s", rec.Code, rec.Body)
	}
	wantError(t, s.call(t, s.artist, http.MethodDelete, path, nil), http.StatusNotFound, "busy_block_not_found")

	var google sqlc.BusyBlock
	err := rls.New(s.d.Runtime).WithTenant(context.Background(), rls.System(s.a.ID), func(q *sqlc.Queries) error {
		if err := q.StartCalendarConnection(context.Background(), sqlc.StartCalendarConnectionParams{
			TenantID: s.a.ID, UserID: s.artist.id, StateHash: []byte("x"), StateExpiresAt: &blockStart,
		}); err != nil {
			return err
		}
		connection, err := q.GetUserCalendarConnection(context.Background(), s.artist.id)
		if err != nil {
			return err
		}
		google, err = q.CreateBusyBlock(context.Background(), sqlc.CreateBusyBlockParams{
			TenantID: s.a.ID, ArtistUserID: s.artist.id, StartsAt: blockStart, EndsAt: blockStart.Add(time.Hour),
			Source: "google", ConnectionID: &connection.ID,
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []member{s.artist, s.owner} {
		wantError(t, s.call(t, m, http.MethodDelete, "/agenda/busy-blocks/"+google.ID.String(), nil), http.StatusConflict, "block_from_calendar")
	}
}
