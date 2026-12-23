package httpx

import (
	"testing"

	"tt-platform-api/internal/platform/token"
)

func TestRedactPath(t *testing.T) {
	raw, _ := token.New()
	for _, tc := range []struct{ route, path, want string }{
		{"/public/unsubscribe/:token", "/public/unsubscribe/abc", "/public/unsubscribe/[redacted]"},
		{"/a/:token/b/:token", "/a/x/b/y", "/a/[redacted]/b/[redacted]"},
		// Segments that do not line up: the whole path goes.
		{"/public/unsubscribe/:token", "/public/unsubscribe/abc/def", "[redacted]"},
		// Other parameters are not secrets.
		{"/clients/:clientId/consents", "/clients/123/consents", "/clients/123/consents"},
		{"/healthz", "/healthz", "/healthz"},
		{"", "/no/route", "/no/route"},
		// A path no route has can still hold a token: a link with a slash too many.
		{"", "/public/studios/a/bookings/" + raw + "/", "/public/studios/a/bookings/[redacted]/"},
	} {
		if got := redactPath(tc.route, tc.path); got != tc.want {
			t.Errorf("redactPath(%q, %q) = %q, want %q", tc.route, tc.path, got, tc.want)
		}
	}
}
