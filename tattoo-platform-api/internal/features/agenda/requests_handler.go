package agenda

import (
	"context"

	"tt-platform-api/internal/api"
)

// The studio's answers to a request, and what it tells a client by hand.

// ConfirmBooking makes a request a confirmed session.
func (h *Handler) ConfirmBooking(ctx context.Context, req api.ConfirmBookingRequestObject) (api.ConfirmBookingResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ConfirmBooking401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ConfirmBooking403JSONResponse(errNoActiveStudio), nil
	}
	out, err := h.svc.ConfirmBooking(ctx, p, req.AppointmentId)
	if err == nil {
		answer := api.ConfirmBooking200JSONResponse{Appointment: appointmentToAPI(out.Appointment)}
		if client := out.Client; client != nil {
			answer.Client = &api.ConfirmedClient{Id: client.ID, Name: client.Name, Created: out.NewClient}
		}
		return answer, nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.ConfirmBooking404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.ConfirmBooking409JSONResponse(answer), nil
	}
	return nil, err
}

// DeclineBooking turns a request down.
func (h *Handler) DeclineBooking(ctx context.Context, req api.DeclineBookingRequestObject) (api.DeclineBookingResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.DeclineBooking401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.DeclineBooking403JSONResponse(errNoActiveStudio), nil
	}
	var message *string
	if req.Body != nil {
		message = req.Body.Message
	}
	out, err := h.svc.DeclineBooking(ctx, p, req.AppointmentId, message)
	if err == nil {
		return api.DeclineBooking200JSONResponse(appointmentToAPI(out)), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.DeclineBooking404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.DeclineBooking409JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.DeclineBooking422JSONResponse(answer), nil
	}
	return nil, err
}

// OpenAppointmentMessage returns what to tell a client by hand, with a fresh private link.
func (h *Handler) OpenAppointmentMessage(ctx context.Context, req api.OpenAppointmentMessageRequestObject) (api.OpenAppointmentMessageResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.OpenAppointmentMessage401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.OpenAppointmentMessage403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.OpenAppointmentMessage400JSONResponse(errNoBody), nil
	}
	if !req.Body.Kind.Valid() {
		return api.OpenAppointmentMessage400JSONResponse(errBadKind), nil
	}
	out, err := h.svc.OpenMessage(ctx, p, req.AppointmentId, Kind(req.Body.Kind))
	if err == nil {
		return api.OpenAppointmentMessage200JSONResponse(messageToAPI(out)), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.OpenAppointmentMessage404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.OpenAppointmentMessage409JSONResponse(answer), nil
	}
	return nil, err
}

func messageToAPI(m OpenedMessage) api.AppointmentMessage {
	out := api.AppointmentMessage{Text: m.Text}
	if m.WhatsAppURL != "" {
		out.WhatsappUrl = &m.WhatsAppURL
	}
	return out
}
