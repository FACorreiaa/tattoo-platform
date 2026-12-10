// Package contact normalises contact details (email now; phone and Instagram handle in
// Task 5) to the one form the database stores. It lives in platform because several
// features need it and features do not import each other.
package contact

import "strings"

// maxEmailLength is the longest address accepted (RFC 5321's path limit, less the brackets).
const maxEmailLength = 254

// NormalizeEmail trims and lowercases s, the form users.email stores. ok is false for
// an address that fails basic validation: no "@" with text on both sides, or longer
// than 254 characters.
func NormalizeEmail(s string) (email string, ok bool) {
	email = strings.ToLower(strings.TrimSpace(s))
	local, domain, found := strings.Cut(email, "@")
	if !found || local == "" || domain == "" || len(email) > maxEmailLength {
		return "", false
	}
	return email, true
}
