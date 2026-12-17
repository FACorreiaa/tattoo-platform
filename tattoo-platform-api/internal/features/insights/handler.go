package insights

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
)

// Handler serves the link operations of the console and the public GET /c/:token route.
// The access guard has already applied each operation's role rule and the stale-tab rule.
type Handler struct {
	svc    *Service
	secure bool
}

// NewHandler returns a Handler on svc. secure sets the Secure attribute of the tp_c cookie:
// true except in dev, which serves plain http.
func NewHandler(svc *Service, secure bool) *Handler { return &Handler{svc: svc, secure: secure} }

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errNotFound        = api.Error{Code: "client_not_found", Message: "no such client"}
)

// MintClientLink mints a personal link for a client, as staff.
func (h *Handler) MintClientLink(ctx context.Context, req api.MintClientLinkRequestObject) (api.MintClientLinkResponseObject, error) {
	p, ok := tenancy.PrincipalFrom(ctx)
	if !ok {
		return api.MintClientLink401JSONResponse(errUnauthenticated), nil
	}
	if p.TenantID == uuid.Nil {
		return api.MintClientLink403JSONResponse(errNoActiveStudio), nil
	}
	raw, err := h.svc.MintLink(ctx, p.Scope(), req.ClientId)
	switch {
	case err == nil:
		return api.MintClientLink201JSONResponse{Url: h.svc.URL(raw)}, nil
	case errors.Is(err, ErrClientNotFound):
		return api.MintClientLink404JSONResponse(errNotFound), nil
	default:
		return nil, err
	}
}

// RevokeClientLinks revokes every live link of a client, as staff.
func (h *Handler) RevokeClientLinks(ctx context.Context, req api.RevokeClientLinksRequestObject) (api.RevokeClientLinksResponseObject, error) {
	p, ok := tenancy.PrincipalFrom(ctx)
	if !ok {
		return api.RevokeClientLinks401JSONResponse(errUnauthenticated), nil
	}
	if p.TenantID == uuid.Nil {
		return api.RevokeClientLinks403JSONResponse(errNoActiveStudio), nil
	}
	err := h.svc.RevokeLinks(ctx, p.Scope(), req.ClientId)
	switch {
	case err == nil:
		return api.RevokeClientLinks204Response{}, nil
	case errors.Is(err, ErrClientNotFound):
		return api.RevokeClientLinks404JSONResponse(errNotFound), nil
	default:
		return nil, err
	}
}

// Follow is GET /c/:token. A live link sets the tp_c cookie and sends the visitor to the
// studio's page; an unknown, malformed or revoked one sends them to / with no cookie, the
// same answer for all three. It is a plain Echo route, not an OpenAPI operation: it answers
// with a cookie and a redirect, not JSON.
func (h *Handler) Follow(c *echo.Context) error {
	raw := c.Param("token")
	ctx := c.Request().Context()
	c.Response().Header().Set("Referrer-Policy", "same-origin")
	v, ok, err := h.svc.Resolve(ctx, raw)
	if err != nil {
		return err
	}
	if !ok {
		return c.Redirect(http.StatusSeeOther, "/")
	}
	slug, err := h.svc.studioSlug(ctx, v.StudioID)
	if err != nil {
		return err
	}
	c.SetCookie(visitorCookie(raw, h.secure))
	return c.Redirect(http.StatusSeeOther, "/"+url.PathEscape(slug))
}
