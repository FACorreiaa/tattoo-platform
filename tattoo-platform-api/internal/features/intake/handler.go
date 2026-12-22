package intake

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
)

// Handler serves the intake operations; httpx delegates to it. The access guard has already
// applied each console operation's role rule and the stale-tab rule. The console's tenant
// comes from the principal, the public routes' from the slug, never from a body.
type Handler struct {
	svc *Service
	ten *tenancy.Service
}

// NewHandler returns the intake handler; ten resolves the slug of the public routes.
func NewHandler(svc *Service, ten *tenancy.Service) *Handler { return &Handler{svc: svc, ten: ten} }

var (
	errUnauthenticated  = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio   = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errOwnerOnly        = api.Error{Code: "owner_only", Message: "only the studio owner can do this"}
	errStudioNotFound   = api.Error{Code: "studio_not_found", Message: "studio not found"}
	errIncomplete       = api.Error{Code: "invalid_request", Message: "send excludedStyleIds, excludedZones and acceptsCoverUps"}
	errUnknownZone      = api.Error{Code: "invalid_request", Message: "excludedZones names a zone that does not exist"}
	errInvalidStyle     = api.Error{Code: "invalid_style", Message: "excluded styles must be active styles of the studio"}
	errInvalidZone      = api.Error{Code: "invalid_zone", Message: "no such zone"}
	errInvalidMinimum   = api.Error{Code: "invalid_minimum", Message: "the minimum is 0 to 1000000 cents"}
	errInvalidReplyDays = api.Error{Code: "invalid_reply_days", Message: "the reply time is 1 to 30 days"}
)

func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

func zonesToAPI(zones []string) []api.Zone {
	out := make([]api.Zone, 0, len(zones))
	for _, z := range zones {
		out = append(out, api.Zone(z))
	}
	return out
}

func rulesToAPI(r Rules) api.IntakeRules {
	return api.IntakeRules{
		ExcludedStyleIds: append([]uuid.UUID{}, r.ExcludedStyleIDs...), ExcludedZones: zonesToAPI(r.ExcludedZones),
		AcceptsCoverUps: r.AcceptsCoverUps, MinSessionCents: r.MinSessionCents, ReplyDays: r.ReplyDays,
	}
}

// GetIntakeRules returns the studio's rules, as staff.
func (h *Handler) GetIntakeRules(ctx context.Context, _ api.GetIntakeRulesRequestObject) (api.GetIntakeRulesResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetIntakeRules401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetIntakeRules403JSONResponse(errNoActiveStudio), nil
	}
	rules, err := h.svc.Rules(ctx, p)
	if err != nil {
		return nil, err
	}
	return api.GetIntakeRules200JSONResponse(rulesToAPI(rules)), nil
}

// UpdateIntakeRules replaces the studio's rules, as the owner.
func (h *Handler) UpdateIntakeRules(ctx context.Context, req api.UpdateIntakeRulesRequestObject) (api.UpdateIntakeRulesResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdateIntakeRules401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdateIntakeRules403JSONResponse(errNoActiveStudio), nil
	}
	// A missing field binds as nil; saved as the zero value it would silently refuse every
	// cover-up or lift every exclusion.
	b := req.Body
	if b == nil || b.ExcludedStyleIds == nil || b.ExcludedZones == nil || b.AcceptsCoverUps == nil {
		return api.UpdateIntakeRules400JSONResponse(errIncomplete), nil
	}
	in := Rules{ExcludedStyleIDs: b.ExcludedStyleIds, AcceptsCoverUps: *b.AcceptsCoverUps, ReplyDays: b.ReplyDays}
	// No request validator runs before the handler, so the enum is checked here.
	for _, z := range b.ExcludedZones {
		if !z.Valid() {
			return api.UpdateIntakeRules400JSONResponse(errUnknownZone), nil
		}
		in.ExcludedZones = append(in.ExcludedZones, string(z))
	}
	if b.MinSessionCents == nil {
		return api.UpdateIntakeRules422JSONResponse(errInvalidMinimum), nil
	}
	in.MinSessionCents = *b.MinSessionCents
	rules, err := h.svc.UpdateRules(ctx, p, in)
	switch {
	case err == nil:
		return api.UpdateIntakeRules200JSONResponse(rulesToAPI(rules)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.UpdateIntakeRules403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrInvalidStyle):
		return api.UpdateIntakeRules422JSONResponse(errInvalidStyle), nil
	case errors.Is(err, ErrInvalidZone):
		return api.UpdateIntakeRules422JSONResponse(errInvalidZone), nil
	case errors.Is(err, ErrInvalidMinimum):
		return api.UpdateIntakeRules422JSONResponse(errInvalidMinimum), nil
	case errors.Is(err, ErrInvalidReplyDays):
		return api.UpdateIntakeRules422JSONResponse(errInvalidReplyDays), nil
	default:
		return nil, err
	}
}

// GetPublicIntake returns what a studio's public form offers and refuses, by slug.
func (h *Handler) GetPublicIntake(ctx context.Context, req api.GetPublicIntakeRequestObject) (api.GetPublicIntakeResponseObject, error) {
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if errors.Is(err, tenancy.ErrStudioNotFound) {
		return api.GetPublicIntake404JSONResponse(errStudioNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	rules, styles, err := h.svc.Public(ctx, st.ID)
	if err != nil {
		return nil, err
	}
	out := api.GetPublicIntake200JSONResponse{
		StudioName: st.Name, Locale: st.DefaultLocale, Styles: make([]api.PublicStyle, 0, len(styles)),
		ExcludedZones: zonesToAPI(rules.ExcludedZones), AcceptsCoverUps: rules.AcceptsCoverUps,
		MinSessionCents: rules.MinSessionCents, ReplyDays: rules.ReplyDays,
		Currency: api.PublicIntakeCurrencyEUR,
		Chat:     false, // no chat yet
	}
	for _, s := range styles {
		out.Styles = append(out.Styles, api.PublicStyle{Id: s.ID, Name: s.Name})
	}
	return out, nil
}
