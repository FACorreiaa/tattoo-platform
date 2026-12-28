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
	"tt-platform-api/internal/platform/token"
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

// The limits of an address (clientip.Bucket), as the intake's: visitors on a phone share
// addresses, so a refused request counts only as an attempt.
const (
	// bookingsPerHour is how many requests it may store.
	bookingsPerHour = 5
	// attemptsPerHour is how many it may send, refused ones included.
	attemptsPerHour = 30
)

// How many requests may wait for an answer at once (planning ruling 10): each holds a time.
const (
	maxOpenPerContact = 2
	maxOpenPerStudio  = 20
)

// How many requests may be made in requestWindow, whatever became of them: each mails the
// address on it, which may be a stranger's.
const (
	requestWindow = 24 * time.Hour
	// maxPerContact is how many one contact may make of a studio (ruling R36).
	maxPerContact = 4
	// maxPerStudio is how many a studio takes from everyone (ruling R52): their mails share one
	// sending quota with sign-in links.
	maxPerStudio = 40
)

// pauseReason is why a studio takes no more requests for now; "" when it does.
type pauseReason string

const (
	pausedByOpen  pauseReason = "open_requests"  // until some are answered
	pausedByDaily pauseReason = "daily_requests" // ends by itself
)

// pauseOf is why a studio with these requests takes no more. The daily limit comes first: while
// it holds, answering the open ones does not let another in.
func pauseOf(n sqlc.CountOpenRequestsRow) pauseReason {
	switch {
	case n.StudioRecent >= maxPerStudio:
		return pausedByDaily
	case n.Studio >= maxOpenPerStudio:
		return pausedByOpen
	}
	return ""
}

var (
	// ErrBookingClosed means the studio takes no bookings online, or not for this service, or
	// not with this artist. An id it does not have is the same.
	ErrBookingClosed = errors.New("agenda: booking closed")
	// ErrInvalidDays means free slots asked for no day, or for over 31.
	ErrInvalidDays = errors.New("agenda: invalid days")
	// ErrBookingPaused means the studio has 20 requests to answer, or was sent 40 in 24 hours.
	ErrBookingPaused = errors.New("agenda: booking paused")
	// ErrTooManyOpenRequests means the visitor has 2 requests waiting for an answer, or made 4
	// in 24 hours.
	ErrTooManyOpenRequests = errors.New("agenda: too many open requests")
	// ErrTooManyBookings means an address that stored too many requests this hour, or tried
	// too often.
	ErrTooManyBookings = errors.New("agenda: too many bookings")
)

// Visitors says whom a personal link stands for. insights.Service implements it.
type Visitors interface {
	// Known is known only for a live link of this studio; consented is the client's current
	// insights consent.
	Known(ctx context.Context, studioID uuid.UUID, cookie string) (clientID uuid.UUID, firstName string, known, consented bool, err error)
}

// PublicArtist is an artist as visitors see them. It has no email: that is never public.
type PublicArtist struct {
	ID          uuid.UUID
	DisplayName string
	Days        *Days // of a guest: from the first day they can be asked for to the last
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
			if out.Artists, err = publicArtists(ctx, q, studioID, settings, s.now()); err != nil {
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
		b, err := bookableIn(ctx, q, studioID, serviceID, artistID, s.now())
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
func bookableIn(ctx context.Context, q *sqlc.Queries, tenantID, serviceID, artistID uuid.UUID, now time.Time) (bookable, error) {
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
	artists, err := listArtists(ctx, q, tenantID, now)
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
// is what ListTakenTimes says at now, so a request past its expiry takes none. A guest has none
// but on the days they are announced for.
func (b *bookable) slotsIn(ctx context.Context, q *sqlc.Queries, now, from time.Time, days int) ([]time.Time, error) {
	// Whole days are calendar days of the studio, 23 or 25 hours long when its clocks change.
	y, m, d := from.Date()
	start, end := WallTime(y, m, d, 0, b.loc), WallTime(y, m, d+days, 0, b.loc)
	if _, closes := bookingDays(now, b.settings.HorizonDays, b.loc); closes.Before(end) {
		end = closes
	}
	if soonest := b.settings.soonest(now); soonest.After(start) {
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
	free := Slots(b.loc, b.artist.Rules, taken, time.Duration(b.service.DurationMinutes)*time.Minute, start, end)
	return slices.DeleteFunc(free, func(at time.Time) bool { return !b.artist.hereOn(dateIn(at, b.loc)) }), nil
}

// soonest is the first instant a visitor can ask for at now.
func (s Settings) soonest(now time.Time) time.Time {
	return now.Add(max(time.Duration(s.MinNoticeHours)*time.Hour, leastNotice))
}

// bookingDays is from the start of today in loc to the end of the last day a visitor can book.
func bookingDays(now time.Time, horizonDays int, loc *time.Location) (from, to time.Time) {
	y, m, d := now.In(loc).Date()
	return WallTime(y, m, d, 0, loc), WallTime(y, m, d+horizonDays+1, 0, loc)
}

// BookingDays is the time a studio takes bookings for at now, from the start of today, in its
// zone and with the horizon it has set. It is what an artist's busy times are read for.
func BookingDays(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, now time.Time) (from, to time.Time, err error) {
	settings, err := settingsIn(ctx, q, tenantID)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	loc, err := studioZone(ctx, q, tenantID)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	from, to = bookingDays(now, settings.HorizonDays, loc)
	return from, to, nil
}

// slotsOnDayOf are slotsIn on the one day, in the studio's zone, that the instant at falls on.
// slotsIn takes a date as it is written, and an instant's own may be the day before or after.
func (b *bookable) slotsOnDayOf(ctx context.Context, q *sqlc.Queries, now, at time.Time) ([]time.Time, error) {
	return b.slotsIn(ctx, q, now, at.In(b.loc), 1)
}

// takesBookings says a visitor may book a: they said so, and have a public name and hours, and a
// guest a visit that the studio announces. Bookings would tell of one it does not.
func (a *Artist) takesBookings() bool {
	return a.BookableOnline && a.DisplayName != nil && len(a.Rules) > 0 && (!a.Guest || len(a.Days) > 0)
}

// publicArtists are the artists a visitor can book at now, by name: of the guests, those with a day that can be asked for.
func publicArtists(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, settings Settings, now time.Time) ([]PublicArtist, error) {
	artists, err := listArtists(ctx, q, tenantID, now)
	if err != nil {
		return nil, err
	}
	loc, err := studioZone(ctx, q, tenantID)
	if err != nil {
		return nil, err
	}
	first, last := dateIn(settings.soonest(now), loc), dateIn(now, loc).AddDate(0, 0, settings.HorizonDays)
	var out []PublicArtist
	for i := range artists {
		a := &artists[i]
		if !a.takesBookings() {
			continue
		}
		one := PublicArtist{ID: a.UserID, DisplayName: *a.DisplayName}
		if a.Guest {
			// None that can be asked for yet: a visitor asks them for a quote instead.
			if one.Days = a.daysWithin(first, last); one.Days == nil {
				continue
			}
		}
		out = append(out, one)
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

// BookingRequest is a session as a visitor asks for it. AsKnownClient asks for it as the
// client of their personal link, and Contact is then not used. Website is a field no person
// sees, so only a program fills it.
type BookingRequest struct {
	ServiceID, ArtistID uuid.UUID
	StartsAt            time.Time
	AsKnownClient       bool
	Contact             Contact
	Note                *string
	Locale              string
	Website             string
}

// Requested is what a visitor gets for a request: the token of its private link, which is
// nowhere else, and when the request ends if the studio does not answer.
type Requested struct {
	Token     string
	ExpiresAt time.Time
}

// RequestBooking stores a visitor's request for a free start, for the address bucket and the
// visitor's link cookie. In order: the rate limits, the fields, the offer, the time, the open
// requests; no refusal says whether the studio knows a contact. What the visitor typed is
// matched with no client here, and too_many_open_requests looks at requests alone, so the
// answers are the same for a client's email as for any other (planning ruling 9).
func (s *Service) RequestBooking(ctx context.Context, studioID uuid.UUID, bucket, cookie string, in BookingRequest) (Requested, error) {
	if !s.attempts.Allow(bucket) {
		return Requested{}, ErrTooManyBookings
	}
	if in.Website != "" {
		return decoy(s.now(), in.StartsAt), nil
	}
	giveBack, ok := s.bookings.Take(bucket)
	if !ok {
		return Requested{}, ErrTooManyBookings
	}
	stored := false
	defer func() {
		if !stored {
			giveBack()
		}
	}()

	row := sqlc.CreateAppointmentParams{TenantID: studioID, ArtistUserID: in.ArtistID, ServiceID: &in.ServiceID, Status: statusRequested, Locale: &in.Locale}
	if err := s.setVisitor(ctx, studioID, cookie, in, &row); err != nil {
		return Requested{}, wrap("request booking", err)
	}
	var err error
	if row.ClientNote, err = cleanNote(in.Note); err != nil {
		return Requested{}, err
	}

	if err := s.expireDue(ctx, studioID); err != nil {
		return Requested{}, wrap("request booking", err)
	}
	var out Requested
	err = s.db.WithTenantJobs(ctx, rls.System(studioID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		if err := LockArtists(ctx, q, studioID, in.ArtistID); err != nil {
			return err
		}
		// Read under the lock: the times that are free now stay free until this ends.
		now := s.now()
		b, err := bookableIn(ctx, q, studioID, in.ServiceID, in.ArtistID, now)
		if err != nil {
			return err
		}
		free, err := b.slotsOnDayOf(ctx, q, now, in.StartsAt)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(free, in.StartsAt.Equal) {
			return ErrSlotTaken
		}
		if err := roomForRequest(ctx, q, now, &row); err != nil {
			return err
		}

		row.ServiceName, row.PriceFrom = b.service.Name, b.service.PriceFrom
		if row.PriceCents, row.DepositCents, err = money(&b.service.PriceCents, &b.service.DepositCents); err != nil {
			return err
		}
		row.StartsAt, row.EndsAt = in.StartsAt, in.StartsAt.Add(time.Duration(b.service.DurationMinutes)*time.Minute)
		row.TimeSetAt, row.RequestedAt = now, &now
		expires, err := requestExpiry(now, row.StartsAt)
		if err != nil {
			return err
		}
		row.ExpiresAt = &expires
		created, err := q.CreateAppointment(ctx, row)
		if err != nil {
			return slotError(err)
		}
		if b.artist.Guest && row.ClientID != nil {
			// They asked for this guest themselves, through their own link. A contact someone typed
			// is matched with no client here, so nothing tells the guest the studio knows it.
			if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: studioID, ClientID: *row.ClientID, UserID: in.ArtistID}); err != nil {
				return err
			}
		}
		for _, kind := range []Kind{KindRequestReceived, KindRequestNew} {
			if err := tellIn(ctx, q, enq, &created, kind); err != nil {
				return err
			}
		}
		out.ExpiresAt = *created.ExpiresAt // in the database's microseconds
		out.Token, _, err = s.MintLinkIn(ctx, q, studioID, created.ID)
		return err
	})
	if err != nil {
		return Requested{}, wrap("request booking", err)
	}
	stored = true
	return out, nil
}

// decoy is the answer to a request that only a program would send: what a stored one gets,
// with a token that opens nothing.
func decoy(now, start time.Time) Requested {
	raw, _ := token.New()
	expires, err := requestExpiry(now, start)
	if err != nil {
		expires = now.Add(requestLife)
	}
	return Requested{Token: raw, ExpiresAt: expires.Truncate(time.Microsecond)}
}

// setVisitor puts in row who asks: the client of the visitor's live personal link when they
// ask as them, and then what they typed is not used, else what they typed. Someone who asks
// as a client and is none never saw the contact step, so what is missing there is
// ErrContactRequired.
func (s *Service) setVisitor(ctx context.Context, studioID uuid.UUID, cookie string, in BookingRequest, row *sqlc.CreateAppointmentParams) error {
	if in.AsKnownClient {
		id, _, known, _, err := s.visitors.Known(ctx, studioID, cookie)
		if err != nil {
			return err
		}
		if known {
			row.ClientID = &id
			return nil
		}
	}
	if in.AsKnownClient && strings.TrimSpace(in.Contact.Name) == "" {
		return ErrContactRequired
	}
	country, err := s.country(ctx, studioID)
	if err != nil {
		return err
	}
	who, err := cleanContact(in.Contact, country)
	if err != nil {
		return err
	}
	row.Name, row.PhoneE164, row.Email, row.InstagramHandle = &who.Name, who.Phone, who.Email, who.Instagram
	return nil
}

// roomForRequest refuses a request, of the client or contact in row, over the limits on the
// ones still open and on those made in requestWindow, the studio's and the contact's own. It
// holds the studio's count until the transaction ends, so requests for two artists at once count
// each other.
func roomForRequest(ctx context.Context, q *sqlc.Queries, now time.Time, row *sqlc.CreateAppointmentParams) error {
	if err := q.LockBookingRequests(ctx, row.TenantID); err != nil {
		return err
	}
	open, err := q.CountOpenRequests(ctx, sqlc.CountOpenRequestsParams{
		PhoneE164: row.PhoneE164, Email: row.Email, InstagramHandle: row.InstagramHandle, ClientID: row.ClientID,
		Now: now, Since: now.Add(-requestWindow),
	})
	switch {
	case err != nil:
		return err
	case pauseOf(open) != "":
		return ErrBookingPaused
	case open.Contact >= maxOpenPerContact, open.ContactRecent >= maxPerContact:
		return ErrTooManyOpenRequests
	}
	return nil
}
