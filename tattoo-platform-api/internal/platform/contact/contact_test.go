package contact_test

import (
	"strings"
	"testing"

	"tt-platform-api/internal/platform/contact"
)

type normCase struct {
	in, want string
	ok       bool
}

func check(t *testing.T, name string, f func(string) (string, bool), cases []normCase) {
	t.Helper()
	for _, c := range cases {
		got, ok := f(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("%s(%q) = %q, %v; want %q, %v", name, c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	long := strings.Repeat("a", 243) + "@example.com" // 255 characters
	check(t, "NormalizeEmail", contact.NormalizeEmail, []normCase{
		{" Ana@Example.COM ", "ana@example.com", true},
		{"ana@example.com", "ana@example.com", true},
		{"\tANA@EXAMPLE.COM\n", "ana@example.com", true},
		{"ana.maria+tattoo@mail.example.pt", "ana.maria+tattoo@mail.example.pt", true},
		{long[1:], long[1:], true}, // 254 characters is the limit
		{long, "", false},
		{"", "", false},
		{"   ", "", false},
		{"ana", "", false},
		{"@example.com", "", false},
		{"ana@", "", false},
		// Tightened in Task 5: invitations create users from this.
		{"a@b", "", false},                 // no dot in the domain
		{"a@localhost", "", false},         // no dot in the domain
		{"a b@c.com", "", false},           // whitespace inside
		{"ana@exa mple.com", "", false},    // whitespace inside
		{"ana\n@example.com", "", false},   // newline inside
		{"ana@example.com\x00", "", false}, // control character
		{"ana@exa\tmple.com", "", false},   // tab inside
		{"ana@b@example.com", "", false},   // two @
		{"ana@.example.com", "", false},    // domain starts with a dot
		{"ana@example.com.", "", false},    // domain ends with a dot
		{"ana@example .com", "", false},
	})
}

func TestNormalizePhone(t *testing.T) {
	check(t, "NormalizePhone", contact.NormalizePhone, []normCase{
		{"+351 912 345 678", "+351912345678", true},
		{"(+44) 7700-900123", "+447700900123", true},
		{"00351912345678", "+351912345678", true},
		{"+351.912.345.678", "+351912345678", true},
		{" +34 600 000 117 ", "+34600000117", true},
		{"+1234567", "+1234567", true},                 // 7 digits, the shortest
		{"+123456789012345", "+123456789012345", true}, // 15 digits, the longest
		{"+123456", "", false},                         // 6 digits
		{"+1234567890123456", "", false},               // 16 digits
		{"912345678", "", false},                       // no country code
		{"+0123", "", false},
		{"+0351912345678", "", false}, // country code cannot start with 0
		{"", "", false},
		{"+", "", false},
		{"+351 912 abc 678", "", false},
		{"++351912345678", "", false},
		{"351+912345678", "", false},
		{"+351\t912345678", "", false},
	})
}

func TestCountryNormalizePhone(t *testing.T) {
	both := []normCase{ // whatever the country: a number with its code is its own
		{"+44 7700 900 398", "+447700900398", true},
		{"0044 7700 900 398", "+447700900398", true},
		{"351912345678", "", false}, // a code without its "+" is not added to
		{"91234567", "", false},
		{"9123456789", "", false},
		{"912 abc 678", "", false},
		{"", "", false},
	}
	for _, zone := range []string{"Europe/Lisbon", "Atlantic/Madeira", "Atlantic/Azores"} {
		check(t, zone, contact.CountryIn(zone).NormalizePhone, append([]normCase{
			{"912 345 678", "+351912345678", true},
			{" (21) 234-56.78 ", "+351212345678", true},
			{"+351 912 345 678", "+351912345678", true},
			{"612 345 678", "", false}, // a Spanish mobile
		}, both...))
	}
	for _, zone := range []string{"Europe/Madrid", "Atlantic/Canary", "Africa/Ceuta"} {
		check(t, zone, contact.CountryIn(zone).NormalizePhone, append([]normCase{
			{"600 000 117", "+34600000117", true},
			{"712 345 678", "+34712345678", true},
			{"912 345 678", "", false}, // a landline there, a mobile in Portugal
			{"212 345 678", "", false},
		}, both...))
	}
	for _, zone := range []string{"Europe/London", "UTC", ""} {
		c := contact.CountryIn(zone)
		check(t, zone, c.NormalizePhone, append([]normCase{{"912 345 678", "", false}}, both...))
		if c.Prefix() != "" || c.National() != "" {
			t.Errorf("%q: %q %q; want no country", zone, c.Prefix(), c.National())
		}
	}
}

func TestNormalizeInstagram(t *testing.T) {
	check(t, "NormalizeInstagram", contact.NormalizeInstagram, []normCase{
		{"@Ana.Tattoo", "ana.tattoo", true},
		{"ana_tattoo", "ana_tattoo", true},
		{"  @ana.tattoo  ", "ana.tattoo", true},
		{strings.Repeat("a", 30), strings.Repeat("a", 30), true},
		{strings.Repeat("a", 31), "", false},
		{"@" + strings.Repeat("a", 31), "", false},
		{"@@ana", "", false}, // only one leading @ is dropped
		{"", "", false},
		{"@", "", false},
		{"ana tattoo", "", false},
		{"ana-tattoo", "", false},
		{"anã", "", false},
		{"instagram.com/ana", "", false},
	})
}
