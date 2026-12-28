package tenancy

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/platform/media"
)

// Handler serves the public studio endpoint and the studio profile. httpx delegates to it.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errOwnerOnly       = api.Error{Code: "owner_only", Message: "only the studio owner can do this"}
	errInvalidName     = api.Error{Code: "invalid_name", Message: "the name is 1 to 80 characters on one line"}
	errInvalidBio      = api.Error{Code: "invalid_bio", Message: "the bio is at most 600 characters, without control characters"}
	errInvalidLinks    = api.Error{Code: "invalid_links", Message: "at most 5 links"}
	errMediaNotFound   = api.Error{Code: "media_not_found", Message: "the logo or cover is not a ready image uploaded as one"}
)

// GetPublicStudio looks a studio up by path slug, with its profile and announced guest
// spots. The slug is only trimmed and lowercased; invalid and reserved slugs are simply
// not found, so the endpoint does not reveal the slug rules.
func (h *Handler) GetPublicStudio(ctx context.Context, req api.GetPublicStudioRequestObject) (api.GetPublicStudioResponseObject, error) {
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	page, err := h.svc.PublicPage(ctx, slug)
	if errors.Is(err, ErrStudioNotFound) {
		return api.GetPublicStudio404JSONResponse{Code: "studio_not_found", Message: "studio not found"}, nil
	}
	if err != nil {
		return nil, err
	}
	spots := make([]api.PublicGuestSpot, 0, len(page.GuestSpots))
	for _, sp := range page.GuestSpots {
		spots = append(spots, api.PublicGuestSpot{
			ArtistId: sp.ArtistID, Name: sp.Name, StartsOn: openapi_types.Date{Time: sp.StartsOn}, EndsOn: openapi_types.Date{Time: sp.EndsOn},
		})
	}
	pr := page.Profile
	return api.GetPublicStudio200JSONResponse{
		Slug: page.Slug, Name: page.Name, DefaultLocale: page.DefaultLocale,
		Profile: api.PublicProfile{
			Bio: pr.Bio, Links: linksToAPI(pr.Links),
			Logo: publicImage(page.Studio, pr.Logo), Cover: publicImage(page.Studio, page.Cover),
		},
		GuestSpots: spots,
	}, nil
}

// principal is the caller, whether one is signed in, and whether they have an active
// studio.
func principal(ctx context.Context) (p Principal, signedIn, hasStudio bool) {
	p, ok := PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

// GetStudioProfile is the active studio's profile. httpx limits it to staff.
func (h *Handler) GetStudioProfile(ctx context.Context, _ api.GetStudioProfileRequestObject) (api.GetStudioProfileResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetStudioProfile401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetStudioProfile403JSONResponse(errNoActiveStudio), nil
	}
	pr, err := h.svc.Profile(ctx, p)
	if err != nil {
		return nil, err
	}
	return api.GetStudioProfile200JSONResponse(profileToAPI(pr)), nil
}

// UpdateStudioProfile replaces the active studio's profile. httpx limits it to the owner.
func (h *Handler) UpdateStudioProfile(ctx context.Context, req api.UpdateStudioProfileRequestObject) (api.UpdateStudioProfileResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdateStudioProfile401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdateStudioProfile403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.UpdateStudioProfile400JSONResponse{Code: "invalid_request", Message: "a body is required"}, nil
	}
	in := ProfileInput{Name: req.Body.Name, Bio: req.Body.Bio, Logo: req.Body.LogoMediaId, Cover: req.Body.CoverMediaId}
	for _, l := range req.Body.Links {
		in.Links = append(in.Links, Link{Kind: string(l.Kind), Value: l.Value})
	}
	pr, err := h.svc.UpdateProfile(ctx, p, in)
	var bad ErrInvalidLink
	switch {
	case err == nil:
		return api.UpdateStudioProfile200JSONResponse(profileToAPI(pr)), nil
	case errors.Is(err, ErrNotOwner):
		return api.UpdateStudioProfile403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrInvalidName):
		return api.UpdateStudioProfile422JSONResponse(errInvalidName), nil
	case errors.Is(err, ErrInvalidBio):
		return api.UpdateStudioProfile422JSONResponse(errInvalidBio), nil
	case errors.Is(err, ErrInvalidLinks):
		return api.UpdateStudioProfile422JSONResponse(errInvalidLinks), nil
	case errors.As(err, &bad):
		return api.UpdateStudioProfile422JSONResponse{Code: "invalid_link", Message: bad.Error()}, nil
	case errors.Is(err, ErrMediaNotFound):
		return api.UpdateStudioProfile422JSONResponse(errMediaNotFound), nil
	default:
		return nil, err
	}
}

func linksToAPI(links []Link) []api.StudioLink {
	out := make([]api.StudioLink, 0, len(links))
	for _, l := range links {
		out = append(out, api.StudioLink{Kind: api.StudioLinkKind(l.Kind), Value: l.Value})
	}
	return out
}

func profileToAPI(pr Profile) api.StudioProfile {
	return api.StudioProfile{Bio: pr.Bio, Links: linksToAPI(pr.Links), Logo: mediaRef(pr.Logo), Cover: mediaRef(pr.Cover)}
}

// mediaRef is img with its console URLs, or nil.
func mediaRef(img *Image) *api.MediaRef {
	if img == nil {
		return nil
	}
	out := &api.MediaRef{MediaId: img.MediaID, Width: img.Width, Height: img.Height, Sources: make([]api.MediaSource, 0, len(img.Variants))}
	for _, v := range img.Variants {
		out.Sources = append(out.Sources, api.MediaSource{Box: v.Box, Width: v.Width, Height: v.Height, Url: media.ConsolePath(img.MediaID, v.Box, v.Ext)})
	}
	return out
}

// publicImage is img at its public URLs under st's slug, or nil. Its alt is the studio's
// name (DESIGN.md §9: never empty, never a filename).
func publicImage(st Studio, img *Image) *api.PublicImage {
	if img == nil {
		return nil
	}
	out := &api.PublicImage{Width: img.Width, Height: img.Height, Alt: cmp.Or(img.Alt, st.Name), Sources: make([]api.MediaSource, 0, len(img.Variants))}
	for _, v := range img.Variants {
		out.Sources = append(out.Sources, api.MediaSource{Box: v.Box, Width: v.Width, Height: v.Height, Url: media.PublicPath(st.Slug, img.MediaID, v.Box, v.Ext)})
	}
	return out
}
