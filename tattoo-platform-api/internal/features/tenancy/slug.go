// Package tenancy holds studio (tenant) identity: slugs, public lookup and the
// request principal that authentication fills.
package tenancy

import (
	"errors"
	"regexp"
	"strings"
)

var (
	// ErrInvalidSlug means the slug does not match the allowed shape.
	ErrInvalidSlug = errors.New("tenancy: invalid slug")
	// ErrReservedSlug means the slug is well formed but shadows a route.
	ErrReservedSlug = errors.New("tenancy: reserved slug")
)

// slugPattern matches the CHECK constraint on tenants.slug.
var slugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,38}[a-z0-9])$`)

var reservedSlugs = map[string]struct{}{
	"app": {}, "api": {}, "admin": {}, "auth": {}, "static": {}, "assets": {},
	"dev": {}, "healthz": {}, "login": {}, "www": {}, "help": {}, "legal": {},
}

// NormalizeSlug trims and lowercases s, then checks the shape (ErrInvalidSlug) and the
// reserved list (ErrReservedSlug, only for an otherwise valid slug). Every new slug
// goes through it.
func NormalizeSlug(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if !slugPattern.MatchString(s) {
		return "", ErrInvalidSlug
	}
	if _, reserved := reservedSlugs[s]; reserved {
		return "", ErrReservedSlug
	}
	return s, nil
}
