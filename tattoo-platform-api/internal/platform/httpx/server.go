// Package httpx builds the HTTP server and wires features into it.
package httpx

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/clients"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/requestid"
)

// Deps are the server's dependencies. It grows per task.
type Deps struct {
	// Env is ENV. Anything but "dev" makes the session cookie Secure; only "dev"
	// registers the dev-only routes.
	Env      string
	Tenancy  *tenancy.Service
	Identity *identity.Service
	// Clients serves GET /clients. Nil only in tests that do not reach it.
	Clients *clients.Handler
	// Outbox is the dev mailer, read by GET /dev/outbox/latest. Nil outside dev.
	Outbox *mailer.Outbox
}

// handlers implements the generated strict server interface. Feature operations
// are delegated to the feature's handler.
type handlers struct {
	tenancy  *tenancy.Handler
	identity *identity.Handler
	clients  *clients.Handler
}

var _ api.StrictServerInterface = (*handlers)(nil)

// GetHealth is the liveness probe.
func (h *handlers) GetHealth(_ context.Context, _ api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: api.HealthStatusOk}, nil
}

// GetPublicStudio is the public studio lookup.
func (h *handlers) GetPublicStudio(ctx context.Context, req api.GetPublicStudioRequestObject) (api.GetPublicStudioResponseObject, error) {
	return h.tenancy.GetPublicStudio(ctx, req)
}

// RequestMagicLink emails a sign-in link.
func (h *handlers) RequestMagicLink(ctx context.Context, req api.RequestMagicLinkRequestObject) (api.RequestMagicLinkResponseObject, error) {
	return h.identity.RequestMagicLink(ctx, req)
}

// VerifyMagicLink exchanges a link for a session.
func (h *handlers) VerifyMagicLink(ctx context.Context, req api.VerifyMagicLinkRequestObject) (api.VerifyMagicLinkResponseObject, error) {
	return h.identity.VerifyMagicLink(ctx, req)
}

// Logout ends the session.
func (h *handlers) Logout(ctx context.Context, req api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	return h.identity.Logout(ctx, req)
}

// GetMe is the signed-in user.
func (h *handlers) GetMe(ctx context.Context, req api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	return h.identity.GetMe(ctx, req)
}

// SetActiveTenant switches the active studio.
func (h *handlers) SetActiveTenant(ctx context.Context, req api.SetActiveTenantRequestObject) (api.SetActiveTenantResponseObject, error) {
	return h.identity.SetActiveTenant(ctx, req)
}

// ListClients lists the active studio's clients.
func (h *handlers) ListClients(ctx context.Context, req api.ListClientsRequestObject) (api.ListClientsResponseObject, error) {
	return h.clients.ListClients(ctx, req)
}

// maxBodyBytes is the global request body limit.
const maxBodyBytes = 64 << 10

// RequestIDFrom returns the request id on ctx, or "". Feature packages cannot import
// httpx (it imports them), so they call requestid.From, which this wraps.
func RequestIDFrom(ctx context.Context) string { return requestid.From(ctx) }

// NewServer returns an Echo instance with the strict handlers, request id (also on the
// request context), request logging, panic recovery, session resolution and the JSON
// error handler registered.
func NewServer(deps Deps) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = errorHandler

	e.Use(middleware.RequestIDWithConfig(middleware.RequestIDConfig{
		RequestIDHandler: func(c *echo.Context, id string) {
			c.SetRequest(c.Request().WithContext(requestid.With(c.Request().Context(), id)))
		},
	}))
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
	// Every JSON body is small; this caps what an unauthenticated caller can make the
	// server read. Over the limit is 413 payload_too_large. Upload routes, when they
	// come, need their own limit.
	e.Use(middleware.BodyLimit(maxBodyBytes))
	if deps.Identity != nil {
		e.Use(identity.Middleware(deps.Identity, deps.Env != "dev"))
	}

	h := &handlers{
		tenancy:  tenancy.NewHandler(deps.Tenancy),
		identity: identity.NewHandler(deps.Identity, deps.Env != "dev"),
		clients:  deps.Clients,
	}
	api.RegisterHandlers(e, api.NewStrictHandler(h, nil))

	// Dev only, and deliberately not in the OpenAPI contract.
	if deps.Env == "dev" && deps.Outbox != nil {
		e.GET("/dev/outbox/latest", devOutboxLatest(deps.Outbox))
	}
	return e
}

// devOutboxLatest returns the subject and text of the latest message to ?email=, so a
// developer or an e2e test can follow a sign-in link without a real inbox.
func devOutboxLatest(o *mailer.Outbox) echo.HandlerFunc {
	return func(c *echo.Context) error {
		m, ok := o.Latest(strings.ToLower(strings.TrimSpace(c.QueryParam("email"))))
		if !ok {
			return echo.ErrNotFound
		}
		return c.JSON(http.StatusOK, map[string]string{"subject": m.Subject, "text": m.Text})
	}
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
