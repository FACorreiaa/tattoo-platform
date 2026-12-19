package styles

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
)

// Handler serves the style operations; httpx delegates to it. The access guard has already
// applied each operation's role rule and the stale-tab rule. The tenant comes from the
// principal, or on the public list from the slug, never from the request body.
type Handler struct {
	svc *Service
	ten *tenancy.Service
}

// NewHandler returns a Handler on svc; ten resolves the slug of the public list.
func NewHandler(svc *Service, ten *tenancy.Service) *Handler { return &Handler{svc: svc, ten: ten} }

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errOwnerOnly       = api.Error{Code: "owner_only", Message: "only the studio owner can do this"}
	errNoBody          = api.Error{Code: "invalid_request", Message: "a body is required"}
	errNotFound        = api.Error{Code: "style_not_found", Message: "no such style"}
	errBadName         = api.Error{Code: "invalid_style_name", Message: "a style name is 1 to 40 characters"}
	errNameTaken       = api.Error{Code: "style_name_taken", Message: "the studio has a style with this name"}
	errTooMany         = api.Error{Code: "too_many_styles", Message: "a studio has at most 40 active styles"}
	errBadPosition     = api.Error{Code: "invalid_style_position", Message: "position must be 0 or more"}
	errStudioNotFound  = api.Error{Code: "studio_not_found", Message: "studio not found"}
)

func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

func toAPI(s Style) api.Style {
	return api.Style{Id: s.ID, Name: s.Name, Position: s.Position, Archived: s.Archived}
}

// ListStyles lists the studio's styles, as staff.
func (h *Handler) ListStyles(ctx context.Context, req api.ListStylesRequestObject) (api.ListStylesResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListStyles401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListStyles403JSONResponse(errNoActiveStudio), nil
	}
	list, err := h.svc.List(ctx, p, req.Params.Archived != nil && *req.Params.Archived)
	if err != nil {
		return nil, err
	}
	out := api.ListStyles200JSONResponse{Items: make([]api.Style, 0, len(list))}
	for _, s := range list {
		out.Items = append(out.Items, toAPI(s))
	}
	return out, nil
}

// CreateStyle adds a style, as the owner.
func (h *Handler) CreateStyle(ctx context.Context, req api.CreateStyleRequestObject) (api.CreateStyleResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CreateStyle401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CreateStyle403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.CreateStyle400JSONResponse(errNoBody), nil
	}
	s, err := h.svc.Create(ctx, p, req.Body.Name)
	switch {
	case err == nil:
		return api.CreateStyle201JSONResponse(toAPI(s)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.CreateStyle403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrBadName):
		return api.CreateStyle422JSONResponse(errBadName), nil
	case errors.Is(err, ErrNameTaken):
		return api.CreateStyle422JSONResponse(errNameTaken), nil
	case errors.Is(err, ErrTooMany):
		return api.CreateStyle422JSONResponse(errTooMany), nil
	default:
		return nil, err
	}
}

// UpdateStyle renames or moves a style, as the owner.
func (h *Handler) UpdateStyle(ctx context.Context, req api.UpdateStyleRequestObject) (api.UpdateStyleResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdateStyle401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdateStyle403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.UpdateStyle400JSONResponse(errNoBody), nil
	}
	s, err := h.svc.Update(ctx, p, req.StyleId, req.Body.Name, req.Body.Position)
	switch {
	case err == nil:
		return api.UpdateStyle200JSONResponse(toAPI(s)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.UpdateStyle403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrNotFound):
		return api.UpdateStyle404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrBadName):
		return api.UpdateStyle422JSONResponse(errBadName), nil
	case errors.Is(err, ErrNameTaken):
		return api.UpdateStyle422JSONResponse(errNameTaken), nil
	case errors.Is(err, ErrBadPosition):
		return api.UpdateStyle422JSONResponse(errBadPosition), nil
	default:
		return nil, err
	}
}

// ArchiveStyle archives a style, as the owner.
func (h *Handler) ArchiveStyle(ctx context.Context, req api.ArchiveStyleRequestObject) (api.ArchiveStyleResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ArchiveStyle401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ArchiveStyle403JSONResponse(errNoActiveStudio), nil
	}
	s, err := h.svc.Archive(ctx, p, req.StyleId)
	switch {
	case err == nil:
		return api.ArchiveStyle200JSONResponse(toAPI(s)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.ArchiveStyle403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrNotFound):
		return api.ArchiveStyle404JSONResponse(errNotFound), nil
	default:
		return nil, err
	}
}

// RestoreStyle brings an archived style back.
func (h *Handler) RestoreStyle(ctx context.Context, req api.RestoreStyleRequestObject) (api.RestoreStyleResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.RestoreStyle401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.RestoreStyle403JSONResponse(errNoActiveStudio), nil
	}
	s, err := h.svc.Restore(ctx, p, req.StyleId)
	switch {
	case err == nil:
		return api.RestoreStyle200JSONResponse(toAPI(s)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.RestoreStyle403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrNotFound):
		return api.RestoreStyle404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrTooMany):
		return api.RestoreStyle422JSONResponse(errTooMany), nil
	default:
		return nil, err
	}
}

// ListPublicStyles lists a studio's active styles by slug, for the public intake form.
// The slug is trimmed and lowercased; an unknown one is simply not found.
func (h *Handler) ListPublicStyles(ctx context.Context, req api.ListPublicStylesRequestObject) (api.ListPublicStylesResponseObject, error) {
	st, err := h.ten.PublicStudio(ctx, strings.ToLower(strings.TrimSpace(req.Slug)))
	if errors.Is(err, tenancy.ErrStudioNotFound) {
		return api.ListPublicStyles404JSONResponse(errStudioNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListActive(ctx, st.ID)
	if err != nil {
		return nil, err
	}
	out := api.ListPublicStyles200JSONResponse{Items: make([]api.PublicStyle, 0, len(list))}
	for _, s := range list {
		out.Items = append(out.Items, api.PublicStyle{Id: s.ID, Name: s.Name})
	}
	return out, nil
}
