// Package token mints the random tokens that stand for a credential or a capability:
// magic links, sessions and unsubscribe links. The raw token goes to its holder (an email
// link or a cookie) and is never stored or logged; only its hash is stored, so a
// database leak yields no usable token.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// size is the entropy of a token, in bytes.
const size = 32

// New returns a fresh random token and its hash: 32 random bytes, base64url without
// padding (43 characters), and the SHA-256 of that string.
func New() (raw string, hash []byte) {
	b := make([]byte, size)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error; it crashes instead.
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, Hash(raw)
}

// Hash is the stored form of a token: SHA-256 of the raw string. Lookups compare hashes
// in the database, so a raw token is never compared in Go.
func Hash(raw string) []byte {
	h := sha256.Sum256([]byte(raw))
	return h[:]
}

// WellFormed reports whether raw could be a token New made: 32 bytes of unpadded
// base64url. A caller may answer "not found" for anything else without a lookup.
func WellFormed(raw string) bool {
	if len(raw) != base64.RawURLEncoding.EncodedLen(size) {
		return false
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	return err == nil && len(b) == size
}
