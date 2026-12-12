package vip

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
)

// Handler serves the client activity, score, ranking and tier operations; httpx
// delegates to it. The access guard has already applied each operation's role rule and
// the stale-tab rule. The tenant always comes from the principal, never from the request.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errClientNotFound  = api.Error{Code: "client_not_found", Message: "no such client"}
	errEventNotFound   = api.Error{Code: "event_not_found", Message: "no such event of this client"}
	errAlreadyVoided   = api.Error{Code: "already_voided", Message: "the event is voided already"}
	errStaffOnly       = api.Error{Code: "forbidden_for_guest", Message: "guests cannot do this"}
	errOwnerOnly       = api.Error{Code: "owner_only", Message: "only the studio owner can do this"}
	errNoBody          = api.Error{Code: "invalid_request", Message: "a body is required"}
	errBadView         = api.Error{Code: "invalid_request", Message: "view must be active or tattooed"}
	errBadTiers        = api.Error{Code: "invalid_tiers", Message: "1 to 4 tiers, ranked 1 to n, minScore above 0 and rising with rank, names 1 to 30 characters, discountPct 0 to 50, perks up to 200 characters"}
)

// eventErrors is the 422 for each refusal of an event: one code per reason, so clients
// switch on the code alone.
var eventErrors = []struct {
	err  error
	body api.Error
}{
	{ErrBadKind, api.Error{Code: "invalid_event_kind", Message: "kind must be session, booking_kept, shop_purchase or reply"}},
	{ErrBadValue, api.Error{Code: "invalid_event_value", Message: "valueCents must be 0 to 1000000000, and 0 for booking_kept and reply"}},
	{ErrFuture, api.Error{Code: "event_in_future", Message: "occurredAt is more than a day ahead"}},
	{ErrBadNote, api.Error{Code: "invalid_event_note", Message: "the note is over 200 characters"}},
}

// principal returns the caller and whether they are signed in, and whether they have an
// active studio.
func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

// ListClientEvents lists a client's ledger, newest first.
func (h *Handler) ListClientEvents(ctx context.Context, req api.ListClientEventsRequestObject) (api.ListClientEventsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListClientEvents401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListClientEvents403JSONResponse(errNoActiveStudio), nil
	}
	entries, err := h.svc.ListEvents(ctx, p, req.ClientId)
	switch {
	case err == nil:
		out := api.ListClientEvents200JSONResponse{Items: make([]api.ClientEvent, 0, len(entries)), Total: len(entries)}
		for _, e := range entries {
			out.Items = append(out.Items, eventToAPI(e))
		}
		return out, nil
	case errors.Is(err, ErrNotFound):
		return api.ListClientEvents404JSONResponse(errClientNotFound), nil
	default:
		return nil, err
	}
}

// RecordClientEvent appends an event to a client's ledger.
func (h *Handler) RecordClientEvent(ctx context.Context, req api.RecordClientEventRequestObject) (api.RecordClientEventResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.RecordClientEvent401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.RecordClientEvent403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.RecordClientEvent400JSONResponse(errNoBody), nil
	}
	in := EventInput{Kind: req.Body.Kind}
	if req.Body.ValueCents != nil {
		in.ValueCents = *req.Body.ValueCents
	}
	if req.Body.OccurredAt != nil {
		in.OccurredAt = *req.Body.OccurredAt
	}
	if req.Body.Note != nil {
		in.Note = *req.Body.Note
	}
	e, err := h.svc.RecordEvent(ctx, p, req.ClientId, in)
	for _, m := range eventErrors {
		if errors.Is(err, m.err) {
			return api.RecordClientEvent422JSONResponse(m.body), nil
		}
	}
	switch {
	case err == nil:
		return api.RecordClientEvent201JSONResponse(eventToAPI(e)), nil
	case errors.Is(err, ErrNotFound):
		return api.RecordClientEvent404JSONResponse(errClientNotFound), nil
	default:
		return nil, err
	}
}

// VoidClientEvent voids an event of a client's ledger.
func (h *Handler) VoidClientEvent(ctx context.Context, req api.VoidClientEventRequestObject) (api.VoidClientEventResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.VoidClientEvent401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.VoidClientEvent403JSONResponse(errNoActiveStudio), nil
	}
	err := h.svc.VoidEvent(ctx, p, req.ClientId, req.EventId)
	switch {
	case err == nil:
		return api.VoidClientEvent204Response{}, nil
	case errors.Is(err, ErrEventNotFound): // before ErrNotFound, which it also is
		return api.VoidClientEvent404JSONResponse(errEventNotFound), nil
	case errors.Is(err, ErrNotFound):
		return api.VoidClientEvent404JSONResponse(errClientNotFound), nil
	case errors.Is(err, ErrAlreadyVoided):
		return api.VoidClientEvent409JSONResponse(errAlreadyVoided), nil
	default:
		return nil, err
	}
}

// GetClientScore returns a client's score, its components and tier.
func (h *Handler) GetClientScore(ctx context.Context, req api.GetClientScoreRequestObject) (api.GetClientScoreResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetClientScore401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetClientScore403JSONResponse(errNoActiveStudio), nil
	}
	sc, err := h.svc.Score(ctx, p, req.ClientId)
	switch {
	case err == nil:
		c := sc.Components
		return api.GetClientScore200JSONResponse{
			Components: api.ScoreComponents{
				Sessions: c.Sessions, SpendPoints: c.SpendPoints, BookingsKept: c.BookingsKept,
				ShopPurchases: c.ShopPurchases, ReferralsConverted: c.ReferralsConverted, Replies: c.Replies,
				Raw: c.Raw, Recency: c.Recency, LastActivity: c.LastActivity, Score: c.Score,
			},
			Tier:       tierToAPI(sc.Tier),
			ComputedAt: sc.ComputedAt,
		}, nil
	case errors.Is(err, ErrStaffOnly):
		return api.GetClientScore403JSONResponse(errStaffOnly), nil
	case errors.Is(err, ErrNotFound):
		return api.GetClientScore404JSONResponse(errClientNotFound), nil
	default:
		return nil, err
	}
}

// GetVipRanking returns the studio's top 20 clients by score.
func (h *Handler) GetVipRanking(ctx context.Context, req api.GetVipRankingRequestObject) (api.GetVipRankingResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetVipRanking401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetVipRanking403JSONResponse(errNoActiveStudio), nil
	}
	view := api.GetVipRankingParamsViewActive
	if req.Params.View != nil {
		view = *req.Params.View
	}
	// No request validator runs before the handler, so the enum is checked here.
	if !view.Valid() {
		return api.GetVipRanking400JSONResponse(errBadView), nil
	}
	entries, err := h.svc.Ranking(ctx, p, view == api.GetVipRankingParamsViewTattooed)
	switch {
	case err == nil:
		out := api.GetVipRanking200JSONResponse{Items: make([]api.VipRankingEntry, 0, len(entries)), Total: len(entries)}
		for _, e := range entries {
			out.Items = append(out.Items, api.VipRankingEntry{
				Rank: e.Rank, Client: api.ClientRef{Id: e.ClientID, Name: e.Name}, Score: e.Score,
				Tier: tierToAPI(e.Tier), LastActivity: e.LastActivity,
			})
		}
		return out, nil
	case errors.Is(err, ErrStaffOnly):
		return api.GetVipRanking403JSONResponse(errStaffOnly), nil
	default:
		return nil, err
	}
}

// GetVipDistribution counts the clients holding each tier.
func (h *Handler) GetVipDistribution(ctx context.Context, _ api.GetVipDistributionRequestObject) (api.GetVipDistributionResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetVipDistribution401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetVipDistribution403JSONResponse(errNoActiveStudio), nil
	}
	d, err := h.svc.Distribution(ctx, p)
	switch {
	case err == nil:
		out := api.GetVipDistribution200JSONResponse{Tiers: make([]api.VipTierCount, 0, len(d.Tiers)), Untiered: d.Untiered}
		for _, c := range d.Tiers {
			out.Tiers = append(out.Tiers, api.VipTierCount{Tier: api.TierRef{Rank: c.Tier.Rank, Name: c.Tier.Name}, Count: c.Count})
		}
		return out, nil
	case errors.Is(err, ErrStaffOnly):
		return api.GetVipDistribution403JSONResponse(errStaffOnly), nil
	default:
		return nil, err
	}
}

// ListVipTiers lists the studio's tiers by rank.
func (h *Handler) ListVipTiers(ctx context.Context, _ api.ListVipTiersRequestObject) (api.ListVipTiersResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListVipTiers401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListVipTiers403JSONResponse(errNoActiveStudio), nil
	}
	tiers, err := h.svc.Tiers(ctx, p)
	switch {
	case err == nil:
		return api.ListVipTiers200JSONResponse(tiersToAPI(tiers)), nil
	case errors.Is(err, ErrStaffOnly):
		return api.ListVipTiers403JSONResponse(errStaffOnly), nil
	default:
		return nil, err
	}
}

// ReplaceVipTiers replaces the studio's tiers, as the owner.
func (h *Handler) ReplaceVipTiers(ctx context.Context, req api.ReplaceVipTiersRequestObject) (api.ReplaceVipTiersResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ReplaceVipTiers401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ReplaceVipTiers403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.ReplaceVipTiers400JSONResponse(errNoBody), nil
	}
	in := make([]TierInput, 0, len(req.Body.Tiers))
	for _, t := range req.Body.Tiers {
		ti := TierInput{Rank: t.Rank, Name: t.Name, MinScore: t.MinScore, DiscountPct: t.DiscountPct}
		if t.Perks != nil {
			ti.Perks = *t.Perks
		}
		in = append(in, ti)
	}
	tiers, err := h.svc.ReplaceTiers(ctx, p, in)
	switch {
	case err == nil:
		return api.ReplaceVipTiers200JSONResponse(tiersToAPI(tiers)), nil
	case errors.Is(err, ErrBadTiers):
		return api.ReplaceVipTiers422JSONResponse(errBadTiers), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.ReplaceVipTiers403JSONResponse(errOwnerOnly), nil
	default:
		return nil, err
	}
}

func eventToAPI(e LedgerEntry) api.ClientEvent {
	out := api.ClientEvent{
		Id: e.ID, Kind: api.ClientEventKind(e.Kind), ValueCents: e.ValueCents, OccurredAt: e.OccurredAt, Voided: e.Voided,
	}
	if e.Note != "" {
		note := e.Note
		out.Note = &note
	}
	return out
}

func tierToAPI(t *TierRef) *api.TierRef {
	if t == nil {
		return nil
	}
	return &api.TierRef{Rank: t.Rank, Name: t.Name}
}

func tiersToAPI(tiers []Tier) api.VipTierList {
	out := api.VipTierList{Items: make([]api.VipTier, 0, len(tiers)), Total: len(tiers)}
	for _, t := range tiers {
		out.Items = append(out.Items, api.VipTier{
			Id: t.ID, Rank: t.Rank, Name: t.Name, MinScore: t.MinScore, DiscountPct: t.DiscountPct, Perks: t.Perks,
		})
	}
	return out
}
