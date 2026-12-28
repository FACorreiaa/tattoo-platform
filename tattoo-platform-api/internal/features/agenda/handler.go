package agenda

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/features/vip"
)

// Handler serves the agenda's services, artists, time off, sessions, settings, policies and
// public offer; httpx delegates to it. The access guard has already applied each console
// operation's role rule and the stale-tab rule. The console's tenant comes from the
// principal, the public routes' from the slug, never from a body.
type Handler struct {
	svc *Service
	ten *tenancy.Service
}

// NewHandler returns a Handler on svc; ten resolves the slug of the public routes.
func NewHandler(svc *Service, ten *tenancy.Service) *Handler { return &Handler{svc: svc, ten: ten} }

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errOwnerOnly       = api.Error{Code: "owner_only", Message: "only the studio owner can do this"}
	errNoBody          = api.Error{Code: "invalid_request", Message: "a body is required"}
	errTooManyRequests = api.Error{Code: "too_many_requests", Message: "too many requests, try again in a minute"}
	errTooManyBookings = api.Error{Code: "too_many_bookings", Message: "too many attempts, try again later"}
	errBadLocale       = api.Error{Code: "invalid_request", Message: "locale is pt-PT, en or es"}
	errBadKind         = api.Error{Code: "invalid_request", Message: "kind is not one of a client's messages"}
	errBadMark         = api.Error{Code: "invalid_request", Message: "state must be done or skipped"}
	errBadOutcome      = api.Error{Code: "invalid_request", Message: "outcome must be completed or no_show"}
)

// The answers to this package's errors, by status.
var (
	notFound = map[error]api.Error{
		ErrServiceNotFound:   {Code: "service_not_found", Message: "no such service"},
		ErrArtistNotFound:    {Code: "artist_not_found", Message: "no such artist"},
		ErrBusyBlockNotFound: {Code: "busy_block_not_found", Message: "no such busy block"},

		ErrAppointmentNotFound: {Code: "appointment_not_found", Message: "no such session"},
		ErrReminderNotFound:    {Code: "reminder_not_found", Message: "no such reminder"},
		ErrClientNotFound:      {Code: "client_not_found", Message: "no such client"},
		// Of the public routes.
		tenancy.ErrStudioNotFound: {Code: "studio_not_found", Message: "studio not found"},
		ErrBookingClosed:          {Code: "booking_closed", Message: "this cannot be booked online"},
		// The intake's own refusals (Leads).
		intake.ErrIntakeNotFound: {Code: "intake_not_found", Message: "no such request"},
	}
	conflict = map[error]api.Error{
		ErrSlotTaken:         {Code: "slot_taken", Message: "the artist has a request or a session in that time"},
		ErrInvalidTransition: {Code: "invalid_transition", Message: "the session's status does not allow this"},
		ErrFormClosed:        {Code: "form_closed", Message: "the form is for a confirmed session, until it starts"},
		// Of a visitor's request.
		ErrBookingPaused:       {Code: "booking_paused", Message: "the studio takes no more requests for now, try again later"},
		ErrTooManyOpenRequests: {Code: "too_many_open_requests", Message: "you have 2 requests waiting for an answer, or made 4 in 24 hours"},

		intake.ErrLeadArchived: {Code: "invalid_transition", Message: "the request is archived"},
	}
	unprocessable = map[error]api.Error{
		ErrInvalidName:        {Code: "invalid_name", Message: "a service name is 1 to 80 characters"},
		ErrInvalidDescription: {Code: "invalid_description", Message: "a description is at most 500 characters"},
		ErrInvalidPrice:       {Code: "invalid_price", Message: "a price is 0 to 1000000 cents"},
		ErrInvalidDuration:    {Code: "invalid_duration", Message: "a duration is 15 to 720 minutes, in steps of 15"},
		ErrInvalidDeposit:     {Code: "invalid_deposit", Message: "a deposit is from 0 to the price"},
		ErrInvalidDisplayName: {Code: "invalid_display_name", Message: "a public name is 1 to 60 characters"},
		ErrInvalidRules:       {Code: "invalid_rules", Message: "a weekday takes at most 4 ranges that end after they start and do not overlap"},
		ErrInvalidTime:        {Code: "invalid_time", Message: "time off ends after it starts and lasts at most 366 days"},
		ErrInvalidNote:        {Code: "invalid_note", Message: "a note is at most 500 characters"},
		ErrInvalidMinNotice:   {Code: "invalid_min_notice", Message: "the minimum notice is 0 to 336 hours"},
		ErrInvalidHorizon:     {Code: "invalid_horizon", Message: "bookings open 7 to 90 days ahead"},
		ErrInvalidPolicy:      {Code: "invalid_policy", Message: "send every field: each text is at most 2000 characters, and the age is 0 to 99"},
		ErrInvalidDays:        {Code: "invalid_days", Message: "days is 1 to 31"},

		ErrInvalidStart:       {Code: "invalid_time", Message: "a session starts within two years of now, and a request more than 2 hours from now"},
		ErrInvalidRange:       {Code: "invalid_range", Message: "to is after from and at most 42 days later"},
		ErrServiceRequired:    {Code: "service_required", Message: "a session needs a serviceId or a serviceName"},
		ErrContactRequired:    {Code: "contact_required", Message: "a session is for one of clientId, contact and intakeId, and a contact has a phone, an email or an Instagram handle"},
		ErrInvalidContactName: {Code: "invalid_contact_name", Message: "a contact's name is 1 to 80 characters"},
		ErrInvalidPhone:       {Code: "invalid_phone", Message: "phone is not a number with its country code"},
		ErrInvalidEmail:       {Code: "invalid_email", Message: "email is not an address"},
		ErrInvalidInstagram:   {Code: "invalid_instagram", Message: "instagram is not a handle"},
		ErrTooEarly:           {Code: "too_early", Message: "the session has not started"},
		ErrInvalidMessage:     {Code: "invalid_message", Message: "a message is at most 500 characters"},
		ErrInvalidValue:       {Code: "invalid_value", Message: "only a completed session has a value"},
		// Of a client's form.
		ErrAdultRequired:      {Code: "adult_required", Message: "the form is for people who are 18 or over"},
		ErrPolicyOutdated:     {Code: "policy_outdated", Message: "the policies changed, read the form again"},
		ErrInvalidIdea:        {Code: "invalid_idea", Message: "an idea is at most 1000 characters"},
		ErrInvalidDesignNotes: {Code: "invalid_design_notes", Message: "the design is at most 1000 characters"},
		ErrInvalidBudget:      {Code: "invalid_budget", Message: "a budget is 0 to 10000000 cents"},
		ErrInvalidPlacement:   {Code: "invalid_placement", Message: "a placement has a view, a zone and a side that exist"},
		ErrInvalidSize:        {Code: "invalid_size", Message: "a width is 1 to 200 cm, with at most one decimal"},
		// The ledger's own limit, which it keeps (Ledger).
		vip.ErrBadValue: {Code: "invalid_value", Message: "a value is 0 to 1000000000 cents"},
	}
	// visitorContact are the refusals of what a visitor types about themselves, in the codes
	// the intake form has for the same fields.
	visitorContact = map[error]api.Error{
		ErrInvalidContactName: {Code: "invalid_name", Message: "give a name of 1 to 80 characters"},
		ErrContactRequired:    {Code: "contact_required", Message: "give a name and a phone number, an email or an Instagram handle"},
	}
	errFromCalendar = api.Error{Code: "block_from_calendar", Message: "this time comes from a calendar; remove it there"}
)

// refusal is the answer to err among answers; false when err is not one of them.
func refusal(answers map[error]api.Error, err error) (api.Error, bool) {
	for target, answer := range answers {
		if errors.Is(err, target) {
			return answer, true
		}
	}
	return api.Error{}, false
}

func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

// orInvalid is a number the request had to give; a missing one is -1, which every limit
// refuses, so it is never read as 0.
func orInvalid(n *int) int {
	if n == nil {
		return -1
	}
	return *n
}

// ListServices lists the studio's services, as staff.
func (h *Handler) ListServices(ctx context.Context, _ api.ListServicesRequestObject) (api.ListServicesResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListServices401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListServices403JSONResponse(errNoActiveStudio), nil
	}
	list, err := h.svc.ListServices(ctx, p)
	if err != nil {
		return nil, err
	}
	out := api.ListServices200JSONResponse{Items: make([]api.AgendaService, 0, len(list))}
	for i := range list {
		out.Items = append(out.Items, serviceToAPI(list[i]))
	}
	return out, nil
}

// CreateService adds a service, as the owner.
func (h *Handler) CreateService(ctx context.Context, req api.CreateServiceRequestObject) (api.CreateServiceResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CreateService401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CreateService403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.CreateService400JSONResponse(errNoBody), nil
	}
	s, err := h.svc.CreateService(ctx, p, serviceFromAPI(*req.Body))
	switch {
	case err == nil:
		return api.CreateService201JSONResponse(serviceToAPI(s)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.CreateService403JSONResponse(errOwnerOnly), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.CreateService422JSONResponse(answer), nil
	}
	return nil, err
}

// UpdateService replaces a service, as the owner.
func (h *Handler) UpdateService(ctx context.Context, req api.UpdateServiceRequestObject) (api.UpdateServiceResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdateService401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdateService403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.UpdateService400JSONResponse(errNoBody), nil
	}
	s, err := h.svc.UpdateService(ctx, p, req.ServiceId, serviceFromAPI(*req.Body))
	switch {
	case err == nil:
		return api.UpdateService200JSONResponse(serviceToAPI(s)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.UpdateService403JSONResponse(errOwnerOnly), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.UpdateService404JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.UpdateService422JSONResponse(answer), nil
	}
	return nil, err
}

// ArchiveService archives a service, as the owner.
func (h *Handler) ArchiveService(ctx context.Context, req api.ArchiveServiceRequestObject) (api.ArchiveServiceResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ArchiveService401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ArchiveService403JSONResponse(errNoActiveStudio), nil
	}
	s, err := h.svc.ArchiveService(ctx, p, req.ServiceId)
	switch {
	case err == nil:
		return api.ArchiveService200JSONResponse(serviceToAPI(s)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.ArchiveService403JSONResponse(errOwnerOnly), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.ArchiveService404JSONResponse(answer), nil
	}
	return nil, err
}

// ListAgendaArtists lists the owners and artists with their weeks, as staff.
func (h *Handler) ListAgendaArtists(ctx context.Context, _ api.ListAgendaArtistsRequestObject) (api.ListAgendaArtistsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListAgendaArtists401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListAgendaArtists403JSONResponse(errNoActiveStudio), nil
	}
	list, err := h.svc.Artists(ctx, p)
	if err != nil {
		return nil, err
	}
	out := api.ListAgendaArtists200JSONResponse{Items: make([]api.AgendaArtist, 0, len(list))}
	for _, a := range list {
		out.Items = append(out.Items, artistToAPI(a))
	}
	return out, nil
}

// PutAgendaArtist replaces an artist's public name, switch and week.
func (h *Handler) PutAgendaArtist(ctx context.Context, req api.PutAgendaArtistRequestObject) (api.PutAgendaArtistResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.PutAgendaArtist401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.PutAgendaArtist403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.PutAgendaArtist400JSONResponse(errNoBody), nil
	}
	in := ArtistInput{DisplayName: req.Body.DisplayName, BookableOnline: req.Body.BookableOnline}
	if req.Body.Rules != nil {
		in.Rules = []Range{} // given, so an empty one clears the week
	}
	for _, r := range req.Body.Rules {
		in.Rules = append(in.Rules, Range{Weekday: r.Weekday, StartMin: orInvalid(r.StartMin), EndMin: r.EndMin})
	}
	a, err := h.svc.PutArtist(ctx, p, req.UserId, in)
	switch {
	case err == nil:
		return api.PutAgendaArtist200JSONResponse(artistToAPI(a)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.PutAgendaArtist403JSONResponse(errOwnerOnly), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.PutAgendaArtist404JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.PutAgendaArtist422JSONResponse(answer), nil
	}
	return nil, err
}

// CreateBusyBlock adds time off.
func (h *Handler) CreateBusyBlock(ctx context.Context, req api.CreateBusyBlockRequestObject) (api.CreateBusyBlockResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CreateBusyBlock401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CreateBusyBlock403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.CreateBusyBlock400JSONResponse(errNoBody), nil
	}
	in := BusyInput{ArtistID: req.Body.ArtistId, StartsAt: req.Body.StartsAt, EndsAt: req.Body.EndsAt}
	if req.Body.Note != nil {
		in.Note = *req.Body.Note
	}
	b, err := h.svc.CreateBusyBlock(ctx, p, in)
	switch {
	case err == nil:
		return api.CreateBusyBlock201JSONResponse(busyToAPI(b)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.CreateBusyBlock403JSONResponse(errOwnerOnly), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.CreateBusyBlock404JSONResponse(answer), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.CreateBusyBlock422JSONResponse(answer), nil
	}
	return nil, err
}

// DeleteBusyBlock removes time off entered by hand.
func (h *Handler) DeleteBusyBlock(ctx context.Context, req api.DeleteBusyBlockRequestObject) (api.DeleteBusyBlockResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.DeleteBusyBlock401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.DeleteBusyBlock403JSONResponse(errNoActiveStudio), nil
	}
	err := h.svc.DeleteBusyBlock(ctx, p, req.BlockId)
	switch {
	case err == nil:
		return api.DeleteBusyBlock204Response{}, nil
	case errors.Is(err, ErrOwnerOnly):
		return api.DeleteBusyBlock403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrBlockFromCalendar):
		return api.DeleteBusyBlock409JSONResponse(errFromCalendar), nil
	}
	if answer, ok := refusal(notFound, err); ok {
		return api.DeleteBusyBlock404JSONResponse(answer), nil
	}
	return nil, err
}

// GetAgendaSettings returns the booking settings, as the owner.
func (h *Handler) GetAgendaSettings(ctx context.Context, _ api.GetAgendaSettingsRequestObject) (api.GetAgendaSettingsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetAgendaSettings401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetAgendaSettings403JSONResponse(errNoActiveStudio), nil
	}
	st, err := h.svc.Settings(ctx, p)
	switch {
	case err == nil:
		return api.GetAgendaSettings200JSONResponse(settingsToAPI(st)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.GetAgendaSettings403JSONResponse(errOwnerOnly), nil
	}
	return nil, err
}

// UpdateAgendaSettings saves the booking settings, as the owner.
func (h *Handler) UpdateAgendaSettings(ctx context.Context, req api.UpdateAgendaSettingsRequestObject) (api.UpdateAgendaSettingsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdateAgendaSettings401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdateAgendaSettings403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.UpdateAgendaSettings400JSONResponse(errNoBody), nil
	}
	st, err := h.svc.UpdateSettings(ctx, p, Settings{
		BookingEnabled: req.Body.BookingEnabled, MinNoticeHours: orInvalid(req.Body.MinNoticeHours), HorizonDays: orInvalid(req.Body.HorizonDays),
	})
	switch {
	case err == nil:
		return api.UpdateAgendaSettings200JSONResponse(settingsToAPI(st)), nil
	case errors.Is(err, ErrOwnerOnly):
		return api.UpdateAgendaSettings403JSONResponse(errOwnerOnly), nil
	}
	if answer, ok := refusal(unprocessable, err); ok {
		return api.UpdateAgendaSettings422JSONResponse(answer), nil
	}
	return nil, err
}

func serviceFromAPI(in api.AgendaServiceInput) StudioService {
	return StudioService{
		Name: in.Name, Description: in.Description, PriceCents: orInvalid(in.PriceCents), PriceFrom: in.PriceFrom,
		DurationMinutes: in.DurationMinutes, DepositCents: orInvalid(in.DepositCents), BookableOnline: in.BookableOnline,
	}
}

func serviceToAPI(s StudioService) api.AgendaService {
	return api.AgendaService{
		Id: s.ID, Name: s.Name, Description: s.Description, PriceCents: s.PriceCents, PriceFrom: s.PriceFrom,
		DurationMinutes: s.DurationMinutes, DepositCents: s.DepositCents, BookableOnline: s.BookableOnline, Archived: s.Archived,
	}
}

func artistToAPI(a Artist) api.AgendaArtist {
	out := api.AgendaArtist{
		UserId: a.UserID, Email: a.Email, DisplayName: a.DisplayName, BookableOnline: a.BookableOnline,
		Rules: make([]api.AgendaRule, 0, len(a.Rules)),
	}
	if a.Guest {
		out.GuestName = &a.GuestName
	}
	for _, r := range a.Rules {
		out.Rules = append(out.Rules, api.AgendaRule{Weekday: r.Weekday, StartMin: r.StartMin, EndMin: r.EndMin})
	}
	return out
}

func busyToAPI(b BusyBlock) api.BusyBlock {
	return api.BusyBlock{
		Id: b.ID, ArtistId: b.ArtistID, StartsAt: b.StartsAt, EndsAt: b.EndsAt, Source: api.BusyBlockSource(b.Source), Note: b.Note,
	}
}

func settingsToAPI(s Settings) api.AgendaSettings {
	return api.AgendaSettings{BookingEnabled: s.BookingEnabled, MinNoticeHours: s.MinNoticeHours, HorizonDays: s.HorizonDays}
}
