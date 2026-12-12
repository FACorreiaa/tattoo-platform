package clients

import (
	"context"
	"errors"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
)

// Handler serves the client operations and the studio member list; httpx delegates to
// it. The access guard has already applied each operation's role rule and the stale-tab
// rule. The tenant always comes from the principal, never from the request.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errNotFound        = api.Error{Code: "client_not_found", Message: "no such client"}
	errEmailTaken      = api.Error{Code: "client_email_taken", Message: "another client of the studio has this email"}
	errUnknownReferrer = api.Error{Code: "unknown_referrer", Message: "referredBy is not a client you can see"}
	errNotAMember      = api.Error{Code: "not_a_member", Message: "this user is not a member of the studio"}
	errStaffOnly       = api.Error{Code: "forbidden_for_guest", Message: "guests cannot do this"}
	errNoBody          = api.Error{Code: "invalid_request", Message: "a body is required"}
)

// principal returns the caller and whether they are signed in, and whether they have an
// active studio.
func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

// invalidCodes is the 422 code for each field ErrInvalid names. Clients switch on the
// code; the message is for people and may change.
var invalidCodes = map[string]string{
	"name":            "invalid_name",
	"email":           "invalid_email",
	"phone":           "invalid_phone",
	"instagramHandle": "invalid_instagram",
	"locale":          "invalid_locale",
	"source":          "invalid_source",
	"referredBy":      "invalid_referrer",
}

// invalid is the 422 for a bad field, with that field's own code.
func invalid(err error) (api.Error, bool) {
	var inv ErrInvalid
	if !errors.As(err, &inv) {
		return api.Error{}, false
	}
	code, ok := invalidCodes[inv.Field]
	if !ok {
		code = "invalid_request"
	}
	return api.Error{Code: code, Message: inv.Field + " is not valid"}, true
}

// ListClients lists the clients the caller may see, filtered by ?q.
func (h *Handler) ListClients(ctx context.Context, req api.ListClientsRequestObject) (api.ListClientsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListClients401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListClients403JSONResponse(errNoActiveStudio), nil
	}
	var q string
	if req.Params.Q != nil {
		q = *req.Params.Q
	}
	items, total, err := h.svc.List(ctx, p, q)
	if err != nil {
		return nil, err
	}
	out := api.ListClients200JSONResponse{Items: make([]api.Client, 0, len(items)), Total: total}
	for i := range items {
		out.Items = append(out.Items, toAPI(items[i]))
	}
	return out, nil
}

// CreateClient creates a client.
func (h *Handler) CreateClient(ctx context.Context, req api.CreateClientRequestObject) (api.CreateClientResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CreateClient401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CreateClient403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.CreateClient400JSONResponse(errNoBody), nil
	}
	c, err := h.svc.Create(ctx, p, input(req.Body))
	if e, ok := invalid(err); ok {
		return api.CreateClient422JSONResponse(e), nil
	}
	switch {
	case err == nil:
		return api.CreateClient201JSONResponse(toAPI(c)), nil
	case errors.Is(err, ErrEmailTaken):
		return api.CreateClient409JSONResponse(errEmailTaken), nil
	case errors.Is(err, ErrUnknownReferrer):
		return api.CreateClient422JSONResponse(errUnknownReferrer), nil
	default:
		return nil, err
	}
}

// GetClient returns one client with its referrer and artists.
func (h *Handler) GetClient(ctx context.Context, req api.GetClientRequestObject) (api.GetClientResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetClient401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetClient403JSONResponse(errNoActiveStudio), nil
	}
	d, err := h.svc.Get(ctx, p, req.ClientId)
	switch {
	case err == nil:
		return api.GetClient200JSONResponse(detailToAPI(d)), nil
	case errors.Is(err, ErrNotFound):
		return api.GetClient404JSONResponse(errNotFound), nil
	default:
		return nil, err
	}
}

// UpdateClient replaces a client's editable fields.
func (h *Handler) UpdateClient(ctx context.Context, req api.UpdateClientRequestObject) (api.UpdateClientResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdateClient401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdateClient403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.UpdateClient400JSONResponse(errNoBody), nil
	}
	c, err := h.svc.Update(ctx, p, req.ClientId, input(req.Body))
	if e, ok := invalid(err); ok {
		return api.UpdateClient422JSONResponse(e), nil
	}
	switch {
	case err == nil:
		return api.UpdateClient200JSONResponse(toAPI(c)), nil
	case errors.Is(err, ErrNotFound):
		return api.UpdateClient404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrEmailTaken):
		return api.UpdateClient409JSONResponse(errEmailTaken), nil
	case errors.Is(err, ErrUnknownReferrer):
		return api.UpdateClient422JSONResponse(errUnknownReferrer), nil
	default:
		return nil, err
	}
}

// AssignClientArtist assigns a member to a client, as staff.
func (h *Handler) AssignClientArtist(ctx context.Context, req api.AssignClientArtistRequestObject) (api.AssignClientArtistResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.AssignClientArtist401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.AssignClientArtist403JSONResponse(errNoActiveStudio), nil
	}
	err := h.svc.Assign(ctx, p, req.ClientId, req.UserId)
	switch {
	case err == nil:
		return api.AssignClientArtist204Response{}, nil
	case errors.Is(err, ErrStaffOnly):
		return api.AssignClientArtist403JSONResponse(errStaffOnly), nil
	case errors.Is(err, ErrNotFound):
		return api.AssignClientArtist404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrNotAMember):
		return api.AssignClientArtist422JSONResponse(errNotAMember), nil
	default:
		return nil, err
	}
}

// UnassignClientArtist removes an artist from a client, as staff.
func (h *Handler) UnassignClientArtist(ctx context.Context, req api.UnassignClientArtistRequestObject) (api.UnassignClientArtistResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UnassignClientArtist401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UnassignClientArtist403JSONResponse(errNoActiveStudio), nil
	}
	err := h.svc.Unassign(ctx, p, req.ClientId, req.UserId)
	switch {
	case err == nil:
		return api.UnassignClientArtist204Response{}, nil
	case errors.Is(err, ErrStaffOnly):
		return api.UnassignClientArtist403JSONResponse(errStaffOnly), nil
	case errors.Is(err, ErrNotFound):
		return api.UnassignClientArtist404JSONResponse(errNotFound), nil
	default:
		return nil, err
	}
}

// ListStudioMembers lists the studio's members, guests included, as staff.
func (h *Handler) ListStudioMembers(ctx context.Context, _ api.ListStudioMembersRequestObject) (api.ListStudioMembersResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListStudioMembers401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListStudioMembers403JSONResponse(errNoActiveStudio), nil
	}
	ms, err := h.svc.Members(ctx, p)
	switch {
	case err == nil:
		out := api.ListStudioMembers200JSONResponse{Items: make([]api.StudioMember, 0, len(ms))}
		for _, m := range ms {
			out.Items = append(out.Items, memberToAPI(m))
		}
		return out, nil
	case errors.Is(err, ErrStaffOnly):
		return api.ListStudioMembers403JSONResponse(errStaffOnly), nil
	default:
		return nil, err
	}
}

func input(b *api.ClientInput) ClientInput {
	return ClientInput{
		Name: b.Name, Email: b.Email, Phone: b.Phone, Instagram: b.InstagramHandle,
		Locale: b.Locale, Source: b.Source, ReferredBy: b.ReferredBy,
	}
}

func toAPI(c Client) api.Client {
	return api.Client{
		Id: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone, InstagramHandle: c.Instagram,
		Locale: (*api.ClientLocale)(c.Locale), Source: (*api.ClientSource)(c.Source), CreatedAt: c.CreatedAt,
		Tier: tierToAPI(c.Tier),
	}
}

func tierToAPI(t *TierRef) *api.TierRef {
	if t == nil {
		return nil
	}
	return &api.TierRef{Rank: t.Rank, Name: t.Name}
}

func detailToAPI(d ClientDetail) api.ClientDetail {
	c := toAPI(d.Client)
	out := api.ClientDetail{
		Id: c.Id, Name: c.Name, Email: c.Email, Phone: c.Phone, InstagramHandle: c.InstagramHandle,
		Locale: c.Locale, Source: c.Source, CreatedAt: c.CreatedAt, Tier: c.Tier,
		Artists: make([]api.StudioMember, 0, len(d.Artists)),
	}
	if d.ReferredBy != nil {
		out.ReferredBy = &api.ClientRef{Id: d.ReferredBy.ID, Name: d.ReferredBy.Name}
	}
	for _, m := range d.Artists {
		out.Artists = append(out.Artists, memberToAPI(m))
	}
	return out
}

func memberToAPI(m Member) api.StudioMember {
	out := api.StudioMember{UserId: m.UserID, Email: m.Email, Role: api.StudioMemberRole(m.Role)}
	if m.Spot != nil {
		out.Spot = &api.SpotDates{
			StartsOn: openapi_types.Date{Time: m.Spot.StartsOn},
			EndsOn:   openapi_types.Date{Time: m.Spot.EndsOn},
		}
	}
	return out
}
