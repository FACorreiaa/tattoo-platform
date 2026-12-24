package insights

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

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
	errInvalidOrder    = api.Error{Code: "invalid_order", Message: "order must be most, least or fading"}
	errInvalidLimit    = api.Error{Code: "invalid_limit", Message: "limit must be between 1 and 100"}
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

// Follow is GET and HEAD /c/:token. A live link sets the tp_c cookie (never for someone signed in to
// the console) and sends the visitor to the studio's page, and records today's link_open when the visitor has granted insights consent
// (a GET by a browser, not a preview agent); an unknown, malformed or revoked one sends them to / with no cookie, the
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
	to := "/" + url.PathEscape(slug)
	// Staff trying a link they copied are not the client. They get no cookie either: once
	// signed out, their browser would pass for the client for as long as it lasts.
	if signedIn(ctx) {
		return c.Redirect(http.StatusSeeOther, to)
	}
	c.SetCookie(visitorCookie(raw, h.secure))
	// A HEAD, or a GET by a known messenger preview or mail scanner, is not a visit: the
	// cookie and the redirect still happen, but no link_open is recorded.
	if c.Request().Method == http.MethodGet && !previewAgent(c.Request().UserAgent()) {
		if err := h.svc.RecordLinkOpen(ctx, v); err != nil {
			logDropped(ctx, "link_open", err)
		}
	}
	return c.Redirect(http.StatusSeeOther, to)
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

// RecordSignal is a beacon: it always answers 204. A failure is logged, not reported. A
// signed-in caller's is dropped: what the people who run a studio open is no visitor's interest.
func (h *Handler) RecordSignal(ctx context.Context, req api.RecordSignalRequestObject) (api.RecordSignalResponseObject, error) {
	// A style_view names a style, a post_view a post and a visit nothing; any other kind,
	// or one without its subject, is dropped.
	b := req.Body
	if b == nil || signedIn(ctx) {
		return api.RecordSignal204Response{}, nil
	}
	bucket := clientip.Bucket(clientip.From(ctx))
	if bucket == "" {
		bucket = clientip.From(ctx)
	}
	var err error
	switch {
	case b.Kind == kindStyleView && b.StyleId != nil:
		err = h.svc.RecordStyleView(ctx, req.Slug, cookieValue(req.Params.TpC), bucket, *b.StyleId)
	case b.Kind == kindPostView && b.PostId != nil:
		err = h.svc.RecordPostView(ctx, req.Slug, cookieValue(req.Params.TpC), bucket, *b.PostId)
	case b.Kind == visitStudioPage || b.Kind == visitIntakeOpen || b.Kind == visitBookingOpen:
		err = h.svc.RecordVisit(ctx, req.Slug, bucket, b.Kind)
	}
	if err != nil {
		logDropped(ctx, b.Kind, err)
	}
	return api.RecordSignal204Response{}, nil
}

// GetInsightsOverview is the studio's engagement by month and its top styles and posts, as staff.
func (h *Handler) GetInsightsOverview(ctx context.Context, _ api.GetInsightsOverviewRequestObject) (api.GetInsightsOverviewResponseObject, error) {
	p, ok := tenancy.PrincipalFrom(ctx)
	if !ok {
		return api.GetInsightsOverview401JSONResponse(errUnauthenticated), nil
	}
	if p.TenantID == uuid.Nil {
		return api.GetInsightsOverview403JSONResponse(errNoActiveStudio), nil
	}
	o, err := h.svc.Overview(ctx, p.Scope())
	if err != nil {
		return nil, err
	}
	out := api.GetInsightsOverview200JSONResponse{
		ComputedAt: o.ComputedAt,
		Months:     make([]api.InsightsMonth, 0, len(o.Months)),
		TopStyles:  make([]api.TopStyle, 0, len(o.TopStyles)),
		TopPosts:   make([]api.TopPost, 0, len(o.TopPosts)),
	}
	for _, p := range o.TopPosts {
		out.TopPosts = append(out.TopPosts, api.TopPost{
			PostId: p.PostID, Title: p.Title, Clients: p.Clients,
			AttributedViews: p.AttributedViews, AnonymousViews: p.AnonymousViews,
		})
	}
	for _, m := range o.Months {
		out.Months = append(out.Months, api.InsightsMonth{Month: m.Month, New: m.New, Active: m.Active, Fading: m.Fading, Lost: m.Lost})
	}
	for _, s := range o.TopStyles {
		out.TopStyles = append(out.TopStyles, api.TopStyle{
			StyleId: s.StyleID, Name: s.Name, Clients: s.Clients,
			AttributedViews: s.AttributedViews, AnonymousViews: s.AnonymousViews,
		})
	}
	return out, nil
}

// GetInsightsRequests is what became of the studio's tattoo requests, as staff.
func (h *Handler) GetInsightsRequests(ctx context.Context, _ api.GetInsightsRequestsRequestObject) (api.GetInsightsRequestsResponseObject, error) {
	p, ok := tenancy.PrincipalFrom(ctx)
	if !ok {
		return api.GetInsightsRequests401JSONResponse(errUnauthenticated), nil
	}
	if p.TenantID == uuid.Nil {
		return api.GetInsightsRequests403JSONResponse(errNoActiveStudio), nil
	}
	r, err := h.svc.Requests(ctx, p.Scope())
	if err != nil {
		return nil, err
	}
	out := api.GetInsightsRequests200JSONResponse{
		Months:  make([]api.RequestMonth, 0, len(r.Months)),
		Sources: make([]api.RequestSource, 0, len(r.Sources)),
		Styles:  make([]api.RequestStyle, 0, len(r.Styles)),
		Zones:   make([]api.RequestZone, 0, len(r.Zones)),
		Replies: r.Replies,
		Waiting: r.Waiting,
	}
	if r.Replies > 0 {
		minutes := int(r.MedianReply.Round(time.Minute) / time.Minute)
		out.MedianReplyMinutes = &minutes
	}
	for _, m := range r.Months {
		out.Months = append(out.Months, api.RequestMonth{Month: m.Month, Received: m.Received, Answered: m.Answered, Booked: m.Booked})
	}
	for _, g := range r.Sources {
		row := api.RequestSource{Received: g.Received, Answered: g.Answered, Booked: g.Booked}
		if g.Key != "" {
			source := api.ClientSource(g.Key)
			row.Source = &source
		}
		out.Sources = append(out.Sources, row)
	}
	for _, st := range r.Styles {
		row := api.RequestStyle{StyleId: st.StyleID, Received: st.Received, Answered: st.Answered, Booked: st.Booked}
		if st.StyleID != nil {
			row.Name = &st.Name
		}
		out.Styles = append(out.Styles, row)
	}
	for _, g := range r.Zones {
		out.Zones = append(out.Zones, api.RequestZone{Zone: api.Zone(g.Key), Received: g.Received, Answered: g.Answered, Booked: g.Booked})
	}
	return out, nil
}

// ListEngagement lists clients by engagement, as staff.
func (h *Handler) ListEngagement(ctx context.Context, req api.ListEngagementRequestObject) (api.ListEngagementResponseObject, error) {
	p, ok := tenancy.PrincipalFrom(ctx)
	if !ok {
		return api.ListEngagement401JSONResponse(errUnauthenticated), nil
	}
	if p.TenantID == uuid.Nil {
		return api.ListEngagement403JSONResponse(errNoActiveStudio), nil
	}
	limit := 0
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
		if limit == 0 { // an explicit 0 is out of range, not "default"
			return api.ListEngagement422JSONResponse(errInvalidLimit), nil
		}
	}
	rows, err := h.svc.ListEngagement(ctx, p.Scope(), req.Params.Order, limit)
	switch {
	case errors.Is(err, ErrBadOrder):
		return api.ListEngagement422JSONResponse(errInvalidOrder), nil
	case errors.Is(err, ErrBadLimit):
		return api.ListEngagement422JSONResponse(errInvalidLimit), nil
	case err != nil:
		return nil, err
	}
	out := api.ListEngagement200JSONResponse{Items: make([]api.EngagementItem, 0, len(rows))}
	for _, r := range rows {
		out.Items = append(out.Items, api.EngagementItem{
			ClientId: r.ClientID, Name: r.Name, Score: r.Score, Status: api.EngagementStatus(r.Status),
			LastAt: r.LastAt, Tier: r.Tier,
		})
	}
	return out, nil
}

// GetClientInsights is what one client has done, as staff.
func (h *Handler) GetClientInsights(ctx context.Context, req api.GetClientInsightsRequestObject) (api.GetClientInsightsResponseObject, error) {
	p, ok := tenancy.PrincipalFrom(ctx)
	if !ok {
		return api.GetClientInsights401JSONResponse(errUnauthenticated), nil
	}
	if p.TenantID == uuid.Nil {
		return api.GetClientInsights403JSONResponse(errNoActiveStudio), nil
	}
	ci, err := h.svc.ClientInsights(ctx, p.Scope(), req.ClientId)
	switch {
	case errors.Is(err, ErrClientNotFound):
		return api.GetClientInsights404JSONResponse(errNotFound), nil
	case err != nil:
		return nil, err
	}
	out := api.GetClientInsights200JSONResponse{
		Score: ci.Score, Status: api.EngagementStatus(ci.Status), LastAt: ci.LastAt,
		Consent: api.ClientInsightsConsent(ci.Consent),
		Styles:  make([]api.ClientStyleViews, 0, len(ci.Styles)),
		Recent:  make([]api.ClientSignal, 0, len(ci.Recent)),
	}
	for _, s := range ci.Styles {
		out.Styles = append(out.Styles, api.ClientStyleViews{StyleId: s.StyleID, Name: s.Name, Views: s.Views})
	}
	for _, r := range ci.Recent {
		out.Recent = append(out.Recent, api.ClientSignal{Kind: r.Kind, StyleName: r.StyleName, Day: openapi_types.Date{Time: r.Day}})
	}
	return out, nil
}
