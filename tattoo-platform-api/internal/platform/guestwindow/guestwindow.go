// Package guestwindow is the guest access window in Go: when a guest spot grants access
// at a studio. It is the rule of the GuestAccessActive query (db/queries/guests.sql), and
// the two must agree; the guests tests hold both to one set of vectors.
//
// It lives here, not in a feature, because the guests feature (Spot.access) and identity
// (/me) both need it, and features do not import each other.
package guestwindow

import (
	"fmt"
	"time"
)

// Access says whether a spot grants access now.
type Access string

// The values of Access.
const (
	Upcoming  Access = "upcoming"
	Active    Access = "active"
	Ended     Access = "ended"
	Cancelled Access = "cancelled"
)

// Window is a studio's guest access window.
type Window struct {
	DaysBefore int
	DaysAfter  int
	Location   *time.Location
}

// New returns the window of a studio from its tenants columns: guest_access_days_before,
// guest_access_days_after and time_zone.
func New(daysBefore, daysAfter int, timeZone string) (Window, error) {
	loc, err := time.LoadLocation(timeZone)
	if err != nil {
		return Window{}, fmt.Errorf("studio time zone %q: %w", timeZone, err)
	}
	return Window{DaysBefore: daysBefore, DaysAfter: daysAfter, Location: loc}, nil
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
func (w Window) AccessAt(status string, startsOn, endsOn, now time.Time) Access {
	switch {
	case status == "cancelled":
		return Cancelled
	case !now.Before(w.Closes(endsOn)):
		return Ended
	case status == "confirmed" && !now.Before(w.Opens(startsOn)):
		return Active
	default:
		return Upcoming
	}
}

// localMidnight is 00:00 on the date y-m-d (normalised, so d may be out of range) in
// loc, chosen the way Postgres reads date::timestamp AT TIME ZONE zone:
//   - a midnight that does not exist (clocks jump from 00:00 to 01:00) is read with the
//     offset in force before the jump, which is the instant of the jump;
//   - a midnight that happens twice (clocks fall back from 01:00 to 00:00) is the later one.
//
// time.Date leaves both cases unspecified. On every IANA zone and every day of 2025 to
// 2027, this matches Postgres 18 exactly; the guests tests pin the Azores and Havana cases.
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
