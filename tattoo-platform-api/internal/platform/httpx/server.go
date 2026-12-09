// Package httpx builds the HTTP server and wires features into it.
package httpx

import (
	"context"
	"log/slog"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"tt-platform-api/internal/api"
)

// Deps are the server's dependencies. It grows per task (Tenancy, Identity,
// Clients, Mailer, Config).
type Deps struct{}

// handlers implements the generated strict server interface.
type handlers struct {
	deps Deps
}

var _ api.StrictServerInterface = (*handlers)(nil)

// GetHealth is the liveness probe.
func (h *handlers) GetHealth(_ context.Context, _ api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: api.HealthStatusOk}, nil
}

// NewServer returns an Echo instance with the strict handlers, request id,
// request logging, panic recovery and the JSON error handler registered.
func NewServer(deps Deps) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = errorHandler

	e.Use(middleware.RequestID())
	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		HandleError:   true,
		LogMethod:     true,
		LogURIPath:    true,
		LogStatus:     true,
		LogLatency:    true,
		LogRequestID:  true,
		LogRoutePath:  true,
		LogValuesFunc: logRequest,
	}))
	e.Use(middleware.Recover())

	api.RegisterHandlers(e, api.NewStrictHandler(&handlers{deps: deps}, nil))
	return e
}

func logRequest(_ *echo.Context, v middleware.RequestLoggerValues) error {
	attrs := []any{
		"request_id", v.RequestID,
		"method", v.Method,
		"path", v.URIPath,
		"route", v.RoutePath,
		"status", v.Status,
		"latency", v.Latency,
	}
	if v.Error != nil {
		attrs = append(attrs, "err", v.Error)
	}
	slog.Info("request", attrs...)
	return nil
}
