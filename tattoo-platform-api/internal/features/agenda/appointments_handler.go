package agenda

import (
	"context"
	"errors"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/platform/contact"
)

// The operations on sessions, for any of the staff and any artist, and for a guest on their own.

// ListAgenda lists the sessions and the time off between two instants.
func (h *Handler) ListAgenda(ctx context.Context, req api.ListAgendaRequestObject) (api.ListAgendaResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListAgenda401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListAgenda403JSONResponse(errNoActiveStudio), nil
	}
	out, err := h.svc.Agenda(ctx, p, req.Params.From, req.Params.To, req.Params.ArtistId)
	if err == nil {
		return api.ListAgenda200JSONResponse(agendaToAPI(out)), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.ListAgenda404JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.ListAgenda422JSONResponse(answer), nil
	}
	return nil, err
}

// CreateAppointment books a session.
func (h *Handler) CreateAppointment(ctx context.Context, req api.CreateAppointmentRequestObject) (api.CreateAppointmentResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CreateAppointment401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CreateAppointment403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.CreateAppointment400JSONResponse(errNoBody), nil
	}
	b := req.Body
	in := AppointmentInput{
		ArtistID: b.ArtistId, ServiceID: b.ServiceId, ServiceName: b.ServiceName, StartsAt: b.StartsAt, DurationMinutes: b.DurationMinutes,
		PriceCents: b.PriceCents, DepositCents: b.DepositCents, ClientID: b.ClientId, IntakeID: b.IntakeId, InternalNote: b.InternalNote,
		Quiet: quiet(b.NotifyClient),
	}
	if c := b.Contact; c != nil {
		in.Contact = &Contact{Name: c.Name, Phone: c.Phone, Email: c.Email, Instagram: c.Instagram}
	}
	out, err := h.svc.CreateAppointment(ctx, p, in)
	if err == nil {
		return api.CreateAppointment201JSONResponse(savedToAPI(out)), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.CreateAppointment404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.CreateAppointment409JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.CreateAppointment422JSONResponse(answer), nil
	}
	return nil, err
}

// GetAppointment returns one session.
func (h *Handler) GetAppointment(ctx context.Context, req api.GetAppointmentRequestObject) (api.GetAppointmentResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetAppointment401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetAppointment403JSONResponse(errNoActiveStudio), nil
	}
	out, err := h.svc.Appointment(ctx, p, req.AppointmentId)
	if err == nil {
		return api.GetAppointment200JSONResponse(appointmentToAPI(out)), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.GetAppointment404JSONResponse(answer), nil
	}
	return nil, err
}

// UpdateAppointment changes a session's note and money.
func (h *Handler) UpdateAppointment(ctx context.Context, req api.UpdateAppointmentRequestObject) (api.UpdateAppointmentResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdateAppointment401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdateAppointment403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.UpdateAppointment400JSONResponse(errNoBody), nil
	}
	out, err := h.svc.UpdateAppointment(ctx, p, req.AppointmentId, AppointmentUpdate{
		InternalNote: req.Body.InternalNote, PriceCents: req.Body.PriceCents, DepositCents: req.Body.DepositCents, DepositPaid: req.Body.DepositPaid,
	})
	if err == nil {
		return api.UpdateAppointment200JSONResponse(appointmentToAPI(out)), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.UpdateAppointment404JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.UpdateAppointment422JSONResponse(answer), nil
	}
	return nil, err
}

// MoveAppointment gives a session a new time and maybe another artist.
func (h *Handler) MoveAppointment(ctx context.Context, req api.MoveAppointmentRequestObject) (api.MoveAppointmentResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.MoveAppointment401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.MoveAppointment403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.MoveAppointment400JSONResponse(errNoBody), nil
	}
	out, err := h.svc.MoveAppointment(ctx, p, req.AppointmentId, MoveInput{
		StartsAt: req.Body.StartsAt, DurationMinutes: req.Body.DurationMinutes, ArtistID: req.Body.ArtistId, Quiet: quiet(req.Body.NotifyClient),
	})
	if err == nil {
		return api.MoveAppointment200JSONResponse(savedToAPI(out)), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.MoveAppointment404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.MoveAppointment409JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.MoveAppointment422JSONResponse(answer), nil
	}
	return nil, err
}

// CancelAppointment calls off a session.
func (h *Handler) CancelAppointment(ctx context.Context, req api.CancelAppointmentRequestObject) (api.CancelAppointmentResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CancelAppointment401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CancelAppointment403JSONResponse(errNoActiveStudio), nil
	}
	var notify *bool
	if req.Body != nil {
		notify = req.Body.NotifyClient
	}
	out, err := h.svc.CancelAppointment(ctx, p, req.AppointmentId, quiet(notify))
	if err == nil {
		return api.CancelAppointment200JSONResponse(appointmentToAPI(out)), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.CancelAppointment404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.CancelAppointment409JSONResponse(answer), nil
	}
	return nil, err
}

// SetAppointmentOutcome says how a session ended.
func (h *Handler) SetAppointmentOutcome(ctx context.Context, req api.SetAppointmentOutcomeRequestObject) (api.SetAppointmentOutcomeResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.SetAppointmentOutcome401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.SetAppointmentOutcome403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.SetAppointmentOutcome400JSONResponse(errNoBody), nil
	}
	out, err := h.svc.SetOutcome(ctx, p, req.AppointmentId, string(req.Body.Outcome), req.Body.ValueCents)
	if err == nil {
		return api.SetAppointmentOutcome200JSONResponse(appointmentToAPI(out)), nil
	}
	if errors.Is(err, ErrInvalidOutcome) {
		return api.SetAppointmentOutcome400JSONResponse(errBadOutcome), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.SetAppointmentOutcome404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.SetAppointmentOutcome409JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.SetAppointmentOutcome422JSONResponse(answer), nil
	}
	return nil, err
}

// quiet says staff asked for the client to get no mail; notifyClient left out is a mail.
func quiet(notifyClient *bool) bool { return notifyClient != nil && !*notifyClient }

func agendaToAPI(a Agenda) api.Agenda {
	out := api.Agenda{
		TimeZone: a.TimeZone, Artists: make([]api.AgendaArtist, 0, len(a.Artists)), Appointments: appointmentsToAPI(a.Appointments),
		Busy: make([]api.BusyBlock, 0, len(a.Busy)), Requests: appointmentsToAPI(a.Requests),
		NeedsOutcome: appointmentsToAPI(a.NeedsOutcome), RemindersToSend: a.RemindersToSend,
	}
	if a.BookingPause != "" {
		why := api.BookingPauseReason(a.BookingPause)
		out.BookingPauseReason = &why
	}
	if country := contact.CountryIn(a.TimeZone); country.Prefix() != "" {
		out.PhoneCountry = &api.IntakePhoneCountry{Prefix: country.Prefix(), National: country.National()}
	}
	for _, artist := range a.Artists {
		out.Artists = append(out.Artists, artistToAPI(artist))
	}
	for _, b := range a.Busy {
		out.Busy = append(out.Busy, busyToAPI(b))
	}
	if a.Occupied != nil {
		occupied := make([]api.OccupiedTime, 0, len(a.Occupied))
		for _, o := range a.Occupied {
			occupied = append(occupied, api.OccupiedTime{ArtistName: o.ArtistName, StartsAt: o.StartsAt, EndsAt: o.EndsAt})
		}
		out.Occupied = &occupied
	}
	return out
}

func appointmentsToAPI(list []Appointment) []api.Appointment {
	out := make([]api.Appointment, 0, len(list))
	for i := range list {
		out = append(out, appointmentToAPI(list[i]))
	}
	return out
}

func savedToAPI(s Saved) api.AppointmentSaved {
	out := api.AppointmentSaved{Appointment: appointmentToAPI(s.Appointment), Warnings: make([]api.AppointmentWarning, 0, len(s.Warnings))}
	for _, w := range s.Warnings {
		out.Warnings = append(out.Warnings, api.AppointmentWarning(w))
	}
	return out
}

func appointmentToAPI(a Appointment) api.Appointment {
	out := api.Appointment{
		Id: a.ID, ArtistId: a.ArtistID, ServiceId: a.ServiceID, ServiceName: a.ServiceName, PriceCents: a.PriceCents, PriceFrom: a.PriceFrom,
		DepositCents: a.DepositCents, DepositPaid: a.DepositPaid, StartsAt: a.StartsAt, EndsAt: a.EndsAt,
		Status: api.AppointmentStatus(a.Status), Conflict: a.Conflict, ClientNote: a.ClientNote, InternalNote: a.InternalNote,
		IntakeId: a.IntakeID, Revision: a.Revision, ExpiresAt: a.ExpiresAt, ContactByHand: a.ContactByHand,
	}
	if a.Client != nil {
		out.Client = &api.ClientRef{Id: a.Client.ID, Name: a.Client.Name}
	}
	if a.Contact != nil {
		out.Contact = &api.AppointmentContact{Name: a.Contact.Name, Phone: a.Contact.Phone, Email: a.Contact.Email, Instagram: a.Contact.Instagram}
	}
	if a.WhatsAppURL != "" {
		out.WhatsappUrl = &a.WhatsAppURL
	}
	return out
}
