// Package keyset writes and reads the opaque cursors of lists ordered by a time and an id.
package keyset

import (
	"encoding/base64"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// maxSkew is how far ahead of this host's clock a cursor's time may be.
const maxSkew = 24 * time.Hour

// Encode is the position (at, id) in the list named prefix, which has no dot: base64url
// over prefix.<micros>.<id>.
func Encode(prefix string, at time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(prefix + "." + strconv.FormatInt(at.UnixMicro(), 10) + "." + id.String()))
}

// Decode reads a cursor of the list named prefix; ok is false for another list's and for
// any malformed text. The time is one the database stamped with now(): never before 1970
// and never ahead of the clock by more than the slack between hosts. Refusing the rest
// here also keeps out times Postgres cannot hold, which would fail the query (a 500).
func Decode(s, prefix string) (at time.Time, id uuid.UUID, ok bool) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	parts := strings.Split(string(raw), ".")
	if len(parts) != 3 || parts[0] != prefix {
		return time.Time{}, uuid.Nil, false
	}
	micros, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || micros < 0 || micros > time.Now().Add(maxSkew).UnixMicro() {
		return time.Time{}, uuid.Nil, false
	}
	id, err = uuid.Parse(parts[2])
	if err != nil {
		return time.Time{}, uuid.Nil, false
	}
	return time.UnixMicro(micros), id, true
}
