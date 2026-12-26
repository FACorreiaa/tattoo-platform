package social

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/requestid"
)

// Handler serves the studio's Instagram; httpx delegates to it. The access guard has already
// applied each operation's role rule and the stale-tab rule, but not Callback's.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errOwnerOnly       = api.Error{Code: "owner_only", Message: "only the owner can do this"}
	errPostNotFound    = api.Error{Code: "post_not_found", Message: "post not found"}
	errInvalidCaption  = api.Error{Code: "invalid_caption", Message: "at most 2200 characters, 30 hashtags and 20 mentions"}
)

// conflicts are the answers to a studio or a post that cannot do what was asked.
var conflicts = map[error]api.Error{
	ErrOff:              {Code: "instagram_off", Message: "this studio has no Instagram to connect to"},
	ErrNotConnected:     {Code: "instagram_not_connected", Message: "connect an Instagram account first"},
	ErrNeedsReauth:      {Code: "instagram_needs_reauth", Message: "connect the Instagram account again"},
	ErrPostNotPublished: {Code: "post_not_published", Message: "publish the post on the studio's page first"},
	ErrAlreadySent:      {Code: "already_crossposted", Message: "this post was sent to Instagram already"},
}

func conflictOf(err error) (api.Error, bool) {
	for target, answer := range conflicts {
		if errors.Is(err, target) {
			return answer, true
		}
	}
	return api.Error{}, false
}

func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

func connectionToAPI(c Connection) api.InstagramConnection {
	return api.InstagramConnection{Status: api.InstagramConnectionStatus(c.Status), Username: c.Username}
}

func viewToAPI(v View) api.CrosspostView {
	out := api.CrosspostView{Connection: connectionToAPI(v.Connection)}
	if v.Shape != nil {
		out.Shape = &api.CrosspostShape{Width: v.Shape.Width, Height: v.Shape.Height}
	}
	if v.Problem != nil {
		out.Problem = &api.CrosspostProblem{Code: api.CrosspostProblemCode(v.Problem.Code), MediaId: v.Problem.MediaID}
	}
	if c := v.Crosspost; c != nil {
		out.Crosspost = &api.Crosspost{State: api.CrosspostState(c.State), Permalink: c.Permalink, RequestedAt: c.RequestedAt}
		if c.ErrorCode != nil {
			code := api.CrosspostErrorCode(*c.ErrorCode)
			out.Crosspost.ErrorCode = &code
		}
	}
	return out
}

// GetInstagramConnection returns the studio's connection, as it is stored.
func (h *Handler) GetInstagramConnection(ctx context.Context, _ api.GetInstagramConnectionRequestObject) (api.GetInstagramConnectionResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetInstagramConnection401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetInstagramConnection403JSONResponse(errNoActiveStudio), nil
	}
	c, err := h.svc.Get(ctx, p)
	if errors.Is(err, ErrOwnerOnly) {
		return api.GetInstagramConnection403JSONResponse(errOwnerOnly), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetInstagramConnection200JSONResponse(connectionToAPI(c)), nil
}

// ConnectInstagram starts a sign-in and says where it goes on.
func (h *Handler) ConnectInstagram(ctx context.Context, _ api.ConnectInstagramRequestObject) (api.ConnectInstagramResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ConnectInstagram401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ConnectInstagram403JSONResponse(errNoActiveStudio), nil
	}
	to, err := h.svc.Connect(ctx, p)
	if errors.Is(err, ErrOwnerOnly) {
		return api.ConnectInstagram403JSONResponse(errOwnerOnly), nil
	}
	if e, ok := conflictOf(err); ok {
		return api.ConnectInstagram409JSONResponse(e), nil
	}
	if err != nil {
		return nil, err
	}
	return api.ConnectInstagram200JSONResponse{Url: to}, nil
}

// DisconnectInstagram forgets the studio's access.
func (h *Handler) DisconnectInstagram(ctx context.Context, _ api.DisconnectInstagramRequestObject) (api.DisconnectInstagramResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.DisconnectInstagram401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.DisconnectInstagram403JSONResponse(errNoActiveStudio), nil
	}
	err := h.svc.Disconnect(ctx, p)
	if errors.Is(err, ErrOwnerOnly) {
		return api.DisconnectInstagram403JSONResponse(errOwnerOnly), nil
	}
	if err != nil {
		return nil, err
	}
	return api.DisconnectInstagram204Response{}, nil
}

// GetCrosspost says whether a post can be sent to Instagram, and what became of it.
func (h *Handler) GetCrosspost(ctx context.Context, req api.GetCrosspostRequestObject) (api.GetCrosspostResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetCrosspost401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetCrosspost403JSONResponse(errNoActiveStudio), nil
	}
	v, err := h.svc.GetCrosspost(ctx, p, req.PostId)
	switch {
	case errors.Is(err, ErrOwnerOnly):
		return api.GetCrosspost403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrPostNotFound):
		return api.GetCrosspost404JSONResponse(errPostNotFound), nil
	case err != nil:
		return nil, err
	}
	return api.GetCrosspost200JSONResponse(viewToAPI(v)), nil
}

// CreateCrosspost sends a post to Instagram in the background.
func (h *Handler) CreateCrosspost(ctx context.Context, req api.CreateCrosspostRequestObject) (api.CreateCrosspostResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CreateCrosspost401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CreateCrosspost403JSONResponse(errNoActiveStudio), nil
	}
	caption := ""
	if req.Body != nil {
		caption = req.Body.Caption
	}
	v, err := h.svc.CreateCrosspost(ctx, p, req.PostId, caption)
	var problem *Problem
	switch {
	case errors.Is(err, ErrOwnerOnly):
		return api.CreateCrosspost403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrPostNotFound):
		return api.CreateCrosspost404JSONResponse(errPostNotFound), nil
	case errors.Is(err, ErrInvalidCaption):
		return api.CreateCrosspost422JSONResponse(errInvalidCaption), nil
	case errors.As(err, &problem):
		return api.CreateCrosspost422JSONResponse{Code: problem.Code, Message: "Instagram would crop photo " + problem.MediaID.String() + " too much"}, nil
	}
	if e, ok := conflictOf(err); ok {
		return api.CreateCrosspost409JSONResponse(e), nil
	}
	if err != nil {
		return nil, err
	}
	return api.CreateCrosspost202JSONResponse(viewToAPI(v)), nil
}

// Callback is GET /oauth/instagram/callback, where Instagram sends the browser back with a code
// and the state it left with. It always answers 303 to the studio's page in the console, which
// says how it went: connected, denied, permission, or failed for anything else.
//
// It is a plain Echo route, so the access guard has not run: who is signed in, and where, comes
// from the session cookie, and the service checks their role. No X-Tp-Tenant can come with a
// redirect; the state, which is tied to that user in that studio, does its job.
//
// Its address holds the code and the state. The request log has the path alone, and this returns
// no error, so nothing here may log or answer with the query.
func (h *Handler) Callback(c *echo.Context) error {
	c.Response().Header().Set("Referrer-Policy", "no-referrer")
	c.Response().Header().Set("Cache-Control", "no-store")
	outcome := "failed"
	ctx := c.Request().Context()
	if p, _, hasStudio := principal(ctx); hasStudio {
		err := h.svc.Callback(ctx, p, c.QueryParam("code"), c.QueryParam("state"), c.QueryParam("error"))
		switch {
		case err == nil:
			outcome = "connected"
		case errors.Is(err, ErrDenied):
			outcome = "denied"
		case errors.Is(err, ErrNoPermission):
			outcome = "permission"
		default:
			slog.WarnContext(ctx, "instagram not connected", "request_id", requestid.From(ctx), "tenant_id", p.TenantID, "err", err)
		}
	}
	return c.Redirect(http.StatusSeeOther, h.svc.cfg.PublicBaseURL+"/app/studio?instagram="+outcome)
}
