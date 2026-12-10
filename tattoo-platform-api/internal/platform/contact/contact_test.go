package contact_test

import (
	"strings"
	"testing"

	"tt-platform-api/internal/platform/contact"
)

func TestNormalizeEmail(t *testing.T) {
	long := strings.Repeat("a", 243) + "@example.com" // 255 characters
	cases := []struct {
		in, want string
		ok       bool
	}{
		{" Ana@Example.COM ", "ana@example.com", true},
		{"ana@example.com", "ana@example.com", true},
		{"\tANA@EXAMPLE.COM\n", "ana@example.com", true},
		{"a@b", "a@b", true},
		{long[1:], long[1:], true}, // 254 characters is the limit
		{long, "", false},
		{"", "", false},
		{"   ", "", false},
		{"ana", "", false},
		{"@example.com", "", false},
		{"ana@", "", false},
	}
	for _, c := range cases {
		got, ok := contact.NormalizeEmail(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
