package contact

import (
	"regexp"
	"strings"
)

// nameLike is a word of letters, with their marks, apostrophes and hyphens, and at most a
// final full stop ("J."). With no dot inside, no digit and no "@", ":" or "/", a mail or
// chat client finds nothing in it to link.
var nameLike = regexp.MustCompile(`^\p{L}[\p{L}\p{M}'’-]*\.?$`)

// FirstName is the first word of full when it looks like a name, else "". An anonymous
// visitor types their name, and it goes into the owners' mail and the studio's messages.
func FirstName(full string) string {
	if words := strings.Fields(full); len(words) > 0 && nameLike.MatchString(words[0]) {
		return words[0]
	}
	return ""
}
