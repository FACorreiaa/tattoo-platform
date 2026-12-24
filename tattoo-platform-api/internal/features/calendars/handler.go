package calendars

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/requestid"
)

// Handler serves an artist's connected calendar; httpx delegates to it. The access guard has
// already applied each operation's role rule and the stale-tab rule, but not Callback's. The
// connection is always the principal's own: no request names one.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errArtist          = api.Error{Code: "artist_not_found", Message: "only the owner and artists connect a calendar"}
	errInvalid         = api.Error{Code: "invalid_calendars", Message: "choose at most 20 calendars from your own list"}
	errUnavailable     = api.Error{Code: "calendar_unavailable", Message: "the calendar did not answer, try again later"}
)

// conflict are the answers to a connection that cannot do what was asked.
var conflict = map[error]api.Error{
	ErrOff:          {Code: "calendar_off", Message: "this studio has no calendar to connect to"},
	ErrNotConnected: {Code: "calendar_not_connected", Message: "connect a calendar first"},
	ErrNeedsReauth:  {Code: "calendar_needs_reauth", Message: "connect the calendar again"},
}

func conflictOf(err error) (api.Error, bool) {
	for target, answer := range conflict {
		if errors.Is(err, target) {
			return answer, true
		}
	}
	return api.Error{}, false
}

// unavailable reports whether err is the vendor's failure, and logs its code.
func unavailable(ctx context.Context, p tenancy.Principal, err error) bool {
	if vendorCode(err) == "" {
		return false
	}
	logVendor(ctx, "calendar unavailable", p.TenantID, err)
	return true
}

func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

func connectionToAPI(c Connection) api.CalendarConnection {
	return api.CalendarConnection{
		Status: api.CalendarConnectionStatus(c.Status), CanWrite: c.CanWrite, CanReadBusy: c.CanReadBusy, CalendarReady: c.Ready,
		AccountLabel: c.AccountLabel, LastReadAt: c.LastReadAt, Unreadable: c.Unreadable,
	}
}

// GetCalendarConnection returns the caller's connection, as it is stored.
func (h *Handler) GetCalendarConnection(ctx context.Context, _ api.GetCalendarConnectionRequestObject) (api.GetCalendarConnectionResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetCalendarConnection401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetCalendarConnection403JSONResponse(errNoActiveStudio), nil
	}
	c, err := h.svc.Get(ctx, p)
	if errors.Is(err, ErrArtistNotFound) {
		return api.GetCalendarConnection404JSONResponse(errArtist), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetCalendarConnection200JSONResponse(connectionToAPI(c)), nil
}

// ConnectCalendar starts a sign-in and says where it goes on.
func (h *Handler) ConnectCalendar(ctx context.Context, _ api.ConnectCalendarRequestObject) (api.ConnectCalendarResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ConnectCalendar401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ConnectCalendar403JSONResponse(errNoActiveStudio), nil
	}
	to, err := h.svc.Connect(ctx, p)
	if errors.Is(err, ErrArtistNotFound) {
		return api.ConnectCalendar404JSONResponse(errArtist), nil
	}
	if e, ok := conflictOf(err); ok {
		return api.ConnectCalendar409JSONResponse(e), nil
	}
	if err != nil {
		return nil, err
	}
	return api.ConnectCalendar200JSONResponse{Url: to}, nil
}

// ListCalendars lists the caller's calendars, from the vendor.
func (h *Handler) ListCalendars(ctx context.Context, _ api.ListCalendarsRequestObject) (api.ListCalendarsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListCalendars401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListCalendars403JSONResponse(errNoActiveStudio), nil
	}
	list, err := h.svc.ListCalendars(ctx, p)
	if errors.Is(err, ErrArtistNotFound) {
		return api.ListCalendars404JSONResponse(errArtist), nil
	}
	if e, ok := conflictOf(err); ok {
		return api.ListCalendars409JSONResponse(e), nil
	}
	if unavailable(ctx, p, err) {
		return api.ListCalendars503JSONResponse(errUnavailable), nil
	}
	if err != nil {
		return nil, err
	}
	out := api.ListCalendars200JSONResponse{Items: make([]api.CalendarInfo, 0, len(list))}
	for _, c := range list {
		out.Items = append(out.Items, api.CalendarInfo{Id: c.ID, Name: c.Name, Selected: c.Selected})
	}
	return out, nil
}

// UpdateCalendarConnection replaces the calendars whose busy times count.
func (h *Handler) UpdateCalendarConnection(ctx context.Context, req api.UpdateCalendarConnectionRequestObject) (api.UpdateCalendarConnectionResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdateCalendarConnection401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdateCalendarConnection403JSONResponse(errNoActiveStudio), nil
	}
	var in UpdateInput
	if req.Body != nil {
		in.BusyCalendarIDs = req.Body.BusyCalendarIds
	}
	c, err := h.svc.Update(ctx, p, in)
	if errors.Is(err, ErrArtistNotFound) {
		return api.UpdateCalendarConnection404JSONResponse(errArtist), nil
	}
	if errors.Is(err, ErrInvalidCalendars) {
		return api.UpdateCalendarConnection422JSONResponse(errInvalid), nil
	}
	if e, ok := conflictOf(err); ok {
		return api.UpdateCalendarConnection409JSONResponse(e), nil
	}
	if unavailable(ctx, p, err) {
		return api.UpdateCalendarConnection503JSONResponse(errUnavailable), nil
	}
	if err != nil {
		return nil, err
	}
	return api.UpdateCalendarConnection200JSONResponse(connectionToAPI(c)), nil
}

// DisconnectCalendar forgets the caller's connection.
func (h *Handler) DisconnectCalendar(ctx context.Context, _ api.DisconnectCalendarRequestObject) (api.DisconnectCalendarResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.DisconnectCalendar401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.DisconnectCalendar403JSONResponse(errNoActiveStudio), nil
	}
	err := h.svc.Disconnect(ctx, p)
	if errors.Is(err, ErrArtistNotFound) {
		return api.DisconnectCalendar404JSONResponse(errArtist), nil
	}
	if err != nil {
		return nil, err
	}
	return api.DisconnectCalendar204Response{}, nil
}

// Callback is GET /oauth/google/callback, where Google sends the browser back with a code and
// the state it left with. It always answers 303 to the settings page, which says how it went:
// connected, denied, or failed for anything else.
//
// It is a plain Echo route, so the access guard has not run: who is signed in, and where,
// comes from the session cookie, and the service checks their role. No X-Tp-Tenant can come
// with a redirect; the state, which is tied to that user's row in that studio, does its job.
//
// Its address holds the code and the state. The request log has the path alone, and this
// returns no error, so nothing here may log or answer with the query.
func (h *Handler) Callback(c *echo.Context) error {
	c.Response().Header().Set("Referrer-Policy", "no-referrer")
	c.Response().Header().Set("Cache-Control", "no-store")
	outcome := "failed"
	ctx := c.Request().Context()
	if p, _, hasStudio := principal(ctx); hasStudio {
		err := h.svc.Callback(ctx, p, c.QueryParam("code"), c.QueryParam("state"), c.QueryParam("error"))
		switch {
		case err == nil:
			outcome = "connected"
		case errors.Is(err, ErrDenied):
			outcome = "denied"
		default:
			slog.WarnContext(ctx, "calendar not connected", "request_id", requestid.From(ctx), "tenant_id", p.TenantID, "err", err)
		}
	}
	return c.Redirect(http.StatusSeeOther, h.svc.cfg.PublicBaseURL+"/app/agenda/settings?calendar="+outcome)
}
