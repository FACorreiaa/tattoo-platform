package tenancy_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"tt-platform-api/internal/features/tenancy"
)

func TestRenameStudio(t *testing.T) {
	s := newSite(t, time.Now)
	put := func(session string, body map[string]any) int {
		t.Helper()
		return s.call(t, http.MethodPut, "/studio/profile", session, body).Code
	}
	wantName := func(want string) {
		t.Helper()
		pub, _ := s.publicStudio(t)
		if pub["name"] != want || pub["slug"] != "loulopesbeta" {
			t.Fatalf("public studio %v %v, want %q at the same address", pub["slug"], pub["name"], want)
		}
		me := decode[struct {
			ActiveTenant struct{ Name string }
			Memberships  []struct{ Tenant struct{ Name string } }
		}](t, s.call(t, http.MethodGet, "/me", s.artist, nil))
		if me.ActiveTenant.Name != want || len(me.Memberships) != 1 || me.Memberships[0].Tenant.Name != want {
			t.Fatalf("/me %+v, want %q", me, want)
		}
	}

	logo := s.media(t, "logo", true)
	if code := put(s.owner, map[string]any{"name": "  Lou & Lopes <Tattoo>  ", "bio": "Olá", "links": []link{}, "logoMediaId": logo}); code != http.StatusOK {
		t.Fatalf("rename: status %d", code)
	}
	wantName("Lou & Lopes <Tattoo>")
	pub, _ := s.publicStudio(t)
	profile, _ := pub["profile"].(map[string]any)
	if img, _ := profile["logo"].(map[string]any); img["alt"] != "Lou & Lopes <Tattoo>" {
		t.Fatalf("logo %v, want the new name as its alt", img)
	}

	// Left out, as a tab from before this field sends it, or null: the name stays.
	for _, body := range []map[string]any{
		{"bio": "Outra", "links": []link{}},
		{"bio": "Outra", "links": []link{}, "name": nil},
	} {
		if code := put(s.owner, body); code != http.StatusOK {
			t.Fatalf("save without a name: status %d", code)
		}
		wantName("Lou & Lopes <Tattoo>")
	}

	for what, bad := range map[string]string{
		"empty": "", "blank": " \t ", "too long": strings.Repeat("ã", 81),
		"line break": "Lou\r\nBcc: x@y.test", "nothing visible": "\u200b",
	} {
		t.Run(what, func(t *testing.T) {
			rec := s.call(t, http.MethodPut, "/studio/profile", s.owner, map[string]any{"name": bad, "bio": "", "links": []link{}})
			wantCode(t, rec, http.StatusUnprocessableEntity, "invalid_name")
		})
	}
	// Refused for another field, or refused outright: the name stays.
	rec := s.call(t, http.MethodPut, "/studio/profile", s.owner, map[string]any{
		"name": "Novo", "bio": "", "links": []link{}, "logoMediaId": s.media(t, "cover", true),
	})
	wantCode(t, rec, http.StatusUnprocessableEntity, "media_not_found")
	rec = s.call(t, http.MethodPut, "/studio/profile", s.artist, map[string]any{"name": "Novo", "bio": "", "links": []link{}})
	wantCode(t, rec, http.StatusForbidden, "owner_only")
	wantName("Lou & Lopes <Tattoo>")
}

func TestNormalizeName(t *testing.T) {
	for _, want := range []string{"Casa Negra", "7", "♠", strings.Repeat("ã", 80)} {
		if got, err := tenancy.NormalizeName(" " + want + "\t"); err != nil || got != want {
			t.Errorf("NormalizeName(%q) = %q, %v", want, got, err)
		}
	}
	for _, in := range []string{"", "  ", "a\x00b", "a\nb", "a\u2028b", "a\xffb", "\u200b", strings.Repeat("a", 81)} {
		if got, err := tenancy.NormalizeName(in); err == nil {
			t.Errorf("NormalizeName(%q) = %q, want an error", in, got)
		}
	}
}
