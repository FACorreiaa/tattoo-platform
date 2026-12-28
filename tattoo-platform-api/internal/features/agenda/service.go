package agenda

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
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/ratelimit"
	"tt-platform-api/internal/platform/rls"
)

var (
	// ErrOwnerOnly means a write that only the studio's owner may make, or a change of
	// another artist's agenda by someone who is not the owner.
	ErrOwnerOnly = errors.New("agenda: owner only")
	// ErrInvalidName means a service name that is empty, over 80 runes or with a control
	// character.
	ErrInvalidName = errors.New("agenda: invalid name")
	// ErrInvalidDescription means a description over 500 runes or with a control character.
	ErrInvalidDescription = errors.New("agenda: invalid description")
	// ErrInvalidPrice means a price outside 0 to 1 000 000 cents.
	ErrInvalidPrice = errors.New("agenda: invalid price")
	// ErrInvalidDuration means a duration that is not 15 to 720 minutes in steps of 15.
	ErrInvalidDuration = errors.New("agenda: invalid duration")
	// ErrInvalidDeposit means a deposit under 0 or over the price.
	ErrInvalidDeposit = errors.New("agenda: invalid deposit")
	// ErrServiceNotFound means the studio has no service with this id, or, on a change,
	// only an archived one.
	ErrServiceNotFound = errors.New("agenda: service not found")
	// ErrInvalidDisplayName means a public name that is empty, over 60 runes or with a
	// control character.
	ErrInvalidDisplayName = errors.New("agenda: invalid display name")
	// ErrInvalidRules means a weekday or a minute out of range, a range that does not end
	// after it starts, over 4 ranges on a weekday, or two of them that overlap.
	ErrInvalidRules = errors.New("agenda: invalid rules")
	// ErrArtistNotFound means the user is not an owner or artist of the studio.
	ErrArtistNotFound = errors.New("agenda: artist not found")
	// ErrInvalidTime means time off that does not end after it starts, or lasts over 366
	// days.
	ErrInvalidTime = errors.New("agenda: invalid time")
	// ErrInvalidNote means a note over 500 runes or with a control character.
	ErrInvalidNote = errors.New("agenda: invalid note")
	// ErrBusyBlockNotFound means the studio has no busy block with this id.
	ErrBusyBlockNotFound = errors.New("agenda: busy block not found")
	// ErrBlockFromCalendar means deleting a block that was read from a calendar.
	ErrBlockFromCalendar = errors.New("agenda: block from a calendar")
	// ErrInvalidMinNotice means a minimum notice outside 0 to 336 hours.
	ErrInvalidMinNotice = errors.New("agenda: invalid minimum notice")
	// ErrInvalidHorizon means a horizon outside 7 to 90 days.
	ErrInvalidHorizon = errors.New("agenda: invalid horizon")
)

// The limits of the settings, as the CHECKs of agenda_settings.
const (
	maxMinNoticeHours = 336
	minHorizonDays    = 7
	maxHorizonDays    = 90
)

// Settings is how a studio takes online bookings.
type Settings struct {
	BookingEnabled bool
	MinNoticeHours int
	HorizonDays    int
}

// defaultSettings is the column defaults: what a studio that never saved has.
var defaultSettings = Settings{MinNoticeHours: 24, HorizonDays: 60}

// Config is the agenda's own configuration.
type Config struct {
	PublicBaseURL string // of the web app, for the links in mails
}

// Service holds a studio's agenda.
type Service struct {
	db       *rls.Runner
	mail     mailer.Mailer
	cfg      Config
	now      func() time.Time
	ledger   Ledger
	leads    Leads
	visitors Visitors
	calendar CalendarSync // nil: no session is in anyone's calendar
	// The limits of the public routes, by clientip.Bucket.
	slotReads, bookings, attempts, cancels, forms *ratelimit.Limiter
}

// NewService returns a Service on r, which must have a job inserter (rls.Runner.WithJobs).
// now is the clock; production passes time.Now. ledger takes what a finished session earns,
// leads are what a session can be booked from, visitors say who asks for one, calendar, which may
// be nil, keeps the sessions in their artists' calendars, and mail takes the mails its jobs send.
func NewService(r *rls.Runner, now func() time.Time, ledger Ledger, leads Leads, visitors Visitors, calendar CalendarSync, mail mailer.Mailer, cfg Config) *Service {
	cfg.PublicBaseURL = strings.TrimSuffix(cfg.PublicBaseURL, "/")
	return &Service{
		db: r, mail: mail, cfg: cfg, now: now, ledger: ledger, leads: leads, visitors: visitors, calendar: calendar,
		slotReads: ratelimit.New(slotReadsPerMinute, time.Minute, now),
		bookings:  ratelimit.New(bookingsPerHour, time.Hour, now),
		attempts:  ratelimit.New(attemptsPerHour, time.Hour, now),
		cancels:   ratelimit.New(cancelsPerMinute, time.Minute, now),
		forms:     ratelimit.New(formsPerMinute, time.Minute, now),
	}
}

// Settings returns the studio's booking settings, as the owner. It writes nothing.
func (s *Service) Settings(ctx context.Context, p tenancy.Principal) (Settings, error) {
	if p.Role != "owner" {
		return Settings{}, ErrOwnerOnly
	}
	var out Settings
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		out, err = settingsIn(ctx, q, p.TenantID)
		return err
	})
	return out, wrap("settings", err)
}

// settingsIn are a studio's booking settings, the defaults if it never saved.
func settingsIn(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (Settings, error) {
	row, err := q.GetAgendaSettings(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultSettings, nil
	}
	return toSettings(row), err
}

// UpdateSettings saves the studio's booking settings, as the owner.
func (s *Service) UpdateSettings(ctx context.Context, p tenancy.Principal, in Settings) (Settings, error) {
	if p.Role != "owner" {
		return Settings{}, ErrOwnerOnly
	}
	if in.MinNoticeHours < 0 || in.MinNoticeHours > maxMinNoticeHours {
		return Settings{}, ErrInvalidMinNotice
	}
	if in.HorizonDays < minHorizonDays || in.HorizonDays > maxHorizonDays {
		return Settings{}, ErrInvalidHorizon
	}
	var out Settings
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.UpsertAgendaSettings(ctx, sqlc.UpsertAgendaSettingsParams{
			TenantID: p.TenantID, BookingEnabled: in.BookingEnabled,
			MinNoticeHours: int16(in.MinNoticeHours), HorizonDays: int16(in.HorizonDays), //nolint:gosec // bounded above
		})
		out = toSettings(row)
		return err
	})
	return out, wrap("update settings", err)
}

func toSettings(row sqlc.AgendaSetting) Settings {
	return Settings{BookingEnabled: row.BookingEnabled, MinNoticeHours: int(row.MinNoticeHours), HorizonDays: int(row.HorizonDays)}
}

// line trims a one-line text and says it is 1 to limit runes with no control character.
func line(s string, limit int) (string, bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	return s, n >= 1 && n <= limit && utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
}

// pasted turns what a word processor puts in a text into what is stored: a tab is a space,
// and every line break "\n".
var pasted = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", " ")

// lines trims a text of several lines and says it is at most limit runes, "" included, with
// no control character but the line break.
func lines(s string, limit int) (string, bool) {
	s = strings.TrimSpace(pasted.Replace(s))
	control := func(r rune) bool { return unicode.IsControl(r) && r != '\n' }
	return s, utf8.RuneCountInString(s) <= limit && utf8.ValidString(s) && !strings.ContainsFunc(s, control)
}

// wrap adds the operation to an error; errors.Is still finds the refusals.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("agenda: %s: %w", op, err)
}
