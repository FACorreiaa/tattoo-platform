package agenda

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/i18n"
)

// What a session is made of: the checks on what staff type, and how a row is shown.

// sessionTime is the time of a session of minutes from startsAt, in the database's
// microseconds, or why it cannot be one.
func (s *Service) sessionTime(startsAt time.Time, minutes int) (Span, error) {
	if !validDuration(minutes) {
		return Span{}, ErrInvalidDuration
	}
	now := s.now()
	if startsAt.Before(now.AddDate(-yearsAway, 0, 0)) || startsAt.After(now.AddDate(yearsAway, 0, 0)) {
		return Span{}, ErrInvalidStart
	}
	start := startsAt.Truncate(time.Microsecond)
	return Span{Start: start, End: start.Add(time.Duration(minutes) * time.Minute)}, nil
}

// requestExpiry is when a request for a session at start stops holding its slot, or
// ErrInvalidStart when that is not after now.
func requestExpiry(now, start time.Time) (time.Time, error) {
	expires := now.Add(requestLife)
	if latest := start.Add(-requestNotice); latest.Before(expires) {
		expires = latest
	}
	if !expires.After(now) {
		return time.Time{}, ErrInvalidStart
	}
	return expires, nil
}

// money checks a session's price, nil for none agreed yet, and deposit, nil for none, and
// returns them as they are stored.
func money(price, deposit *int) (priceCents *int32, depositCents int32, err error) {
	limit := maxPriceCents
	if price != nil {
		if *price < 0 || *price > maxPriceCents {
			return nil, 0, ErrInvalidPrice
		}
		cents := int32(*price)
		priceCents, limit = &cents, *price
	}
	if deposit == nil {
		return priceCents, 0, nil
	}
	if *deposit < 0 || *deposit > limit {
		return nil, 0, ErrInvalidDeposit
	}
	return priceCents, int32(*deposit), nil //nolint:gosec // bounded just above
}

// orElse is v or, when it was left out, the stored cents.
func orElse(v *int, cents int32) *int {
	if v != nil {
		return v
	}
	n := int(cents)
	return &n
}

func orEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// cleanNote is a note as it is stored, nil when it was left out or is blank.
func cleanNote(note *string) (*string, error) {
	if note == nil {
		return nil, nil
	}
	text, ok := lines(*note, maxNote)
	if !ok {
		return nil, ErrInvalidNote
	}
	if text == "" {
		return nil, nil
	}
	return &text, nil
}

// country is the studio's, by its time zone; the zero Country when that names none we know.
func (s *Service) country(ctx context.Context, studioID uuid.UUID) (contact.Country, error) {
	var zone string
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		zone, err = q.GetTenantTimeZone(ctx, studioID)
		return err
	})
	return contact.CountryIn(zone), err
}

// cleanContact is in with its contacts in the form the database stores, blank ones left out.
// A phone number without its code is one of country.
func cleanContact(in Contact, country contact.Country) (Contact, error) {
	var out Contact
	var ok bool
	if out.Name, ok = line(in.Name, maxContactName); !ok {
		return Contact{}, ErrInvalidContactName
	}
	for _, c := range []struct {
		in        *string
		out       **string
		normalize func(string) (string, bool)
		refusal   error
	}{
		{in.Phone, &out.Phone, country.NormalizePhone, ErrInvalidPhone},
		{in.Email, &out.Email, contact.NormalizeEmail, ErrInvalidEmail},
		{in.Instagram, &out.Instagram, contact.NormalizeInstagram, ErrInvalidInstagram},
	} {
		if c.in == nil || strings.TrimSpace(*c.in) == "" {
			continue
		}
		v, ok := c.normalize(*c.in)
		if !ok {
			return Contact{}, c.refusal
		}
		*c.out = &v
	}
	if out.Phone == nil && out.Email == nil && out.Instagram == nil {
		return Contact{}, ErrContactRequired
	}
	return out, nil
}

// whatsApp is the link that opens a chat with who the session is for, with a greeting typed in,
// in their language, else the studio's. "" when there is no phone.
func whatsApp(row *sqlc.GetAppointmentViewRow, studioLocale string) (string, error) {
	a := &row.Appointment
	phone := clientPhone(row)
	if phone == "" {
		return "", nil
	}
	locale := firstSet(a.Locale, row.ClientLocale)
	if locale == "" {
		locale = studioLocale
	}
	text, err := greeting(locale, firstSet(a.Name, row.ClientName))
	if err != nil {
		return "", err
	}
	return contact.WhatsAppLink(phone, text), nil
}

// clientPhone is the phone on the session, else its client's, else "" (ruling R41): the one they
// gave last. The name and the language go the same way, as in the mails: what is on the session
// may be a stranger's, who is not told whose contact they gave.
func clientPhone(row *sqlc.GetAppointmentViewRow) string {
	return firstSet(row.Appointment.PhoneE164, row.ClientPhoneE164)
}

// greeting greets name by its first word in locale, or nobody when that is not like a name.
func greeting(locale, name string) (string, error) {
	key, first := "appointment_greeting", contact.FirstName(name)
	if first == "" {
		key += ".no_name"
	}
	text, err := i18n.Message(locale, key)
	return strings.ReplaceAll(text, "{first}", first), err
}

// firstSet is the first of the two that is set, else "".
func firstSet(a, b *string) string {
	if a != nil {
		return *a
	}
	return orEmpty(b)
}

func toAppointment(r sqlc.GetAppointmentViewRow) Appointment {
	a := &r.Appointment
	out := Appointment{
		ID: a.ID, ArtistID: a.ArtistUserID, ServiceID: a.ServiceID, ServiceName: a.ServiceName, PriceFrom: a.PriceFrom,
		DepositCents: int(a.DepositCents), DepositPaid: a.DepositPaidAt != nil, StartsAt: a.StartsAt, EndsAt: a.EndsAt,
		Status: a.Status, Conflict: r.Conflict, ClientNote: a.ClientNote, InternalNote: a.InternalNote, IntakeID: a.IntakeID,
		Revision: int(a.Revision), ExpiresAt: a.ExpiresAt, ContactByHand: clientEmail(&r) == "",
	}
	if a.PriceCents != nil {
		out.PriceCents = orElse(nil, *a.PriceCents)
	}
	if a.ClientID != nil && r.ClientName != nil {
		out.Client = &ClientRef{ID: *a.ClientID, Name: *r.ClientName}
	}
	if a.Name != nil {
		out.Contact = &Contact{Name: *a.Name, Phone: a.PhoneE164, Email: a.Email, Instagram: a.InstagramHandle}
	}
	return out
}

// seenAt is r as staff see it at now. A request past its expiry is over, as the client's link
// says too, whether or not its row is marked so yet (ruling R48).
func seenAt(r sqlc.GetAppointmentViewRow, now time.Time) Appointment {
	out := toAppointment(r)
	if out.Status == statusRequested && !out.ExpiresAt.After(now) {
		out.Status, out.ExpiresAt, out.Conflict = statusExpired, nil, false
	}
	return out
}
