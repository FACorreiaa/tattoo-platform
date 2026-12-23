package httpx

import (
	"strings"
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
		// Or with something stuck to it, as in a text that ends in a full stop.
		{"", "/x/" + raw + ".", "/x/[redacted]"},
		{"", "/x/" + raw + "x/more", "/x/[redacted]/more"},
		{"", "/x/x" + raw, "/x/[redacted]"},
		{"", "/x/(" + raw + "),%20", "/x/[redacted]"},
		{"", "/x/" + raw[:42], "/x/[redacted]"},
		// The longest slug, an id and a long file name are none.
		{"", "/" + strings.Repeat("a", 40) + "/p/7c9e6679-7425-40de-944b-e07fc1f90ae7", "/" + strings.Repeat("a", 40) + "/p/7c9e6679-7425-40de-944b-e07fc1f90ae7"},
		{"", "/assets/app.agenda.$appointmentId-BvX3k9_Q.a-very-long-chunk-name.js", "/assets/app.agenda.$appointmentId-BvX3k9_Q.a-very-long-chunk-name.js"},
	} {
		if got := redactPath(tc.route, tc.path); got != tc.want {
			t.Errorf("redactPath(%q, %q) = %q, want %q", tc.route, tc.path, got, tc.want)
		}
	}
}
