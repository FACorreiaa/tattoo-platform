package agenda_test

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type serviceBody struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	PriceCents      int       `json:"priceCents"`
	PriceFrom       bool      `json:"priceFrom"`
	DurationMinutes int       `json:"durationMinutes"`
	DepositCents    int       `json:"depositCents"`
	BookableOnline  bool      `json:"bookableOnline"`
	Archived        bool      `json:"archived"`
}

type serviceList struct {
	Items []serviceBody `json:"items"`
}

func serviceInput(change map[string]any) map[string]any {
	in := map[string]any{
		"name": "Flash", "description": "", "priceCents": 8000, "priceFrom": false,
		"durationMinutes": 60, "depositCents": 2000, "bookableOnline": true,
	}
	maps.Copy(in, change)
	return in
}

func TestServiceValidation(t *testing.T) {
	s := newSite(t)
	saved := want[serviceBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/services", serviceInput(nil)), http.StatusCreated)

	cases := []struct {
		name   string
		change map[string]any
		code   string // "" means accepted
	}{
		{"empty name", map[string]any{"name": "  "}, "invalid_name"},
		{"80 runes of name", map[string]any{"name": strings.Repeat("ã", 80)}, ""},
		{"81 runes of name", map[string]any{"name": strings.Repeat("ã", 81)}, "invalid_name"},
		{"a line break in the name", map[string]any{"name": "a\nb"}, "invalid_name"},
		{"500 runes of description", map[string]any{"description": strings.Repeat("ã", 500)}, ""},
		{"501 runes of description", map[string]any{"description": strings.Repeat("ã", 501)}, "invalid_description"},
		{"a NUL in the description", map[string]any{"description": "a\x00"}, "invalid_description"},
		{"free", map[string]any{"priceCents": 0, "depositCents": 0}, ""},
		{"the highest price", map[string]any{"priceCents": 1_000_000}, ""},
		{"price over it", map[string]any{"priceCents": 1_000_001}, "invalid_price"},
		{"negative price", map[string]any{"priceCents": -1}, "invalid_price"},
		{"no price", map[string]any{"priceCents": nil}, "invalid_price"},
		{"shortest", map[string]any{"durationMinutes": 15}, ""},
		{"longest", map[string]any{"durationMinutes": 720}, ""},
		{"no duration", map[string]any{"durationMinutes": 0}, "invalid_duration"},
		{"not a step of 15", map[string]any{"durationMinutes": 50}, "invalid_duration"},
		{"over 720", map[string]any{"durationMinutes": 735}, "invalid_duration"},
		{"over int16", map[string]any{"durationMinutes": 65536 + 60}, "invalid_duration"},
		{"deposit as the price", map[string]any{"depositCents": 8000}, ""},
		{"deposit over the price", map[string]any{"depositCents": 8001}, "invalid_deposit"},
		{"negative deposit", map[string]any{"depositCents": -1}, "invalid_deposit"},
		{"no deposit", map[string]any{"depositCents": nil}, "invalid_deposit"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			create := s.call(t, s.owner, http.MethodPost, "/agenda/services", serviceInput(c.change))
			update := s.call(t, s.owner, http.MethodPut, "/agenda/services/"+saved.ID.String(), serviceInput(c.change))
			if c.code != "" {
				wantError(t, create, http.StatusUnprocessableEntity, c.code)
				wantError(t, update, http.StatusUnprocessableEntity, c.code)
				return
			}
			want[serviceBody](t, create, http.StatusCreated)
			want[serviceBody](t, update, http.StatusOK)
		})
	}
}

func TestServicesOverHTTP(t *testing.T) {
	s := newSite(t)
	names := func(m member) []string {
		var out []string
		for _, v := range want[serviceList](t, s.call(t, m, http.MethodGet, "/agenda/services", nil), http.StatusOK).Items {
			out = append(out, v.Name)
		}
		return out
	}
	create := func(name string) {
		want[serviceBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/services", serviceInput(map[string]any{"name": name})), http.StatusCreated)
	}

	first := want[serviceBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/services",
		serviceInput(map[string]any{"name": " Zebra ", "description": " two\r\nlines\there ", "priceFrom": true})), http.StatusCreated)
	if first.Name != "Zebra" || first.Description != "two\nlines here" || first.PriceCents != 8000 || !first.PriceFrom ||
		first.DurationMinutes != 60 || first.DepositCents != 2000 || !first.BookableOnline || first.Archived {
		t.Fatalf("created = %+v", first)
	}
	create("Alpha")
	if got := names(s.artist); !slices.Equal(got, []string{"Zebra", "Alpha"}) {
		t.Fatalf("a new service goes last: %v", got)
	}

	path := "/agenda/services/" + first.ID.String()
	updated := want[serviceBody](t, s.call(t, s.owner, http.MethodPut, path,
		serviceInput(map[string]any{"name": "Yak", "priceCents": 100, "depositCents": 100, "bookableOnline": false})), http.StatusOK)
	if updated.Name != "Yak" || updated.PriceCents != 100 || updated.BookableOnline {
		t.Fatalf("updated = %+v", updated)
	}
	if got := names(s.assistant); !slices.Equal(got, []string{"Yak", "Alpha"}) {
		t.Fatalf("a change keeps the position: %v", got)
	}

	for range 2 { // archiving twice changes nothing
		got := want[serviceBody](t, s.call(t, s.owner, http.MethodPost, path+"/archive", nil), http.StatusOK)
		if !got.Archived || got.Name != "Yak" {
			t.Fatalf("archived = %+v", got)
		}
	}
	create("Beta")
	if got := names(s.owner); !slices.Equal(got, []string{"Alpha", "Beta", "Yak"}) {
		t.Fatalf("the archived ones go last: %v", got)
	}
	wantError(t, s.call(t, s.owner, http.MethodPut, path, serviceInput(nil)), http.StatusNotFound, "service_not_found")
	unknown := "/agenda/services/" + uuid.NewString()
	wantError(t, s.call(t, s.owner, http.MethodPut, unknown, serviceInput(nil)), http.StatusNotFound, "service_not_found")
	wantError(t, s.call(t, s.owner, http.MethodPost, unknown+"/archive", nil), http.StatusNotFound, "service_not_found")

	for _, m := range []member{s.artist, s.assistant} {
		wantError(t, s.call(t, m, http.MethodPost, "/agenda/services", serviceInput(nil)), http.StatusForbidden, "owner_only")
		wantError(t, s.call(t, m, http.MethodPut, path, serviceInput(nil)), http.StatusForbidden, "owner_only")
		wantError(t, s.call(t, m, http.MethodPost, path+"/archive", nil), http.StatusForbidden, "owner_only")
	}
}

// The owner archives a service in one tab while another tab saves it.
func TestUpdateServiceArchivedMeanwhile(t *testing.T) {
	s := newSite(t)
	saved := want[serviceBody](t, s.call(t, s.owner, http.MethodPost, "/agenda/services", serviceInput(nil)), http.StatusCreated)
	release := s.hold(t, `UPDATE services SET archived_at = now() WHERE id = $1`, saved.ID)
	update := later(func() *httptest.ResponseRecorder {
		return s.call(t, s.owner, http.MethodPut, "/agenda/services/"+saved.ID.String(), serviceInput(map[string]any{"name": "Late"}))
	})
	s.blocked(t, 1) // it read the service before the archive was committed
	release()
	wantError(t, answer(t, update), http.StatusNotFound, "service_not_found")
	got := want[serviceList](t, s.call(t, s.owner, http.MethodGet, "/agenda/services", nil), http.StatusOK).Items
	if len(got) != 1 || got[0].Name != "Flash" || !got[0].Archived {
		t.Fatalf("services = %+v, want the archived one as it was", got)
	}
}
