package storage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNewPicksAdapter(t *testing.T) {
	full := Settings{Endpoint: "a.r2.cloudflarestorage.com", Bucket: "b", AccessKeyID: "k", SecretAccessKey: "s"}
	dir := t.TempDir()
	cases := []struct {
		name     string
		s        Settings
		env      string
		wantKind string
		wantErr  string
	}{
		{"dev is disk", Settings{Dir: dir}, "dev", "disk", ""},
		{"dev ignores R2", Settings{Dir: dir, Bucket: "b"}, "dev", "disk", ""},
		{"prod with all four is r2", full, "prod", "r2", ""},
		{"prod with none is disabled", Settings{}, "prod", "disabled", ""},
		{"staging with none is disabled", Settings{}, "staging", "disabled", ""},
		{"prod with only a bucket fails", Settings{Bucket: "b"}, "prod", "", "R2_ENDPOINT, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st, kind, err := New(c.s, c.env, "http://localhost:5173")
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want it to name %q", err, c.wantErr)
				}
				return
			}
			if err != nil || kind != c.wantKind || st == nil {
				t.Fatalf("New = %v, %q, %v; want kind %q", st, kind, err, c.wantKind)
			}
		})
	}
}

func TestDevHandlerOnlyForDisk(t *testing.T) {
	d, _, err := New(Settings{Dir: t.TempDir()}, "dev", "http://x")
	if err != nil {
		t.Fatal(err)
	}
	if DevHandler(d) == nil {
		t.Error("disk store has no dev handler")
	}
	if DevHandler(Disabled{}) != nil {
		t.Error("disabled store has a dev handler")
	}
}

func TestDisabledStore(t *testing.T) {
	ctx := context.Background()
	var st Store = Disabled{}
	checks := map[string]error{}
	_, checks["PresignPut"] = st.PresignPut(ctx, "k", "image/png", 1, time.Minute)
	checks["Put"] = st.Put(ctx, "k", strings.NewReader("x"), 1, "image/png")
	_, _, checks["Open"] = st.Open(ctx, "k")
	_, checks["Stat"] = st.Stat(ctx, "k")
	checks["Delete"] = st.Delete(ctx, "k")
	for name, err := range checks {
		if !errors.Is(err, ErrUnavailable) {
			t.Errorf("%s = %v, want ErrUnavailable", name, err)
		}
	}
}
