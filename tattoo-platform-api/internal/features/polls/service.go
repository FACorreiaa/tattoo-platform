// Package polls is the studio's polls with named voters: a staff-managed question with
// two to six options, a public page that takes votes (a visitor with a personal link needs
// no handle, anyone else gives an Instagram handle), and the results with who voted.
// Polls never create clients on their own; staff can turn a voter into one.
package polls

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/ratelimit"
	"tt-platform-api/internal/platform/rls"
)

// Poll states.
const (
	StateDraft  = "draft"
	StateOpen   = "open"
	StateClosed = "closed"
)

const (
	maxQuestion      = 200
	maxLabel         = 80
	maxVoterName     = 80
	minOptions       = 2
	maxOptions       = 6
	votesPerHour     = 20
	kindPollVote     = "poll_vote"
	castLink         = "link"
	castHandle       = "handle"
	consentWithdrawn = "withdrawn"
	sourceInstagram  = "instagram"
)

var (
	// ErrNotFound means the scope sees no such poll, or (on the public routes) the poll is a draft.
	ErrNotFound = errors.New("polls: poll not found")
	// ErrNotDraft means a poll that is no longer a draft was edited.
	ErrNotDraft = errors.New("polls: poll is not a draft")
	// ErrBadState means a poll was opened or closed from the wrong state.
	ErrBadState = errors.New("polls: wrong state for this change")
	// ErrBadQuestion means the question is not 1 to 200 characters.
	ErrBadQuestion = errors.New("polls: bad question")
	// ErrBadOptions means there are not 2 to 6 options of 1 to 80 characters.
	ErrBadOptions = errors.New("polls: bad options")
	// ErrBadClosingDay means the last day to vote is already over in the studio's zone, or
	// more than a year away.
	ErrBadClosingDay = errors.New("polls: bad closing day")
	// ErrStyleNotFound means an option names no active post value of the studio: unknown,
	// archived, in an archived group, or a photo's Tipo.
	ErrStyleNotFound = errors.New("polls: style not found")
	// ErrStudioNotFound means no studio has the slug.
	ErrStudioNotFound = errors.New("polls: studio not found")
	// ErrClosed means the poll no longer takes votes.
	ErrClosed = errors.New("polls: poll closed")
	// ErrTooManyVotes means the caller is over the vote limit.
	ErrTooManyVotes = errors.New("polls: too many votes")
	// ErrInvalidHandle means the voter gave no usable Instagram handle.
	ErrInvalidHandle = errors.New("polls: invalid instagram handle")
	// ErrInvalidOption means the option is not one of the poll's.
	ErrInvalidOption = errors.New("polls: invalid option")
	// ErrBadName means the voter's name is over 80 characters, or holds a control character or a brace.
	ErrBadName = errors.New("polls: bad voter name")
	// ErrVoterNotFound means no vote with the handle exists in the poll.
	ErrVoterNotFound = errors.New("polls: voter not found")
)

// Visitors says whom a tp_c cookie stands for at a studio. insights.Service implements it;
// polls does not import insights. known is true only for a live personal link of this
// studio, and consented is true when that client's insights consent is granted.
type Visitors interface {
	Known(ctx context.Context, studioID uuid.UUID, cookie string) (clientID uuid.UUID, firstName string, known, consented bool, err error)
	// ConsentIn is the client's current insights consent: "granted", "withdrawn" or "unasked".
	// It runs on the caller's transaction (q) and never opens one: a vote must never hold one
	// pooled connection while it waits for a second.
	ConsentIn(ctx context.Context, q *sqlc.Queries, clientID uuid.UUID) (state string, err error)
}

// Service manages polls and takes votes.
type Service struct {
	db       *rls.Runner
	now      func() time.Time
	visitors Visitors
	limiter  *ratelimit.Limiter
}

// NewService returns a Service on r, on the clock now.
func NewService(r *rls.Runner, now func() time.Time, v Visitors) *Service {
	return &Service{db: r, now: now, visitors: v, limiter: ratelimit.New(votesPerHour, time.Hour, now)}
}

// Option is one choice of a poll.
type Option struct {
	ID      uuid.UUID
	Label   string
	StyleID *uuid.UUID
}

// Poll is a poll with its options in order.
type Poll struct {
	ID        uuid.UUID
	Question  string
	State     string
	ClosesOn  *time.Time // the last day to vote in the studio's zone, at midnight UTC
	ClosesAt  *time.Time // when that day ends
	Options   []Option
	CreatedAt time.Time
}

// OptionInput is one option of a new or replaced poll.
type OptionInput struct {
	Label   string
	StyleID *uuid.UUID
}

// Input is a poll's editable content.
type Input struct {
	Question string
	Options  []OptionInput
	ClosesOn *time.Time // the last day to vote; only its date counts
	// KeepClosing keeps an updated poll's closing time when there is no ClosesOn: the sender
	// knows of the closing time, but not of the day.
	KeepClosing bool
}

func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("polls: %s: %w", op, err)
}

func runes(s string) int { return utf8.RuneCountInString(s) }

// clean validates in and returns it trimmed.
func clean(in Input) (Input, error) {
	q := strings.TrimSpace(in.Question)
	if n := runes(q); n == 0 || n > maxQuestion || !utf8.ValidString(q) {
		return Input{}, ErrBadQuestion
	}
	if len(in.Options) < minOptions || len(in.Options) > maxOptions {
		return Input{}, ErrBadOptions
	}
	out := Input{Question: q, ClosesOn: in.ClosesOn, KeepClosing: in.KeepClosing, Options: make([]OptionInput, 0, len(in.Options))}
	for _, o := range in.Options {
		l := strings.TrimSpace(o.Label)
		if n := runes(l); n == 0 || n > maxLabel || !utf8.ValidString(l) {
			return Input{}, ErrBadOptions
		}
		out.Options = append(out.Options, OptionInput{Label: l, StyleID: o.StyleID})
	}
	return out, nil
}

// dayAfter is the first moment of the day after y-m-d in loc. That is midnight, or later
// where the clocks go forward at midnight and it does not exist.
func dayAfter(y int, m time.Month, d int, loc *time.Location) time.Time {
	at := time.Date(y, m, d+1, 0, 0, 0, 0, loc)
	if at.Hour() >= 12 { // still the evening before
		_, at = at.ZoneBounds()
	}
	return at
}

// closingTime is when the last day to vote, on, ends in the studio's zone. A day that is
// already over is refused, because the poll would be closed from the start, and so is one
// more than a year from today.
func closingTime(on *time.Time, loc *time.Location, now time.Time) (*time.Time, error) {
	if on == nil {
		return nil, nil
	}
	y, m, d := on.Date()
	at := dayAfter(y, m, d, loc)
	ty, tm, td := now.In(loc).Date()
	if !now.Before(at) || at.After(dayAfter(ty+1, tm, td, loc)) {
		return nil, ErrBadClosingDay
	}
	return &at, nil
}

// closingDay is the last day with a moment before at in the studio's zone, at midnight UTC.
func closingDay(at *time.Time, loc *time.Location) *time.Time {
	if at == nil {
		return nil
	}
	y, m, d := at.Add(-time.Nanosecond).In(loc).Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return &day
}

// zone is the studio's time zone.
func (s *Service) zone(ctx context.Context, tenantID uuid.UUID) (*time.Location, error) {
	var name string
	if err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		name, err = q.GetTenantTimeZone(ctx, tenantID)
		return err
	}); err != nil {
		return nil, wrap("studio zone", err)
	}
	return loadZone(name), nil
}

// effectiveState is the state a poll answers with: an open poll whose closing time has
// passed is closed.
func effectiveState(p sqlc.Poll, now time.Time) string {
	if p.State == StateOpen && p.ClosesAt != nil && !now.Before(*p.ClosesAt) {
		return StateClosed
	}
	return p.State
}

func toPoll(p sqlc.Poll, opts []sqlc.PollOption, now time.Time, loc *time.Location) Poll {
	out := Poll{
		ID: p.ID, Question: p.Question, State: effectiveState(p, now), CreatedAt: p.CreatedAt,
		ClosesOn: closingDay(p.ClosesAt, loc), ClosesAt: p.ClosesAt, Options: make([]Option, 0, len(opts)),
	}
	for _, o := range opts {
		out.Options = append(out.Options, Option{ID: o.ID, Label: o.Label, StyleID: o.StyleID})
	}
	return out
}

// writeOptions stores the options of poll, after checking each style is an active post
// value of the studio: not archived, not in an archived group, not a photo's Tipo.
func writeOptions(ctx context.Context, q *sqlc.Queries, tenantID, poll uuid.UUID, opts []OptionInput) error {
	for i, o := range opts {
		if o.StyleID != nil {
			_, err := q.GetActivePostStyle(ctx, *o.StyleID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrStyleNotFound
			}
			if err != nil {
				return err
			}
		}
		if err := q.InsertPollOption(ctx, sqlc.InsertPollOptionParams{
			TenantID: tenantID, PollID: poll, Label: o.Label, Position: int16(i), StyleID: o.StyleID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// List lists the studio's polls, newest first.
func (s *Service) List(ctx context.Context, scope rls.Scope) ([]Poll, error) {
	loc, err := s.zone(ctx, scope.TenantID)
	if err != nil {
		return nil, err
	}
	var out []Poll
	err = s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		polls, err := q.ListPolls(ctx)
		if err != nil {
			return err
		}
		opts, err := q.ListAllPollOptions(ctx)
		if err != nil {
			return err
		}
		byPoll := make(map[uuid.UUID][]sqlc.PollOption, len(polls))
		for _, o := range opts {
			byPoll[o.PollID] = append(byPoll[o.PollID], o)
		}
		out = make([]Poll, 0, len(polls))
		for i := range polls {
			out = append(out, toPoll(polls[i], byPoll[polls[i].ID], s.now(), loc))
		}
		return nil
	})
	return out, wrap("list", err)
}

func (s *Service) load(ctx context.Context, q *sqlc.Queries, p sqlc.Poll, loc *time.Location) (Poll, error) {
	opts, err := q.ListPollOptions(ctx, p.ID)
	if err != nil {
		return Poll{}, err
	}
	return toPoll(p, opts, s.now(), loc), nil
}

// Create stores a draft poll made by scope's user.
func (s *Service) Create(ctx context.Context, scope rls.Scope, in Input) (Poll, error) {
	in, err := clean(in)
	if err != nil {
		return Poll{}, err
	}
	loc, err := s.zone(ctx, scope.TenantID)
	if err != nil {
		return Poll{}, err
	}
	closesAt, err := closingTime(in.ClosesOn, loc, s.now())
	if err != nil {
		return Poll{}, err
	}
	var out Poll
	err = s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		p, err := q.InsertPoll(ctx, sqlc.InsertPollParams{TenantID: scope.TenantID, Question: in.Question, ClosesAt: closesAt, CreatedBy: scope.UserID})
		if err != nil {
			return err
		}
		if err := writeOptions(ctx, q, scope.TenantID, p.ID, in.Options); err != nil {
			return err
		}
		out, err = s.load(ctx, q, p, loc)
		return err
	})
	if errors.Is(err, ErrStyleNotFound) {
		return Poll{}, err
	}
	return out, wrap("create", err)
}

// Update replaces a draft poll's question, options and closing time.
func (s *Service) Update(ctx context.Context, scope rls.Scope, id uuid.UUID, in Input) (Poll, error) {
	in, err := clean(in)
	if err != nil {
		return Poll{}, err
	}
	loc, err := s.zone(ctx, scope.TenantID)
	if err != nil {
		return Poll{}, err
	}
	closesAt, err := closingTime(in.ClosesOn, loc, s.now())
	if err != nil {
		return Poll{}, err
	}
	var out Poll
	err = s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		cur, err := q.GetPollForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if cur.State != StateDraft {
			return ErrNotDraft
		}
		if in.ClosesOn == nil && in.KeepClosing {
			closesAt = cur.ClosesAt
		}
		p, err := q.UpdateDraftPoll(ctx, sqlc.UpdateDraftPollParams{ID: id, Question: in.Question, ClosesAt: closesAt})
		if err != nil {
			return err
		}
		if err := q.DeletePollOptions(ctx, id); err != nil {
			return err
		}
		if err := writeOptions(ctx, q, scope.TenantID, id, in.Options); err != nil {
			return err
		}
		out, err = s.load(ctx, q, p, loc)
		return err
	})
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrNotDraft) || errors.Is(err, ErrStyleNotFound) {
		return Poll{}, err
	}
	return out, wrap("update", err)
}

// Open opens a draft poll, unless its last day to vote is over.
func (s *Service) Open(ctx context.Context, scope rls.Scope, id uuid.UUID) (Poll, error) {
	return s.move(ctx, scope, id, StateDraft, StateOpen)
}

// Close closes an open poll.
func (s *Service) Close(ctx context.Context, scope rls.Scope, id uuid.UUID) (Poll, error) {
	return s.move(ctx, scope, id, StateOpen, StateClosed)
}

func (s *Service) move(ctx context.Context, scope rls.Scope, id uuid.UUID, from, to string) (Poll, error) {
	loc, err := s.zone(ctx, scope.TenantID)
	if err != nil {
		return Poll{}, err
	}
	var out Poll
	err = s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		cur, err := q.GetPollForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if to == StateOpen && cur.State == from && cur.ClosesAt != nil && !s.now().Before(*cur.ClosesAt) {
			return ErrBadClosingDay // it would be closed from the start, and no longer editable
		}
		p, err := q.SetPollState(ctx, sqlc.SetPollStateParams{ID: id, FromState: from, ToState: to})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBadState
		}
		if err != nil {
			return err
		}
		out, err = s.load(ctx, q, p, loc)
		return err
	})
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrBadState) || errors.Is(err, ErrBadClosingDay) {
		return Poll{}, err
	}
	return out, wrap("change state", err)
}

// OptionResult is an option and its votes.
type OptionResult struct {
	ID    uuid.UUID
	Label string
	Votes int64
}

// Voter is one vote, with whoever cast it.
type Voter struct {
	Name     string
	Handle   *string
	ClientID *uuid.UUID
	OptionID uuid.UUID
}

// Results is a poll's counts and its voters, oldest vote first.
type Results struct {
	Options []OptionResult
	Voters  []Voter
}

// Results returns the counts per option and who voted.
func (s *Service) Results(ctx context.Context, scope rls.Scope, id uuid.UUID) (Results, error) {
	var out Results
	err := s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		if _, err := q.GetPoll(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		opts, err := q.PollOptionVotes(ctx, id)
		if err != nil {
			return err
		}
		voters, err := q.ListPollVoters(ctx, id)
		if err != nil {
			return err
		}
		out.Options = make([]OptionResult, 0, len(opts))
		for _, o := range opts {
			out.Options = append(out.Options, OptionResult{ID: o.ID, Label: o.Label, Votes: o.Votes})
		}
		out.Voters = make([]Voter, 0, len(voters))
		for _, v := range voters {
			name := ""
			switch {
			case v.VoterName != nil:
				name = *v.VoterName
			case v.ClientName != nil:
				name = *v.ClientName
			case v.VoterHandle != nil:
				name = *v.VoterHandle
			}
			out.Voters = append(out.Voters, Voter{Name: name, Handle: v.VoterHandle, ClientID: v.ClientID, OptionID: v.OptionID})
		}
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		return Results{}, err
	}
	return out, wrap("results", err)
}

// AddVoterAsClient makes the voter with this handle a client. A vote that is already linked
// answers with its client and changes nothing, even when that client's handle is another by
// now. If the studio already has a client with the handle, that client is used. In both cases
// created is false: no duplicate. Unless the vote was linked, every unlinked vote with the
// handle, in any poll of the studio, is linked to the client.
func (s *Service) AddVoterAsClient(ctx context.Context, scope rls.Scope, pollID uuid.UUID, rawHandle string) (c sqlc.Client, created bool, err error) {
	err = s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		if _, err := q.GetPoll(ctx, pollID); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		handle, ok := contact.NormalizeInstagram(rawHandle)
		if !ok {
			return ErrInvalidHandle
		}
		if err := q.LockVoter(ctx, "handle:"+handle); err != nil {
			return err
		}
		name, err := q.PollVoterName(ctx, sqlc.PollVoterNameParams{PollID: pollID, Handle: &handle})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrVoterNotFound
		}
		if err != nil {
			return err
		}
		c, err = q.PollVoterClient(ctx, sqlc.PollVoterClientParams{PollID: pollID, Handle: &handle})
		if err == nil || !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		c, err = q.GetClientByInstagram(ctx, &handle)
		switch {
		case err == nil:
		case errors.Is(err, pgx.ErrNoRows):
			if name == "" {
				name = handle
			}
			source := sourceInstagram
			id := uuid.New()
			// As clients.Create: the creator is assigned, unless an assistant.
			if scope.Role != rls.RoleAssistant {
				if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: scope.TenantID, ClientID: id, UserID: scope.UserID}); err != nil {
					return err
				}
			}
			c, err = q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{
				TenantID: scope.TenantID, ID: id, Name: name, InstagramHandle: &handle, Source: &source,
			})
			if err != nil {
				return err
			}
			created = true
		default:
			return err
		}
		_, err = q.LinkVotesToClient(ctx, sqlc.LinkVotesToClientParams{ClientID: &c.ID, Handle: &handle})
		return err
	})
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalidHandle) || errors.Is(err, ErrVoterNotFound) {
		return sqlc.Client{}, false, err
	}
	return c, created, wrap("add voter as client", err)
}

// PublicPoll is what the public page shows of a poll.
type PublicPoll struct {
	Question  string
	State     string // open or closed
	ClosesAt  *time.Time
	Options   []Option
	Known     bool
	FirstName string
}

type studio struct {
	ID  uuid.UUID
	Loc *time.Location
}

func (s studio) today(t time.Time) time.Time {
	y, m, d := t.In(s.Loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func loadZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		loc, err = time.LoadLocation("Europe/Lisbon")
		if err != nil {
			return time.UTC
		}
	}
	return loc
}

// publicStudio resolves a slug on the server.
func (s *Service) publicStudio(ctx context.Context, slug string) (studio, error) {
	var row sqlc.GetTenantPublicBySlugRow
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		row, err = q.GetTenantPublicBySlug(ctx, strings.TrimSpace(slug))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return studio{}, ErrStudioNotFound
	}
	if err != nil {
		return studio{}, wrap("studio by slug", err)
	}
	return studio{ID: row.ID, Loc: loadZone(row.TimeZone)}, nil
}

// Public returns a poll of the studio named by slug. A draft is not found; a poll that no
// longer takes votes is shown with state closed.
func (s *Service) Public(ctx context.Context, slug, cookie string, id uuid.UUID) (PublicPoll, error) {
	st, err := s.publicStudio(ctx, slug)
	if err != nil {
		return PublicPoll{}, err
	}
	var out PublicPoll
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		p, err := q.GetPoll(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && p.State == StateDraft) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		full, err := s.load(ctx, q, p, st.Loc)
		if err != nil {
			return err
		}
		out = PublicPoll{Question: full.Question, State: full.State, ClosesAt: full.ClosesAt, Options: full.Options}
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		return PublicPoll{}, err
	}
	if err != nil {
		return PublicPoll{}, wrap("public poll", err)
	}
	_, out.FirstName, out.Known, _, err = s.visitors.Known(ctx, st.ID, cookie)
	return out, wrap("visitor", err)
}

// VoteInput is a vote as the public page sends it.
type VoteInput struct {
	OptionID uuid.UUID
	Handle   string
	Name     string
}

// Vote records a vote in an open poll of the studio named by slug. bucket is the caller's
// rate-limit key.
//
// A visitor whose cookie is a live link of this studio votes as that client and needs no
// handle. Anyone else gives an Instagram handle, which is matched to a client of the
// studio when one has it. The vote of a known visitor with granted consent, or of a voter
// matched to a client by handle (who identified themselves) unless that client withdrew
// insights consent, also records a poll_vote signal for that client, once a day, in the
// vote's transaction.
//
// A handle can be typed by anyone, so a vote cast by handle never overwrites one cast
// through the client's link (cast_via): it is dropped and the answer is the same. A link
// vote replaces an earlier handle vote.
func (s *Service) Vote(ctx context.Context, slug, cookie, bucket string, pollID uuid.UUID, in VoteInput) error {
	if !s.limiter.Allow(bucket) {
		return ErrTooManyVotes
	}
	st, err := s.publicStudio(ctx, slug)
	if err != nil {
		return err
	}
	visitorID, _, known, consented, err := s.visitors.Known(ctx, st.ID, cookie)
	if err != nil {
		return wrap("visitor", err)
	}
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		p, err := q.GetPoll(ctx, pollID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && p.State == StateDraft) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if effectiveState(p, s.now()) != StateOpen {
			return ErrClosed
		}
		opts, err := q.ListPollOptions(ctx, pollID)
		if err != nil {
			return err
		}
		if !hasOption(opts, in.OptionID) {
			return ErrInvalidOption
		}
		name := strings.TrimSpace(in.Name)
		if runes(name) > maxVoterName || !utf8.ValidString(name) ||
			strings.ContainsFunc(name, unicode.IsControl) || strings.ContainsAny(name, "{}") {
			return ErrBadName
		}
		var namePtr *string
		if name != "" {
			namePtr = &name
		}

		var clientID *uuid.UUID
		var handle *string
		signal := false
		cast := castHandle
		if known {
			cast = castLink
			clientID = &visitorID
			signal = consented
		} else {
			h, ok := contact.NormalizeInstagram(in.Handle)
			if !ok {
				return ErrInvalidHandle
			}
			handle = &h
			match, err := q.GetClientByInstagram(ctx, &h)
			switch {
			case err == nil:
				clientID = &match.ID
				state, err := s.visitors.ConsentIn(ctx, q, match.ID)
				if err != nil {
					return err
				}
				signal = state != consentWithdrawn // they identified themselves to vote
			case errors.Is(err, pgx.ErrNoRows):
			default:
				return err
			}
		}

		key := pollID.String() + ":handle:" + *orEmpty(handle)
		if clientID != nil {
			key = pollID.String() + ":client:" + clientID.String()
		}
		if err := q.LockVoter(ctx, key); err != nil {
			return err
		}
		existing, err := q.FindPollVotes(ctx, sqlc.FindPollVotesParams{PollID: pollID, ClientID: clientID, VoterHandle: handle})
		if err != nil {
			return err
		}
		if cast == castHandle {
			for _, e := range existing {
				if e.CastVia == castLink {
					return nil // a handle cannot overwrite the client's own link vote
				}
			}
		}
		if len(existing) == 0 {
			err = q.InsertPollVote(ctx, sqlc.InsertPollVoteParams{
				TenantID: st.ID, PollID: pollID, OptionID: in.OptionID, ClientID: clientID, VoterHandle: handle, VoterName: namePtr, CastVia: cast,
			})
		} else {
			for _, extra := range existing[1:] { // a handle and a client that are one person
				if err := q.DeletePollVote(ctx, extra.ID); err != nil {
					return err
				}
			}
			err = q.ReplacePollVote(ctx, sqlc.ReplacePollVoteParams{
				ID: existing[0].ID, OptionID: in.OptionID, ClientID: clientID, VoterHandle: handle, VoterName: namePtr, CastVia: cast,
			})
		}
		if err != nil {
			return err
		}
		if signal && clientID != nil {
			_, err = q.InsertSignal(ctx, sqlc.InsertSignalParams{
				TenantID: st.ID, ClientID: *clientID, Kind: kindPollVote, SubjectID: &pollID, Day: st.today(s.now()),
			})
		}
		return err
	})
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrClosed), errors.Is(err, ErrInvalidOption),
		errors.Is(err, ErrBadName), errors.Is(err, ErrInvalidHandle):
		return err
	}
	return wrap("vote", err)
}

func hasOption(opts []sqlc.PollOption, id uuid.UUID) bool {
	for _, o := range opts {
		if o.ID == id {
			return true
		}
	}
	return false
}

func orEmpty(s *string) *string {
	if s == nil {
		e := ""
		return &e
	}
	return s
}
