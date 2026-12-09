package httpx

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
)

// errorBody is the wire shape of every error: clients switch on code.
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// errorHandler renders every error as {"code","message"}. Echo HTTP errors keep
// their status; anything else is a 500 with a fixed message so internals never leak.
func errorHandler(c *echo.Context, err error) {
	if resp, uErr := echo.UnwrapResponse(c.Response()); uErr == nil && resp.Committed {
		return
	}

	status := http.StatusInternalServerError
	body := errorBody{Code: "internal", Message: "internal server error"}

	var sc echo.HTTPStatusCoder
	if errors.As(err, &sc) && sc.StatusCode() != 0 && sc.StatusCode() != http.StatusInternalServerError {
		status = sc.StatusCode()
		message := http.StatusText(status)
		var he *echo.HTTPError
		if errors.As(err, &he) && he.Message != "" {
			message = he.Message
		}
		body = errorBody{Code: codeFor(status), Message: message}
	} else {
		slog.Error("unhandled error", "err", err, "method", c.Request().Method, "path", c.Request().URL.Path)
	}

	if c.Request().Method == http.MethodHead {
		_ = c.NoContent(status)
		return
	}
	if err := c.JSON(status, body); err != nil {
		slog.Error("write error response", "err", err)
	}
}

// codeFor turns a status into a snake_case code: 404 becomes "not_found".
func codeFor(status int) string {
	text := http.StatusText(status)
	if text == "" {
		return "error"
	}
	return strings.ReplaceAll(strings.ToLower(text), " ", "_")
}
