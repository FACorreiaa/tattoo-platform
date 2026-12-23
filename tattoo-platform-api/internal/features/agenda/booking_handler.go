package agenda

import (
	"context"
	"errors"
	"time"

	"tt-platform-api/internal/api"
)

// GetPolicies returns the studio's policies in force, as staff.
func (h *Handler) GetPolicies(ctx context.Context, _ api.GetPoliciesRequestObject) (api.GetPoliciesResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetPolicies401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetPolicies403JSONResponse(errNoActiveStudio), nil
	}
	out, err := h.svc.Policies(ctx, p)
	if err != nil {
		return nil, err
	}
	return api.GetPolicies200JSONResponse(policiesToAPI(out)), nil
}

// PutPolicies saves the studio's policies as a new version, as the owner.
func (h *Handler) PutPolicies(ctx context.Context, req api.PutPoliciesRequestObject) (api.PutPoliciesResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.PutPolicies401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.PutPolicies403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.PutPolicies400JSONResponse(errNoBody), nil
	}
	// A missing text binds as nil; saved as "" it would take the studio's policy away.
	b := req.Body
	if b.Deposit == nil || b.Cancellation == nil || b.PreCare == nil || b.Aftercare == nil {
		return api.PutPolicies422JSONResponse(unprocessable[ErrInvalidPolicy]), nil
	}
	out, err := h.svc.PutPolicies(ctx, p, Policies{
		Deposit: *b.Deposit, Cancellation: *b.Cancellation, MinAge: orInvalid(b.MinAge), PreCare: *b.PreCare, Aftercare: *b.Aftercare,
	})
	switch {
	case err == nil:
		return api.PutPolicies200JSONResponse(policiesToAPI(out)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.PutPolicies403JSONResponse(errOwnerOnly), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.PutPolicies422JSONResponse(answer), nil
	}
	return nil, err
}

// GetPublicBooking returns a studio's offer, by slug.
func (h *Handler) GetPublicBooking(ctx context.Context, req api.GetPublicBookingRequestObject) (api.GetPublicBookingResponseObject, error) {
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if answer, ok := refusal(notFound, err); ok {
		return api.GetPublicBooking404JSONResponse(answer), nil
	}
	if err != nil {
		return nil, err
	}
	offer, err := h.svc.PublicBooking(ctx, st.ID)
	if err != nil {
		return nil, err
	}
	out := api.GetPublicBooking200JSONResponse{
		Open: offer.Open, TimeZone: offer.TimeZone,
		Services: make([]api.PublicService, 0, len(offer.Services)), Artists: make([]api.PublicArtist, 0, len(offer.Artists)),
	}
	for i := range offer.Services {
		s := &offer.Services[i]
		out.Services = append(out.Services, api.PublicService{
			Id: s.ID, Name: s.Name, Description: s.Description, PriceCents: s.PriceCents, PriceFrom: s.PriceFrom,
			DurationMinutes: s.DurationMinutes, DepositCents: s.DepositCents, BookableOnline: s.BookableOnline,
		})
	}
	for _, a := range offer.Artists {
		out.Artists = append(out.Artists, api.PublicArtist{Id: a.ID, DisplayName: a.DisplayName})
	}
	if offer.Policies != nil {
		policies := policiesToAPI(*offer.Policies)
		out.Policies = &policies
	}
	return out, nil
}

// ListPublicSlots returns the free starts of a service with an artist, by slug.
func (h *Handler) ListPublicSlots(ctx context.Context, req api.ListPublicSlotsRequestObject) (api.ListPublicSlotsResponseObject, error) {
	if !h.svc.slotReads.Allow(callerBucket(ctx)) {
		return api.ListPublicSlots429JSONResponse(errTooManyRequests), nil
	}
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if answer, ok := refusal(notFound, err); ok {
		return api.ListPublicSlots404JSONResponse(answer), nil
	}
	if err != nil {
		return nil, err
	}
	in := req.Params
	slots, err := h.svc.PublicSlots(ctx, st.ID, in.ServiceId, in.ArtistId, in.From.Time, in.Days)
	if err == nil {
		out := api.ListPublicSlots200JSONResponse{Slots: make([]time.Time, 0, len(slots))}
		for _, start := range slots {
			out.Slots = append(out.Slots, start.UTC())
		}
		return out, nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.ListPublicSlots404JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.ListPublicSlots422JSONResponse(answer), nil
	}
	return nil, err
}

func policiesToAPI(p Policies) api.StudioPolicies {
	return api.StudioPolicies{
		Version: p.Version, Deposit: p.Deposit, Cancellation: p.Cancellation, MinAge: p.MinAge, PreCare: p.PreCare, Aftercare: p.Aftercare,
	}
}
