package styles

import "tt-platform-api/internal/platform/i18n"

// defaultKeys are the message keys of the default styles, in the order they are inserted.
var defaultKeys = []string{
	"styles.default.fineline",
	"styles.default.blackwork",
	"styles.default.realism",
	"styles.default.old_school",
	"styles.default.neo_traditional",
	"styles.default.japanese",
	"styles.default.greek_mythology",
	"styles.default.roman",
	"styles.default.freestyle",
	"styles.default.lettering",
}

// DefaultNames are the style names a studio starts with, in locale, or pt-PT for a locale
// the app does not have. Every catalogue has every key (TestMessageKeyParity in i18n), so
// a name is never empty in practice; an empty one is skipped rather than stored.
func DefaultNames(locale string) []string {
	out := make([]string, 0, len(defaultKeys))
	for _, k := range defaultKeys {
		if s, err := i18n.Message(locale, k); err == nil && s != "" {
			out = append(out, s)
		}
	}
	return out
}
