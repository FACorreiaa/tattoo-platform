// Package guests invites guest artists for spots at a studio, lets a guest accept, and
// holds the studio's guest access window.
//
// guest_spots is a tenant table, read and written inside rls.WithTenant in the caller's
// scope. The window settings live on tenants, and an invitation writes users and
// memberships: those are global tables, so every statement on them names the principal's
// tenant or user explicitly. Postgres does not filter them.
package guests

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/requestid"
	"tt-platform-api/internal/platform/rls"
)

const (
	maxGuestName  = 80  // characters, as the guest_spots CHECK counts them
	maxDaysAhead  = 365 // a spot may start at most this many days after today
	maxWindowDays = 60  // the most guest_access_days_before or _after may be
)

var (
	// ErrAlreadyMember means the email belongs to someone who is already a member of the
	// studio in a role other than guest.
	ErrAlreadyMember = errors.New("guests: already a member of the studio")
	// ErrBadDates means the spot ends before it starts, or starts over 365 days ahead.
	ErrBadDates = errors.New("guests: invalid spot dates")
	// ErrBadEmail means the email is not an address.
	ErrBadEmail = errors.New("guests: invalid email")
	// ErrBadName means the guest name is empty or longer than 80 characters.
	ErrBadName = errors.New("guests: invalid guest name")
	// ErrSpotNotFound means the scope can see no spot with that id.
	ErrSpotNotFound = errors.New("guests: spot not found")
	// ErrNotInvited means the spot is confirmed or cancelled, so it cannot be accepted.
	ErrNotInvited = errors.New("guests: spot is not invited")
	// ErrBadSettings means a day count outside 0 to 60, or an unknown time zone.
	ErrBadSettings = errors.New("guests: invalid settings")
	// ErrNotOwner means the principal is not the studio's owner. The HTTP access guard
	// refuses these calls first; this is the same rule for any other caller.
	ErrNotOwner = errors.New("guests: owner only")
	// ErrNotGuest means the principal is not a guest of the studio, so has no spot to accept.
	ErrNotGuest = errors.New("guests: not a guest")
)

// Access says whether a spot grants access now.
type Access string

// The values of Access.
const (
	AccessUpcoming  Access = "upcoming"
	AccessActive    Access = "active"
	AccessEnded     Access = "ended"
	AccessCancelled Access = "cancelled"
)

// Window is a studio's guest access window.
type Window struct {
	DaysBefore int
	DaysAfter  int
	Location   *time.Location
}

// Opens is when a confirmed spot starting on startsOn begins to grant access: 00:00 in
// w.Location, w.DaysBefore days before startsOn.
func (w Window) Opens(startsOn time.Time) time.Time {
	y, m, d := startsOn.Date()
	return localMidnight(y, m, d-w.DaysBefore, w.Location)
}

// Closes is when a spot ending on endsOn stops granting access: 00:00 in w.Location on
// the day after endsOn, plus w.DaysAfter days.
func (w Window) Closes(endsOn time.Time) time.Time {
	y, m, d := endsOn.Date()
	return localMidnight(y, m, d+1+w.DaysAfter, w.Location)
}

// AccessAt is the access a spot gives at now. It is the rule of the GuestAccessActive
// query in Go, and the two must agree: a spot is active exactly when its status is
// confirmed and Opens <= now < Closes. A cancelled spot is cancelled whatever the time;
// otherwise a spot is ended from Closes on and upcoming before that, which includes a
// spot that is still invited inside its window, because it grants nothing yet.
func AccessAt(status string, startsOn, endsOn time.Time, w Window, now time.Time) Access {
	switch {
	case status == "cancelled":
		return AccessCancelled
	case !now.Before(w.Closes(endsOn)):
		return AccessEnded
	case status == "confirmed" && !now.Before(w.Opens(startsOn)):
		return AccessActive
	default:
		return AccessUpcoming
	}
}

// localMidnight is 00:00 on the date y-m-d (normalised, so d may be out of range) in
// loc, chosen the way Postgres reads date::timestamp AT TIME ZONE zone:
//   - a midnight that does not exist (clocks jump from 00:00 to 01:00) is read with the
//     offset in force before the jump, which is the instant of the jump;
//   - a midnight that happens twice (clocks fall back from 01:00 to 00:00) is the later one.
//
// time.Date leaves both cases unspecified. On every IANA zone and every day of 2025 to
// 2027, this matches Postgres 18 exactly; the tests pin the Azores and Havana cases.
func localMidnight(y int, m time.Month, d int, loc *time.Location) time.Time {
	wall := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	// Zone transitions are months apart, so the offsets a day and a half either side are
	// the ones before and after any transition near this midnight.
	before, after := offsetAt(wall.Add(-36*time.Hour), loc), offsetAt(wall.Add(36*time.Hour), loc)
	early, late := wall.Add(-before), wall.Add(-after)
	earlyValid, lateValid := offsetAt(early, loc) == before, offsetAt(late, loc) == after
	if lateValid && (!earlyValid || before != after) {
		return late.In(loc) // the only reading, or the later of two
	}
	return early.In(loc) // no transition, or a gap: the offset before it
}

func offsetAt(t time.Time, loc *time.Location) time.Duration {
	_, off := t.In(loc).Zone()
	return time.Duration(off) * time.Second
}

// Spot is a guest spot as the API shows it.
type Spot struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	GuestName string
	Email     string
	StartsOn  time.Time // a date: 00:00 UTC
	EndsOn    time.Time // a date: 00:00 UTC
	Status    string    // invited, confirmed or cancelled
	Announce  bool
	Access    Access
}

// InviteInput is an invitation as the owner enters it. StartsOn and EndsOn are dates;
// only their year, month and day count.
type InviteInput struct {
	Email     string
	GuestName string
	StartsOn  time.Time
	EndsOn    time.Time
	Announce  bool
}

// Settings is a studio's guest access window as the owner edits it.
type Settings struct {
	DaysBefore int
	DaysAfter  int
	TimeZone   string
}

// Config is what the service needs from process configuration.
type Config struct {
	PublicBaseURL string // origin of the web app; the invitation links {PublicBaseURL}/login
}

// Service manages guest spots through an rls.Runner.
type Service struct {
	db   *rls.Runner
	mail mailer.Mailer
	cfg  Config
	now  func() time.Time
}

// NewService returns a Service. now is the clock; production passes time.Now.
func NewService(db *rls.Runner, mail mailer.Mailer, cfg Config, now func() time.Time) *Service {
	return &Service{db: db, mail: mail, cfg: cfg, now: now}
}

// studio is what the service reads from tenants for one request.
type studio struct {
	name   string
	locale string
	window Window
}

// loadStudio reads p's studio. tenants is global, so the id is explicit.
func loadStudio(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (studio, error) {
	row, err := q.GetTenantGuestSettings(ctx, tenantID)
	if err != nil {
		return studio{}, err
	}
	loc, err := time.LoadLocation(row.TimeZone)
	if err != nil {
		return studio{}, fmt.Errorf("studio time zone %q: %w", row.TimeZone, err)
	}
	return studio{
		name:   row.Name,
		locale: row.DefaultLocale,
		window: Window{DaysBefore: int(row.GuestAccessDaysBefore), DaysAfter: int(row.GuestAccessDaysAfter), Location: loc},
	}, nil
}

// date is d's calendar date at 00:00 UTC, the form pgx writes to a date column.
func date(d time.Time) time.Time {
	y, m, dd := d.Date()
	return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC)
}

// Invite invites the guest with in.Email to p's studio for a spot, as the owner.
//
// In one transaction in the owner's scope it makes sure the user exists, makes them a
// guest of the studio and creates the spot as invited. If the user is already a member
// in another role it returns ErrAlreadyMember and writes nothing. After the commit it
// emails the invitation in the studio's default locale; emailSent is false if that
// failed, which is logged and is not an error, as the spot exists either way.
func (s *Service) Invite(ctx context.Context, p tenancy.Principal, in InviteInput) (spot Spot, emailSent bool, err error) {
	if p.Role != "owner" {
		return Spot{}, false, ErrNotOwner
	}
	email, ok := contact.NormalizeEmail(in.Email)
	if !ok {
		return Spot{}, false, ErrBadEmail
	}
	name := strings.TrimSpace(in.GuestName)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxGuestName {
		return Spot{}, false, ErrBadName
	}
	startsOn, endsOn := date(in.StartsOn), date(in.EndsOn)
	if endsOn.Before(startsOn) {
		return Spot{}, false, ErrBadDates
	}

	now := s.now()
	var st studio
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		if st, err = loadStudio(ctx, q, p.TenantID); err != nil {
			return err
		}
		// "Today" is the studio's today.
		if startsOn.After(date(now.In(st.window.Location)).AddDate(0, 0, maxDaysAhead)) {
			return ErrBadDates
		}
		userID, err := q.EnsureUserByEmail(ctx, email)
		if err != nil {
			return err
		}
		if err := q.EnsureMembership(ctx, sqlc.EnsureMembershipParams{UserID: userID, TenantID: p.TenantID, Role: "guest"}); err != nil {
			return err
		}
		role, err := q.GetMembershipRole(ctx, sqlc.GetMembershipRoleParams{UserID: userID, TenantID: p.TenantID})
		if err != nil {
			return err
		}
		if role != "guest" {
			return ErrAlreadyMember // rolls back the user upsert too
		}
		row, err := q.CreateGuestSpot(ctx, sqlc.CreateGuestSpotParams{
			TenantID: p.TenantID, UserID: userID, GuestName: name, StartsOn: startsOn, EndsOn: endsOn, Announce: in.Announce,
		})
		if err != nil {
			return err
		}
		spot = toSpot(row.ID, row.UserID, row.GuestName, email, row.StartsOn, row.EndsOn, row.Status, row.Announce, st.window, now)
		return nil
	})
	if errors.Is(err, ErrBadDates) || errors.Is(err, ErrAlreadyMember) {
		return Spot{}, false, err
	}
	if err != nil {
		return Spot{}, false, fmt.Errorf("guests: invite: %w", err)
	}
	return spot, s.sendInvite(ctx, st, spot), nil
}

// sendInvite renders and sends the invitation and reports whether it went out. It runs
// after the commit, so no transaction waits on the network, and nothing it does can
// undo the spot: a failure is logged with a redacted address and returned as false.
func (s *Service) sendInvite(ctx context.Context, st studio, spot Spot) bool {
	subject, text, html, err := i18n.Render(st.locale, "guest_invite", i18n.GuestInviteData{
		StudioName: st.name,
		GuestName:  spot.GuestName,
		StartsOn:   spot.StartsOn,
		EndsOn:     spot.EndsOn,
		URL:        strings.TrimSuffix(s.cfg.PublicBaseURL, "/") + "/login",
	})
	if err == nil {
		err = s.mail.Send(ctx, mailer.Message{To: spot.Email, Subject: subject, Text: text, HTML: html, Purpose: "guest_invite"})
	}
	if err != nil {
		slog.ErrorContext(ctx, "guest invitation not sent", "request_id", requestid.From(ctx),
			"recipient", mailer.RedactEmail(spot.Email), "spot_id", spot.ID, "err", err)
		return false
	}
	return true
}

// ListSpots returns the spots p may see in p's studio, ordered by start date: all of
// them for staff, their own for a guest, whether or not a spot grants access now.
func (s *Service) ListSpots(ctx context.Context, p tenancy.Principal) ([]Spot, error) {
	now := s.now()
	var out []Spot
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		st, err := loadStudio(ctx, q, p.TenantID)
		if err != nil {
			return err
		}
		rows, err := q.ListGuestSpots(ctx)
		if err != nil {
			return err
		}
		out = make([]Spot, 0, len(rows))
		for i := range rows {
			r := &rows[i]
			out = append(out, toSpot(r.ID, r.UserID, r.GuestName, r.Email, r.StartsOn, r.EndsOn, r.Status, r.Announce, st.window, now))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("guests: list spots: %w", err)
	}
	return out, nil
}

// Accept confirms the guest p's own invited spot. Another guest's spot, or one that does
// not exist, is ErrSpotNotFound; a confirmed or cancelled one is ErrNotInvited.
//
// It runs in p's scope, which is guest_inactive until a spot is active: the guest_spots
// policy admits it for the guest's own rows, so an invitation can be accepted at all.
func (s *Service) Accept(ctx context.Context, p tenancy.Principal, spotID uuid.UUID) (Spot, error) {
	if p.Role != "guest" {
		return Spot{}, ErrNotGuest
	}
	return s.transition(ctx, p, spotID, "accept", func(q *sqlc.Queries) (int64, error) {
		return q.AcceptGuestSpot(ctx, spotID)
	}, ErrNotInvited)
}

// Cancel cancels a spot of p's studio, as the owner. It stops granting access from the
// guest's next request. Cancelling a cancelled spot returns it unchanged.
func (s *Service) Cancel(ctx context.Context, p tenancy.Principal, spotID uuid.UUID) (Spot, error) {
	if p.Role != "owner" {
		return Spot{}, ErrNotOwner
	}
	return s.transition(ctx, p, spotID, "cancel", func(q *sqlc.Queries) (int64, error) {
		return q.CancelGuestSpot(ctx, spotID)
	}, nil)
}

// transition runs update, an UPDATE of one spot, and returns the spot afterwards. If
// update changed nothing, the spot is read to tell why: none visible is ErrSpotNotFound,
// otherwise unchanged is returned as the error (nil: return the spot as it is).
func (s *Service) transition(ctx context.Context, p tenancy.Principal, spotID uuid.UUID, op string,
	update func(q *sqlc.Queries) (int64, error), unchanged error,
) (Spot, error) {
	now := s.now()
	var spot Spot
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		n, err := update(q)
		if err != nil {
			return err
		}
		r, err := q.GetGuestSpot(ctx, spotID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSpotNotFound
		}
		if err != nil {
			return err
		}
		if n == 0 && unchanged != nil {
			return unchanged
		}
		st, err := loadStudio(ctx, q, p.TenantID)
		if err != nil {
			return err
		}
		spot = toSpot(r.ID, r.UserID, r.GuestName, r.Email, r.StartsOn, r.EndsOn, r.Status, r.Announce, st.window, now)
		return nil
	})
	if errors.Is(err, ErrSpotNotFound) || (unchanged != nil && errors.Is(err, unchanged)) {
		return Spot{}, err
	}
	if err != nil {
		return Spot{}, fmt.Errorf("guests: %s: %w", op, err)
	}
	return spot, nil
}

func toSpot(id, userID uuid.UUID, guestName, email string, startsOn, endsOn time.Time, status string, announce bool, w Window, now time.Time) Spot {
	return Spot{
		ID: id, UserID: userID, GuestName: guestName, Email: email,
		StartsOn: date(startsOn), EndsOn: date(endsOn), Status: status, Announce: announce,
		Access: AccessAt(status, startsOn, endsOn, w, now),
	}
}

// Settings returns p's studio's guest access window, as the owner.
func (s *Service) Settings(ctx context.Context, p tenancy.Principal) (Settings, error) {
	if p.Role != "owner" {
		return Settings{}, ErrNotOwner
	}
	var out Settings
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.GetTenantGuestSettings(ctx, p.TenantID)
		out = Settings{DaysBefore: int(row.GuestAccessDaysBefore), DaysAfter: int(row.GuestAccessDaysAfter), TimeZone: row.TimeZone}
		return err
	})
	if err != nil {
		return Settings{}, fmt.Errorf("guests: settings: %w", err)
	}
	return out, nil
}

// UpdateSettings saves p's studio's guest access window, as the owner. Each day count
// must be 0 to 60, and the time zone an IANA name both Go and Postgres know; anything
// else is ErrBadSettings. The new window applies from the next request.
func (s *Service) UpdateSettings(ctx context.Context, p tenancy.Principal, in Settings) (Settings, error) {
	if p.Role != "owner" {
		return Settings{}, ErrNotOwner
	}
	if in.DaysBefore < 0 || in.DaysBefore > maxWindowDays || in.DaysAfter < 0 || in.DaysAfter > maxWindowDays {
		return Settings{}, ErrBadSettings
	}
	// LoadLocation reads "" as UTC and "Local" as the server's zone; neither is a name.
	if in.TimeZone == "" || in.TimeZone == "Local" {
		return Settings{}, ErrBadSettings
	}
	if _, err := time.LoadLocation(in.TimeZone); err != nil {
		return Settings{}, ErrBadSettings
	}
	var out Settings
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		known, err := q.TimeZoneKnown(ctx, in.TimeZone)
		if err != nil {
			return err
		}
		if !known {
			return ErrBadSettings
		}
		row, err := q.UpdateTenantGuestSettings(ctx, sqlc.UpdateTenantGuestSettingsParams{
			TenantID: p.TenantID, DaysBefore: int32(in.DaysBefore), DaysAfter: int32(in.DaysAfter), TimeZone: in.TimeZone, //nolint:gosec // bounded to 0..60 above
		})
		out = Settings{DaysBefore: int(row.GuestAccessDaysBefore), DaysAfter: int(row.GuestAccessDaysAfter), TimeZone: row.TimeZone}
		return err
	})
	if errors.Is(err, ErrBadSettings) {
		return Settings{}, err
	}
	if err != nil {
		return Settings{}, fmt.Errorf("guests: update settings: %w", err)
	}
	return out, nil
}
