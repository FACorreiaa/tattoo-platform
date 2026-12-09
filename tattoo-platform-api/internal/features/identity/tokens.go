// Package identity is passwordless sign-in: magic links, sessions, the middleware that
// turns a session into the request principal, and /me.
package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// tokenBytes is the entropy of magic-link and session tokens.
const tokenBytes = 32

// NewToken returns a fresh random token and its hash. The raw token goes to the user
// (email link or cookie) and is never stored or logged; only the hash is stored.
func NewToken() (raw string, hash []byte) {
	b := make([]byte, tokenBytes)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error; it crashes instead.
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashToken(raw)
}

// HashToken is the stored form of a token: SHA-256 of the raw string. Lookups compare
// hashes in the database, so a raw token is never compared in Go.
func HashToken(raw string) []byte {
	h := sha256.Sum256([]byte(raw))
	return h[:]
}
