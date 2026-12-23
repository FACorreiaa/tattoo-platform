package keyset

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRoundTrip(t *testing.T) {
	at, id := time.UnixMicro(1_765_000_000_123_456), uuid.New()
	gotAt, gotID, ok := Decode(Encode("i", at, id), "i")
	if !ok || !gotAt.Equal(at) || gotID != id {
		t.Errorf("got %s %s %t", gotAt, gotID, ok)
	}
	if _, _, ok := Decode(Encode("r", at, id), "i"); ok {
		t.Error("another list's cursor was read")
	}
	for _, bad := range []time.Time{time.UnixMicro(-1), time.Now().Add(48 * time.Hour)} {
		if _, _, ok := Decode(Encode("i", bad, id), "i"); ok {
			t.Errorf("a cursor at %s was read", bad)
		}
	}
}
