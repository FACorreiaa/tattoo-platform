package agenda_test

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

type policiesBody struct {
	Version      int    `json:"version"`
	Deposit      string `json:"deposit"`
	Cancellation string `json:"cancellation"`
	MinAge       int    `json:"minAge"`
	PreCare      string `json:"preCare"`
	Aftercare    string `json:"aftercare"`
}

// policiesInput is a valid body with changes on top.
func policiesInput(changes map[string]any) map[string]any {
	body := map[string]any{"deposit": "50 €", "cancellation": "48 horas", "minAge": 18, "preCare": "Dorme bem.", "aftercare": "Lava com água."}
	maps.Copy(body, changes)
	return body
}

func (s site) policies(t *testing.T, m member) policiesBody {
	t.Helper()
	return want[policiesBody](t, s.call(t, m, http.MethodGet, "/agenda/policies", nil), http.StatusOK)
}

func (s site) savePolicies(t *testing.T, m member, changes map[string]any) policiesBody {
	t.Helper()
	return want[policiesBody](t, s.call(t, m, http.MethodPut, "/agenda/policies", policiesInput(changes)), http.StatusOK)
}

// Every save is a version of its own, and the ones before it stay as they were.
func TestPolicyVersions(t *testing.T) {
	s := newSite(t)
	if got := s.policies(t, s.assistant); got != (policiesBody{}) {
		t.Fatalf("never saved = %+v, want version 0 with nothing in it", got)
	}
	first := s.savePolicies(t, s.owner, map[string]any{"deposit": "  50 €\r\nna marcação ", "minAge": 16})
	if first != (policiesBody{1, "50 €\nna marcação", "48 horas", 16, "Dorme bem.", "Lava com água."}) {
		t.Fatalf("first save = %+v", first)
	}
	second := s.savePolicies(t, s.owner, map[string]any{"deposit": "60 €"})
	if second != (policiesBody{2, "60 €", "48 horas", 18, "Dorme bem.", "Lava com água."}) {
		t.Fatalf("second save = %+v", second)
	}
	for _, m := range []member{s.owner, s.artist, s.assistant} {
		if got := s.policies(t, m); got != second {
			t.Fatalf("in force = %+v, want %+v", got, second)
		}
	}
	// Another studio counts its own.
	if got := s.policies(t, s.bOwner); got.Version != 0 {
		t.Fatalf("beta's = %+v, want none", got)
	}
	if got := s.savePolicies(t, s.bOwner, nil); got.Version != 1 {
		t.Fatalf("beta's first save = %+v", got)
	}

	got := s.text(t, `SELECT string_agg(version || ':' || deposit, ', ' ORDER BY version) FROM studio_policies WHERE created_by = $1`, s.owner.id)
	if got != "1:50 €\nna marcação, 2:60 €" {
		t.Fatalf("stored = %q, want both saves", got)
	}
}

func TestPolicyValidation(t *testing.T) {
	s := newSite(t)
	long := strings.Repeat("ã", 2000)
	refused := []map[string]any{{"minAge": -1}, {"minAge": 100}, {"minAge": 65536 + 18}, {"minAge": nil}}
	for _, field := range []string{"deposit", "cancellation", "preCare", "aftercare"} {
		refused = append(refused, map[string]any{field: long + "a"}, map[string]any{field: "a\x00b"}, map[string]any{field: "a\x1bb"}, map[string]any{field: nil})
	}
	for _, changes := range refused {
		wantError(t, s.call(t, s.owner, http.MethodPut, "/agenda/policies", policiesInput(changes)), http.StatusUnprocessableEntity, "invalid_policy")
	}
	for _, m := range []member{s.artist, s.assistant} {
		wantError(t, s.call(t, m, http.MethodPut, "/agenda/policies", policiesInput(nil)), http.StatusForbidden, "owner_only")
	}
	if got := s.policies(t, s.owner); got.Version != 0 {
		t.Fatalf("a refused save wrote %+v", got)
	}
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		// The guest has no spot, so they are outside every window.
		if rec := s.call(t, s.guest, method, "/agenda/policies", policiesInput(nil)); rec.Code != http.StatusForbidden {
			t.Fatalf("a guest: %d %s", rec.Code, rec.Body)
		}
	}

	all := map[string]any{"deposit": long, "cancellation": long, "preCare": long, "aftercare": long, "minAge": 99}
	if got := s.savePolicies(t, s.owner, all); got != (policiesBody{1, long, long, 99, long, long}) {
		t.Fatal("the longest texts did not come back as sent")
	}
	none := map[string]any{"deposit": "", "cancellation": " \n ", "preCare": "", "aftercare": "", "minAge": 0}
	if got := s.savePolicies(t, s.owner, none); got != (policiesBody{Version: 2}) {
		t.Fatalf("empty texts = %+v", got)
	}
}

// Two saves at once are two versions, never an error: the second waits for the first.
func TestPoliciesTwiceAtOnce(t *testing.T) {
	s := newSite(t)
	// LockStudioPolicies' own lock.
	release := s.hold(t, `SELECT pg_advisory_xact_lock(hashtextextended('agenda.policies:' || $1::text, 0))`, s.a.ID.String())
	save := func() <-chan *httptest.ResponseRecorder {
		return later(func() *httptest.ResponseRecorder {
			return s.call(t, s.owner, http.MethodPut, "/agenda/policies", policiesInput(nil))
		})
	}
	one, two := save(), save()
	s.blocked(t, 2)
	release()
	versions := []int{
		want[policiesBody](t, answer(t, one), http.StatusOK).Version,
		want[policiesBody](t, answer(t, two), http.StatusOK).Version,
	}
	slices.Sort(versions)
	if !slices.Equal(versions, []int{1, 2}) {
		t.Fatalf("versions = %v, want 1 and 2", versions)
	}
}
