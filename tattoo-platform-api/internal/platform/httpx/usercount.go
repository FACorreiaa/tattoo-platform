package httpx

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
)

// userCount answers {"users": n}, how many people have an account, to a caller that sends
// secret as its bearer token. It is for the owner's board of apps, not for the web client, so
// it is not in the OpenAPI contract. It never says who the users are or which studios exist.
func userCount(secret string, count func(context.Context) (int64, error)) echo.HandlerFunc {
	want := sha256.Sum256([]byte(secret))
	return func(c *echo.Context) error {
		scheme, sent, _ := strings.Cut(c.Request().Header.Get("Authorization"), " ")
		// Hashed first, so the comparison takes the same time whatever the length sent.
		got := sha256.Sum256([]byte(sent))
		if !strings.EqualFold(scheme, "Bearer") || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			return c.JSON(http.StatusUnauthorized, errorBody{Code: "unauthenticated", Message: "the metrics secret is missing or wrong"})
		}
		n, err := count(c.Request().Context())
		if err != nil {
			return err
		}
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.JSON(http.StatusOK, map[string]int64{"users": n})
	}
}
