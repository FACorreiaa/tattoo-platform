package portfolio

import (
	"context"
	"errors"
	"regexp"
	"strconv"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/storage"
)

// Handler serves the media operations; httpx delegates to it. The access guard has
// already applied each operation's role rule and the stale-tab rule. The tenant always
// comes from the principal.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// fileCacheControl lets the browser keep a variant for an hour. A variant never changes
// under its URL, but it is private: it was read through the caller's scope.
const fileCacheControl = "private, max-age=3600"

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errOwnerOnly       = api.Error{Code: "owner_only", Message: "only the studio owner can do this"}
	errNotFound        = api.Error{Code: "media_not_found", Message: "no such media"}
	errBadType         = api.Error{Code: "invalid_media_type", Message: "send a JPEG, PNG or WebP image"}
	errBadSize         = api.Error{Code: "invalid_media_size", Message: "the image must be at most 20 MiB"}
	errIncomplete      = api.Error{Code: "upload_incomplete", Message: "the file has not been fully uploaded"}
	errUnavailable     = api.Error{Code: "uploads_unavailable", Message: "uploads are not available right now"}
)

// fileName is a variant's file name in the URL: its box label and format.
var fileName = regexp.MustCompile(`^([0-9]{1,5})\.(jpg|png)$`)

// principal returns the caller and whether they are signed in, and whether they have an
// active studio.
func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

// CreateMediaUpload starts an upload.
func (h *Handler) CreateMediaUpload(ctx context.Context, req api.CreateMediaUploadRequestObject) (api.CreateMediaUploadResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CreateMediaUpload401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CreateMediaUpload403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.CreateMediaUpload400JSONResponse{Code: "invalid_request", Message: "a body is required"}, nil
	}
	up, err := h.svc.CreateUpload(ctx, p, string(req.Body.Kind), req.Body.ContentType, req.Body.Bytes)
	switch {
	case err == nil:
		return api.CreateMediaUpload201JSONResponse{
			MediaId: up.MediaID, UploadUrl: up.URL, UploadHeaders: up.Headers, ExpiresAt: up.ExpiresAt,
		}, nil
	case errors.Is(err, ErrInvalidKind):
		return api.CreateMediaUpload400JSONResponse{Code: "invalid_request", Message: "kind is post, logo or cover"}, nil
	case errors.Is(err, ErrOwnerOnly):
		return api.CreateMediaUpload403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrInvalidType):
		return api.CreateMediaUpload422JSONResponse(errBadType), nil
	case errors.Is(err, ErrInvalidSize):
		return api.CreateMediaUpload422JSONResponse(errBadSize), nil
	case errors.Is(err, storage.ErrUnavailable):
		return api.CreateMediaUpload503JSONResponse(errUnavailable), nil
	}
	return nil, err
}

// CompleteMediaUpload checks the file arrived and queues its variants.
func (h *Handler) CompleteMediaUpload(ctx context.Context, req api.CompleteMediaUploadRequestObject) (api.CompleteMediaUploadResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CompleteMediaUpload401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CompleteMediaUpload403JSONResponse(errNoActiveStudio), nil
	}
	m, err := h.svc.Complete(ctx, p, req.MediaId)
	switch {
	case err == nil:
		return api.CompleteMediaUpload202JSONResponse(toAPI(m)), nil
	case errors.Is(err, ErrNotFound):
		return api.CompleteMediaUpload404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrIncomplete):
		return api.CompleteMediaUpload422JSONResponse(errIncomplete), nil
	}
	return nil, err
}

// GetMedia returns one media.
func (h *Handler) GetMedia(ctx context.Context, req api.GetMediaRequestObject) (api.GetMediaResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetMedia401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetMedia403JSONResponse(errNoActiveStudio), nil
	}
	m, err := h.svc.Get(ctx, p, req.MediaId)
	if errors.Is(err, ErrNotFound) {
		return api.GetMedia404JSONResponse(errNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetMedia200JSONResponse(toAPI(m)), nil
}

// GetMediaFile streams one variant; the generated response closes the reader.
func (h *Handler) GetMediaFile(ctx context.Context, req api.GetMediaFileRequestObject) (api.GetMediaFileResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetMediaFile401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetMediaFile403JSONResponse(errNoActiveStudio), nil
	}
	match := fileName.FindStringSubmatch(req.File)
	if match == nil {
		return api.GetMediaFile404JSONResponse(errNotFound), nil
	}
	width, _ := strconv.Atoi(match[1]) // at most five digits
	ext := match[2]
	rc, obj, err := h.svc.OpenVariant(ctx, p, req.MediaId, width, ext)
	if errors.Is(err, ErrNotFound) {
		return api.GetMediaFile404JSONResponse(errNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	cc := fileCacheControl
	headers := api.GetMediaFile200ResponseHeaders{CacheControl: &cc}
	if ext == "png" {
		return api.GetMediaFile200ImagepngResponse{Body: rc, Headers: headers, ContentLength: obj.Size}, nil
	}
	return api.GetMediaFile200ImagejpegResponse{Body: rc, Headers: headers, ContentLength: obj.Size}, nil
}

func toAPI(m Media) api.Media {
	out := api.Media{
		Id: m.ID, Kind: api.MediaKind(m.Kind), State: api.MediaState(m.State),
		Sources: make([]api.MediaSource, 0, len(m.Variants)),
	}
	if m.FailureReason != "" {
		r := api.MediaFailureReason(m.FailureReason)
		out.FailureReason = &r
	}
	if m.Width > 0 {
		w, hgt := m.Width, m.Height
		out.Width, out.Height = &w, &hgt
	}
	for _, v := range m.Variants {
		out.Sources = append(out.Sources, api.MediaSource{Width: v.Width, Url: media.ConsolePath(m.ID, v.Width, v.Ext)})
	}
	return out
}
