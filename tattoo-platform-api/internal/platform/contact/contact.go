// Package contact normalises contact details (email, phone number and Instagram handle)
// to the one form the database stores. It lives in platform because several features
// need it and features do not import each other.
//
// Each function returns the stored form and true, or "" and false for input that is not
// a value of its kind. The clients table holds CHECKs with the same rules
// (db/migrations/00008_client_crm.sql), so a value that passes here is one Postgres accepts.
package contact

import (
	"regexp"
	"strings"
	"unicode"
)

// maxEmailLength is the longest address accepted (RFC 5321's path limit, less the brackets).
const maxEmailLength = 254

var (
	// phoneE164 is the stored form: + and a country code that does not start with 0,
	// 7 to 15 digits in all. The clients_phone_e164 CHECK uses the same pattern.
	phoneE164 = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
	// instagramHandle is Instagram's own rule, lowercased, without the @. The
	// clients_instagram_handle CHECK uses the same pattern.
	instagramHandle = regexp.MustCompile(`^[a-z0-9._]{1,30}$`)
	// phoneSeparators are what people type between digits.
	phoneSeparators = strings.NewReplacer(" ", "", "-", "", ".", "", "(", "", ")", "")
)

// NormalizeEmail trims and lowercases s, the form users.email and clients.email store.
// It is a sanity check, not an RFC 5322 parser. ok is false unless the address is
// exactly one "@" with text before it, a domain after it that contains a dot and
// neither starts nor ends with one, no whitespace or control character anywhere, and
// at most 254 characters.
func NormalizeEmail(s string) (email string, ok bool) {
	email = strings.ToLower(strings.TrimSpace(s))
	if email == "" || len(email) > maxEmailLength || strings.ContainsFunc(email, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return "", false
	}
	local, domain, found := strings.Cut(email, "@")
	if !found || local == "" || strings.Contains(domain, "@") ||
		!strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", false
	}
	return email, true
}

// bareNumber is s without the space around it and the separators in it.
func bareNumber(s string) string { return phoneSeparators.Replace(strings.TrimSpace(s)) }

// NormalizePhone returns s in E.164: spaces, "-", ".", "(" and ")" are removed and a
// leading "00" becomes "+". A number without a country code ("912345678") is not
// accepted here: Country.NormalizePhone takes one for a studio whose country is known.
func NormalizePhone(s string) (phone string, ok bool) {
	phone = bareNumber(s)
	if rest, found := strings.CutPrefix(phone, "00"); found {
		phone = "+" + rest
	}
	if !phoneE164.MatchString(phone) {
		return "", false
	}
	return phone, true
}

// NormalizeInstagram returns the handle in s without its leading "@" (only one is
// dropped), lowercased: "@Ana.Tattoo" is "ana.tattoo". A handle is 1 to 30 letters,
// digits, dots and underscores.
func NormalizeInstagram(s string) (handle string, ok bool) {
	handle = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "@"))
	if !instagramHandle.MatchString(handle) {
		return "", false
	}
	return handle, true
}
