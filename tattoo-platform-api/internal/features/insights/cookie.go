package insights

import "net/http"

// CookieName is the cookie that carries a visitor's personal link token.
const CookieName = "tp_c"

// cookieMaxAge is 180 days, in seconds.
const cookieMaxAge = 180 * 24 * 60 * 60

// visitorCookie is the tp_c cookie for the raw link token. Secure is a flag because dev
// serves plain http on localhost; the server sets it from ENV.
func visitorCookie(raw string, secure bool) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // G124: Secure comes from config, off only for local http in dev.
		Name:     CookieName,
		Value:    raw,
		Path:     "/",
		MaxAge:   cookieMaxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
}
