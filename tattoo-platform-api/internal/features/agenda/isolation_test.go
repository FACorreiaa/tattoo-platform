package agenda_test

import (
	"net/http"
	"testing"
	"time"
)

// Another studio's ids are unknown ids, and its rows are in no list.
func TestAgendaStudioIsolation(t *testing.T) {
	s := newSite(t)
	theirs := want[serviceBody](t, s.call(t, s.bOwner, http.MethodPost, "/agenda/services", serviceInput(nil)), http.StatusCreated)
	want[artistBody](t, s.call(t, s.bArtist, http.MethodPut, artistPath(s.bArtist), artistInput("Beta", rule{1, 0, 60})), http.StatusOK)
	block := want[blockBody](t, s.call(t, s.bArtist, http.MethodPost, "/agenda/busy-blocks",
		blockInput(s.bArtist, blockStart, blockStart.Add(time.Hour), nil)), http.StatusCreated)

	path := "/agenda/services/" + theirs.ID.String()
	wantError(t, s.call(t, s.owner, http.MethodPut, path, serviceInput(nil)), http.StatusNotFound, "service_not_found")
	wantError(t, s.call(t, s.owner, http.MethodPost, path+"/archive", nil), http.StatusNotFound, "service_not_found")
	wantError(t, s.call(t, s.owner, http.MethodDelete, "/agenda/busy-blocks/"+block.ID.String(), nil), http.StatusNotFound, "busy_block_not_found")
	wantError(t, s.call(t, s.owner, http.MethodPut, artistPath(s.bArtist), artistInput("Ours")), http.StatusNotFound, "artist_not_found")
	wantError(t, s.call(t, s.owner, http.MethodPost, "/agenda/busy-blocks",
		blockInput(s.bArtist, blockStart, blockStart.Add(time.Hour), nil)), http.StatusNotFound, "artist_not_found")

	if got := want[serviceList](t, s.call(t, s.owner, http.MethodGet, "/agenda/services", nil), http.StatusOK); len(got.Items) != 0 {
		t.Fatalf("alpha sees services %+v", got.Items)
	}
	for _, a := range s.artists(t, s.owner) {
		if a.UserID == s.bArtist.id || a.UserID == s.bOwner.id || a.DisplayName != nil || len(a.Rules) != 0 {
			t.Fatalf("alpha sees %+v", a)
		}
	}
	// And theirs is as they left it.
	got := want[serviceList](t, s.call(t, s.bOwner, http.MethodGet, "/agenda/services", nil), http.StatusOK)
	if len(got.Items) != 1 || got.Items[0].Archived {
		t.Fatalf("beta's services = %+v", got.Items)
	}
}
