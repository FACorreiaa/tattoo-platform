package intake

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/clientip"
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
	errIncomplete       = api.Error{Code: "invalid_request", Message: "send excludedStyleIds, excludedZones, acceptsCoverUps and budgetOptionsCents"}
	errUnknownZone      = api.Error{Code: "invalid_request", Message: "excludedZones names a zone that does not exist"}
	errInvalidStyle     = api.Error{Code: "invalid_style", Message: "excluded styles must be active styles of the studio"}
	errInvalidZone      = api.Error{Code: "invalid_zone", Message: "no such zone"}
	errInvalidMinimum   = api.Error{Code: "invalid_minimum", Message: "the minimum is 0 to 1000000 cents"}
	errInvalidReplyDays = api.Error{Code: "invalid_reply_days", Message: "the reply time is 1 to 30 days"}
	errInvalidOptions   = api.Error{Code: "invalid_budget_options", Message: "send no amounts, or 2 to 4 ascending ones from the minimum to 10000000 cents"}
	errInvalidPrivacy   = api.Error{Code: "invalid_privacy_text", Message: "the privacy text is at most 5000 characters, with no control characters but line breaks"}

	errSessionInvalid  = api.Error{Code: "intake_session_invalid", Message: "the form has expired, start again"}
	errTooManySessions = api.Error{Code: "too_many_sessions", Message: "too many attempts, try again later"}
	errTooManyIntakes  = api.Error{Code: "too_many_intakes", Message: "too many attempts, try again later"}
	errNoBody          = api.Error{Code: "invalid_request", Message: "a body is required"}
	errBadKind         = api.Error{Code: "invalid_request", Message: "kind is reference or croqui"}
	errBadType         = api.Error{Code: "invalid_media_type", Message: "send a JPEG, PNG or WebP image, a PNG for a croqui"}
	errBadSize         = api.Error{Code: "invalid_media_size", Message: "the image must be at most 10 MiB"}
	errTooManyUploads  = api.Error{Code: "too_many_uploads", Message: "no more images can be added"}
	errUnavailable     = api.Error{Code: "uploads_unavailable", Message: "uploads are not available right now"}
	errMediaNotFound   = api.Error{Code: "media_not_found", Message: "no such media"}
	errNotSent         = api.Error{Code: "upload_incomplete", Message: "the file has not been fully uploaded"}

	errIntakeNotFound    = api.Error{Code: "intake_not_found", Message: "no such request"}
	errIntakeHasClient   = api.Error{Code: "intake_has_client", Message: "the request belongs to a client"}
	errInvalidTransition = api.Error{Code: "invalid_transition", Message: "the request cannot move to this status"}
	errInvalidCursor     = api.Error{Code: "invalid_cursor", Message: "start again from the first page"}
	errUnknownStatus     = api.Error{Code: "invalid_request", Message: "status is new, replied, booked or archived"}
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
		BudgetOptionsCents: append([]int32{}, r.BudgetOptionsCents...), PrivacyText: r.PrivacyText,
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
	// cover-up, lift every exclusion or take the amounts away.
	b := req.Body
	if b == nil || b.ExcludedStyleIds == nil || b.ExcludedZones == nil || b.AcceptsCoverUps == nil || b.BudgetOptionsCents == nil {
		return api.UpdateIntakeRules400JSONResponse(errIncomplete), nil
	}
	in := Rules{
		ExcludedStyleIDs: b.ExcludedStyleIds, AcceptsCoverUps: *b.AcceptsCoverUps, ReplyDays: b.ReplyDays,
		BudgetOptionsCents: b.BudgetOptionsCents, PrivacyText: b.PrivacyText,
	}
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
	case errors.Is(err, ErrInvalidBudgetOptions):
		return api.UpdateIntakeRules422JSONResponse(errInvalidOptions), nil
	case errors.Is(err, ErrInvalidPrivacyText):
		return api.UpdateIntakeRules422JSONResponse(errInvalidPrivacy), nil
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
	country, err := h.svc.country(ctx, st.ID)
	if err != nil {
		return nil, err
	}
	out := api.GetPublicIntake200JSONResponse{
		StudioName: st.Name, Locale: st.DefaultLocale, Styles: make([]api.IntakeStyle, 0, len(styles)),
		ExcludedZones: zonesToAPI(rules.ExcludedZones), AcceptsCoverUps: rules.AcceptsCoverUps,
		MinSessionCents: rules.MinSessionCents, ReplyDays: rules.ReplyDays,
		BudgetOptionsCents: append([]int32{}, rules.BudgetOptionsCents...), PrivacyText: rules.PrivacyText,
		Currency: api.PublicIntakeCurrencyEUR,
		Chat:     false, // no chat yet
	}
	if country.Prefix() != "" {
		out.PhoneCountry = &api.IntakePhoneCountry{Prefix: country.Prefix(), National: country.National()}
	}
	for _, s := range styles {
		out.Styles = append(out.Styles, api.IntakeStyle{Id: s.ID, Name: s.Name, GroupName: s.GroupName})
	}
	return out, nil
}

// StartIntakeSession starts a visitor's draft at the slug's studio.
func (h *Handler) StartIntakeSession(ctx context.Context, req api.StartIntakeSessionRequestObject) (api.StartIntakeSessionResponseObject, error) {
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if errors.Is(err, tenancy.ErrStudioNotFound) {
		return api.StartIntakeSession404JSONResponse(errStudioNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	raw, expiresAt, err := h.svc.StartSession(ctx, st.ID, callerBucket(ctx))
	if errors.Is(err, ErrTooManySessions) {
		return api.StartIntakeSession429JSONResponse(errTooManySessions), nil
	}
	if err != nil {
		return nil, err
	}
	return api.StartIntakeSession201JSONResponse{Token: raw, ExpiresAt: expiresAt}, nil
}

// sessionToken is the X-Tp-Intake header, "" when it was not sent.
func sessionToken(h *api.IntakeToken) string {
	if h == nil {
		return ""
	}
	return *h
}

// CreateIntakeUpload starts a visitor's upload.
func (h *Handler) CreateIntakeUpload(ctx context.Context, req api.CreateIntakeUploadRequestObject) (api.CreateIntakeUploadResponseObject, error) {
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if errors.Is(err, tenancy.ErrStudioNotFound) {
		return api.CreateIntakeUpload404JSONResponse(errStudioNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return api.CreateIntakeUpload400JSONResponse(errNoBody), nil
	}
	up, err := h.svc.createUpload(ctx, st.ID, sessionToken(req.Params.XTpIntake),
		string(req.Body.Kind), req.Body.ContentType, req.Body.Bytes)
	switch {
	case err == nil:
		return api.CreateIntakeUpload201JSONResponse{
			MediaId: up.MediaID, UploadUrl: up.URL, UploadHeaders: up.Headers, ExpiresAt: up.ExpiresAt,
		}, nil
	case errors.Is(err, ErrSessionInvalid):
		return api.CreateIntakeUpload401JSONResponse(errSessionInvalid), nil
	case errors.Is(err, ErrInvalidKind):
		return api.CreateIntakeUpload400JSONResponse(errBadKind), nil
	case errors.Is(err, ErrInvalidType):
		return api.CreateIntakeUpload422JSONResponse(errBadType), nil
	case errors.Is(err, ErrInvalidSize):
		return api.CreateIntakeUpload422JSONResponse(errBadSize), nil
	case errors.Is(err, ErrTooManyUploads):
		return api.CreateIntakeUpload429JSONResponse(errTooManyUploads), nil
	case errors.Is(err, ErrUnavailable):
		return api.CreateIntakeUpload503JSONResponse(errUnavailable), nil
	}
	return nil, err
}

// CompleteIntakeUpload checks a visitor's file arrived and queues its variants.
func (h *Handler) CompleteIntakeUpload(ctx context.Context, req api.CompleteIntakeUploadRequestObject) (api.CompleteIntakeUploadResponseObject, error) {
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if errors.Is(err, tenancy.ErrStudioNotFound) {
		return api.CompleteIntakeUpload404JSONResponse(errStudioNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	state, err := h.svc.completeUpload(ctx, st.ID, sessionToken(req.Params.XTpIntake), req.MediaId)
	switch {
	case err == nil:
		return api.CompleteIntakeUpload202JSONResponse{State: api.IntakeUploadStateState(state)}, nil
	case errors.Is(err, ErrSessionInvalid):
		return api.CompleteIntakeUpload401JSONResponse(errSessionInvalid), nil
	case errors.Is(err, ErrMediaNotFound):
		return api.CompleteIntakeUpload404JSONResponse(errMediaNotFound), nil
	case errors.Is(err, ErrIncomplete):
		return api.CompleteIntakeUpload422JSONResponse(errNotSent), nil
	}
	return nil, err
}

// SubmitIntake turns a visitor's draft into a lead. The answer says nothing about who the
// visitor is.
func (h *Handler) SubmitIntake(ctx context.Context, req api.SubmitIntakeRequestObject) (api.SubmitIntakeResponseObject, error) {
	st, err := h.ten.PublicStudio(ctx, req.Slug)
	if errors.Is(err, tenancy.ErrStudioNotFound) {
		return api.SubmitIntake404JSONResponse(errStudioNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return api.SubmitIntake400JSONResponse(errNoBody), nil
	}
	var cookie string
	if req.Params.TpC != nil {
		cookie = *req.Params.TpC
	}
	replyDays, err := h.svc.submit(ctx, st.ID, sessionToken(req.Params.XTpIntake), callerBucket(ctx), cookie, *req.Body)
	var no *refusal
	switch {
	case err == nil:
		return api.SubmitIntake201JSONResponse{ReplyDays: replyDays}, nil
	case errors.As(err, &no) && no.Code == "invalid_request":
		return api.SubmitIntake400JSONResponse(*no), nil
	case errors.As(err, &no):
		return api.SubmitIntake422JSONResponse(*no), nil
	case errors.Is(err, ErrSessionInvalid):
		return api.SubmitIntake401JSONResponse(errSessionInvalid), nil
	case errors.Is(err, ErrTooManyIntakes):
		return api.SubmitIntake429JSONResponse(errTooManyIntakes), nil
	}
	return nil, err
}

// ListIntakes returns a page of the lead inbox, as staff.
func (h *Handler) ListIntakes(ctx context.Context, req api.ListIntakesRequestObject) (api.ListIntakesResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListIntakes401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListIntakes403JSONResponse(errNoActiveStudio), nil
	}
	var status, cursor string
	var limit int
	if st := req.Params.Status; st != nil {
		if !st.Valid() {
			return api.ListIntakes400JSONResponse(errUnknownStatus), nil
		}
		status = string(*st)
	}
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	page, err := h.svc.list(ctx, p, status, cursor, limit)
	if errors.Is(err, ErrInvalidCursor) {
		return api.ListIntakes400JSONResponse(errInvalidCursor), nil
	}
	if err != nil {
		return nil, err
	}
	return api.ListIntakes200JSONResponse(page), nil
}

// GetIntake returns one lead, as staff.
func (h *Handler) GetIntake(ctx context.Context, req api.GetIntakeRequestObject) (api.GetIntakeResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetIntake401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetIntake403JSONResponse(errNoActiveStudio), nil
	}
	in, err := h.svc.get(ctx, p, req.IntakeId)
	if errors.Is(err, ErrIntakeNotFound) {
		return api.GetIntake404JSONResponse(errIntakeNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetIntake200JSONResponse(in), nil
}

// SetIntakeStatus moves a lead to another status, as staff.
func (h *Handler) SetIntakeStatus(ctx context.Context, req api.SetIntakeStatusRequestObject) (api.SetIntakeStatusResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.SetIntakeStatus401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.SetIntakeStatus403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil || !req.Body.Status.Valid() {
		return api.SetIntakeStatus400JSONResponse(errUnknownStatus), nil
	}
	in, err := h.svc.setStatus(ctx, p, req.IntakeId, string(req.Body.Status))
	switch {
	case err == nil:
		return api.SetIntakeStatus200JSONResponse(in), nil
	case errors.Is(err, ErrIntakeNotFound):
		return api.SetIntakeStatus404JSONResponse(errIntakeNotFound), nil
	case errors.Is(err, ErrInvalidTransition):
		return api.SetIntakeStatus409JSONResponse(errInvalidTransition), nil
	}
	return nil, err
}

// ConvertIntake makes a lead's sender a client, as staff.
func (h *Handler) ConvertIntake(ctx context.Context, req api.ConvertIntakeRequestObject) (api.ConvertIntakeResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ConvertIntake401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ConvertIntake403JSONResponse(errNoActiveStudio), nil
	}
	out, err := h.svc.convert(ctx, p, req.IntakeId)
	if errors.Is(err, ErrIntakeNotFound) {
		return api.ConvertIntake404JSONResponse(errIntakeNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	return api.ConvertIntake200JSONResponse(out), nil
}

// DeleteIntake erases a lead that has no client, as staff.
func (h *Handler) DeleteIntake(ctx context.Context, req api.DeleteIntakeRequestObject) (api.DeleteIntakeResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.DeleteIntake401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.DeleteIntake403JSONResponse(errNoActiveStudio), nil
	}
	err := h.svc.erase(ctx, p, req.IntakeId)
	switch {
	case err == nil:
		return api.DeleteIntake204Response{}, nil
	case errors.Is(err, ErrIntakeNotFound):
		return api.DeleteIntake404JSONResponse(errIntakeNotFound), nil
	case errors.Is(err, ErrIntakeHasClient):
		return api.DeleteIntake409JSONResponse(errIntakeHasClient), nil
	}
	return nil, err
}

// callerBucket is the caller's rate-limit key; callers whose address is unknown share one.
func callerBucket(ctx context.Context) string {
	if bucket := clientip.Bucket(clientip.From(ctx)); bucket != "" {
		return bucket
	}
	return clientip.From(ctx)
}
