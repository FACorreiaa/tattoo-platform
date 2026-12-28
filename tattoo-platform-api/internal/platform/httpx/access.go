package httpx

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
)

// access is the role rule of one operation.
type access int

const (
	// accessOpen has no role rule; the handler does its own 401.
	accessOpen access = iota
	// accessMember is staff or an active guest.
	accessMember
	// accessStaff is staff only. An active guest gets 403 forbidden_for_guest.
	accessStaff
	// accessOwner is the owner only. Anyone else gets 403 owner_only.
	// On member, staff and owner operations an inactive guest gets 403 guest_spot_inactive.
	accessOwner
	// accessMemberItem is accessMember for an operation on one post, media, lead or session, which RLS
	// limits a guest to their own: an inactive guest is let through, and the handler
	// answers them that item's 404, as it answers an active guest asking for someone
	// else's (ruling T3). A 403 would say the item exists.
	accessMemberItem
)

// operationAccess is the access level of every operation, by operationId as the generated
// code spells it (ListClients). A test fails when the spec and this table disagree. An
// operation missing here is logged and treated as accessStaff: a guest is refused it, and
// it gets the stale-tab check. That holds only for a caller with an active studio; a
// request with no principal, or none active, still reaches the handler, which must answer
// 401 or 403 itself.
var operationAccess = map[string]access{
	"GetHealth":       accessOpen,
	"GetPublicStudio": accessOpen,
	// The studio's public profile: staff read it, the owner changes it.
	"GetStudioProfile":    accessStaff,
	"UpdateStudioProfile": accessOwner,
	"RequestMagicLink":    accessOpen,
	"VerifyMagicLink":     accessOpen,
	"Logout":              accessOpen,
	"GetMe":               accessOpen,
	"SetActiveTenant":     accessOpen,
	"ListClients":         accessMember,
	"CreateClient":        accessMember,
	"GetClient":           accessMember,
	"UpdateClient":        accessMember,
	// Staff only: a guest cannot change who a client is assigned to, and the member list
	// reads global tables (users, memberships) that no policy guards.
	"AssignClientArtist":   accessStaff,
	"UnassignClientArtist": accessStaff,
	"ListStudioMembers":    accessStaff,
	// GDPR requests are the owner's to answer: the file holds everything about a client, and
	// erasing one takes their sessions and amounts out of the studio's history for good.
	"ExportClient": accessOwner,
	"EraseClient":  accessOwner,
	// Open so that a guest outside every window still sees their spots; the handler
	// needs an active studio, and the guest_spots policy shows a guest only their own.
	"ListGuestSpots":       accessOpen,
	"InviteGuest":          accessOwner,
	"AcceptGuestSpot":      accessOpen, // the handler refuses anyone but a guest (403 forbidden)
	"CancelGuestSpot":      accessOwner,
	"GetStudioSettings":    accessOwner,
	"UpdateStudioSettings": accessOwner,
	// A guest reads and records the activity of the clients assigned to them (the
	// client_events policy), and voids only what they recorded (vip.Service).
	"ListClientEvents":  accessMember,
	"RecordClientEvent": accessMember,
	"VoidClientEvent":   accessMember,
	// Scores, the ranking and tiers are staff only: a guest never sees the studio's VIPs.
	"GetClientScore":     accessStaff,
	"GetVipRanking":      accessStaff,
	"GetVipDistribution": accessStaff,
	"ListVipTiers":       accessStaff,
	"ReplaceVipTiers":    accessOwner,
	// A guest reads and records the consents of the clients assigned to them (the
	// consents policy).
	"GetClientConsents":   accessMember,
	"RecordClientConsent": accessMember,
	// Public: the link's token names the studio and the client. Not in staleTabOps.
	"GetUnsubscribe": accessOpen,
	"Unsubscribe":    accessOpen,
	// Campaigns reach the studio's whole client list: staff only.
	"GetCampaignDefaults": accessStaff,
	"ListCampaigns":       accessStaff,
	"CreateCampaign":      accessStaff,
	"GetCampaign":         accessStaff,
	"UpdateCampaign":      accessStaff,
	"PreviewCampaign":     accessStaff,
	"SendCampaign":        accessStaff,
	"GetCampaignQueue":    accessStaff,
	"MarkCampaignMessage": accessStaff,
	"OpenCampaignMessage": accessStaff,
	// The style catalogue: staff read it, the owner changes it. The public list names its
	// studio by slug, so it is not in staleTabOps.
	"ListStyles":        accessStaff,
	"CreateStyle":       accessOwner,
	"UpdateStyle":       accessOwner,
	"ArchiveStyle":      accessOwner,
	"RestoreStyle":      accessOwner,
	"ListStyleGroups":   accessMember,
	"CreateStyleGroup":  accessOwner,
	"UpdateStyleGroup":  accessOwner,
	"ArchiveStyleGroup": accessOwner,
	"RestoreStyleGroup": accessOwner,
	"ListPublicStyles":  accessOpen,
	// The intake rules: staff read them, the owner changes them. The public form names its
	// studio by slug, so it is not in staleTabOps.
	"GetIntakeRules":    accessStaff,
	"UpdateIntakeRules": accessOwner,
	"GetPublicIntake":   accessOpen,
	// The lead inbox. RLS limits a guest to the leads that are for them; making a client of one
	// or erasing it is for staff.
	"ListIntakes":     accessMember,
	"GetIntake":       accessMemberItem,
	"SetIntakeStatus": accessMemberItem,
	"ConvertIntake":   accessStaff,
	"DeleteIntake":    accessStaff,
	// A visitor's draft and uploads: the slug names the studio and X-Tp-Intake the
	// session, so they are not in staleTabOps.
	"StartIntakeSession":   accessOpen,
	"CreateIntakeUpload":   accessOpen,
	"CompleteIntakeUpload": accessOpen,
	"SubmitIntake":         accessOpen,
	// A personal link reaches one client of the studio: staff only. GET /c/:token is a
	// plain route, not an operation.
	"MintClientLink":    accessStaff,
	"RevokeClientLinks": accessStaff,
	// The insights reads: staff only (RLS would hide the rows from a guest anyway).
	"GetInsightsOverview": accessStaff,
	"GetInsightsRequests": accessStaff,
	"ListEngagement":      accessStaff,
	"GetClientInsights":   accessStaff,
	// The visitor routes name the studio by slug and the client by the tp_c cookie, so
	// they are not in staleTabOps (as the unsubscribe operations).
	"GetVisitor":         accessOpen,
	"SetInsightsConsent": accessOpen,
	"RecordSignal":       accessOpen,
	// Polls and their results name the studio's clients and followers: staff only. The
	// public poll operations name the studio by slug and the visitor by the tp_c cookie, so
	// they are not in staleTabOps (as the visitor operations).
	"ListPolls":        accessStaff,
	"CreatePoll":       accessStaff,
	"UpdatePoll":       accessStaff,
	"OpenPoll":         accessStaff,
	"ClosePoll":        accessStaff,
	"GetPollResults":   accessStaff,
	"AddVoterAsClient": accessStaff,
	"GetPublicPoll":    accessOpen,
	"VotePublicPoll":   accessOpen,
	// Media and posts: staff and active guests; RLS limits a guest to their own. A logo
	// or cover is the owner's, checked by the service from the body; changing a post is
	// its artist's or the owner's (not_post_artist), checked by the service. The
	// operations on one media or post answer an inactive guest 404 (accessMemberItem).
	"CreateMediaUpload":   accessMember,
	"CompleteMediaUpload": accessMemberItem,
	"GetMedia":            accessMemberItem,
	"GetMediaFile":        accessMemberItem,
	"ListPosts":           accessMember,
	"CreatePost":          accessMember,
	"GetPost":             accessMemberItem,
	"UpdatePost":          accessMemberItem,
	"PublishPost":         accessMemberItem,
	"UnpublishPost":       accessMemberItem,
	"DeletePost":          accessMemberItem,
	// The public gallery and its images name the studio by slug, not by the session, so
	// they are not in staleTabOps (as GetPublicStudio).
	"ListPublicPosts": accessOpen,
	"ListPublicTags":  accessOpen,
	"GetPublicPost":   accessOpen,
	"GetPublicMedia":  accessOpen,
	// What the agenda is set up with is for staff only. Services: staff read them, the owner
	// changes them. An artist changes only their own hours and time off (agenda.Service).
	"ListServices":      accessStaff,
	"CreateService":     accessOwner,
	"UpdateService":     accessOwner,
	"ArchiveService":    accessOwner,
	"ListAgendaArtists": accessStaff,
	"PutAgendaArtist":   accessStaff,
	"CreateBusyBlock":   accessStaff,
	"DeleteBusyBlock":   accessStaff,
	// Sessions: any of the staff, for any artist. RLS limits a guest to their own, which they answer,
	// move, call off and say the outcome of; booking one, its terms and its messages are for staff.
	"ListAgenda":             accessMember,
	"CreateAppointment":      accessStaff,
	"GetAppointment":         accessMemberItem,
	"GetAppointmentForm":     accessMemberItem,
	"UpdateAppointment":      accessStaff,
	"MoveAppointment":        accessMemberItem,
	"CancelAppointment":      accessMemberItem,
	"SetAppointmentOutcome":  accessMemberItem,
	"ConfirmBooking":         accessMemberItem,
	"DeclineBooking":         accessMemberItem,
	"OpenAppointmentMessage": accessStaff,
	"ListReminderQueue":      accessStaff,
	"OpenReminder":           accessStaff,
	"MarkReminder":           accessStaff,
	"GetAgendaSettings":      accessOwner,
	"UpdateAgendaSettings":   accessOwner,
	// An artist's own connected calendar: the principal names it, never the request. The
	// service refuses an assistant (artist_not_found). GET /oauth/google/callback is a plain
	// route, not an operation.
	"GetCalendarConnection":    accessStaff,
	"ConnectCalendar":          accessStaff,
	"ListCalendars":            accessStaff,
	"UpdateCalendarConnection": accessStaff,
	"DisconnectCalendar":       accessStaff,
	// The studio's own Instagram, and what is sent there. GET /oauth/instagram/callback is a
	// plain route, not an operation; the service checks the role again for it.
	"GetInstagramConnection": accessOwner,
	"ConnectInstagram":       accessOwner,
	"DisconnectInstagram":    accessOwner,
	"GetCrosspost":           accessOwner,
	"CreateCrosspost":        accessOwner,
	// The studio's policies: staff read them, the owner changes them. The public offer and
	// its free slots name the studio by slug, so they are not in staleTabOps.
	"GetPolicies":      accessStaff,
	"PutPolicies":      accessOwner,
	"GetPublicBooking": accessOpen,
	"ListPublicSlots":  accessOpen,
	// A visitor's request and its private link: the slug names the studio and the token the
	// session, so they are not in staleTabOps either.
	"RequestBooking":          accessOpen,
	"GetPublicAppointment":    accessOpen,
	"CancelPublicAppointment": accessOpen,
	"GetPublicForm":           accessOpen,
	"SubmitPublicForm":        accessOpen,
}

// staleTabOps are the accessOpen operations that still read or write studio data, so they
// get the X-Tp-Tenant check too. Every non-open operation has it already. GetMe, Logout and
// SetActiveTenant are never checked: they are how a stale tab finds its way back, and a 409
// on GetMe would loop the web's recheck. Nor are operations whose studio comes from a
// token, not the session (GetUnsubscribe, Unsubscribe): the session's studio has nothing
// to do with them, and a signed-in member must still be able to follow a link.
var staleTabOps = map[string]bool{
	"AcceptGuestSpot": true,
	"ListGuestSpots":  true,
}

// tenantHeader names the studio the tab believes it is working in.
const tenantHeader = "X-Tp-Tenant"

// accessMiddleware is the strict middleware for the server's own tables. used, unless nil, is
// told of every use of the console (accessGuard).
func accessMiddleware(used func(context.Context, tenancy.Principal)) api.StrictMiddlewareFunc {
	return accessGuard(operationAccess, staleTabOps, used)
}

// accessGuard enforces the stale-tab rule, then levels, before the handler runs. A
// request with no principal, or no active studio, is left to the handler, which answers
// 401 or 403 no_active_studio itself.
//
// The stale-tab rule covers every studio-scoped operation (non-open, or in stale). A write
// must carry X-Tp-Tenant (400 without it) naming the active studio (409 otherwise). A read
// may leave it out; when it carries one, it must name the active studio too, so a stale
// tab never gets another studio's data under its own.
//
// used is called, before the handler, with whoever is let through to an operation that is not
// open: only the console sends those. The open ones say nothing, because a studio's public
// pages ask them too.
func accessGuard(levels map[string]access, stale map[string]bool, used func(context.Context, tenancy.Principal)) api.StrictMiddlewareFunc {
	return func(next api.StrictHandlerFunc, generatedID string) api.StrictHandlerFunc {
		// oapi-codegen passes the operationId as GetSwagger holds it (ListClients).
		opID := generatedID
		return func(c *echo.Context, request any) (any, error) {
			level, known := levels[opID]
			if !known {
				slog.Error("operation has no access level; treating it as staff only", "operation", opID)
				level = accessStaff
			}
			p, ok := tenancy.PrincipalFrom(c.Request().Context())
			if !ok || p.TenantID == uuid.Nil {
				return next(c, request)
			}
			// A stale tab is told so first: its principal may already be another studio's,
			// and the web rechecks /me on studio_changed.
			if level != accessOpen || stale[opID] {
				header := c.Request().Header.Get(tenantHeader)
				if header != "" || isUnsafe(c.Request().Method) {
					if status, code, msg := staleTab(header, p); status != 0 {
						return nil, c.JSON(status, errorBody{Code: code, Message: msg})
					}
				}
			}
			if status, code, msg := denied(level, p); status != 0 {
				return nil, c.JSON(status, errorBody{Code: code, Message: msg})
			}
			if used != nil && level != accessOpen {
				used(c.Request().Context(), p)
			}
			return next(c, request)
		}
	}
}

// denied is the role rule: a status of 0 means allowed.
func denied(level access, p tenancy.Principal) (status int, code, message string) {
	if level == accessOpen {
		return 0, "", ""
	}
	switch p.Role {
	case "owner":
		return 0, "", ""
	case "artist", "assistant":
		if level == accessOwner {
			return http.StatusForbidden, "owner_only", "only the studio owner can do this"
		}
		return 0, "", ""
	case "guest":
		// An inactive guest is refused every studio operation with the same code, except
		// those on one item, whose handler answers 404.
		if !p.GuestActive {
			if level == accessMemberItem {
				return 0, "", ""
			}
			return http.StatusForbidden, "guest_spot_inactive", "your guest spot is not active"
		}
		switch level {
		case accessMember, accessMemberItem:
			return 0, "", ""
		case accessOwner:
			return http.StatusForbidden, "owner_only", "only the studio owner can do this"
		default:
			return http.StatusForbidden, "forbidden_for_guest", "guests cannot do this"
		}
	default: // an unknown role gets nothing
		return http.StatusForbidden, "forbidden", "you cannot do this"
	}
}

func isUnsafe(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// staleTab compares the tab's studio with the session's: a status of 0 means they match.
func staleTab(header string, p tenancy.Principal) (status int, code, message string) {
	if header == "" {
		return http.StatusBadRequest, "studio_header_required", "send the X-Tp-Tenant header on writes"
	}
	if id, err := uuid.Parse(header); err != nil || id != p.TenantID {
		return http.StatusConflict, "studio_changed", "the active studio changed; reload and try again"
	}
	return 0, "", ""
}
