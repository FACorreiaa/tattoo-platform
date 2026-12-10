package clients

import (
	"context"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"

	"github.com/google/uuid"
)

// Handler serves GET /clients. httpx delegates to it.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// ListClients lists the active studio's clients. The tenant comes from the principal,
// never from the request.
func (h *Handler) ListClients(ctx context.Context, _ api.ListClientsRequestObject) (api.ListClientsResponseObject, error) {
	p, ok := tenancy.PrincipalFrom(ctx)
	if !ok {
		return api.ListClients401JSONResponse{Code: "unauthenticated", Message: "sign in required"}, nil
	}
	if p.TenantID == uuid.Nil {
		return api.ListClients403JSONResponse{Code: "no_active_studio", Message: "choose a studio first"}, nil
	}
	items, total, err := h.svc.List(ctx, p.TenantID)
	if err != nil {
		return nil, err
	}
	out := api.ListClients200JSONResponse{Items: make([]api.Client, 0, len(items)), Total: total}
	for _, c := range items {
		out.Items = append(out.Items, api.Client{Id: c.ID, Name: c.Name, Email: c.Email, InstagramHandle: c.InstagramHandle})
	}
	return out, nil
}
