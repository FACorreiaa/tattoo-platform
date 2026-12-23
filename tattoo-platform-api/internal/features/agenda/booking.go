package agenda

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

const (
	// leastNotice is the notice a visitor gives even when the studio asks for less (ruling
	// R25): a request expires requestNotice before its start, so this leaves the artist an
	// hour to answer.
	leastNotice = requestNotice + time.Hour
	// maxSlotDays is the most days of free slots asked for at once.
	maxSlotDays = 31
	// slotReadsPerMinute is how often one address (clientip.Bucket) may ask for free slots,
	// the heaviest of what a stranger can read (ruling R33).
	slotReadsPerMinute = 60
)

var (
	// ErrBookingClosed means the studio takes no bookings online, or not for this service, or
	// not with this artist. An id it does not have is the same.
	ErrBookingClosed = errors.New("agenda: booking closed")
	// ErrInvalidDays means free slots asked for no day, or for over 31.
	ErrInvalidDays = errors.New("agenda: invalid days")
)

// PublicArtist is an artist as visitors see them. It has no email: that is never public.
type PublicArtist struct {
	ID          uuid.UUID
	DisplayName string
}

// Offer is what a studio's public page says about booking.
type Offer struct {
	Open     bool // the studio takes bookings online
	TimeZone string
	Services []StudioService // the archived ones left out
	Artists  []PublicArtist  // who can be booked, by name; none unless Open
	Policies *Policies       // nil when there is nothing to show
}

// PublicBooking returns the studio's offer to a visitor. It writes nothing.
func (s *Service) PublicBooking(ctx context.Context, studioID uuid.UUID) (Offer, error) {
	var out Offer
	err := s.db.WithTenant(ctx, rls.System(studioID), func(q *sqlc.Queries) error {
		settings, err := settingsIn(ctx, q, studioID)
		if err != nil {
			return err
		}
		out.Open = settings.BookingEnabled
		if out.TimeZone, err = q.GetTenantTimeZone(ctx, studioID); err != nil {
			return err
		}
		services, err := q.ListServices(ctx)
		if err != nil {
			return err
		}
		for i := range services {
			if services[i].ArchivedAt == nil {
				out.Services = append(out.Services, toStudioService(services[i]))
			}
		}
		if out.Open {
			if out.Artists, err = publicArtists(ctx, q, studioID); err != nil {
				return err
			}
		}
		policies, err := policiesIn(ctx, q)
		if err == nil && !policies.empty() {
			out.Policies = &policies
		}
		return err
	})
	if err != nil {
		return Offer{}, wrap("public booking", err)
	}
	return out, nil
}

// PublicSlots returns the starts a visitor can ask for, of a service with an artist, on days
// calendar days from the date of from, in the studio's zone. It writes nothing.
func (s *Service) PublicSlots(ctx context.Context, studioID, serviceID, artistID uuid.UUID, from time.Time, days int) ([]time.Time, error) {
	if days < 1 || days > maxSlotDays {
		return nil, ErrInvalidDays
	}
	var out []time.Time
	err := s.db.WithTenant(ctx, rls.System(studioID), func(q *sqlc.Queries) error {
		b, err := bookableIn(ctx, q, studioID, serviceID, artistID)
		if err != nil {
			return err
		}
		out, err = b.slotsIn(ctx, q, s.now(), from, days)
		return err
	})
	return out, wrap("public slots", err)
}

// bookable is a service that a visitor can book online with an artist.
type bookable struct {
	service  StudioService
	artist   Artist // with a DisplayName and Rules
	settings Settings
	loc      *time.Location // the studio's
}

// bookableIn reads what a visitor asks to book, in the caller's transaction: a booking checks
// it again after it takes the artist's agenda. ErrBookingClosed when it is not on offer.
func bookableIn(ctx context.Context, q *sqlc.Queries, tenantID, serviceID, artistID uuid.UUID) (bookable, error) {
	settings, err := settingsIn(ctx, q, tenantID)
	if err != nil {
		return bookable{}, err
	}
	if !settings.BookingEnabled {
		return bookable{}, ErrBookingClosed
	}
	service, err := q.GetService(ctx, serviceID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (service.ArchivedAt != nil || !service.BookableOnline)) {
		return bookable{}, ErrBookingClosed
	}
	if err != nil {
		return bookable{}, err
	}
	artists, err := listArtists(ctx, q, tenantID)
	if err != nil {
		return bookable{}, err
	}
	i := slices.IndexFunc(artists, func(a Artist) bool { return a.UserID == artistID && a.takesBookings() })
	if i < 0 {
		return bookable{}, ErrBookingClosed
	}
	loc, err := studioZone(ctx, q, tenantID)
	if err != nil {
		return bookable{}, err
	}
	return bookable{service: toStudioService(service), artist: artists[i], settings: settings, loc: loc}, nil
}

// slotsIn are the free starts of b on days calendar days from the date of from, in b.loc, in
// the caller's transaction. A start is at least the studio's notice from now, or leastNotice
// if that is longer, and at the latest on the day HorizonDays after today. What takes a time
// is what ListTakenTimes says at now, so a request past its expiry takes none.
func (b *bookable) slotsIn(ctx context.Context, q *sqlc.Queries, now, from time.Time, days int) ([]time.Time, error) {
	// Whole days are calendar days of the studio, 23 or 25 hours long when its clocks change.
	y, m, d := from.Date()
	start, end := WallTime(y, m, d, 0, b.loc), WallTime(y, m, d+days, 0, b.loc)
	y, m, d = now.In(b.loc).Date()
	if closes := WallTime(y, m, d+b.settings.HorizonDays+1, 0, b.loc); closes.Before(end) {
		end = closes
	}
	if soonest := now.Add(max(time.Duration(b.settings.MinNoticeHours)*time.Hour, leastNotice)); soonest.After(start) {
		start = soonest
	}
	if !start.Before(end) {
		return nil, nil
	}
	rows, err := q.ListTakenTimes(ctx, sqlc.ListTakenTimesParams{ArtistUserID: b.artist.UserID, FromAt: start, ToAt: end, Now: now})
	if err != nil {
		return nil, err
	}
	taken := make([]Span, 0, len(rows))
	for _, r := range rows {
		taken = append(taken, Span{Start: r.StartsAt, End: r.EndsAt})
	}
	return Slots(b.loc, b.artist.Rules, taken, time.Duration(b.service.DurationMinutes)*time.Minute, start, end), nil
}

// slotsOnDayOf are slotsIn on the one day, in the studio's zone, that the instant at falls on.
// slotsIn takes a date as it is written, and an instant's own may be the day before or after.
func (b *bookable) slotsOnDayOf(ctx context.Context, q *sqlc.Queries, now, at time.Time) ([]time.Time, error) {
	return b.slotsIn(ctx, q, now, at.In(b.loc), 1)
}

// takesBookings says a visitor may book a: they said so, and have a public name and hours.
func (a *Artist) takesBookings() bool {
	return a.BookableOnline && a.DisplayName != nil && len(a.Rules) > 0
}

// publicArtists are the artists a visitor can book, by name. A guest is none of listArtists.
func publicArtists(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) ([]PublicArtist, error) {
	artists, err := listArtists(ctx, q, tenantID)
	if err != nil {
		return nil, err
	}
	var out []PublicArtist
	for i := range artists {
		if a := &artists[i]; a.takesBookings() {
			out = append(out, PublicArtist{ID: a.UserID, DisplayName: *a.DisplayName})
		}
	}
	slices.SortFunc(out, func(a, b PublicArtist) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName)), cmp.Compare(a.ID.String(), b.ID.String()))
	})
	return out, nil
}

// studioZone is the time zone of a studio.
func studioZone(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (*time.Location, error) {
	zone, err := q.GetTenantTimeZone(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return time.LoadLocation(zone)
}
