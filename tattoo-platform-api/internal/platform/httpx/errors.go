package httpx

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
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
	switch {
	case malformedForm(err):
		status = http.StatusBadRequest
		body = errorBody{Code: codeFor(status), Message: "the form body does not parse"}
	case errors.As(err, &sc) && sc.StatusCode() != 0 && sc.StatusCode() != http.StatusInternalServerError:
		status = sc.StatusCode()
		message := http.StatusText(status)
		var he *echo.HTTPError
		if errors.As(err, &he) && he.Message != "" {
			message = he.Message
		}
		body = errorBody{Code: codeFor(status), Message: message}
	default:
		slog.Error("unhandled error", "err", err, "request_id", c.Response().Header().Get(echo.HeaderXRequestID),
			"method", c.Request().Method, "path", redactPath(c.Path(), c.Request().URL.Path))
	}

	if c.Request().Method == http.MethodHead {
		_ = c.NoContent(status)
		return
	}
	if err := c.JSON(status, body); err != nil {
		slog.Error("write error response", "err", err)
	}
}

// codeFor turns a status into a snake_case code: 404 becomes "not_found". 400, which
// Echo returns when a body or parameter does not bind, is "invalid_request", and 413
// is "payload_too_large" (its current RFC 9110 name).
func codeFor(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "invalid_request"
	case http.StatusRequestEntityTooLarge:
		return "payload_too_large"
	}
	text := http.StatusText(status)
	if text == "" {
		return "error"
	}
	return strings.ReplaceAll(strings.ToLower(text), " ", "_")
}

// malformedForm reports the errors the generated binder returns for a form body that does
// not parse (the one-click unsubscribe POST): multipart with no boundary or not multipart
// at all, and a urlencoded body with a bad escape. They are the caller's, so a 400.
func malformedForm(err error) bool {
	var escape url.EscapeError
	return errors.Is(err, http.ErrMissingBoundary) || errors.Is(err, http.ErrNotMultipart) || errors.As(err, &escape)
}
