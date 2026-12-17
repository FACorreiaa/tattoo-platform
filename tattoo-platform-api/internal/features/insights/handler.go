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
	"tt-platform-api/internal/platform/clientip"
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

// Follow is GET and HEAD /c/:token. A live link sets the tp_c cookie and sends the visitor to the
// studio's page, and records today's link_open when the visitor has granted insights consent
// (a GET only); an unknown, malformed or revoked one sends them to / with no cookie, the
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
	// A HEAD is a link preview or a scanner, not a visit.
	if c.Request().Method == http.MethodGet {
		if err := h.svc.RecordLinkOpen(ctx, v); err != nil {
			logDropped(ctx, "link_open", err)
		}
	}
	return c.Redirect(http.StatusSeeOther, "/"+url.PathEscape(slug))
}

var (
	errStudioNotFound = api.Error{Code: "studio_not_found", Message: "no such studio"}
	errVisitorUnknown = api.Error{Code: "visitor_unknown", Message: "this link is not known here"}
)

func cookieValue(p *api.VisitorCookie) string {
	if p == nil {
		return ""
	}
	return *p
}

// GetVisitor says whom the cookie stands for at the studio, and their insights consent.
func (h *Handler) GetVisitor(ctx context.Context, req api.GetVisitorRequestObject) (api.GetVisitorResponseObject, error) {
	st, err := h.svc.StateFor(ctx, req.Slug, cookieValue(req.Params.TpC))
	if errors.Is(err, ErrStudioNotFound) {
		return api.GetVisitor404JSONResponse(errStudioNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	out := api.GetVisitor200JSONResponse{Known: st.Known, Consent: api.VisitorConsent(st.Consent)}
	if st.FirstName != "" {
		out.FirstName = &st.FirstName
	}
	return out, nil
}

// SetInsightsConsent records the visitor's grant or withdrawal.
func (h *Handler) SetInsightsConsent(ctx context.Context, req api.SetInsightsConsentRequestObject) (api.SetInsightsConsentResponseObject, error) {
	if req.Body == nil {
		return nil, errors.New("insights: no body")
	}
	err := h.svc.SetConsent(ctx, req.Slug, cookieValue(req.Params.TpC), req.Body.Granted)
	switch {
	case err == nil:
		return api.SetInsightsConsent204Response{}, nil
	case errors.Is(err, ErrStudioNotFound):
		return api.SetInsightsConsent404JSONResponse(errStudioNotFound), nil
	case errors.Is(err, ErrVisitorUnknown):
		return api.SetInsightsConsent404JSONResponse(errVisitorUnknown), nil
	default:
		return nil, err
	}
}

// RecordSignal is a beacon: it always answers 204. A failure is logged, not reported.
func (h *Handler) RecordSignal(ctx context.Context, req api.RecordSignalRequestObject) (api.RecordSignalResponseObject, error) {
	// Slice 1 knows style_view only; anything else, or a style_view with no style, is dropped.
	if b := req.Body; b != nil && b.Kind == kindStyleView && b.StyleId != nil {
		bucket := clientip.Bucket(clientip.From(ctx))
		if bucket == "" {
			bucket = clientip.From(ctx)
		}
		if err := h.svc.RecordStyleView(ctx, req.Slug, cookieValue(req.Params.TpC), bucket, *b.StyleId); err != nil {
			logDropped(ctx, kindStyleView, err)
		}
	}
	return api.RecordSignal204Response{}, nil
}
