package agenda

import (
	"context"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/platform/clientip"
)

// GetPublicForm returns the form of the session a private link opens.
func (h *Handler) GetPublicForm(ctx context.Context, req api.GetPublicFormRequestObject) (api.GetPublicFormResponseObject, error) {
	missing := func(answer api.Error) api.GetPublicForm404JSONResponse {
		return api.GetPublicForm404JSONResponse{Body: answer, Headers: api.GetPublicForm404ResponseHeaders{CacheControl: noStore}}
	}
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if answer, ok := refusal(notFound, err); ok {
		return missing(answer), nil
	}
	if err != nil {
		return nil, err
	}
	out, err := h.svc.PublicForm(ctx, st.ID, req.Token)
	if answer, ok := refusal(notFound, err); ok {
		return missing(answer), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetPublicForm200JSONResponse{
		Body: publicFormToAPI(out), Headers: api.GetPublicForm200ResponseHeaders{CacheControl: noStore},
	}, nil
}

// SubmitPublicForm stores what a client sends through a private link.
func (h *Handler) SubmitPublicForm(ctx context.Context, req api.SubmitPublicFormRequestObject) (api.SubmitPublicFormResponseObject, error) {
	if !h.svc.forms.Allow(clientip.Caller(ctx)) {
		return api.SubmitPublicForm429JSONResponse(errTooManyRequests), nil
	}
	if req.Body == nil {
		return api.SubmitPublicForm400JSONResponse(errNoBody), nil
	}
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if answer, ok := refusal(notFound, err); ok {
		return api.SubmitPublicForm404JSONResponse(answer), nil
	}
	if err != nil {
		return nil, err
	}
	in := FormInput{Adult: req.Body.Adult != nil && *req.Body.Adult, PolicyVersion: req.Body.AcknowledgedPolicyVersion}
	if d := req.Body.Details; d != nil {
		in.Details = FormDetails{Idea: d.Idea, BudgetCents: d.BudgetCents, WidthCm: d.WidthCm, DesignNotes: d.DesignNotes}
		if p := d.Placement; p != nil {
			in.Details.Placement = &Placement{View: string(p.View), Zone: string(p.Zone), Side: string(p.Side)}
		}
	}
	out, err := h.svc.SubmitForm(ctx, st.ID, req.Token, in)
	if err == nil {
		return api.SubmitPublicForm200JSONResponse{
			Body: publicFormToAPI(out), Headers: api.SubmitPublicForm200ResponseHeaders{CacheControl: noStore},
		}, nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.SubmitPublicForm404JSONResponse(answer), nil
	}
	if answer, ok := refusal(conflict, err); ok {
		return api.SubmitPublicForm409JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.SubmitPublicForm422JSONResponse(answer), nil
	}
	return nil, err
}

// GetAppointmentForm returns what the client sent for a session, as staff.
func (h *Handler) GetAppointmentForm(ctx context.Context, req api.GetAppointmentFormRequestObject) (api.GetAppointmentFormResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetAppointmentForm401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetAppointmentForm403JSONResponse(errNoActiveStudio), nil
	}
	form, err := h.svc.AppointmentForm(ctx, p, req.AppointmentId)
	if answer, ok := refusal(notFound, err); ok {
		return api.GetAppointmentForm404JSONResponse(answer), nil
	}
	if err != nil {
		return nil, err
	}
	var out api.GetAppointmentForm200JSONResponse
	if form != nil {
		out.Form = &api.SubmittedForm{Details: detailsToAPI(form.Details), PolicyVersion: form.PolicyVersion, SubmittedAt: form.SubmittedAt.UTC()}
	}
	return out, nil
}

func publicFormToAPI(f PublicForm) api.PublicForm {
	out := api.PublicForm{State: api.FormState(f.State), Details: detailsToAPI(f.Details), PolicyVersion: f.Policies.Version}
	if f.SubmittedAt != nil {
		at := f.SubmittedAt.UTC()
		out.SubmittedAt = &at
	}
	if !f.Policies.empty() {
		policies := policiesToAPI(f.Policies)
		out.Policies = &policies
	}
	return out
}

func detailsToAPI(d FormDetails) api.FormDetails {
	out := api.FormDetails{Idea: d.Idea, BudgetCents: d.BudgetCents, WidthCm: d.WidthCm, DesignNotes: d.DesignNotes}
	if p := d.Placement; p != nil {
		out.Placement = &api.IntakePlacement{View: api.BodyView(p.View), Zone: api.Zone(p.Zone), Side: api.BodySide(p.Side)}
	}
	return out
}
