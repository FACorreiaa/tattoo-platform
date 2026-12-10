package tenancy

import (
	"context"
	"errors"
	"strings"

	"tt-platform-api/internal/api"
)

// Handler serves the public studio endpoint. httpx delegates to it.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// GetPublicStudio looks a studio up by path slug. The slug is only trimmed and
// lowercased; invalid and reserved slugs are simply not found, so the endpoint does
// not reveal the slug rules.
func (h *Handler) GetPublicStudio(ctx context.Context, req api.GetPublicStudioRequestObject) (api.GetPublicStudioResponseObject, error) {
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	st, err := h.svc.PublicStudio(ctx, slug)
	if errors.Is(err, ErrStudioNotFound) {
		return api.GetPublicStudio404JSONResponse{Code: "studio_not_found", Message: "studio not found"}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetPublicStudio200JSONResponse{Slug: st.Slug, Name: st.Name, DefaultLocale: st.DefaultLocale}, nil
}
