package token_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"testing"

	"tt-platform-api/internal/platform/token"
)

func TestNew(t *testing.T) {
	raw, hash := token.New()
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(b) != 32 {
		t.Fatalf("raw %q: %d bytes, err %v; want 32 bytes of base64url", raw, len(b), err)
	}
	want := sha256.Sum256([]byte(raw))
	if !bytes.Equal(hash, want[:]) || !bytes.Equal(token.Hash(raw), want[:]) {
		t.Fatal("hash is not SHA-256 of the raw token")
	}
	if other, _ := token.New(); other == raw {
		t.Fatal("two tokens are equal")
	}
}

func TestWellFormed(t *testing.T) {
	raw, _ := token.New()
	if !token.WellFormed(raw) {
		t.Fatalf("WellFormed(%q) = false for a fresh token", raw)
	}
	for _, bad := range []string{"", "abc", raw + "A", raw[:42], raw[:42] + "!", raw + "=="} {
		if token.WellFormed(bad) {
			t.Errorf("WellFormed(%q) = true, want false", bad)
		}
	}
}
