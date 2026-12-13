package identity

import (
	"context"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/token"
)

// CookieName is the session cookie.
const CookieName = "tp_session"

type sessionKey struct{}

// sessionHashFrom returns the hash of the session that authenticated the request.
func sessionHashFrom(ctx context.Context) ([]byte, bool) {
	h, ok := ctx.Value(sessionKey{}).([]byte)
	return h, ok
}

// Middleware resolves the session, if the request carries one, and puts the principal
// on the request context with tenancy.WithPrincipal. Every tenant-scoped handler
// downstream trusts that principal.
//
// The credential is an "Authorization: Bearer <token>" header or, failing that, the
// tp_session cookie. With no credential, or one that is unknown or expired, the request
// passes through with no principal; handlers that need one answer 401. A database
// error is returned, so the request fails rather than run unauthenticated by accident.
//
// When the session slides and the credential was the cookie, the cookie is re-issued
// with a fresh 30-day Max-Age, so the browser keeps it as long as the server does.
// Bearer clients hold the token themselves and get no cookie. secureCookie sets the
// re-issued cookie's Secure attribute, as for the handler.
func Middleware(svc *Service, secureCookie bool) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			raw, fromCookie := credential(c.Request())
			if raw == "" {
				return next(c)
			}
			ctx := c.Request().Context()
			hash := token.Hash(raw)
			p, ok, slid, err := svc.authenticate(ctx, hash)
			if err != nil {
				return err
			}
			if ok {
				ctx = context.WithValue(tenancy.WithPrincipal(ctx, p), sessionKey{}, hash)
				c.SetRequest(c.Request().WithContext(ctx))
				if slid && fromCookie {
					// Handlers that set the cookie themselves (logout) replace this header.
					c.Response().Header().Add("Set-Cookie", sessionCookie(raw, sessionMaxAge, secureCookie))
				}
			}
			return next(c)
		}
	}
}

// credential returns the raw session token from a Bearer header or the cookie, and
// whether it came from the cookie.
func credential(r *http.Request) (raw string, fromCookie bool) {
	if scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " "); found && strings.EqualFold(scheme, "Bearer") {
		return strings.TrimSpace(token), false
	}
	if c, err := r.Cookie(CookieName); err == nil {
		return c.Value, true
	}
	return "", false
}
