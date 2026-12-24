package clientip_test

import (
	"context"
	"testing"

	"tt-platform-api/internal/platform/clientip"
)

func TestBucket(t *testing.T) {
	for _, tc := range []struct{ ip, want string }{
		{"203.0.113.9", "203.0.113.9"},
		{"::ffff:203.0.113.9", "203.0.113.9"},
		{"2001:db8:1:2:3:4:5:6", "2001:db8:1:2::/64"},
		{"2001:db8:1:2:ffff::1", "2001:db8:1:2::/64"},
		{"2001:db8:1:3::1", "2001:db8:1:3::/64"},
		{"", ""},
		{"not-an-ip", ""},
		{"203.0.113.9:443", ""},
	} {
		if got := clientip.Bucket(tc.ip); got != tc.want {
			t.Errorf("Bucket(%q) = %q, want %q", tc.ip, got, tc.want)
		}
	}
}

func TestContext(t *testing.T) {
	if got := clientip.From(context.Background()); got != "" {
		t.Fatalf("From(empty context) = %q, want empty", got)
	}
	ctx := clientip.With(context.Background(), "203.0.113.9")
	if got := clientip.From(ctx); got != "203.0.113.9" {
		t.Fatalf("From = %q, want 203.0.113.9", got)
	}
}

// A caller with no usable address still has a key, which all of them share.
func TestCaller(t *testing.T) {
	for _, tc := range []struct{ ip, want string }{
		{"2001:db8:1:2:3:4:5:6", "2001:db8:1:2::/64"},
		{"not-an-ip", "not-an-ip"},
		{"", ""},
	} {
		if got := clientip.Caller(clientip.With(context.Background(), tc.ip)); got != tc.want {
			t.Errorf("Caller(%q) = %q, want %q", tc.ip, got, tc.want)
		}
	}
}
