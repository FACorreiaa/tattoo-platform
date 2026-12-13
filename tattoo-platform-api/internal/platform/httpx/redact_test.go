package httpx

import "testing"

func TestRedactPath(t *testing.T) {
	for _, tc := range []struct{ route, path, want string }{
		{"/public/unsubscribe/:token", "/public/unsubscribe/abc", "/public/unsubscribe/[redacted]"},
		{"/a/:token/b/:token", "/a/x/b/y", "/a/[redacted]/b/[redacted]"},
		// Segments that do not line up: the whole path goes.
		{"/public/unsubscribe/:token", "/public/unsubscribe/abc/def", "[redacted]"},
		// Other parameters are not secrets.
		{"/clients/:clientId/consents", "/clients/123/consents", "/clients/123/consents"},
		{"/healthz", "/healthz", "/healthz"},
		{"", "/no/route", "/no/route"},
	} {
		if got := redactPath(tc.route, tc.path); got != tc.want {
			t.Errorf("redactPath(%q, %q) = %q, want %q", tc.route, tc.path, got, tc.want)
		}
	}
}
