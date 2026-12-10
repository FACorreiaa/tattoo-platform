package i18n

import (
	"encoding/json"
	"sort"
	"testing"
)

func TestNegotiateLocale(t *testing.T) {
	cases := []struct {
		name                                   string
		explicit, user, acceptLanguage, tenant string
		want                                   string
	}{
		{"accept pt", "", "", "pt", "", "pt-PT"},
		{"accept pt-BR first", "", "", "pt-BR,pt;q=0.9", "", "pt-PT"},
		{"accept es-MX", "", "", "es-MX", "", "es"},
		{"accept unsupported", "", "", "xx", "", "pt-PT"},
		{"user beats accept", "", "en", "es", "", "en"},
		{"explicit beats all", "es", "en", "pt", "", "es"},
		{"tenant default", "", "", "", "en", "en"},
		{"skips unsupported by q order", "", "", "de,es;q=0.5", "", "es"},
		{"case-insensitive explicit", "PT-pt", "", "", "", "pt-PT"},
		{"en-GB maps to en", "", "", "en-GB", "", "en"},
		{"malformed header is empty", "", "", ";;;", "", "pt-PT"},
		{"malformed header falls to tenant", "", "", ";;;", "es", "es"},
		{"unsupported explicit is skipped", "de", "en", "", "", "en"},
		{"unsupported user is skipped", "", "fr", "es", "", "es"},
		{"unsupported tenant falls back", "", "", "", "fr", "pt-PT"},
		{"q ordering honoured", "", "", "en;q=0.4,es;q=0.8", "", "es"},
		{"q=0 is refused", "", "", "en;q=0,es;q=0.1", "", "es"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Negotiate(c.explicit, c.user, c.acceptLanguage, c.tenant); got != c.want {
				t.Fatalf("Negotiate(%q,%q,%q,%q) = %q, want %q", c.explicit, c.user, c.acceptLanguage, c.tenant, got, c.want)
			}
		})
	}
}

func TestMessageKeyParity(t *testing.T) {
	keys := map[string]map[string]bool{}
	for _, loc := range Locales {
		raw, err := messagesFS.ReadFile("messages/" + loc + ".json")
		if err != nil {
			t.Fatalf("read %s: %v", loc, err)
		}
		var m map[string]string
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("parse %s: %v", loc, err)
		}
		set := map[string]bool{}
		for k := range m {
			set[k] = true
		}
		keys[loc] = set
	}
	for _, a := range Locales {
		for _, b := range Locales {
			if a == b {
				continue
			}
			var missing []string
			for k := range keys[a] {
				if !keys[b][k] {
					missing = append(missing, k)
				}
			}
			sort.Strings(missing)
			if len(missing) > 0 {
				t.Errorf("keys in %s.json missing from %s.json: %v", a, b, missing)
			}
		}
	}
}
