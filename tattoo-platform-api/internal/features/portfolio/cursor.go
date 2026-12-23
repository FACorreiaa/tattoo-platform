package portfolio

import (
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/platform/keyset"
)

// sortRecent is the one sort of the public list in slice 1: newest published_at first.
const sortRecent = "recent"

// cursor is a position in the public list (planning ruling 10). It is opaque to clients:
// base64url over text that starts with the sort, so a cursor of one sort is refused by
// another. Slice 1 writes and reads r.<micros>.<id> only; pinned, pin and offset are for
// the featured and popular sorts of slice 2.
type cursor struct {
	sort        string
	pinned      bool
	pin, offset int
	at          time.Time
	id          uuid.UUID
}

// encodeCursor is c as a client sees it. Only the recent sort is written for now.
func encodeCursor(c cursor) string {
	return keyset.Encode("r", c.at, c.id)
}

// decodeCursor reads a cursor of sort; empty is the first page. A cursor of another sort,
// one of the form before tags (<micros>.<id>) and any malformed text are ErrInvalidCursor.
func decodeCursor(s, sort string) (*cursor, error) {
	if s == "" {
		return nil, nil //nolint:nilnil // no cursor: the first page
	}
	at, id, ok := keyset.Decode(s, "r")
	if sort != sortRecent || !ok {
		return nil, ErrInvalidCursor
	}
	return &cursor{sort: sortRecent, at: at, id: id}, nil
}
