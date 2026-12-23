package polls

import (
	"context"
	"errors"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/clientip"
)

// Handler serves the poll operations; httpx delegates to it. The access guard has already
// applied each console operation's role rule and the stale-tab rule. The console's tenant
// comes from the principal, the public routes' from the slug, never from a body.
type Handler struct{ svc *Service }

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errNoBody          = api.Error{Code: "invalid_request", Message: "a body is required"}
	errNotFound        = api.Error{Code: "poll_not_found", Message: "no such poll"}
	errNotDraft        = api.Error{Code: "poll_not_draft", Message: "only a draft poll can be edited"}
	errBadState        = api.Error{Code: "invalid_poll_state", Message: "the poll is not in a state that allows this"}
	errBadQuestion     = api.Error{Code: "invalid_poll_question", Message: "a question is 1 to 200 characters"}
	errBadOptions      = api.Error{Code: "invalid_poll_options", Message: "a poll has 2 to 6 options of 1 to 80 characters"}
	errBadClosingDay   = api.Error{Code: "invalid_poll_closes_on", Message: "the last day to vote is from today to a year from today"}
	errStyleNotFound   = api.Error{Code: "invalid_style", Message: "no such style"}
	errStudioNotFound  = api.Error{Code: "studio_not_found", Message: "studio not found"}
	errClosed          = api.Error{Code: "poll_closed", Message: "this poll is closed"}
	errTooMany         = api.Error{Code: "too_many_votes", Message: "too many votes, try again later"}
	errBadHandle       = api.Error{Code: "invalid_instagram", Message: "give the Instagram handle you vote with"}
	errBadOption       = api.Error{Code: "invalid_option", Message: "the poll has no such option"}
	errBadName         = api.Error{Code: "invalid_voter_name", Message: "a name is at most 80 characters, with no control character or brace"}
	errVoterNotFound   = api.Error{Code: "voter_not_found", Message: "no voter with this handle in this poll"}
)

func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

func toAPI(p Poll) api.Poll {
	out := api.Poll{Id: p.ID, Question: p.Question, State: api.PollState(p.State), ClosesAt: p.ClosesAt, CreatedAt: p.CreatedAt, Options: make([]api.PollOption, 0, len(p.Options))}
	if p.ClosesOn != nil {
		out.ClosesOn = &openapi_types.Date{Time: *p.ClosesOn}
	}
	for _, o := range p.Options {
		out.Options = append(out.Options, api.PollOption{Id: o.ID, Label: o.Label, StyleId: o.StyleID})
	}
	return out
}

func inputOf(b *api.PollInput) Input {
	in := Input{Question: b.Question, KeepClosing: b.ClosesAt != nil, Options: make([]OptionInput, 0, len(b.Options))}
	if b.ClosesOn != nil {
		in.ClosesOn = &b.ClosesOn.Time
	}
	for _, o := range b.Options {
		in.Options = append(in.Options, OptionInput{Label: o.Label, StyleID: o.StyleId})
	}
	return in
}

func cookieValue(p *api.VisitorCookie) string {
	if p == nil {
		return ""
	}
	return *p
}

// ListPolls lists the studio's polls, as staff.
func (h *Handler) ListPolls(ctx context.Context, _ api.ListPollsRequestObject) (api.ListPollsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListPolls401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListPolls403JSONResponse(errNoActiveStudio), nil
	}
	list, err := h.svc.List(ctx, p.Scope())
	if err != nil {
		return nil, err
	}
	out := api.ListPolls200JSONResponse{Items: make([]api.Poll, 0, len(list))}
	for _, x := range list {
		out.Items = append(out.Items, toAPI(x))
	}
	return out, nil
}

// CreatePoll creates a draft poll, as staff.
func (h *Handler) CreatePoll(ctx context.Context, req api.CreatePollRequestObject) (api.CreatePollResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CreatePoll401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CreatePoll403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.CreatePoll400JSONResponse(errNoBody), nil
	}
	poll, err := h.svc.Create(ctx, p.Scope(), inputOf(req.Body))
	switch {
	case err == nil:
		return api.CreatePoll201JSONResponse(toAPI(poll)), nil
	case errors.Is(err, ErrBadQuestion):
		return api.CreatePoll422JSONResponse(errBadQuestion), nil
	case errors.Is(err, ErrBadOptions):
		return api.CreatePoll422JSONResponse(errBadOptions), nil
	case errors.Is(err, ErrBadClosingDay):
		return api.CreatePoll422JSONResponse(errBadClosingDay), nil
	case errors.Is(err, ErrStyleNotFound):
		return api.CreatePoll422JSONResponse(errStyleNotFound), nil
	default:
		return nil, err
	}
}

// UpdatePoll replaces a draft poll, as staff.
func (h *Handler) UpdatePoll(ctx context.Context, req api.UpdatePollRequestObject) (api.UpdatePollResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdatePoll401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdatePoll403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.UpdatePoll400JSONResponse(errNoBody), nil
	}
	poll, err := h.svc.Update(ctx, p.Scope(), req.PollId, inputOf(req.Body))
	switch {
	case err == nil:
		return api.UpdatePoll200JSONResponse(toAPI(poll)), nil
	case errors.Is(err, ErrNotFound):
		return api.UpdatePoll404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrNotDraft):
		return api.UpdatePoll409JSONResponse(errNotDraft), nil
	case errors.Is(err, ErrBadQuestion):
		return api.UpdatePoll422JSONResponse(errBadQuestion), nil
	case errors.Is(err, ErrBadOptions):
		return api.UpdatePoll422JSONResponse(errBadOptions), nil
	case errors.Is(err, ErrBadClosingDay):
		return api.UpdatePoll422JSONResponse(errBadClosingDay), nil
	case errors.Is(err, ErrStyleNotFound):
		return api.UpdatePoll422JSONResponse(errStyleNotFound), nil
	default:
		return nil, err
	}
}

// OpenPoll opens a draft poll, as staff.
func (h *Handler) OpenPoll(ctx context.Context, req api.OpenPollRequestObject) (api.OpenPollResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.OpenPoll401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.OpenPoll403JSONResponse(errNoActiveStudio), nil
	}
	poll, err := h.svc.Open(ctx, p.Scope(), req.PollId)
	switch {
	case err == nil:
		return api.OpenPoll200JSONResponse(toAPI(poll)), nil
	case errors.Is(err, ErrNotFound):
		return api.OpenPoll404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrBadState):
		return api.OpenPoll409JSONResponse(errBadState), nil
	case errors.Is(err, ErrBadClosingDay):
		return api.OpenPoll422JSONResponse(errBadClosingDay), nil
	default:
		return nil, err
	}
}

// ClosePoll closes an open poll, as staff.
func (h *Handler) ClosePoll(ctx context.Context, req api.ClosePollRequestObject) (api.ClosePollResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ClosePoll401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ClosePoll403JSONResponse(errNoActiveStudio), nil
	}
	poll, err := h.svc.Close(ctx, p.Scope(), req.PollId)
	switch {
	case err == nil:
		return api.ClosePoll200JSONResponse(toAPI(poll)), nil
	case errors.Is(err, ErrNotFound):
		return api.ClosePoll404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrBadState):
		return api.ClosePoll409JSONResponse(errBadState), nil
	default:
		return nil, err
	}
}

// GetPollResults returns the counts and the voters, as staff.
func (h *Handler) GetPollResults(ctx context.Context, req api.GetPollResultsRequestObject) (api.GetPollResultsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetPollResults401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetPollResults403JSONResponse(errNoActiveStudio), nil
	}
	r, err := h.svc.Results(ctx, p.Scope(), req.PollId)
	switch {
	case errors.Is(err, ErrNotFound):
		return api.GetPollResults404JSONResponse(errNotFound), nil
	case err != nil:
		return nil, err
	}
	out := api.GetPollResults200JSONResponse{Options: make([]api.PollOptionResult, 0, len(r.Options)), Voters: make([]api.PollVoter, 0, len(r.Voters))}
	for _, o := range r.Options {
		out.Options = append(out.Options, api.PollOptionResult{Id: o.ID, Label: o.Label, Votes: o.Votes})
	}
	for _, v := range r.Voters {
		out.Voters = append(out.Voters, api.PollVoter{Name: v.Name, Handle: v.Handle, ClientId: v.ClientID, OptionId: v.OptionID})
	}
	return out, nil
}

func clientToAPI(c sqlc.Client) api.Client {
	return api.Client{
		Id: c.ID, Name: c.Name, Email: c.Email, Phone: c.PhoneE164, InstagramHandle: c.InstagramHandle,
		Locale: (*api.ClientLocale)(c.Locale), Source: (*api.ClientSource)(c.Source), CreatedAt: c.CreatedAt,
	}
}

// AddVoterAsClient makes a voter a client, as staff: 201 for a new client, 200 when the
// studio already had one with the handle.
func (h *Handler) AddVoterAsClient(ctx context.Context, req api.AddVoterAsClientRequestObject) (api.AddVoterAsClientResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.AddVoterAsClient401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.AddVoterAsClient403JSONResponse(errNoActiveStudio), nil
	}
	c, created, err := h.svc.AddVoterAsClient(ctx, p.Scope(), req.PollId, req.Handle)
	switch {
	case err == nil && created:
		return api.AddVoterAsClient201JSONResponse(clientToAPI(c)), nil
	case err == nil:
		return api.AddVoterAsClient200JSONResponse(clientToAPI(c)), nil
	case errors.Is(err, ErrNotFound):
		return api.AddVoterAsClient404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrVoterNotFound):
		return api.AddVoterAsClient404JSONResponse(errVoterNotFound), nil
	case errors.Is(err, ErrInvalidHandle):
		return api.AddVoterAsClient422JSONResponse(errBadHandle), nil
	default:
		return nil, err
	}
}

// GetPublicPoll shows a poll by studio slug.
func (h *Handler) GetPublicPoll(ctx context.Context, req api.GetPublicPollRequestObject) (api.GetPublicPollResponseObject, error) {
	p, err := h.svc.Public(ctx, req.Slug, cookieValue(req.Params.TpC), req.PollId)
	switch {
	case errors.Is(err, ErrStudioNotFound):
		return api.GetPublicPoll404JSONResponse(errStudioNotFound), nil
	case errors.Is(err, ErrNotFound):
		return api.GetPublicPoll404JSONResponse(errNotFound), nil
	case err != nil:
		return nil, err
	}
	out := api.GetPublicPoll200JSONResponse{
		Question: p.Question, State: api.PublicPollState(p.State), ClosesAt: p.ClosesAt,
		Options: make([]api.PublicPollOption, 0, len(p.Options)),
		Visitor: api.PollVisitor{Known: p.Known},
	}
	if p.FirstName != "" {
		out.Visitor.FirstName = &p.FirstName
	}
	for _, o := range p.Options {
		out.Options = append(out.Options, api.PublicPollOption{Id: o.ID, Label: o.Label})
	}
	return out, nil
}

// VotePublicPoll records a vote by studio slug.
func (h *Handler) VotePublicPoll(ctx context.Context, req api.VotePublicPollRequestObject) (api.VotePublicPollResponseObject, error) {
	if req.Body == nil {
		return api.VotePublicPoll400JSONResponse(errNoBody), nil
	}
	bucket := clientip.Bucket(clientip.From(ctx))
	if bucket == "" {
		bucket = clientip.From(ctx)
	}
	in := VoteInput{OptionID: req.Body.OptionId}
	if req.Body.Handle != nil {
		in.Handle = *req.Body.Handle
	}
	if req.Body.Name != nil {
		in.Name = *req.Body.Name
	}
	err := h.svc.Vote(ctx, req.Slug, cookieValue(req.Params.TpC), bucket, req.PollId, in)
	switch {
	case err == nil:
		return api.VotePublicPoll200JSONResponse{OptionId: in.OptionID}, nil
	case errors.Is(err, ErrTooManyVotes):
		return api.VotePublicPoll429JSONResponse(errTooMany), nil
	case errors.Is(err, ErrStudioNotFound):
		return api.VotePublicPoll404JSONResponse(errStudioNotFound), nil
	case errors.Is(err, ErrNotFound):
		return api.VotePublicPoll404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrClosed):
		return api.VotePublicPoll409JSONResponse(errClosed), nil
	case errors.Is(err, ErrInvalidHandle):
		return api.VotePublicPoll422JSONResponse(errBadHandle), nil
	case errors.Is(err, ErrInvalidOption):
		return api.VotePublicPoll422JSONResponse(errBadOption), nil
	case errors.Is(err, ErrBadName):
		return api.VotePublicPoll422JSONResponse(errBadName), nil
	default:
		return nil, err
	}
}
