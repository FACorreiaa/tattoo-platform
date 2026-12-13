package consent

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
)

// Handler serves the consent and unsubscribe operations; httpx delegates to it. For the
// member operations the access guard has already applied the role rule and the stale-tab
// rule, and the tenant comes from the principal. The public unsubscribe operations never
// read the principal: their studio comes from the token.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var (
	errUnauthenticated     = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio      = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errClientNotFound      = api.Error{Code: "client_not_found", Message: "no such client"}
	errNoBody              = api.Error{Code: "invalid_request", Message: "a body is required"}
	errUnsubscribeNotFound = api.Error{Code: "unsubscribe_not_found", Message: "no such unsubscribe link"}
)

// recordErrors is the 422 for each refusal of a record: one code per reason, so clients
// switch on the code alone.
var recordErrors = []struct {
	err  error
	body api.Error
}{
	{ErrBadChannel, api.Error{Code: "invalid_consent_channel", Message: "channel must be email or whatsapp"}},
	{ErrBadStatus, api.Error{Code: "invalid_consent_status", Message: "status must be granted or withdrawn"}},
	{ErrBadProof, api.Error{Code: "invalid_proof", Message: "proof must be 3 to 500 characters"}},
}

// principal returns the caller and whether they are signed in, and whether they have an
// active studio.
func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

// GetClientConsents returns a client's current consent per channel and its history.
func (h *Handler) GetClientConsents(ctx context.Context, req api.GetClientConsentsRequestObject) (api.GetClientConsentsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetClientConsents401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetClientConsents403JSONResponse(errNoActiveStudio), nil
	}
	cur, hist, err := h.svc.CurrentAndHistory(ctx, p, req.ClientId)
	switch {
	case err == nil:
		out := api.GetClientConsents200JSONResponse{
			Current: api.CurrentConsents{Email: recordPtr(cur, ChannelEmail), Whatsapp: recordPtr(cur, ChannelWhatsApp)},
			History: api.ConsentRecordList{Items: make([]api.ConsentRecord, 0, len(hist)), Total: len(hist)},
		}
		for _, r := range hist {
			out.History.Items = append(out.History.Items, recordToAPI(r))
		}
		return out, nil
	case errors.Is(err, ErrNotFound):
		return api.GetClientConsents404JSONResponse(errClientNotFound), nil
	default:
		return nil, err
	}
}

// RecordClientConsent appends a consent decision for a client's channel.
func (h *Handler) RecordClientConsent(ctx context.Context, req api.RecordClientConsentRequestObject) (api.RecordClientConsentResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.RecordClientConsent401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.RecordClientConsent403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.RecordClientConsent400JSONResponse(errNoBody), nil
	}
	r, err := h.svc.Record(ctx, p, req.ClientId, req.Body.Channel, req.Body.Status, req.Body.Proof)
	for _, m := range recordErrors {
		if errors.Is(err, m.err) {
			return api.RecordClientConsent422JSONResponse(m.body), nil
		}
	}
	switch {
	case err == nil:
		return api.RecordClientConsent201JSONResponse(recordToAPI(r)), nil
	case errors.Is(err, ErrNotFound):
		return api.RecordClientConsent404JSONResponse(errClientNotFound), nil
	default:
		return nil, err
	}
}

// GetUnsubscribe says what an unsubscribe link is for. Public and read-only.
func (h *Handler) GetUnsubscribe(ctx context.Context, req api.GetUnsubscribeRequestObject) (api.GetUnsubscribeResponseObject, error) {
	u, err := h.svc.LookupUnsubscribe(ctx, req.Token)
	switch {
	case err == nil:
		return api.GetUnsubscribe200JSONResponse(unsubscribeToAPI(u)), nil
	case errors.Is(err, ErrTokenNotFound):
		return api.GetUnsubscribe404JSONResponse(errUnsubscribeNotFound), nil
	default:
		return nil, err
	}
}

// Unsubscribe withdraws consent through a link. Public. The body (a one-click form, or
// none) is ignored: the token in the path is the authority.
func (h *Handler) Unsubscribe(ctx context.Context, req api.UnsubscribeRequestObject) (api.UnsubscribeResponseObject, error) {
	u, err := h.svc.Unsubscribe(ctx, req.Token)
	switch {
	case err == nil:
		return api.Unsubscribe200JSONResponse(unsubscribeToAPI(u)), nil
	case errors.Is(err, ErrTokenNotFound):
		return api.Unsubscribe404JSONResponse(errUnsubscribeNotFound), nil
	default:
		return nil, err
	}
}

func recordToAPI(r Record) api.ConsentRecord {
	return api.ConsentRecord{
		Id: r.ID, Channel: api.ConsentChannel(r.Channel), Status: api.ConsentStatus(r.Status), Proof: r.Proof,
		WordingVersion: r.WordingVersion, RecordedBy: r.RecordedBy, CreatedAt: r.CreatedAt,
	}
}

func recordPtr(cur map[Channel]Record, ch Channel) *api.ConsentRecord {
	r, ok := cur[ch]
	if !ok {
		return nil
	}
	out := recordToAPI(r)
	return &out
}

func unsubscribeToAPI(u Unsubscribe) api.UnsubscribeState {
	return api.UnsubscribeState{StudioName: u.StudioName, Channel: api.ConsentChannel(u.Channel), Done: u.Done}
}
