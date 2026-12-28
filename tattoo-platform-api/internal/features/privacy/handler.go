package privacy

import (
	"bytes"
	"context"
	"errors"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
)

// Handler serves the export and the erase of one client; httpx delegates to it. The access guard
// has already applied the role rule and the stale-tab rule. The tenant always comes from the
// principal, never from the request.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errOwnerOnly       = api.Error{Code: "owner_only", Message: "only the studio owner can do this"}
	errNotFound        = api.Error{Code: "client_not_found", Message: "no such client"}
)

// ExportClient answers with a zip of everything about a client.
func (h *Handler) ExportClient(ctx context.Context, req api.ExportClientRequestObject) (api.ExportClientResponseObject, error) {
	p, ok := tenancy.PrincipalFrom(ctx)
	if !ok {
		return api.ExportClient401JSONResponse(errUnauthenticated), nil
	}
	if p.TenantID == uuid.Nil {
		return api.ExportClient403JSONResponse(errNoActiveStudio), nil
	}
	file, err := h.svc.Export(ctx, p, req.ClientId)
	switch {
	case err == nil:
		cache, disposition := "no-store", `attachment; filename="client.zip"`
		return api.ExportClient200ApplicationzipResponse{
			Body: bytes.NewReader(file), ContentLength: int64(len(file)),
			Headers: api.ExportClient200ResponseHeaders{CacheControl: &cache, ContentDisposition: &disposition},
		}, nil
	case errors.Is(err, ErrNotFound):
		return api.ExportClient404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.ExportClient403JSONResponse(errOwnerOnly), nil
	default:
		return nil, err
	}
}

// EraseClient erases a client for good.
func (h *Handler) EraseClient(ctx context.Context, req api.EraseClientRequestObject) (api.EraseClientResponseObject, error) {
	p, ok := tenancy.PrincipalFrom(ctx)
	if !ok {
		return api.EraseClient401JSONResponse(errUnauthenticated), nil
	}
	if p.TenantID == uuid.Nil {
		return api.EraseClient403JSONResponse(errNoActiveStudio), nil
	}
	out, err := h.svc.Erase(ctx, p, req.ClientId)
	switch {
	case err == nil:
		return api.EraseClient200JSONResponse{CalendarEventsLeft: out.CalendarEventsLeft}, nil
	case errors.Is(err, ErrNotFound):
		return api.EraseClient404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.EraseClient403JSONResponse(errOwnerOnly), nil
	default:
		return nil, err
	}
}
