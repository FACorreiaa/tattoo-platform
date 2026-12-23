package guests

import (
	"context"
	"errors"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
)

// Handler serves the guest spot and studio settings operations; httpx delegates to it.
// The access guard has already applied each operation's role rule and the stale-tab
// rule. The tenant always comes from the principal.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errOwnerOnly       = api.Error{Code: "owner_only", Message: "only the studio owner can do this"}
	errNotFound        = api.Error{Code: "guest_spot_not_found", Message: "no such guest spot"}
)

// principal returns the caller and whether they are signed in, and whether they have an
// active studio.
func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

// ListGuestSpots lists the spots the caller may see. It is open to every role, a guest
// outside their window included.
func (h *Handler) ListGuestSpots(ctx context.Context, _ api.ListGuestSpotsRequestObject) (api.ListGuestSpotsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListGuestSpots401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListGuestSpots403JSONResponse(errNoActiveStudio), nil
	}
	spots, err := h.svc.ListSpots(ctx, p)
	if err != nil {
		return nil, err
	}
	out := api.ListGuestSpots200JSONResponse{Items: make([]api.GuestSpot, 0, len(spots)), Total: len(spots)}
	for i := range spots {
		out.Items = append(out.Items, toAPI(spots[i]))
	}
	return out, nil
}

// InviteGuest invites a guest artist, as the owner.
func (h *Handler) InviteGuest(ctx context.Context, req api.InviteGuestRequestObject) (api.InviteGuestResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.InviteGuest401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.InviteGuest403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.InviteGuest400JSONResponse{Code: "invalid_request", Message: "a body is required"}, nil
	}
	in := InviteInput{
		Email: req.Body.Email, GuestName: req.Body.GuestName,
		StartsOn: req.Body.StartsOn.Time, EndsOn: req.Body.EndsOn.Time,
		Announce: req.Body.Announce != nil && *req.Body.Announce,
	}
	spot, sent, err := h.svc.Invite(ctx, p, in)
	switch {
	case err == nil:
		return api.InviteGuest201JSONResponse{Spot: toAPI(spot), EmailSent: sent}, nil
	case errors.Is(err, ErrNotOwner):
		return api.InviteGuest403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrAlreadyMember):
		return api.InviteGuest409JSONResponse{Code: "already_member", Message: "this email belongs to a member of the studio"}, nil
	case errors.Is(err, ErrBadDates):
		return api.InviteGuest422JSONResponse{
			Code: "invalid_dates", Message: "both dates are required; the spot must end on or after its start and today, and start within 365 days",
		}, nil
	case errors.Is(err, ErrBadEmail):
		return api.InviteGuest422JSONResponse{Code: "invalid_email", Message: "enter an email address"}, nil
	case errors.Is(err, ErrBadName):
		return api.InviteGuest422JSONResponse{Code: "invalid_guest_name", Message: "the guest name must be 1 to 80 characters, without control characters"}, nil
	default:
		return nil, err
	}
}

// AcceptGuestSpot confirms the caller's own invitation. The operation is open to every
// role in the access table, so a guest outside their window can accept; anyone who is
// not a guest of the studio is refused here.
func (h *Handler) AcceptGuestSpot(ctx context.Context, req api.AcceptGuestSpotRequestObject) (api.AcceptGuestSpotResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.AcceptGuestSpot401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.AcceptGuestSpot403JSONResponse(errNoActiveStudio), nil
	}
	if p.Role != "guest" {
		return api.AcceptGuestSpot403JSONResponse{Code: "forbidden", Message: "only the invited guest can accept a spot"}, nil
	}
	spot, err := h.svc.Accept(ctx, p, req.SpotId)
	switch {
	case err == nil:
		return api.AcceptGuestSpot200JSONResponse(toAPI(spot)), nil
	case errors.Is(err, ErrSpotNotFound):
		return api.AcceptGuestSpot404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrNotInvited):
		return api.AcceptGuestSpot409JSONResponse{Code: "spot_not_invited", Message: "this spot is no longer waiting to be accepted"}, nil
	default:
		return nil, err
	}
}

// CancelGuestSpot cancels a spot, as the owner.
func (h *Handler) CancelGuestSpot(ctx context.Context, req api.CancelGuestSpotRequestObject) (api.CancelGuestSpotResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CancelGuestSpot401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CancelGuestSpot403JSONResponse(errNoActiveStudio), nil
	}
	spot, err := h.svc.Cancel(ctx, p, req.SpotId)
	switch {
	case err == nil:
		return api.CancelGuestSpot200JSONResponse(toAPI(spot)), nil
	case errors.Is(err, ErrNotOwner):
		return api.CancelGuestSpot403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrSpotNotFound):
		return api.CancelGuestSpot404JSONResponse(errNotFound), nil
	default:
		return nil, err
	}
}

// GetStudioSettings returns the studio's guest access window, as the owner.
func (h *Handler) GetStudioSettings(ctx context.Context, _ api.GetStudioSettingsRequestObject) (api.GetStudioSettingsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetStudioSettings401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetStudioSettings403JSONResponse(errNoActiveStudio), nil
	}
	st, err := h.svc.Settings(ctx, p)
	switch {
	case err == nil:
		return api.GetStudioSettings200JSONResponse(settingsToAPI(st)), nil
	case errors.Is(err, ErrNotOwner):
		return api.GetStudioSettings403JSONResponse(errOwnerOnly), nil
	default:
		return nil, err
	}
}

// UpdateStudioSettings replaces the studio's guest access window, as the owner. Every
// field is required; a missing one is 422 invalid_settings.
func (h *Handler) UpdateStudioSettings(ctx context.Context, req api.UpdateStudioSettingsRequestObject) (api.UpdateStudioSettingsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdateStudioSettings401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdateStudioSettings403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.UpdateStudioSettings400JSONResponse{Code: "invalid_request", Message: "a body is required"}, nil
	}
	// All three are required. A missing day count decodes as nil, not 0, so it is refused
	// here rather than saved as "no days".
	err := ErrBadSettings
	var st Settings
	if req.Body.GuestAccessDaysBefore != nil && req.Body.GuestAccessDaysAfter != nil {
		st, err = h.svc.UpdateSettings(ctx, p, Settings{
			DaysBefore: *req.Body.GuestAccessDaysBefore, DaysAfter: *req.Body.GuestAccessDaysAfter, TimeZone: req.Body.TimeZone,
		})
	}
	switch {
	case err == nil:
		return api.UpdateStudioSettings200JSONResponse(settingsToAPI(st)), nil
	case errors.Is(err, ErrNotOwner):
		return api.UpdateStudioSettings403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrBadSettings):
		return api.UpdateStudioSettings422JSONResponse{
			Code: "invalid_settings", Message: "days must be 0 to 60 and the time zone an IANA name such as Europe/Lisbon",
		}, nil
	case errors.Is(err, ErrTimeZoneInUse):
		return api.UpdateStudioSettings422JSONResponse{
			Code: "time_zone_in_use", Message: "the time zone cannot change while there are sessions or requests to come",
		}, nil
	default:
		return nil, err
	}
}

func toAPI(s Spot) api.GuestSpot {
	return api.GuestSpot{
		Id: s.ID, UserId: s.UserID, GuestName: s.GuestName, Email: s.Email,
		StartsOn: openapi_types.Date{Time: s.StartsOn}, EndsOn: openapi_types.Date{Time: s.EndsOn},
		Status: api.GuestSpotStatus(s.Status), Announce: s.Announce, Access: api.GuestSpotAccess(s.Access),
	}
}

func settingsToAPI(s Settings) api.StudioSettings {
	return api.StudioSettings{GuestAccessDaysBefore: s.DaysBefore, GuestAccessDaysAfter: s.DaysAfter, TimeZone: s.TimeZone}
}
