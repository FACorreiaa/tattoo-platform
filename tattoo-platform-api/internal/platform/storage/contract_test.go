package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

// runStoreContract is what every adapter must do. It runs against the disk store and
// against R2 pointed at a local stub.
func runStoreContract(t *testing.T, newStore func(t *testing.T) Store) {
	t.Helper()
	ctx := context.Background()

	t.Run("put then open and stat", func(t *testing.T) {
		st := newStore(t)
		body := []byte("not really a jpeg")
		if err := st.Put(ctx, "t1/m1/orig", bytes.NewReader(body), int64(len(body)), "image/jpeg"); err != nil {
			t.Fatalf("Put: %v", err)
		}
		rc, o, err := st.Open(ctx, "t1/m1/orig")
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		got, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil || !bytes.Equal(got, body) {
			t.Fatalf("Open bytes = %q, %v; want %q", got, err, body)
		}
		if o.Size != int64(len(body)) || o.ContentType != "image/jpeg" {
			t.Fatalf("Open object = %+v", o)
		}
		s, err := st.Stat(ctx, "t1/m1/orig")
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if s.Size != o.Size || s.ContentType != o.ContentType {
			t.Fatalf("Stat = %+v, Open = %+v", s, o)
		}
	})

	t.Run("missing key", func(t *testing.T) {
		st := newStore(t)
		if _, _, err := st.Open(ctx, "nope/x"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Open missing = %v, want ErrNotFound", err)
		}
		if _, err := st.Stat(ctx, "nope/x"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Stat missing = %v, want ErrNotFound", err)
		}
		if err := st.Delete(ctx, "nope/x"); err != nil {
			t.Fatalf("Delete missing = %v, want nil", err)
		}
	})

	t.Run("delete removes every key", func(t *testing.T) {
		st := newStore(t)
		for _, k := range []string{"d/a", "d/b"} {
			if err := st.Put(ctx, k, bytes.NewReader([]byte("x")), 1, "image/png"); err != nil {
				t.Fatalf("Put %s: %v", k, err)
			}
		}
		if err := st.Delete(ctx, "d/a", "d/b"); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		for _, k := range []string{"d/a", "d/b"} {
			if _, err := st.Stat(ctx, k); !errors.Is(err, ErrNotFound) {
				t.Fatalf("Stat %s after Delete = %v, want ErrNotFound", k, err)
			}
		}
	})
}

func TestDiskContract(t *testing.T) {
	runStoreContract(t, func(t *testing.T) Store {
		d, err := newDisk(t.TempDir(), "http://localhost:5173")
		if err != nil {
			t.Fatal(err)
		}
		return d
	})
}

func TestR2Contract(t *testing.T) {
	runStoreContract(t, func(t *testing.T) Store {
		return newStubR2(t)
	})
}

func TestDiskRejectsEscapingKeys(t *testing.T) {
	d, err := newDisk(t.TempDir(), "http://x")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"", "../x", "a/../../x", "/abs", "a//b", "a/./b"} {
		if err := d.Put(context.Background(), k, bytes.NewReader(nil), 0, "x/y"); !errors.Is(err, ErrBadKey) {
			t.Errorf("Put(%q) = %v, want ErrBadKey", k, err)
		}
	}
}
