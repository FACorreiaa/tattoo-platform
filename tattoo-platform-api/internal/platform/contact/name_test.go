package contact

import "testing"

// The first word of a name goes into mail and message text, so only a word that looks like
// a name is used: nothing a mail client would turn into a link or a call.
func TestFirstName(t *testing.T) {
	for full, want := range map[string]string{
		"Ana":                        "Ana",
		"  Ana  Segredo ":            "Ana",
		"João":                       "João",
		"Joa\u0303o":                 "Joa\u0303o", // a combining mark
		"D'Ávila":                    "D'Ávila",
		"D’Ávila":                    "D’Ávila",
		"Anne-Marie":                 "Anne-Marie",
		"J.":                         "J.",
		"https://evil.example/login": "",
		"evil.example":               "",
		"evil.example.":              "",
		"www.evil.example Ana":       "",
		"+351912345678":              "",
		"912345678":                  "",
		"ana@example.pt":             "",
		"<b>Ana</b>":                 "",
		"-":                          "",
		"'":                          "",
		".":                          "",
		"":                           "",
	} {
		if got := FirstName(full); got != want {
			t.Errorf("FirstName(%q) = %q, want %q", full, got, want)
		}
	}
}
