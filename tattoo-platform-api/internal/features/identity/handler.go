package identity

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/requestid"
)

// Handler serves the auth and /me endpoints. httpx delegates to it.
type Handler struct {
	svc          *Service
	secureCookie bool
	uploads      bool
}

// NewHandler returns a Handler. secureCookie sets the cookie's Secure attribute; it is
// true unless ENV=dev. uploads is whether the server has a blob store, which GET /me
// reports as uploadsAvailable (ruling T26).
func NewHandler(svc *Service, secureCookie, uploads bool) *Handler {
	return &Handler{svc: svc, secureCookie: secureCookie, uploads: uploads}
}

func unauthenticated() api.Error {
	return api.Error{Code: "unauthenticated", Message: "sign in required"}
}

// sessionMaxAge is the cookie's Max-Age in seconds, the session TTL.
const sessionMaxAge = sessionTTLDays * 24 * 60 * 60

// sessionCookie renders the tp_session cookie. maxAge < 0 clears it (Max-Age=0).
func sessionCookie(value string, maxAge int, secure bool) string {
	// Secure is a flag because dev serves plain http on localhost; the server sets it from ENV.
	c := http.Cookie{ //nolint:gosec // G124: Secure comes from config, off only for local http in dev.
		Name:     CookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
	return c.String()
}

func (h *Handler) cookie(value string, maxAge int) string {
	return sessionCookie(value, maxAge, h.secureCookie)
}

// RequestMagicLink always answers 202 with an empty body, so the response never says
// whether the address has an account. Failures are logged with a redacted address.
func (h *Handler) RequestMagicLink(ctx context.Context, req api.RequestMagicLinkRequestObject) (api.RequestMagicLinkResponseObject, error) {
	var email, locale, acceptLanguage string
	if req.Body != nil {
		email = req.Body.Email
		if req.Body.Locale != nil {
			locale = *req.Body.Locale
		}
	}
	if req.Params.AcceptLanguage != nil {
		acceptLanguage = *req.Params.AcceptLanguage
	}
	if err := h.svc.RequestLink(ctx, email, locale, acceptLanguage); err != nil {
		slog.ErrorContext(ctx, "magic link request failed", "request_id", requestid.From(ctx),
			"recipient", mailer.RedactEmail(email), "err", err)
	}
	return api.RequestMagicLink202Response{}, nil
}

// VerifyMagicLink exchanges a link token for a session cookie.
func (h *Handler) VerifyMagicLink(ctx context.Context, req api.VerifyMagicLinkRequestObject) (api.VerifyMagicLinkResponseObject, error) {
	var token string
	if req.Body != nil {
		token = req.Body.Token
	}
	raw, err := h.svc.VerifyLink(ctx, token)
	if errors.Is(err, ErrInvalidLink) {
		return api.VerifyMagicLink401JSONResponse{Code: "invalid_link", Message: "this sign-in link is invalid or has expired"}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.VerifyMagicLink204Response{Headers: api.VerifyMagicLink204ResponseHeaders{
		SetCookie: h.cookie(raw, sessionMaxAge),
	}}, nil
}

// Logout deletes the current session and clears the cookie.
func (h *Handler) Logout(ctx context.Context, _ api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	hash, ok := sessionHashFrom(ctx)
	if !ok {
		return api.Logout401JSONResponse(unauthenticated()), nil
	}
	if err := h.svc.logout(ctx, hash); err != nil {
		return nil, err
	}
	return api.Logout204Response{Headers: api.Logout204ResponseHeaders{SetCookie: h.cookie("", -1)}}, nil
}

// GetMe returns the signed-in user.
func (h *Handler) GetMe(ctx context.Context, _ api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	p, ok := tenancy.PrincipalFrom(ctx)
	if !ok {
		return api.GetMe401JSONResponse(unauthenticated()), nil
	}
	me, err := h.svc.Me(ctx, p)
	if err != nil {
		return nil, err
	}
	out := api.GetMe200JSONResponse{
		Email: me.Email, Locale: me.Locale, Memberships: make([]api.Membership, 0, len(me.Memberships)),
		UploadsAvailable: h.uploads,
	}
	if me.ActiveTenant != nil {
		st := publicStudio(*me.ActiveTenant)
		out.ActiveTenant = &st
		id := me.ActiveTenantID
		out.ActiveTenantId = &id
	}
	for _, m := range me.Memberships {
		out.Memberships = append(out.Memberships, api.Membership{
			Tenant: publicStudio(m.Studio), Role: api.MembershipRole(m.Role), GuestSpot: guestSpotSummary(m.GuestSpot),
		})
	}
	return out, nil
}

// guestSpotSummary is s as /me shows it; nil stays nil, so the field is omitted.
func guestSpotSummary(s *GuestSpot) *api.GuestSpotSummary {
	if s == nil {
		return nil
	}
	return &api.GuestSpotSummary{
		Id:             s.ID,
		StartsOn:       openapi_types.Date{Time: s.StartsOn},
		EndsOn:         openapi_types.Date{Time: s.EndsOn},
		Status:         api.GuestSpotSummaryStatus(s.Status),
		Access:         api.GuestSpotSummaryAccess(s.Access),
		AccessOpensAt:  s.OpensAt,
		AccessClosesAt: s.ClosesAt,
		TimeZone:       s.TimeZone,
	}
}

// SetActiveTenant switches the session's active studio.
func (h *Handler) SetActiveTenant(ctx context.Context, req api.SetActiveTenantRequestObject) (api.SetActiveTenantResponseObject, error) {
	hash, ok := sessionHashFrom(ctx)
	if !ok {
		return api.SetActiveTenant401JSONResponse(unauthenticated()), nil
	}
	var slug string
	if req.Body != nil {
		slug = req.Body.Slug
	}
	err := h.svc.setActiveTenant(ctx, hash, slug)
	if errors.Is(err, ErrNotAMember) {
		return api.SetActiveTenant403JSONResponse{Code: "not_a_member", Message: "you are not a member of this studio"}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.SetActiveTenant204Response{}, nil
}

func publicStudio(s Studio) api.StudioSummary {
	return api.StudioSummary{Slug: s.Slug, Name: s.Name, DefaultLocale: s.DefaultLocale}
}
