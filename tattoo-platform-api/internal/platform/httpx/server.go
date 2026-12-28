// Package httpx builds the HTTP server and wires features into it.
package httpx

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/features/campaigns"
	"tt-platform-api/internal/features/clients"
	"tt-platform-api/internal/features/consent"
	"tt-platform-api/internal/features/guests"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/features/polls"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/features/privacy"
	"tt-platform-api/internal/features/social"
	"tt-platform-api/internal/features/styles"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/clientip"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/requestid"
	"tt-platform-api/internal/platform/storage"
)

// Deps are the server's dependencies. It grows per task.
type Deps struct {
	// Env is ENV. Anything but "dev" makes the session cookie Secure and limits sign-in
	// link requests per address; only "dev" registers the dev-only routes.
	Env string
	// TrustedProxies are the CIDRs whose X-Forwarded-For is believed
	// (config.TrustedProxies). Empty means the connection's own address is the caller.
	TrustedProxies []netip.Prefix
	Tenancy        *tenancy.Service
	Identity       *identity.Service
	// Clients serves the client operations and GET /studio/members. Nil only in tests
	// that do not reach it.
	Clients *clients.Handler
	// Privacy serves the export and the erase of one client. Nil only in tests that do not
	// reach it.
	Privacy *privacy.Handler
	// Guests serves guest spots and studio settings. Nil only in tests that do not reach it.
	Guests *guests.Handler
	// VIP serves client activity, scores, the ranking and tiers. Nil only in tests that
	// do not reach it.
	VIP *vip.Handler
	// Intake serves the intake rules and the public form. Nil only in tests that do not
	// reach it.
	Intake *intake.Handler
	// Consent serves consent records and the public unsubscribe link. Nil only in tests
	// that do not reach it.
	Consent *consent.Handler
	// Campaigns serves campaigns, their preview and send, and the WhatsApp queue. Nil only
	// in tests that do not reach it.
	Campaigns *campaigns.Handler
	// Styles serves the studio's style catalogue and its public list. Nil only in tests
	// that do not reach it.
	Styles *styles.Handler
	// Insights serves personal client links and the public GET /c/:token route. Nil only
	// in tests that do not reach it.
	Insights *insights.Handler
	// Polls serves the polls console and the public poll routes. Nil only in tests that
	// do not exercise them.
	Polls *polls.Handler
	// Portfolio serves media uploads and their variants, posts, and the public gallery and
	// media. Nil only in tests that do not
	// reach it.
	Portfolio *portfolio.Handler
	// Agenda serves the services, the artists' hours, time off, sessions, the agenda settings,
	// the policies and the public offer; nil is for tests that do not call them.
	Agenda *agenda.Handler
	// Calendars serves an artist's connected calendar and the public GET
	// /oauth/google/callback route. Nil only in tests that do not reach it.
	Calendars *calendars.Handler
	// Social serves the studio's Instagram and the public GET /oauth/instagram/callback
	// route. Nil only in tests that do not reach it.
	Social *social.Handler
	// Outbox is the dev mailer, read by GET /dev/outbox/latest. Nil outside dev.
	Outbox *mailer.Outbox
	// Blobs is the object store; later features presign uploads through it. GET /me reports
	// whether it can take uploads (storage.Available): nil or storage.Disabled cannot.
	Blobs storage.Store
	// DevBlobs takes PUT /dev/blobs/* for the disk store (storage.DevHandler). Nil outside dev.
	DevBlobs http.Handler
	// MetricsSecret is the bearer token of GET /internal/metrics (config.MetricsSecret).
	// Empty means there is no such route.
	MetricsSecret string
}

// handlers implements the generated strict server interface. Feature operations
// are delegated to the feature's handler.
type handlers struct {
	tenancy   *tenancy.Handler
	identity  *identity.Handler
	clients   *clients.Handler
	privacy   *privacy.Handler
	guests    *guests.Handler
	vip       *vip.Handler
	consent   *consent.Handler
	campaigns *campaigns.Handler
	styles    *styles.Handler
	insights  *insights.Handler
	polls     *polls.Handler
	portfolio *portfolio.Handler
	intake    *intake.Handler
	agenda    *agenda.Handler
	calendars *calendars.Handler
	social    *social.Handler
}

var _ api.StrictServerInterface = (*handlers)(nil)

// GetHealth is the liveness probe.
func (h *handlers) GetHealth(_ context.Context, _ api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: api.HealthStatusOk}, nil
}

// GetIntakeRules returns the studio's intake rules.
func (h *handlers) GetIntakeRules(ctx context.Context, req api.GetIntakeRulesRequestObject) (api.GetIntakeRulesResponseObject, error) {
	return h.intake.GetIntakeRules(ctx, req)
}

// UpdateIntakeRules replaces the studio's intake rules.
func (h *handlers) UpdateIntakeRules(ctx context.Context, req api.UpdateIntakeRulesRequestObject) (api.UpdateIntakeRulesResponseObject, error) {
	return h.intake.UpdateIntakeRules(ctx, req)
}

// GetPublicIntake returns what a studio's public form offers and refuses, by slug.
func (h *handlers) GetPublicIntake(ctx context.Context, req api.GetPublicIntakeRequestObject) (api.GetPublicIntakeResponseObject, error) {
	return h.intake.GetPublicIntake(ctx, req)
}

// ListIntakes lists the lead inbox.
func (h *handlers) ListIntakes(ctx context.Context, req api.ListIntakesRequestObject) (api.ListIntakesResponseObject, error) {
	return h.intake.ListIntakes(ctx, req)
}

// GetIntake returns one lead.
func (h *handlers) GetIntake(ctx context.Context, req api.GetIntakeRequestObject) (api.GetIntakeResponseObject, error) {
	return h.intake.GetIntake(ctx, req)
}

// SetIntakeStatus moves a lead to another status.
func (h *handlers) SetIntakeStatus(ctx context.Context, req api.SetIntakeStatusRequestObject) (api.SetIntakeStatusResponseObject, error) {
	return h.intake.SetIntakeStatus(ctx, req)
}

// ConvertIntake makes a lead's sender a client.
func (h *handlers) ConvertIntake(ctx context.Context, req api.ConvertIntakeRequestObject) (api.ConvertIntakeResponseObject, error) {
	return h.intake.ConvertIntake(ctx, req)
}

func (h *handlers) DeleteIntake(ctx context.Context, req api.DeleteIntakeRequestObject) (api.DeleteIntakeResponseObject, error) {
	return h.intake.DeleteIntake(ctx, req)
}

// StartIntakeSession starts a visitor's intake draft.
func (h *handlers) StartIntakeSession(ctx context.Context, req api.StartIntakeSessionRequestObject) (api.StartIntakeSessionResponseObject, error) {
	return h.intake.StartIntakeSession(ctx, req)
}

// CreateIntakeUpload starts a visitor's upload.
func (h *handlers) CreateIntakeUpload(ctx context.Context, req api.CreateIntakeUploadRequestObject) (api.CreateIntakeUploadResponseObject, error) {
	return h.intake.CreateIntakeUpload(ctx, req)
}

// SubmitIntake turns a visitor's draft into a lead.
func (h *handlers) SubmitIntake(ctx context.Context, req api.SubmitIntakeRequestObject) (api.SubmitIntakeResponseObject, error) {
	return h.intake.SubmitIntake(ctx, req)
}

// CompleteIntakeUpload checks a visitor's file arrived.
func (h *handlers) CompleteIntakeUpload(ctx context.Context, req api.CompleteIntakeUploadRequestObject) (api.CompleteIntakeUploadResponseObject, error) {
	return h.intake.CompleteIntakeUpload(ctx, req)
}

// GetPublicStudio is the public studio lookup.
func (h *handlers) GetPublicStudio(ctx context.Context, req api.GetPublicStudioRequestObject) (api.GetPublicStudioResponseObject, error) {
	return h.tenancy.GetPublicStudio(ctx, req)
}

// RequestMagicLink emails a sign-in link.
func (h *handlers) RequestMagicLink(ctx context.Context, req api.RequestMagicLinkRequestObject) (api.RequestMagicLinkResponseObject, error) {
	return h.identity.RequestMagicLink(ctx, req)
}

// VerifyMagicLink exchanges a link for a session.
func (h *handlers) VerifyMagicLink(ctx context.Context, req api.VerifyMagicLinkRequestObject) (api.VerifyMagicLinkResponseObject, error) {
	return h.identity.VerifyMagicLink(ctx, req)
}

// Logout ends the session.
func (h *handlers) Logout(ctx context.Context, req api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	return h.identity.Logout(ctx, req)
}

// GetMe is the signed-in user.
func (h *handlers) GetMe(ctx context.Context, req api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	return h.identity.GetMe(ctx, req)
}

// SetActiveTenant switches the active studio.
func (h *handlers) SetActiveTenant(ctx context.Context, req api.SetActiveTenantRequestObject) (api.SetActiveTenantResponseObject, error) {
	return h.identity.SetActiveTenant(ctx, req)
}

// ListClients lists the clients the caller may see.
func (h *handlers) ListClients(ctx context.Context, req api.ListClientsRequestObject) (api.ListClientsResponseObject, error) {
	return h.clients.ListClients(ctx, req)
}

// CreateClient creates a client.
func (h *handlers) CreateClient(ctx context.Context, req api.CreateClientRequestObject) (api.CreateClientResponseObject, error) {
	return h.clients.CreateClient(ctx, req)
}

// GetClient returns one client with its referrer and artists.
func (h *handlers) GetClient(ctx context.Context, req api.GetClientRequestObject) (api.GetClientResponseObject, error) {
	return h.clients.GetClient(ctx, req)
}

// UpdateClient replaces a client's editable fields.
func (h *handlers) UpdateClient(ctx context.Context, req api.UpdateClientRequestObject) (api.UpdateClientResponseObject, error) {
	return h.clients.UpdateClient(ctx, req)
}

// ExportClient is everything the studio holds about a client, as a file.
func (h *handlers) ExportClient(ctx context.Context, req api.ExportClientRequestObject) (api.ExportClientResponseObject, error) {
	return h.privacy.ExportClient(ctx, req)
}

// EraseClient erases a client and everything about them.
func (h *handlers) EraseClient(ctx context.Context, req api.EraseClientRequestObject) (api.EraseClientResponseObject, error) {
	return h.privacy.EraseClient(ctx, req)
}

// AssignClientArtist assigns a member to a client.
func (h *handlers) AssignClientArtist(ctx context.Context, req api.AssignClientArtistRequestObject) (api.AssignClientArtistResponseObject, error) {
	return h.clients.AssignClientArtist(ctx, req)
}

// UnassignClientArtist removes an artist from a client.
func (h *handlers) UnassignClientArtist(ctx context.Context, req api.UnassignClientArtistRequestObject) (api.UnassignClientArtistResponseObject, error) {
	return h.clients.UnassignClientArtist(ctx, req)
}

// ListStudioMembers lists the studio's members.
func (h *handlers) ListStudioMembers(ctx context.Context, req api.ListStudioMembersRequestObject) (api.ListStudioMembersResponseObject, error) {
	return h.clients.ListStudioMembers(ctx, req)
}

// ListGuestSpots lists the guest spots the caller may see.
func (h *handlers) ListGuestSpots(ctx context.Context, req api.ListGuestSpotsRequestObject) (api.ListGuestSpotsResponseObject, error) {
	return h.guests.ListGuestSpots(ctx, req)
}

// InviteGuest invites a guest artist for a spot.
func (h *handlers) InviteGuest(ctx context.Context, req api.InviteGuestRequestObject) (api.InviteGuestResponseObject, error) {
	return h.guests.InviteGuest(ctx, req)
}

// AcceptGuestSpot confirms the caller's own invitation.
func (h *handlers) AcceptGuestSpot(ctx context.Context, req api.AcceptGuestSpotRequestObject) (api.AcceptGuestSpotResponseObject, error) {
	return h.guests.AcceptGuestSpot(ctx, req)
}

// CancelGuestSpot cancels a spot.
func (h *handlers) CancelGuestSpot(ctx context.Context, req api.CancelGuestSpotRequestObject) (api.CancelGuestSpotResponseObject, error) {
	return h.guests.CancelGuestSpot(ctx, req)
}

// GetStudioSettings returns the studio's settings.
func (h *handlers) GetStudioSettings(ctx context.Context, req api.GetStudioSettingsRequestObject) (api.GetStudioSettingsResponseObject, error) {
	return h.guests.GetStudioSettings(ctx, req)
}

// UpdateStudioSettings changes the studio's settings.
func (h *handlers) UpdateStudioSettings(ctx context.Context, req api.UpdateStudioSettingsRequestObject) (api.UpdateStudioSettingsResponseObject, error) {
	return h.guests.UpdateStudioSettings(ctx, req)
}

// GetStudioProfile returns the studio's public profile.
func (h *handlers) GetStudioProfile(ctx context.Context, req api.GetStudioProfileRequestObject) (api.GetStudioProfileResponseObject, error) {
	return h.tenancy.GetStudioProfile(ctx, req)
}

// UpdateStudioProfile replaces the studio's public profile.
func (h *handlers) UpdateStudioProfile(ctx context.Context, req api.UpdateStudioProfileRequestObject) (api.UpdateStudioProfileResponseObject, error) {
	return h.tenancy.UpdateStudioProfile(ctx, req)
}

// ListClientEvents lists a client's activity ledger.
func (h *handlers) ListClientEvents(ctx context.Context, req api.ListClientEventsRequestObject) (api.ListClientEventsResponseObject, error) {
	return h.vip.ListClientEvents(ctx, req)
}

// RecordClientEvent records an activity of a client.
func (h *handlers) RecordClientEvent(ctx context.Context, req api.RecordClientEventRequestObject) (api.RecordClientEventResponseObject, error) {
	return h.vip.RecordClientEvent(ctx, req)
}

// VoidClientEvent voids an event of a client's ledger.
func (h *handlers) VoidClientEvent(ctx context.Context, req api.VoidClientEventRequestObject) (api.VoidClientEventResponseObject, error) {
	return h.vip.VoidClientEvent(ctx, req)
}

// GetClientScore returns a client's score, its components and tier.
func (h *handlers) GetClientScore(ctx context.Context, req api.GetClientScoreRequestObject) (api.GetClientScoreResponseObject, error) {
	return h.vip.GetClientScore(ctx, req)
}

// CreateMediaUpload starts an upload and presigns its PUT.
func (h *handlers) CreateMediaUpload(ctx context.Context, req api.CreateMediaUploadRequestObject) (api.CreateMediaUploadResponseObject, error) {
	return h.portfolio.CreateMediaUpload(ctx, req)
}

// CompleteMediaUpload queues the variants of an uploaded file.
func (h *handlers) CompleteMediaUpload(ctx context.Context, req api.CompleteMediaUploadRequestObject) (api.CompleteMediaUploadResponseObject, error) {
	return h.portfolio.CompleteMediaUpload(ctx, req)
}

// GetMedia returns one media.
func (h *handlers) GetMedia(ctx context.Context, req api.GetMediaRequestObject) (api.GetMediaResponseObject, error) {
	return h.portfolio.GetMedia(ctx, req)
}

// GetMediaFile streams one variant of a media.
func (h *handlers) GetMediaFile(ctx context.Context, req api.GetMediaFileRequestObject) (api.GetMediaFileResponseObject, error) {
	return h.portfolio.GetMediaFile(ctx, req)
}

// ListPosts lists the posts the caller may see.
func (h *handlers) ListPosts(ctx context.Context, req api.ListPostsRequestObject) (api.ListPostsResponseObject, error) {
	return h.portfolio.ListPosts(ctx, req)
}

// CreatePost creates a post.
func (h *handlers) CreatePost(ctx context.Context, req api.CreatePostRequestObject) (api.CreatePostResponseObject, error) {
	return h.portfolio.CreatePost(ctx, req)
}

// GetPost returns one post.
func (h *handlers) GetPost(ctx context.Context, req api.GetPostRequestObject) (api.GetPostResponseObject, error) {
	return h.portfolio.GetPost(ctx, req)
}

// UpdatePost changes a post's text or images.
func (h *handlers) UpdatePost(ctx context.Context, req api.UpdatePostRequestObject) (api.UpdatePostResponseObject, error) {
	return h.portfolio.UpdatePost(ctx, req)
}

// PublishPost publishes a post.
func (h *handlers) PublishPost(ctx context.Context, req api.PublishPostRequestObject) (api.PublishPostResponseObject, error) {
	return h.portfolio.PublishPost(ctx, req)
}

// UnpublishPost takes a post off the studio's page.
func (h *handlers) UnpublishPost(ctx context.Context, req api.UnpublishPostRequestObject) (api.UnpublishPostResponseObject, error) {
	return h.portfolio.UnpublishPost(ctx, req)
}

// DeletePost deletes a post and its images.
func (h *handlers) DeletePost(ctx context.Context, req api.DeletePostRequestObject) (api.DeletePostResponseObject, error) {
	return h.portfolio.DeletePost(ctx, req)
}

// ListPublicPosts lists a studio's published posts by slug.
func (h *handlers) ListPublicPosts(ctx context.Context, req api.ListPublicPostsRequestObject) (api.ListPublicPostsResponseObject, error) {
	return h.portfolio.ListPublicPosts(ctx, req)
}

// ListPublicTags lists the tag values a studio's visible posts carry, by slug.
func (h *handlers) ListPublicTags(ctx context.Context, req api.ListPublicTagsRequestObject) (api.ListPublicTagsResponseObject, error) {
	return h.portfolio.ListPublicTags(ctx, req)
}

// GetPublicPost returns one published post of a studio by slug.
func (h *handlers) GetPublicPost(ctx context.Context, req api.GetPublicPostRequestObject) (api.GetPublicPostResponseObject, error) {
	return h.portfolio.GetPublicPost(ctx, req)
}

// GetPublicMedia streams one variant of a studio's public image.
func (h *handlers) GetPublicMedia(ctx context.Context, req api.GetPublicMediaRequestObject) (api.GetPublicMediaResponseObject, error) {
	return h.portfolio.GetPublicMedia(ctx, req)
}

// GetVipRanking returns the studio's top clients by score.
func (h *handlers) GetVipRanking(ctx context.Context, req api.GetVipRankingRequestObject) (api.GetVipRankingResponseObject, error) {
	return h.vip.GetVipRanking(ctx, req)
}

// GetVipDistribution counts the clients per tier.
func (h *handlers) GetVipDistribution(ctx context.Context, req api.GetVipDistributionRequestObject) (api.GetVipDistributionResponseObject, error) {
	return h.vip.GetVipDistribution(ctx, req)
}

// ListVipTiers lists the studio's tiers.
func (h *handlers) ListVipTiers(ctx context.Context, req api.ListVipTiersRequestObject) (api.ListVipTiersResponseObject, error) {
	return h.vip.ListVipTiers(ctx, req)
}

// ReplaceVipTiers replaces the studio's tiers.
func (h *handlers) ReplaceVipTiers(ctx context.Context, req api.ReplaceVipTiersRequestObject) (api.ReplaceVipTiersResponseObject, error) {
	return h.vip.ReplaceVipTiers(ctx, req)
}

// GetClientConsents returns a client's current consent per channel and its history.
func (h *handlers) GetClientConsents(ctx context.Context, req api.GetClientConsentsRequestObject) (api.GetClientConsentsResponseObject, error) {
	return h.consent.GetClientConsents(ctx, req)
}

// RecordClientConsent records a client's consent decision for a channel.
func (h *handlers) RecordClientConsent(ctx context.Context, req api.RecordClientConsentRequestObject) (api.RecordClientConsentResponseObject, error) {
	return h.consent.RecordClientConsent(ctx, req)
}

// GetUnsubscribe says what an unsubscribe link is for.
func (h *handlers) GetUnsubscribe(ctx context.Context, req api.GetUnsubscribeRequestObject) (api.GetUnsubscribeResponseObject, error) {
	return h.consent.GetUnsubscribe(ctx, req)
}

// Unsubscribe withdraws consent through an unsubscribe link.
func (h *handlers) Unsubscribe(ctx context.Context, req api.UnsubscribeRequestObject) (api.UnsubscribeResponseObject, error) {
	return h.consent.Unsubscribe(ctx, req)
}

// GetCampaignDefaults returns a campaign kind and channel's starting text.
func (h *handlers) GetCampaignDefaults(ctx context.Context, req api.GetCampaignDefaultsRequestObject) (api.GetCampaignDefaultsResponseObject, error) {
	return h.campaigns.GetCampaignDefaults(ctx, req)
}

// ListCampaigns lists the studio's campaigns.
func (h *handlers) ListCampaigns(ctx context.Context, req api.ListCampaignsRequestObject) (api.ListCampaignsResponseObject, error) {
	return h.campaigns.ListCampaigns(ctx, req)
}

// CreateCampaign saves a draft campaign.
func (h *handlers) CreateCampaign(ctx context.Context, req api.CreateCampaignRequestObject) (api.CreateCampaignResponseObject, error) {
	return h.campaigns.CreateCampaign(ctx, req)
}

// GetCampaign returns one campaign.
func (h *handlers) GetCampaign(ctx context.Context, req api.GetCampaignRequestObject) (api.GetCampaignResponseObject, error) {
	return h.campaigns.GetCampaign(ctx, req)
}

// UpdateCampaign replaces a draft's fields.
func (h *handlers) UpdateCampaign(ctx context.Context, req api.UpdateCampaignRequestObject) (api.UpdateCampaignResponseObject, error) {
	return h.campaigns.UpdateCampaign(ctx, req)
}

// PreviewCampaign counts who a send would reach.
func (h *handlers) PreviewCampaign(ctx context.Context, req api.PreviewCampaignRequestObject) (api.PreviewCampaignResponseObject, error) {
	return h.campaigns.PreviewCampaign(ctx, req)
}

// SendCampaign sends a draft.
func (h *handlers) SendCampaign(ctx context.Context, req api.SendCampaignRequestObject) (api.SendCampaignResponseObject, error) {
	return h.campaigns.SendCampaign(ctx, req)
}

// GetCampaignQueue lists a campaign's queued WhatsApp messages.
func (h *handlers) GetCampaignQueue(ctx context.Context, req api.GetCampaignQueueRequestObject) (api.GetCampaignQueueResponseObject, error) {
	return h.campaigns.GetCampaignQueue(ctx, req)
}

// OpenCampaignMessage returns a queued WhatsApp message's wa.me link with a fresh personal link.
func (h *handlers) OpenCampaignMessage(ctx context.Context, req api.OpenCampaignMessageRequestObject) (api.OpenCampaignMessageResponseObject, error) {
	return h.campaigns.OpenCampaignMessage(ctx, req)
}

// MarkCampaignMessage marks a queued WhatsApp message sent or skipped.
func (h *handlers) MarkCampaignMessage(ctx context.Context, req api.MarkCampaignMessageRequestObject) (api.MarkCampaignMessageResponseObject, error) {
	return h.campaigns.MarkCampaignMessage(ctx, req)
}

// maxBodyBytes is the global request body limit.
const maxBodyBytes = 64 << 10

// RequestIDFrom returns the request id on ctx, or "". Feature packages cannot import
// httpx (it imports them), so they call requestid.From, which this wraps.
func RequestIDFrom(ctx context.Context) string { return requestid.From(ctx) }

// NewServer returns an Echo instance with the strict handlers, request id (also on the
// request context), request logging, panic recovery, session resolution and the JSON
// error handler registered.
func NewServer(deps Deps) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = errorHandler
	e.IPExtractor = ipExtractor(deps.TrustedProxies)

	e.Use(middleware.RequestIDWithConfig(middleware.RequestIDConfig{
		RequestIDHandler: func(c *echo.Context, id string) {
			c.SetRequest(c.Request().WithContext(requestid.With(c.Request().Context(), id)))
		},
	}))
	e.Use(withClientIP(deps.TrustedProxies))
	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		HandleError:   true,
		LogMethod:     true,
		LogURIPath:    true,
		LogStatus:     true,
		LogLatency:    true,
		LogRequestID:  true,
		LogRoutePath:  true,
		LogValuesFunc: logRequest,
	}))
	e.Use(middleware.Recover())
	// Every JSON body is small; this caps what an unauthenticated caller can make the
	// server read. Over the limit is 413 payload_too_large. Upload routes, when they
	// come, need their own limit.
	e.Use(middleware.BodyLimitWithConfig(middleware.BodyLimitConfig{
		LimitBytes: maxBodyBytes,
		// The dev upload route takes photos; its handler checks the length it signed.
		Skipper: func(c *echo.Context) bool { return strings.HasPrefix(c.Request().URL.Path, "/dev/blobs/") },
	}))
	if deps.Env != "dev" {
		e.Use(magicLinkLimiter())
	}
	if deps.Identity != nil {
		e.Use(identity.Middleware(deps.Identity, deps.Env != "dev"))
	}

	h := &handlers{
		tenancy:   tenancy.NewHandler(deps.Tenancy),
		identity:  identity.NewHandler(deps.Identity, deps.Env != "dev", storage.Available(deps.Blobs)),
		clients:   deps.Clients,
		privacy:   deps.Privacy,
		guests:    deps.Guests,
		vip:       deps.VIP,
		consent:   deps.Consent,
		campaigns: deps.Campaigns,
		styles:    deps.Styles,
		insights:  deps.Insights,
		polls:     deps.Polls,
		portfolio: deps.Portfolio,
		intake:    deps.Intake,
		agenda:    deps.Agenda,
		calendars: deps.Calendars,
		social:    deps.Social,
	}
	var used func(context.Context, tenancy.Principal)
	if deps.Identity != nil {
		used = deps.Identity.RecordConsoleDay
	}
	api.RegisterHandlers(e, api.NewStrictHandler(h, []api.StrictMiddlewareFunc{accessMiddleware(used)}))

	// The personal link: a cookie and a redirect, not JSON, so not in the OpenAPI contract.
	// Slugs have 3 characters or more, so "c" shadows no studio.
	if deps.Insights != nil {
		e.GET("/c/:token", deps.Insights.Follow)
		e.HEAD("/c/:token", deps.Insights.Follow) // a link preview gets the same 303
		// A bare /c/ has an empty token: the same answer as a malformed one.
		e.GET("/c/", deps.Insights.Follow)
		e.HEAD("/c/", deps.Insights.Follow)
	}

	// Google sends the browser back here: a redirect, not JSON, so not in the OpenAPI
	// contract. The access guard does not run for it; the handler checks who is signed in.
	if deps.Calendars != nil {
		e.GET("/oauth/google/callback", deps.Calendars.Callback)
	}
	// And Instagram here, in the same way.
	if deps.Social != nil {
		e.GET("/oauth/instagram/callback", deps.Social.Callback)
	}

	if deps.MetricsSecret != "" {
		e.GET("/internal/metrics", userCount(deps.MetricsSecret, deps.Tenancy.CountUsers))
	}

	// Dev only, and deliberately not in the OpenAPI contract.
	if deps.Env == "dev" && deps.Outbox != nil {
		e.GET("/dev/outbox/latest", devOutboxLatest(deps.Outbox))
	}
	if deps.Env == "dev" && deps.DevBlobs != nil {
		e.PUT("/dev/blobs/*", echo.WrapHandler(deps.DevBlobs))
	}
	return e
}

// ipExtractor reads the caller's address. With no trusted proxy it is the connection's
// own, and X-Forwarded-For is ignored, so a caller cannot choose it. With trusted
// proxies it is the last X-Forwarded-For entry not in them; loopback, link-local and
// private addresses are trusted only if listed.
func ipExtractor(trusted []netip.Prefix) echo.IPExtractor {
	if len(trusted) == 0 {
		return echo.ExtractIPDirect()
	}
	opts := []echo.TrustOption{echo.TrustLoopback(false), echo.TrustLinkLocal(false), echo.TrustPrivateNet(false)}
	for _, p := range trusted {
		opts = append(opts, echo.TrustIPRange(&net.IPNet{
			IP:   net.IP(p.Addr().AsSlice()),
			Mask: net.CIDRMask(p.Bits(), p.Addr().BitLen()),
		}))
	}
	return echo.ExtractIPFromXFFHeader(opts...)
}

// withClientIP puts the caller's address on the request context, for code that sees
// only a context.Context (the strict handlers and the services below them). An address
// inside trusted is a proxy's, not a caller's: the ingress sent no X-Forwarded-For, or
// only proxies are in it. It is stored as unknown (""), because counting it would put
// every caller behind that proxy in one bucket. magicLinkLimiter logs it.
func withClientIP(trusted []netip.Prefix) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			ip := c.RealIP()
			if isTrusted(ip, trusted) {
				ip = ""
			}
			c.SetRequest(c.Request().WithContext(clientip.With(c.Request().Context(), ip)))
			return next(c)
		}
	}
}

func isTrusted(ip string, trusted []netip.Prefix) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap().WithZone("")
	for _, p := range trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

const (
	// One address (an IPv4 address or an IPv6 /64) may ask for this many sign-in
	// links at once, then one more per linkRefill, whatever the emails. Per-account
	// limits are in identity; this one stops one caller spraying many addresses.
	linkBurstPerAddress = 10
	linkRefill          = time.Minute
	linkLimiterIdle     = 15 * time.Minute // an address's counter is dropped after this
)

// magicLinkLimiter answers POST /auth/magic-link with 429 too_many_requests and a
// Retry-After once an address is over its allowance. It does not depend on the email,
// so it reveals nothing about accounts. The counters are in memory, per process.
func magicLinkLimiter() echo.MiddlewareFunc {
	store := middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
		Rate:      1 / linkRefill.Seconds(),
		Burst:     linkBurstPerAddress,
		ExpiresIn: linkLimiterIdle,
	})
	mw, err := middleware.RateLimiterConfig{
		// An unknown address (see withClientIP) is not limited here: every caller would
		// share its allowance. The per-account limits in identity still apply. It is
		// logged here, on link requests only, so probes from inside the trusted range do
		// not bury the warning: it means the ingress is not forwarding the caller.
		Skipper: func(c *echo.Context) bool {
			if c.Request().Method != http.MethodPost || c.Path() != "/auth/magic-link" {
				return true
			}
			if clientip.Bucket(clientip.From(c.Request().Context())) != "" {
				return false
			}
			slog.WarnContext(c.Request().Context(), "sign-in request from an unknown address: not limited per address; is the ingress forwarding the caller (X-Forwarded-For, TRUSTED_PROXIES)?",
				"request_id", requestid.From(c.Request().Context()), "address", c.RealIP())
			return true
		},
		IdentifierExtractor: func(c *echo.Context) (string, error) {
			return clientip.Bucket(clientip.From(c.Request().Context())), nil
		},
		Store: store,
		DenyHandler: func(c *echo.Context, _ string, _ error) error {
			c.Response().Header().Set("Retry-After", strconv.Itoa(int(linkRefill.Seconds())))
			return echo.ErrTooManyRequests
		},
	}.ToMiddleware()
	if err != nil {
		panic("httpx: magic-link limiter: " + err.Error()) // only on a bad constant above
	}
	return mw
}

// devOutboxLatest returns the subject and text of the latest message to ?email=, so a
// developer or an e2e test can follow a sign-in link without a real inbox.
// devOutboxMessage is what GET /dev/outbox/latest returns; headers is {} when none.
type devOutboxMessage struct {
	Subject string            `json:"subject"`
	Text    string            `json:"text"`
	Headers map[string]string `json:"headers"`
}

func devOutboxLatest(o *mailer.Outbox) echo.HandlerFunc {
	return func(c *echo.Context) error {
		m, ok := o.Latest(strings.ToLower(strings.TrimSpace(c.QueryParam("email"))))
		if !ok {
			return echo.ErrNotFound
		}
		headers := m.Headers
		if headers == nil {
			headers = map[string]string{}
		}
		return c.JSON(http.StatusOK, devOutboxMessage{Subject: m.Subject, Text: m.Text, Headers: headers})
	}
}

func logRequest(_ *echo.Context, v middleware.RequestLoggerValues) error {
	attrs := []any{
		"request_id", v.RequestID,
		"method", v.Method,
		"path", redactPath(v.RoutePath, v.URIPath),
		"route", v.RoutePath,
		"status", v.Status,
		"latency", v.Latency,
	}
	if v.Error != nil {
		attrs = append(attrs, "err", v.Error)
	}
	slog.Info("request", attrs...)
	return nil
}

// secretParams are the path parameters that carry a capability: whoever holds the value
// can act with it (an unsubscribe token withdraws a client's consent). Raw tokens are never
// logged, so a logged path shows them as redacted; the route template is logged as is.
var secretParams = map[string]bool{"token": true}

// redacted replaces a secret path segment in a logged path.
const redacted = "[redacted]"

// tokenRun is what a token looks like inside a path segment, with whatever is stuck to it: 41
// or more of its characters in a row. A token has 43 (internal/platform/token); a slug has at
// most 40 and an id 36, so neither is ever hidden.
var tokenRun = regexp.MustCompile(`[A-Za-z0-9_-]{41}`)

// redactPath returns path with every segment that route binds to a secret parameter
// replaced by [redacted]. If route has a secret parameter but the two do not line up
// segment for segment (a wildcard, an encoded slash), the whole path is redacted rather
// than risk logging the secret. A path that no route has says nothing about its segments, so
// the ones with a tokenRun are replaced: a link typed with a slash too many has one.
func redactPath(route, path string) string {
	if route == "" {
		segs := strings.Split(path, "/")
		for i, seg := range segs {
			if tokenRun.MatchString(seg) {
				segs[i] = redacted
			}
		}
		return strings.Join(segs, "/")
	}
	if !strings.Contains(route, ":") {
		return path
	}
	routeSegs, pathSegs := strings.Split(route, "/"), strings.Split(path, "/")
	secret := false
	for _, seg := range routeSegs {
		if strings.HasPrefix(seg, ":") && secretParams[seg[1:]] {
			secret = true
		}
	}
	if !secret {
		return path
	}
	if len(routeSegs) != len(pathSegs) {
		return redacted
	}
	for i, seg := range routeSegs {
		if strings.HasPrefix(seg, ":") && secretParams[seg[1:]] {
			pathSegs[i] = redacted
		}
	}
	return strings.Join(pathSegs, "/")
}

// ListStyles lists the studio's styles.
func (h *handlers) ListStyles(ctx context.Context, req api.ListStylesRequestObject) (api.ListStylesResponseObject, error) {
	return h.styles.ListStyles(ctx, req)
}

// CreateStyle adds a style.
func (h *handlers) CreateStyle(ctx context.Context, req api.CreateStyleRequestObject) (api.CreateStyleResponseObject, error) {
	return h.styles.CreateStyle(ctx, req)
}

// UpdateStyle renames or moves a style.
func (h *handlers) UpdateStyle(ctx context.Context, req api.UpdateStyleRequestObject) (api.UpdateStyleResponseObject, error) {
	return h.styles.UpdateStyle(ctx, req)
}

// ArchiveStyle archives a style.
func (h *handlers) ArchiveStyle(ctx context.Context, req api.ArchiveStyleRequestObject) (api.ArchiveStyleResponseObject, error) {
	return h.styles.ArchiveStyle(ctx, req)
}

// RestoreStyle brings an archived style back.
func (h *handlers) RestoreStyle(ctx context.Context, req api.RestoreStyleRequestObject) (api.RestoreStyleResponseObject, error) {
	return h.styles.RestoreStyle(ctx, req)
}

// ListStyleGroups lists the studio's tag groups with their values.
func (h *handlers) ListStyleGroups(ctx context.Context, req api.ListStyleGroupsRequestObject) (api.ListStyleGroupsResponseObject, error) {
	return h.styles.ListStyleGroups(ctx, req)
}

// CreateStyleGroup adds a tag group.
func (h *handlers) CreateStyleGroup(ctx context.Context, req api.CreateStyleGroupRequestObject) (api.CreateStyleGroupResponseObject, error) {
	return h.styles.CreateStyleGroup(ctx, req)
}

// UpdateStyleGroup renames or moves a tag group.
func (h *handlers) UpdateStyleGroup(ctx context.Context, req api.UpdateStyleGroupRequestObject) (api.UpdateStyleGroupResponseObject, error) {
	return h.styles.UpdateStyleGroup(ctx, req)
}

// ArchiveStyleGroup archives a tag group.
func (h *handlers) ArchiveStyleGroup(ctx context.Context, req api.ArchiveStyleGroupRequestObject) (api.ArchiveStyleGroupResponseObject, error) {
	return h.styles.ArchiveStyleGroup(ctx, req)
}

// RestoreStyleGroup brings an archived tag group back.
func (h *handlers) RestoreStyleGroup(ctx context.Context, req api.RestoreStyleGroupRequestObject) (api.RestoreStyleGroupResponseObject, error) {
	return h.styles.RestoreStyleGroup(ctx, req)
}

// ListPublicStyles lists a studio's active styles by slug.
func (h *handlers) ListPublicStyles(ctx context.Context, req api.ListPublicStylesRequestObject) (api.ListPublicStylesResponseObject, error) {
	return h.styles.ListPublicStyles(ctx, req)
}

// GetInsightsOverview is the studio's engagement by month and its top styles and posts.
func (h *handlers) GetInsightsOverview(ctx context.Context, req api.GetInsightsOverviewRequestObject) (api.GetInsightsOverviewResponseObject, error) {
	return h.insights.GetInsightsOverview(ctx, req)
}

// GetInsightsRequests is what became of the studio's tattoo requests.
func (h *handlers) GetInsightsRequests(ctx context.Context, req api.GetInsightsRequestsRequestObject) (api.GetInsightsRequestsResponseObject, error) {
	return h.insights.GetInsightsRequests(ctx, req)
}

// ListEngagement lists clients by engagement.
func (h *handlers) ListEngagement(ctx context.Context, req api.ListEngagementRequestObject) (api.ListEngagementResponseObject, error) {
	return h.insights.ListEngagement(ctx, req)
}

// GetClientInsights is what one client has done.
func (h *handlers) GetClientInsights(ctx context.Context, req api.GetClientInsightsRequestObject) (api.GetClientInsightsResponseObject, error) {
	return h.insights.GetClientInsights(ctx, req)
}

// MintClientLink mints a personal link for a client.
func (h *handlers) MintClientLink(ctx context.Context, req api.MintClientLinkRequestObject) (api.MintClientLinkResponseObject, error) {
	return h.insights.MintClientLink(ctx, req)
}

// GetVisitor says whom the tp_c cookie stands for at a studio.
func (h *handlers) GetVisitor(ctx context.Context, req api.GetVisitorRequestObject) (api.GetVisitorResponseObject, error) {
	return h.insights.GetVisitor(ctx, req)
}

// SetInsightsConsent records a visitor's insights consent.
func (h *handlers) SetInsightsConsent(ctx context.Context, req api.SetInsightsConsentRequestObject) (api.SetInsightsConsentResponseObject, error) {
	return h.insights.SetInsightsConsent(ctx, req)
}

// RecordSignal records a view beacon.
func (h *handlers) RecordSignal(ctx context.Context, req api.RecordSignalRequestObject) (api.RecordSignalResponseObject, error) {
	return h.insights.RecordSignal(ctx, req)
}

// RevokeClientLinks revokes a client's personal links.
func (h *handlers) RevokeClientLinks(ctx context.Context, req api.RevokeClientLinksRequestObject) (api.RevokeClientLinksResponseObject, error) {
	return h.insights.RevokeClientLinks(ctx, req)
}

// ListPolls list the studio's polls.
func (h *handlers) ListPolls(ctx context.Context, req api.ListPollsRequestObject) (api.ListPollsResponseObject, error) {
	return h.polls.ListPolls(ctx, req)
}

// CreatePoll create a draft poll.
func (h *handlers) CreatePoll(ctx context.Context, req api.CreatePollRequestObject) (api.CreatePollResponseObject, error) {
	return h.polls.CreatePoll(ctx, req)
}

// UpdatePoll replace a draft poll.
func (h *handlers) UpdatePoll(ctx context.Context, req api.UpdatePollRequestObject) (api.UpdatePollResponseObject, error) {
	return h.polls.UpdatePoll(ctx, req)
}

// OpenPoll open a draft poll.
func (h *handlers) OpenPoll(ctx context.Context, req api.OpenPollRequestObject) (api.OpenPollResponseObject, error) {
	return h.polls.OpenPoll(ctx, req)
}

// ClosePoll close an open poll.
func (h *handlers) ClosePoll(ctx context.Context, req api.ClosePollRequestObject) (api.ClosePollResponseObject, error) {
	return h.polls.ClosePoll(ctx, req)
}

// GetPollResults return a poll's counts and voters.
func (h *handlers) GetPollResults(ctx context.Context, req api.GetPollResultsRequestObject) (api.GetPollResultsResponseObject, error) {
	return h.polls.GetPollResults(ctx, req)
}

// AddVoterAsClient make a voter a client.
func (h *handlers) AddVoterAsClient(ctx context.Context, req api.AddVoterAsClientRequestObject) (api.AddVoterAsClientResponseObject, error) {
	return h.polls.AddVoterAsClient(ctx, req)
}

// GetPublicPoll show a poll by studio slug.
func (h *handlers) GetPublicPoll(ctx context.Context, req api.GetPublicPollRequestObject) (api.GetPublicPollResponseObject, error) {
	return h.polls.GetPublicPoll(ctx, req)
}

// VotePublicPoll record a vote by studio slug.
func (h *handlers) VotePublicPoll(ctx context.Context, req api.VotePublicPollRequestObject) (api.VotePublicPollResponseObject, error) {
	return h.polls.VotePublicPoll(ctx, req)
}

func (h *handlers) ListServices(ctx context.Context, req api.ListServicesRequestObject) (api.ListServicesResponseObject, error) {
	return h.agenda.ListServices(ctx, req)
}

func (h *handlers) CreateService(ctx context.Context, req api.CreateServiceRequestObject) (api.CreateServiceResponseObject, error) {
	return h.agenda.CreateService(ctx, req)
}

func (h *handlers) UpdateService(ctx context.Context, req api.UpdateServiceRequestObject) (api.UpdateServiceResponseObject, error) {
	return h.agenda.UpdateService(ctx, req)
}

func (h *handlers) ArchiveService(ctx context.Context, req api.ArchiveServiceRequestObject) (api.ArchiveServiceResponseObject, error) {
	return h.agenda.ArchiveService(ctx, req)
}

func (h *handlers) ListAgendaArtists(ctx context.Context, req api.ListAgendaArtistsRequestObject) (api.ListAgendaArtistsResponseObject, error) {
	return h.agenda.ListAgendaArtists(ctx, req)
}

func (h *handlers) PutAgendaArtist(ctx context.Context, req api.PutAgendaArtistRequestObject) (api.PutAgendaArtistResponseObject, error) {
	return h.agenda.PutAgendaArtist(ctx, req)
}

func (h *handlers) CreateBusyBlock(ctx context.Context, req api.CreateBusyBlockRequestObject) (api.CreateBusyBlockResponseObject, error) {
	return h.agenda.CreateBusyBlock(ctx, req)
}

func (h *handlers) DeleteBusyBlock(ctx context.Context, req api.DeleteBusyBlockRequestObject) (api.DeleteBusyBlockResponseObject, error) {
	return h.agenda.DeleteBusyBlock(ctx, req)
}

func (h *handlers) ListAgenda(ctx context.Context, req api.ListAgendaRequestObject) (api.ListAgendaResponseObject, error) {
	return h.agenda.ListAgenda(ctx, req)
}

func (h *handlers) CreateAppointment(ctx context.Context, req api.CreateAppointmentRequestObject) (api.CreateAppointmentResponseObject, error) {
	return h.agenda.CreateAppointment(ctx, req)
}

func (h *handlers) GetAppointment(ctx context.Context, req api.GetAppointmentRequestObject) (api.GetAppointmentResponseObject, error) {
	return h.agenda.GetAppointment(ctx, req)
}

func (h *handlers) UpdateAppointment(ctx context.Context, req api.UpdateAppointmentRequestObject) (api.UpdateAppointmentResponseObject, error) {
	return h.agenda.UpdateAppointment(ctx, req)
}

func (h *handlers) MoveAppointment(ctx context.Context, req api.MoveAppointmentRequestObject) (api.MoveAppointmentResponseObject, error) {
	return h.agenda.MoveAppointment(ctx, req)
}

func (h *handlers) CancelAppointment(ctx context.Context, req api.CancelAppointmentRequestObject) (api.CancelAppointmentResponseObject, error) {
	return h.agenda.CancelAppointment(ctx, req)
}

func (h *handlers) ConfirmBooking(ctx context.Context, req api.ConfirmBookingRequestObject) (api.ConfirmBookingResponseObject, error) {
	return h.agenda.ConfirmBooking(ctx, req)
}

func (h *handlers) DeclineBooking(ctx context.Context, req api.DeclineBookingRequestObject) (api.DeclineBookingResponseObject, error) {
	return h.agenda.DeclineBooking(ctx, req)
}

func (h *handlers) OpenAppointmentMessage(ctx context.Context, req api.OpenAppointmentMessageRequestObject) (api.OpenAppointmentMessageResponseObject, error) {
	return h.agenda.OpenAppointmentMessage(ctx, req)
}

func (h *handlers) ListReminderQueue(ctx context.Context, req api.ListReminderQueueRequestObject) (api.ListReminderQueueResponseObject, error) {
	return h.agenda.ListReminderQueue(ctx, req)
}

func (h *handlers) OpenReminder(ctx context.Context, req api.OpenReminderRequestObject) (api.OpenReminderResponseObject, error) {
	return h.agenda.OpenReminder(ctx, req)
}

func (h *handlers) MarkReminder(ctx context.Context, req api.MarkReminderRequestObject) (api.MarkReminderResponseObject, error) {
	return h.agenda.MarkReminder(ctx, req)
}

func (h *handlers) SetAppointmentOutcome(ctx context.Context, req api.SetAppointmentOutcomeRequestObject) (api.SetAppointmentOutcomeResponseObject, error) {
	return h.agenda.SetAppointmentOutcome(ctx, req)
}

func (h *handlers) GetAgendaSettings(ctx context.Context, req api.GetAgendaSettingsRequestObject) (api.GetAgendaSettingsResponseObject, error) {
	return h.agenda.GetAgendaSettings(ctx, req)
}

func (h *handlers) UpdateAgendaSettings(ctx context.Context, req api.UpdateAgendaSettingsRequestObject) (api.UpdateAgendaSettingsResponseObject, error) {
	return h.agenda.UpdateAgendaSettings(ctx, req)
}

func (h *handlers) GetPolicies(ctx context.Context, req api.GetPoliciesRequestObject) (api.GetPoliciesResponseObject, error) {
	return h.agenda.GetPolicies(ctx, req)
}

func (h *handlers) PutPolicies(ctx context.Context, req api.PutPoliciesRequestObject) (api.PutPoliciesResponseObject, error) {
	return h.agenda.PutPolicies(ctx, req)
}

func (h *handlers) GetPublicBooking(ctx context.Context, req api.GetPublicBookingRequestObject) (api.GetPublicBookingResponseObject, error) {
	return h.agenda.GetPublicBooking(ctx, req)
}

func (h *handlers) ListPublicSlots(ctx context.Context, req api.ListPublicSlotsRequestObject) (api.ListPublicSlotsResponseObject, error) {
	return h.agenda.ListPublicSlots(ctx, req)
}

func (h *handlers) RequestBooking(ctx context.Context, req api.RequestBookingRequestObject) (api.RequestBookingResponseObject, error) {
	return h.agenda.RequestBooking(ctx, req)
}

func (h *handlers) GetPublicAppointment(ctx context.Context, req api.GetPublicAppointmentRequestObject) (api.GetPublicAppointmentResponseObject, error) {
	return h.agenda.GetPublicAppointment(ctx, req)
}

func (h *handlers) CancelPublicAppointment(ctx context.Context, req api.CancelPublicAppointmentRequestObject) (api.CancelPublicAppointmentResponseObject, error) {
	return h.agenda.CancelPublicAppointment(ctx, req)
}

func (h *handlers) GetPublicForm(ctx context.Context, req api.GetPublicFormRequestObject) (api.GetPublicFormResponseObject, error) {
	return h.agenda.GetPublicForm(ctx, req)
}

func (h *handlers) SubmitPublicForm(ctx context.Context, req api.SubmitPublicFormRequestObject) (api.SubmitPublicFormResponseObject, error) {
	return h.agenda.SubmitPublicForm(ctx, req)
}

func (h *handlers) GetAppointmentForm(ctx context.Context, req api.GetAppointmentFormRequestObject) (api.GetAppointmentFormResponseObject, error) {
	return h.agenda.GetAppointmentForm(ctx, req)
}

func (h *handlers) GetCalendarConnection(ctx context.Context, req api.GetCalendarConnectionRequestObject) (api.GetCalendarConnectionResponseObject, error) {
	return h.calendars.GetCalendarConnection(ctx, req)
}

func (h *handlers) ConnectCalendar(ctx context.Context, req api.ConnectCalendarRequestObject) (api.ConnectCalendarResponseObject, error) {
	return h.calendars.ConnectCalendar(ctx, req)
}

func (h *handlers) ListCalendars(ctx context.Context, req api.ListCalendarsRequestObject) (api.ListCalendarsResponseObject, error) {
	return h.calendars.ListCalendars(ctx, req)
}

func (h *handlers) UpdateCalendarConnection(ctx context.Context, req api.UpdateCalendarConnectionRequestObject) (api.UpdateCalendarConnectionResponseObject, error) {
	return h.calendars.UpdateCalendarConnection(ctx, req)
}

func (h *handlers) DisconnectCalendar(ctx context.Context, req api.DisconnectCalendarRequestObject) (api.DisconnectCalendarResponseObject, error) {
	return h.calendars.DisconnectCalendar(ctx, req)
}

func (h *handlers) GetInstagramConnection(ctx context.Context, req api.GetInstagramConnectionRequestObject) (api.GetInstagramConnectionResponseObject, error) {
	return h.social.GetInstagramConnection(ctx, req)
}

func (h *handlers) ConnectInstagram(ctx context.Context, req api.ConnectInstagramRequestObject) (api.ConnectInstagramResponseObject, error) {
	return h.social.ConnectInstagram(ctx, req)
}

func (h *handlers) DisconnectInstagram(ctx context.Context, req api.DisconnectInstagramRequestObject) (api.DisconnectInstagramResponseObject, error) {
	return h.social.DisconnectInstagram(ctx, req)
}

func (h *handlers) GetCrosspost(ctx context.Context, req api.GetCrosspostRequestObject) (api.GetCrosspostResponseObject, error) {
	return h.social.GetCrosspost(ctx, req)
}

func (h *handlers) CreateCrosspost(ctx context.Context, req api.CreateCrosspostRequestObject) (api.CreateCrosspostResponseObject, error) {
	return h.social.CreateCrosspost(ctx, req)
}
