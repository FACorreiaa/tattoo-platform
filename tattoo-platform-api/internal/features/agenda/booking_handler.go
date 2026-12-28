package agenda

import (
	"context"
	"errors"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/platform/clientip"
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
		artist := api.PublicArtist{Id: a.ID, DisplayName: a.DisplayName}
		if a.Days != nil {
			artist.From, artist.To = &openapi_types.Date{Time: a.Days.First}, &openapi_types.Date{Time: a.Days.Last}
		}
		out.Artists = append(out.Artists, artist)
	}
	if offer.Policies != nil {
		policies := policiesToAPI(*offer.Policies)
		out.Policies = &policies
	}
	return out, nil
}

// ListPublicSlots returns the free starts of a service with an artist, by slug.
func (h *Handler) ListPublicSlots(ctx context.Context, req api.ListPublicSlotsRequestObject) (api.ListPublicSlotsResponseObject, error) {
	if !h.svc.slotReads.Allow(clientip.Caller(ctx)) {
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

// noStore is the Cache-Control of an answer about a private link: whoever has the link has the
// session, so no browser or proxy may keep it.
const noStore = "no-store"

// RequestBooking stores a visitor's request. The answer says nothing about who they are.
func (h *Handler) RequestBooking(ctx context.Context, req api.RequestBookingRequestObject) (api.RequestBookingResponseObject, error) {
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if answer, ok := refusal(notFound, err); ok {
		return api.RequestBooking404JSONResponse(answer), nil
	}
	if err != nil {
		return nil, err
	}
	b := req.Body
	if b == nil {
		return api.RequestBooking400JSONResponse(errNoBody), nil
	}
	if !b.Locale.Valid() {
		return api.RequestBooking400JSONResponse(errBadLocale), nil
	}
	out, err := h.svc.RequestBooking(ctx, st.ID, clientip.Caller(ctx), orEmpty(req.Params.TpC), BookingRequest{
		ServiceID: b.ServiceId, ArtistID: b.ArtistId, StartsAt: b.StartsAt, AsKnownClient: b.AsKnownClient,
		Contact: Contact{Name: orEmpty(b.Name), Phone: b.Phone, Email: b.Email, Instagram: b.Instagram},
		Note:    b.Note, Locale: string(b.Locale), Website: orEmpty(b.Website),
	})
	if err == nil {
		return api.RequestBooking201JSONResponse{
			Body:    api.BookingRequested{Token: out.Token, ExpiresAt: out.ExpiresAt.UTC()},
			Headers: api.RequestBooking201ResponseHeaders{CacheControl: noStore},
		}, nil
	}
	if errors.Is(err, ErrTooManyBookings) {
		return api.RequestBooking429JSONResponse(errTooManyBookings), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.RequestBooking404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.RequestBooking409JSONResponse(answer), nil
	}
	if answer, ok := refusal(visitorContact, err); ok {
		return api.RequestBooking422JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.RequestBooking422JSONResponse(answer), nil
	}
	return nil, err
}

// GetPublicAppointment returns the session a private link opens.
func (h *Handler) GetPublicAppointment(ctx context.Context, req api.GetPublicAppointmentRequestObject) (api.GetPublicAppointmentResponseObject, error) {
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if answer, ok := refusal(notFound, err); ok {
		return linkNotFound(answer), nil
	}
	if err != nil {
		return nil, err
	}
	out, err := h.svc.PublicAppointment(ctx, st.ID, req.Token)
	if answer, ok := refusal(notFound, err); ok {
		return linkNotFound(answer), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetPublicAppointment200JSONResponse{
		Body: publicAppointmentToAPI(out), Headers: api.GetPublicAppointment200ResponseHeaders{CacheControl: noStore},
	}, nil
}

func linkNotFound(answer api.Error) api.GetPublicAppointment404JSONResponse {
	return api.GetPublicAppointment404JSONResponse{Body: answer, Headers: api.GetPublicAppointment404ResponseHeaders{CacheControl: noStore}}
}

// CancelPublicAppointment calls off the session a private link opens.
func (h *Handler) CancelPublicAppointment(ctx context.Context, req api.CancelPublicAppointmentRequestObject) (api.CancelPublicAppointmentResponseObject, error) {
	if !h.svc.cancels.Allow(clientip.Caller(ctx)) {
		return api.CancelPublicAppointment429JSONResponse(errTooManyRequests), nil
	}
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if answer, ok := refusal(notFound, err); ok {
		return api.CancelPublicAppointment404JSONResponse(answer), nil
	}
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CancelByLink(ctx, st.ID, req.Token)
	if err == nil {
		return api.CancelPublicAppointment200JSONResponse(publicAppointmentToAPI(out)), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.CancelPublicAppointment404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.CancelPublicAppointment409JSONResponse(answer), nil
	}
	return nil, err
}

func publicAppointmentToAPI(a PublicAppointment) api.PublicAppointment {
	out := api.PublicAppointment{
		Status: api.AppointmentStatus(a.Status), ServiceName: a.ServiceName, ArtistName: a.ArtistName,
		StartsAt: a.StartsAt.UTC(), EndsAt: a.EndsAt.UTC(), TimeZone: a.TimeZone,
		DepositCents: a.DepositCents, DepositPaid: a.DepositPaid, CanCancel: a.CanCancel, Form: api.FormState(a.Form),
	}
	if a.Policies != nil {
		policies := policiesToAPI(*a.Policies)
		out.Policies = &policies
	}
	return out
}

func policiesToAPI(p Policies) api.StudioPolicies {
	return api.StudioPolicies{
		Version: p.Version, Deposit: p.Deposit, Cancellation: p.Cancellation, MinAge: p.MinAge, PreCare: p.PreCare, Aftercare: p.Aftercare,
	}
}
