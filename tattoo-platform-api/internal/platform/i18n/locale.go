// Package i18n is the server-side localisation library: locale negotiation and
// localised email rendering. It is pure: no database, no HTTP.
package i18n

import (
	"strings"

	"golang.org/x/text/language"
)

// Locales are the supported locales. pt-PT is the base.
var Locales = []string{"pt-PT", "en", "es"}

// Default is the fallback locale.
const Default = "pt-PT"

// fromBase maps a language base subtag to a supported locale.
func fromBase(base string) (string, bool) {
	switch base {
	case "pt":
		return "pt-PT", true
	case "es":
		return "es", true
	case "en":
		return "en", true
	}
	return "", false
}

// fromTag maps a single language tag (any case, "pt-BR", "en_GB") to a supported locale.
func fromTag(s string) (string, bool) {
	tag, err := language.Parse(strings.TrimSpace(s))
	if err != nil {
		return "", false
	}
	base, _ := tag.Base()
	return fromBase(base.String())
}

// fromAcceptLanguage returns the first supported locale in q-value order.
// Tags with q=0 are refused; a malformed header counts as empty.
func fromAcceptLanguage(header string) (string, bool) {
	tags, q, err := language.ParseAcceptLanguage(header)
	if err != nil {
		return "", false
	}
	for i, tag := range tags {
		if q[i] <= 0 {
			continue
		}
		base, _ := tag.Base()
		if loc, ok := fromBase(base.String()); ok {
			return loc, true
		}
	}
	return "", false
}

// Negotiate picks a locale: explicit, then userLocale, then Accept-Language,
// then tenantDefault, then pt-PT. Each source counts only if it maps to a
// supported locale (any pt* is pt-PT, es* is es, en* is en; case-insensitive).
func Negotiate(explicit, userLocale, acceptLanguage, tenantDefault string) string {
	if loc, ok := fromTag(explicit); ok {
		return loc
	}
	if loc, ok := fromTag(userLocale); ok {
		return loc
	}
	if loc, ok := fromAcceptLanguage(acceptLanguage); ok {
		return loc
	}
	if loc, ok := fromTag(tenantDefault); ok {
		return loc
	}
	return Default
}
