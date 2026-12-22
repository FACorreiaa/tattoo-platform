package portfolio

import (
	"encoding/base64"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCursorRoundTrip(t *testing.T) {
	want := cursor{sort: sortRecent, at: time.UnixMicro(1_765_000_000_123_456), id: uuid.New()}
	got, err := decodeCursor(encodeCursor(want), sortRecent)
	if err != nil || got == nil {
		t.Fatalf("decode: %v %v", got, err)
	}
	if got.sort != want.sort || !got.at.Equal(want.at) || got.id != want.id {
		t.Errorf("round trip: got %+v, want %+v", *got, want)
	}

	if got, err := decodeCursor("", sortRecent); got != nil || err != nil {
		t.Errorf("empty cursor: %v %v, want the first page", got, err)
	}
	// An r. cursor read as another sort.
	if _, err := decodeCursor(encodeCursor(want), "featured"); !errors.Is(err, ErrInvalidCursor) {
		t.Errorf("r. cursor as featured: %v, want ErrInvalidCursor", err)
	}
	// The form before this change: <micros>.<uuid>.
	old := base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(want.at.UnixMicro(), 10) + "." + want.id.String()))
	if _, err := decodeCursor(old, sortRecent); !errors.Is(err, ErrInvalidCursor) {
		t.Errorf("pre-change cursor: %v, want ErrInvalidCursor", err)
	}
	// Well formed, but a time no post can have (the first is out of Postgres's range too).
	for _, micros := range []string{"-1000000000000000000", "-1", "9000000000000000000"} {
		out := base64.RawURLEncoding.EncodeToString([]byte("r." + micros + "." + want.id.String()))
		if _, err := decodeCursor(out, sortRecent); !errors.Is(err, ErrInvalidCursor) {
			t.Errorf("micros %s: %v, want ErrInvalidCursor", micros, err)
		}
	}
	for _, bad := range []string{
		"garbage", "!!!", base64.RawURLEncoding.EncodeToString([]byte("r.x.y")),
		base64.RawURLEncoding.EncodeToString([]byte("r.1")), base64.RawURLEncoding.EncodeToString([]byte("f.p.1")),
		base64.RawURLEncoding.EncodeToString([]byte("r.1." + want.id.String() + ".extra")),
	} {
		if _, err := decodeCursor(bad, sortRecent); !errors.Is(err, ErrInvalidCursor) {
			t.Errorf("cursor %q: %v, want ErrInvalidCursor", bad, err)
		}
	}
}
