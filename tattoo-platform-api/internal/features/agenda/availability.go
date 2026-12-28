package agenda

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
)

const (
	maxDisplayName  = 60  // runes
	maxRangesPerDay = 4   // opening ranges on one weekday
	maxNote         = 500 // runes
	maxBlock        = 366 * 24 * time.Hour
	minutesPerDay   = 24 * 60
	sourceManual    = "manual"
)

// Artist is someone with an agenda at the studio, with their public name and weekly hours: an
// owner, an artist, or a guest who is invited or here. One who never saved has no DisplayName,
// takes no online bookings and has no rules.
type Artist struct {
	UserID         uuid.UUID
	Email          string
	Guest          bool
	GuestName      string // a guest's name in the invitation
	Days           []Days // when a visitor may ask for a guest, by first day
	DisplayName    *string
	BookableOnline bool
	Rules          []Range // by weekday, then start
}

// ArtistInput is what PutArtist saves: the public name, the booking switch and the whole
// week.
type ArtistInput struct {
	DisplayName    string
	BookableOnline bool
	Rules          []Range // empty clears the week; nil, none given, is refused
}

// BusyBlock is a stretch of time an artist is not free.
type BusyBlock struct {
	ID       uuid.UUID
	ArtistID uuid.UUID
	StartsAt time.Time
	EndsAt   time.Time
	Source   string // manual or google
	Note     *string
}

// BusyInput is time off as it is entered by hand.
type BusyInput struct {
	ArtistID uuid.UUID
	StartsAt time.Time
	EndsAt   time.Time
	Note     string
}

// Artists returns everyone with an agenda at the studio, by email.
func (s *Service) Artists(ctx context.Context, p tenancy.Principal) ([]Artist, error) {
	var out []Artist
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		out, err = s.artists(ctx, q, p)
		return err
	})
	return out, wrap("artists", err)
}

// listArtists is everyone with an agenda at a studio at now, by email.
func listArtists(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, now time.Time) ([]Artist, error) {
	members, err := artistMembers(ctx, q, tenantID, now)
	if err != nil {
		return nil, err
	}
	days, err := q.ListPublicGuestDays(ctx, now)
	if err != nil {
		return nil, err
	}
	saved, err := q.ListAgendaArtists(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := q.ListAvailabilityRules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Artist, 0, len(members))
	at := map[uuid.UUID]int{}
	for _, m := range members {
		at[m.UserID] = len(out)
		m.Rules = []Range{}
		out = append(out, m)
	}
	for _, d := range days {
		if n, ok := at[d.UserID]; ok {
			out[n].Days = append(out[n].Days, Days{First: d.StartsOn, Last: d.EndsOn})
		}
	}
	// A row of someone who is no longer an artist here is left out.
	for i := range saved {
		if n, ok := at[saved[i].UserID]; ok {
			out[n].DisplayName, out[n].BookableOnline = &saved[i].DisplayName, saved[i].BookableOnline
		}
	}
	for _, r := range rules {
		if n, ok := at[r.ArtistUserID]; ok {
			out[n].Rules = append(out[n].Rules, toRange(r))
		}
	}
	return out, nil
}

// PutArtist replaces an artist's public name, booking switch and week in one transaction.
// Only the owner does it for someone else.
func (s *Service) PutArtist(ctx context.Context, p tenancy.Principal, userID uuid.UUID, in ArtistInput) (Artist, error) {
	if !mayEdit(p, userID) {
		return Artist{}, ErrOwnerOnly
	}
	name, ok := line(in.DisplayName, maxDisplayName)
	if !ok {
		return Artist{}, ErrInvalidDisplayName
	}
	week, err := cleanWeek(in.Rules)
	if err != nil {
		return Artist{}, err
	}
	var out Artist
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		if out, err = artistMember(ctx, q, p.TenantID, userID, s.now()); err != nil {
			return err
		}
		out.DisplayName, out.BookableOnline, out.Rules = &name, in.BookableOnline, week
		// The upsert goes first: it locks the artist's row, so two saves at once take
		// turns and the week is one of theirs, not both.
		if _, err := q.UpsertAgendaArtist(ctx, sqlc.UpsertAgendaArtistParams{
			TenantID: p.TenantID, UserID: userID, DisplayName: name, BookableOnline: in.BookableOnline,
		}); err != nil {
			return err
		}
		if err := q.DeleteAvailabilityRules(ctx, userID); err != nil {
			return err
		}
		for _, r := range week {
			if _, err := q.CreateAvailabilityRule(ctx, sqlc.CreateAvailabilityRuleParams{
				TenantID: p.TenantID, ArtistUserID: userID,
				Weekday: int16(r.Weekday), StartsMin: int16(r.StartMin), EndsMin: int16(r.EndMin), //nolint:gosec // bounded by cleanWeek
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Artist{}, wrap("put artist", err)
	}
	return out, nil
}

// CreateBusyBlock adds time off to an artist's agenda. Only the owner does it for someone
// else.
func (s *Service) CreateBusyBlock(ctx context.Context, p tenancy.Principal, in BusyInput) (BusyBlock, error) {
	if !mayEdit(p, in.ArtistID) {
		return BusyBlock{}, ErrOwnerOnly
	}
	// The database keeps microseconds, so compare what it will store.
	start, end := in.StartsAt.Truncate(time.Microsecond), in.EndsAt.Truncate(time.Microsecond)
	if !end.After(start) || end.Sub(start) > maxBlock {
		return BusyBlock{}, ErrInvalidTime
	}
	text, ok := lines(in.Note, maxNote)
	if !ok {
		return BusyBlock{}, ErrInvalidNote
	}
	var note *string
	if text != "" {
		note = &text
	}
	var out BusyBlock
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if _, err := artistMember(ctx, q, p.TenantID, in.ArtistID, s.now()); err != nil {
			return err
		}
		row, err := q.CreateBusyBlock(ctx, sqlc.CreateBusyBlockParams{
			TenantID: p.TenantID, ArtistUserID: in.ArtistID, StartsAt: start, EndsAt: end, Source: sourceManual, Note: note,
		})
		out = toBusyBlock(row)
		return err
	})
	return out, wrap("create busy block", err)
}

// DeleteBusyBlock removes time off entered by hand. Only the owner does it for someone
// else.
func (s *Service) DeleteBusyBlock(ctx context.Context, p tenancy.Principal, id uuid.UUID) error {
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.GetBusyBlock(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBusyBlockNotFound
		}
		if err != nil {
			return err
		}
		if !mayEdit(p, row.ArtistUserID) {
			return ErrOwnerOnly
		}
		if row.Source != sourceManual {
			return ErrBlockFromCalendar
		}
		n, err := q.DeleteManualBusyBlock(ctx, id)
		if err == nil && n == 0 {
			return ErrBusyBlockNotFound
		}
		return err
	})
	return wrap("delete busy block", err)
}

// mayEdit says p may change the agenda of the artist userID: their own, or any for the
// owner.
func mayEdit(p tenancy.Principal, userID uuid.UUID) bool {
	return p.Role == "owner" || p.UserID == userID
}

// artistMembers are the members of a studio who have an agenda at now, with no more of it than who
// they are: its owners and artists, and the guests with a spot that is not over (ListAgendaGuests).
// memberships is global, so the tenant is explicit.
func artistMembers(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, now time.Time) ([]Artist, error) {
	guests, err := q.ListAgendaGuests(ctx, now)
	if err != nil {
		return nil, err
	}
	names := map[uuid.UUID]string{}
	for _, g := range guests {
		names[g.UserID] = g.GuestName
	}
	rows, err := q.ListStudioMembers(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	var out []Artist
	for _, m := range rows {
		name, isHere := names[m.UserID]
		switch {
		case m.Role == "owner" || m.Role == "artist":
			out = append(out, Artist{UserID: m.UserID, Email: m.Email})
		case m.Role == roleGuest && isHere:
			out = append(out, Artist{UserID: m.UserID, Email: m.Email, Guest: true, GuestName: name})
		}
	}
	return out, nil
}

// artistMember is userID among them; ErrArtistNotFound if they are not one. It is the only
// guard: the user columns of the agenda point at users, not at this studio's members.
func artistMember(ctx context.Context, q *sqlc.Queries, tenantID, userID uuid.UUID, now time.Time) (Artist, error) {
	members, err := artistMembers(ctx, q, tenantID, now)
	if err != nil {
		return Artist{}, err
	}
	for _, m := range members {
		if m.UserID == userID {
			return m, nil
		}
	}
	return Artist{}, ErrArtistNotFound
}

// cleanWeek checks a week of opening ranges and returns it by weekday, then start. Two
// ranges of one day may touch but not overlap.
func cleanWeek(rules []Range) ([]Range, error) {
	if rules == nil {
		return nil, ErrInvalidRules // a week left out must not clear the one saved
	}
	week := append([]Range{}, rules...)
	slices.SortFunc(week, func(a, b Range) int {
		return cmp.Or(cmp.Compare(a.Weekday, b.Weekday), cmp.Compare(a.StartMin, b.StartMin))
	})
	onDay := 0
	for i, r := range week {
		if r.Weekday < 1 || r.Weekday > 7 || r.StartMin < 0 || r.EndMin > minutesPerDay || r.EndMin <= r.StartMin {
			return nil, ErrInvalidRules
		}
		if i == 0 || week[i-1].Weekday != r.Weekday {
			onDay = 1
			continue
		}
		onDay++
		if onDay > maxRangesPerDay || r.StartMin < week[i-1].EndMin {
			return nil, ErrInvalidRules
		}
	}
	return week, nil
}

func toRange(r sqlc.AvailabilityRule) Range {
	return Range{Weekday: int(r.Weekday), StartMin: int(r.StartsMin), EndMin: int(r.EndsMin)}
}

func toBusyBlock(r sqlc.BusyBlock) BusyBlock {
	return BusyBlock{ID: r.ID, ArtistID: r.ArtistUserID, StartsAt: r.StartsAt, EndsAt: r.EndsAt, Source: r.Source, Note: r.Note}
}
