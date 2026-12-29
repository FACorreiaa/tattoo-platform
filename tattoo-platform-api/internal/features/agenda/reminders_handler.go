package agenda

import (
	"context"

	"tt-platform-api/internal/api"
)

// The reminders staff send by hand.

// ListReminderQueue lists them.
func (h *Handler) ListReminderQueue(ctx context.Context, _ api.ListReminderQueueRequestObject) (api.ListReminderQueueResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListReminderQueue401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListReminderQueue403JSONResponse(errNoActiveStudio), nil
	}
	queue, err := h.svc.ReminderQueue(ctx, p)
	if err != nil {
		return nil, err
	}
	out := api.ListReminderQueue200JSONResponse{TimeZone: queue.TimeZone, Reminders: make([]api.Reminder, 0, len(queue.Reminders))}
	for i := range queue.Reminders {
		r := &queue.Reminders[i]
		card := api.Reminder{
			Id: r.ID, Kind: api.ReminderKind(r.Kind), AppointmentId: r.AppointmentID, ArtistId: r.ArtistID, ClientName: r.ClientName,
			ServiceName: r.ServiceName, StartsAt: r.StartsAt, EndsAt: r.EndsAt,
		}
		if r.Phone != "" {
			card.Phone = &r.Phone
		}
		if r.Instagram != "" {
			card.Instagram = &r.Instagram
		}
		out.Reminders = append(out.Reminders, card)
	}
	return out, nil
}

// OpenReminder returns what to send for a reminder by hand, with a fresh private link.
func (h *Handler) OpenReminder(ctx context.Context, req api.OpenReminderRequestObject) (api.OpenReminderResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.OpenReminder401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.OpenReminder403JSONResponse(errNoActiveStudio), nil
	}
	out, err := h.svc.OpenReminder(ctx, p, req.ReminderId)
	if err == nil {
		return api.OpenReminder200JSONResponse(messageToAPI(out)), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.OpenReminder404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.OpenReminder409JSONResponse(answer), nil
	}
	return nil, err
}

// MarkReminder says what staff did with a reminder.
func (h *Handler) MarkReminder(ctx context.Context, req api.MarkReminderRequestObject) (api.MarkReminderResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.MarkReminder401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.MarkReminder403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.MarkReminder400JSONResponse(errNoBody), nil
	}
	if !req.Body.State.Valid() {
		return api.MarkReminder400JSONResponse(errBadMark), nil
	}
	err := h.svc.MarkReminder(ctx, p, req.ReminderId, string(req.Body.State))
	if err == nil {
		return api.MarkReminder204Response{}, nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.MarkReminder404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.MarkReminder409JSONResponse(answer), nil
	}
	return nil, err
}
