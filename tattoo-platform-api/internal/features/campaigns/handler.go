package campaigns

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
)

// Handler serves the campaign operations; httpx delegates to it. The access guard has
// already refused guests (every operation is staff only) and applied the stale-tab rule.
// The tenant always comes from the principal, never from the request.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var (
	errUnauthenticated  = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio   = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errNoBody           = api.Error{Code: "invalid_request", Message: "a body is required"}
	errCampaignNotFound = api.Error{Code: "campaign_not_found", Message: "no such campaign"}
	errMessageNotFound  = api.Error{Code: "message_not_found", Message: "no such message"}
	errAlreadySent      = api.Error{Code: "campaign_already_sent", Message: "the campaign is sent already"}
	errMessageNotQueued = api.Error{Code: "message_not_queued", Message: "the message is not a queued WhatsApp message"}
	errConsentWithdrawn = api.Error{Code: "consent_withdrawn", Message: "the client withdrew WhatsApp consent; skip the message instead"}
	errBadMessageStatus = api.Error{Code: "invalid_message_status", Message: "status must be sent or skipped"}
	errBadKind          = api.Error{Code: "invalid_campaign_kind", Message: "kind must be promo, promo_reminder, new_post or guest_spot"}
	errBadChannel       = api.Error{Code: "invalid_campaign_channel", Message: "channel must be email or whatsapp"}
	errSpotNotAnnounced = api.Error{Code: "spot_not_announceable", Message: "a guest_spot campaign needs a confirmed, announced guest spot of this studio"}
)

// campaignErrors is the 422 for each refusal of a campaign: one code per reason, so
// clients switch on the code alone. ErrUnknownPlaceholder is mapped apart, with its name
// in the message.
var campaignErrors = []struct {
	err  error
	body api.Error
}{
	{ErrBadKind, errBadKind},
	{ErrBadChannel, errBadChannel},
	{ErrBadName, api.Error{Code: "invalid_name", Message: "name must be 1 to 80 characters"}},
	{ErrBadSubject, api.Error{Code: "invalid_subject", Message: "an email needs a subject of 1 to 200 characters, on one line"}},
	{ErrBadBody, api.Error{Code: "invalid_body", Message: "body must be 1 to 2000 characters"}},
	{ErrBadLink, api.Error{Code: "invalid_link", Message: "linkUrl must be an https URL"}},
	{ErrBadAudience, api.Error{Code: "invalid_audience", Message: "the audience needs a tier of this studio, or includeUntiered"}},
	{ErrTierPlaceholderNeedsTiers, api.Error{Code: "tier_placeholder_needs_tiers", Message: "{tier} and {discount} need an audience without untiered clients"}},
	{ErrDiscountPlaceholderNeedsDiscount, api.Error{Code: "discount_placeholder_needs_discount", Message: "{discount} needs every tier of the audience to give a discount above 0%"}},
	{ErrGuestPlaceholderNeedsSpot, api.Error{Code: "guest_placeholder_needs_spot", Message: "{guest} and {dates} are for guest_spot campaigns"}},
	{ErrLinkNeeded, api.Error{Code: "link_needed", Message: "new_post campaigns and {link} need linkUrl"}},
	{ErrSpotNotAnnounceable, errSpotNotAnnounced},
}

// campaignError returns the 422 body for err, if it is a refusal of the campaign.
func campaignError(err error) (api.Error, bool) {
	var u ErrUnknownPlaceholder
	if errors.As(err, &u) {
		return api.Error{Code: "unknown_placeholder", Message: "unknown placeholder {" + u.Name + "}"}, true
	}
	for _, m := range campaignErrors {
		if errors.Is(err, m.err) {
			return m.body, true
		}
	}
	return api.Error{}, false
}

// principal returns the caller and whether they are signed in, and whether they have an
// active studio.
func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

// GetCampaignDefaults returns the starting text of a kind and channel.
func (h *Handler) GetCampaignDefaults(ctx context.Context, req api.GetCampaignDefaultsRequestObject) (api.GetCampaignDefaultsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetCampaignDefaults401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetCampaignDefaults403JSONResponse(errNoActiveStudio), nil
	}
	t, err := h.svc.Defaults(ctx, p, req.Params.Kind, req.Params.Channel)
	switch {
	case err == nil:
		return api.GetCampaignDefaults200JSONResponse{Subject: optional(t.Subject), Body: t.Body}, nil
	case errors.Is(err, ErrBadKind):
		return api.GetCampaignDefaults422JSONResponse(errBadKind), nil
	case errors.Is(err, ErrBadChannel):
		return api.GetCampaignDefaults422JSONResponse(errBadChannel), nil
	default:
		return nil, err
	}
}

// ListCampaigns lists the studio's campaigns, newest first.
func (h *Handler) ListCampaigns(ctx context.Context, _ api.ListCampaignsRequestObject) (api.ListCampaignsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListCampaigns401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListCampaigns403JSONResponse(errNoActiveStudio), nil
	}
	list, err := h.svc.List(ctx, p)
	if err != nil {
		return nil, err
	}
	out := api.ListCampaigns200JSONResponse{Items: make([]api.Campaign, 0, len(list)), Total: len(list)}
	for i := range list {
		out.Items = append(out.Items, campaignToAPI(&list[i].Campaign, list[i].Counts))
	}
	return out, nil
}

// CreateCampaign saves a draft.
func (h *Handler) CreateCampaign(ctx context.Context, req api.CreateCampaignRequestObject) (api.CreateCampaignResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CreateCampaign401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CreateCampaign403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.CreateCampaign400JSONResponse(errNoBody), nil
	}
	c, err := h.svc.Create(ctx, p, inputFromAPI(req.Body))
	if body, ok := campaignError(err); ok {
		return api.CreateCampaign422JSONResponse(body), nil
	}
	if err != nil {
		return nil, err
	}
	return api.CreateCampaign201JSONResponse(campaignToAPI(&c, Counts{})), nil
}

// GetCampaign returns one campaign with its message counts.
func (h *Handler) GetCampaign(ctx context.Context, req api.GetCampaignRequestObject) (api.GetCampaignResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetCampaign401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetCampaign403JSONResponse(errNoActiveStudio), nil
	}
	c, err := h.svc.Get(ctx, p, req.CampaignId)
	switch {
	case err == nil:
		return api.GetCampaign200JSONResponse(campaignToAPI(&c.Campaign, c.Counts)), nil
	case errors.Is(err, ErrNotFound):
		return api.GetCampaign404JSONResponse(errCampaignNotFound), nil
	default:
		return nil, err
	}
}

// UpdateCampaign replaces a draft's fields.
func (h *Handler) UpdateCampaign(ctx context.Context, req api.UpdateCampaignRequestObject) (api.UpdateCampaignResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdateCampaign401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdateCampaign403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.UpdateCampaign400JSONResponse(errNoBody), nil
	}
	c, err := h.svc.Update(ctx, p, req.CampaignId, inputFromAPI(req.Body))
	if body, ok := campaignError(err); ok {
		return api.UpdateCampaign422JSONResponse(body), nil
	}
	switch {
	case err == nil:
		return api.UpdateCampaign200JSONResponse(campaignToAPI(&c, Counts{})), nil
	case errors.Is(err, ErrNotFound):
		return api.UpdateCampaign404JSONResponse(errCampaignNotFound), nil
	case errors.Is(err, ErrAlreadySent):
		return api.UpdateCampaign409JSONResponse(errAlreadySent), nil
	default:
		return nil, err
	}
}

// PreviewCampaign counts who a send would reach now and renders a sample.
func (h *Handler) PreviewCampaign(ctx context.Context, req api.PreviewCampaignRequestObject) (api.PreviewCampaignResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.PreviewCampaign401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.PreviewCampaign403JSONResponse(errNoActiveStudio), nil
	}
	pv, err := h.svc.Preview(ctx, p, req.CampaignId)
	switch {
	case err == nil:
		out := api.PreviewCampaign200JSONResponse{
			Eligible:       pv.Eligible,
			Excluded:       api.CampaignExcluded{NoConsent: pv.Excluded.NoConsent, NoContact: pv.Excluded.NoContact},
			MissingTierIds: pv.MissingTierIDs,
		}
		if s := pv.Sample; s != nil {
			out.Sample = &api.CampaignSample{
				ClientId: s.ClientID, ClientName: s.ClientName, Subject: optional(s.Subject), Body: s.Body, WaLink: optional(s.WaLink),
			}
		}
		return out, nil
	case errors.Is(err, ErrNotFound):
		return api.PreviewCampaign404JSONResponse(errCampaignNotFound), nil
	case errors.Is(err, ErrSpotNotAnnounceable):
		return api.PreviewCampaign422JSONResponse(errSpotNotAnnounced), nil
	default:
		return nil, err
	}
}

// SendCampaign sends a draft.
func (h *Handler) SendCampaign(ctx context.Context, req api.SendCampaignRequestObject) (api.SendCampaignResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.SendCampaign401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.SendCampaign403JSONResponse(errNoActiveStudio), nil
	}
	c, err := h.svc.Send(ctx, p, req.CampaignId)
	switch {
	case err == nil:
		return api.SendCampaign200JSONResponse(campaignToAPI(&c.Campaign, c.Counts)), nil
	case errors.Is(err, ErrNotFound):
		return api.SendCampaign404JSONResponse(errCampaignNotFound), nil
	case errors.Is(err, ErrAlreadySent):
		return api.SendCampaign409JSONResponse(errAlreadySent), nil
	case errors.Is(err, ErrSpotNotAnnounceable):
		return api.SendCampaign422JSONResponse(errSpotNotAnnounced), nil
	default:
		return nil, err
	}
}

// GetCampaignQueue lists a campaign's queued WhatsApp messages.
func (h *Handler) GetCampaignQueue(ctx context.Context, req api.GetCampaignQueueRequestObject) (api.GetCampaignQueueResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetCampaignQueue401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetCampaignQueue403JSONResponse(errNoActiveStudio), nil
	}
	msgs, err := h.svc.Queue(ctx, p, req.CampaignId)
	switch {
	case err == nil:
		out := api.GetCampaignQueue200JSONResponse{Items: make([]api.CampaignMessage, 0, len(msgs)), Total: len(msgs)}
		for _, m := range msgs {
			out.Items = append(out.Items, api.CampaignMessage{
				Id: m.ID, ClientId: m.ClientID, ClientName: m.ClientName, Status: api.CampaignMessageStatus(m.Status), Body: m.Body, WaLink: m.WaLink, Phone: m.Phone,
			})
		}
		return out, nil
	case errors.Is(err, ErrNotFound):
		return api.GetCampaignQueue404JSONResponse(errCampaignNotFound), nil
	default:
		return nil, err
	}
}

// OpenCampaignMessage returns the wa.me link of a queued WhatsApp message with a fresh
// personal link in it.
func (h *Handler) OpenCampaignMessage(ctx context.Context, req api.OpenCampaignMessageRequestObject) (api.OpenCampaignMessageResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.OpenCampaignMessage401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.OpenCampaignMessage403JSONResponse(errNoActiveStudio), nil
	}
	link, err := h.svc.OpenMessage(ctx, p, req.CampaignId, req.MessageId)
	switch {
	case err == nil:
		return api.OpenCampaignMessage200JSONResponse{WaLink: link}, nil
	case errors.Is(err, ErrNotFound):
		return api.OpenCampaignMessage404JSONResponse(errCampaignNotFound), nil
	case errors.Is(err, ErrMessageNotFound):
		return api.OpenCampaignMessage404JSONResponse(errMessageNotFound), nil
	case errors.Is(err, ErrMessageNotQueued):
		return api.OpenCampaignMessage409JSONResponse(errMessageNotQueued), nil
	case errors.Is(err, ErrConsentWithdrawn):
		return api.OpenCampaignMessage409JSONResponse(errConsentWithdrawn), nil
	default:
		return nil, err
	}
}

// MarkCampaignMessage marks a queued WhatsApp message sent or skipped.
func (h *Handler) MarkCampaignMessage(ctx context.Context, req api.MarkCampaignMessageRequestObject) (api.MarkCampaignMessageResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.MarkCampaignMessage401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.MarkCampaignMessage403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.MarkCampaignMessage400JSONResponse(errNoBody), nil
	}
	err := h.svc.MarkMessage(ctx, p, req.MessageId, req.Body.Status)
	switch {
	case err == nil:
		return api.MarkCampaignMessage204Response{}, nil
	case errors.Is(err, ErrBadMessageStatus):
		return api.MarkCampaignMessage422JSONResponse(errBadMessageStatus), nil
	case errors.Is(err, ErrMessageNotFound):
		return api.MarkCampaignMessage404JSONResponse(errMessageNotFound), nil
	case errors.Is(err, ErrMessageNotQueued):
		return api.MarkCampaignMessage409JSONResponse(errMessageNotQueued), nil
	case errors.Is(err, ErrConsentWithdrawn):
		return api.MarkCampaignMessage409JSONResponse(errConsentWithdrawn), nil
	default:
		return nil, err
	}
}

func inputFromAPI(b *api.CampaignInput) Input {
	in := Input{
		Kind: b.Kind, Channel: b.Channel, Name: b.Name, Body: b.Body, GuestSpotID: b.GuestSpotId,
		Audience: Audience{TierIDs: b.Audience.TierIds, IncludeUntiered: b.Audience.IncludeUntiered},
	}
	if b.Subject != nil {
		in.Subject = *b.Subject
	}
	if b.LinkUrl != nil {
		in.LinkURL = *b.LinkUrl
	}
	return in
}

func campaignToAPI(c *Campaign, n Counts) api.Campaign {
	return api.Campaign{
		Id: c.ID, Kind: api.CampaignKind(c.Kind), Channel: api.CampaignChannel(c.Channel), Name: c.Name,
		Audience: api.CampaignAudience{TierIds: c.Audience.TierIDs, IncludeUntiered: c.Audience.IncludeUntiered},
		Subject:  optional(c.Subject), Body: c.Body, GuestSpotId: c.GuestSpotID, LinkUrl: optional(c.LinkURL),
		Status: api.CampaignStatus(c.Status), CreatedAt: c.CreatedAt, SentAt: c.SentAt,
		Counts: api.CampaignCounts{Queued: n.Queued, Sent: n.Sent, Skipped: n.Skipped, Failed: n.Failed},
	}
}
