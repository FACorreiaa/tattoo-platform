package insights

import (
	"math"
	"time"
)

// Status is where a client stands with the studio, from their first and last activity.
type Status string

// The statuses client_engagement.status holds.
const (
	StatusNever  Status = "never"
	StatusNew    Status = "new"
	StatusActive Status = "active"
	StatusFading Status = "fading"
	StatusLost   Status = "lost"
)

const (
	// pointsWindowDays is the scoring window, today included: days today-89 to today.
	pointsWindowDays = 90
	// newDays and fadingDays are the status boundaries, in whole calendar days.
	newDays    = 30
	fadingDays = 90
	// viewCapPerDay bounds style_view and post_view together on one calendar day.
	viewCapPerDay = 10
)

// Activity is one thing a client did, on a calendar day of the studio. Kind is a
// client_signals kind or a non-voided client_events kind. Day carries a date: only its
// year, month and day (in its own location) are read.
type Activity struct {
	Kind string
	Day  time.Time
}

// points of each kind; a kind not listed (booking_kept, shop_purchase) is activity that
// scores nothing. style_view and post_view are 1 each, capped per day.
var kindPoints = map[string]int{
	"poll_vote": 5, "intake": 20, "link_open": 2, "session": 10, "reply": 3,
}

// dayNumber is the days since the epoch of t's calendar date, so differences are whole
// calendar days whatever the location or any daylight saving change.
func dayNumber(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// Engagement scores acts and derives the status. today is a date in the studio's zone;
// every Day is a date in the same zone, and voided ledger events are not passed in.
//
// Points count activities on a day >= today-89 (90 calendar days with today): poll_vote
// 5, intake 20, link_open 2, session 10, reply 3, and style_view and post_view 1 each,
// at most 10 a day together. Status uses all-time first and last dates, daysSince being
// whole calendar days: new when the first is under 30 days ago (before active), active
// when the last is under 30, fading from 30 to 90, lost over 90, never with no activity.
// first and last are the earliest and latest Day as given, and the zero time for never.
func Engagement(acts []Activity, today time.Time) (score int, status Status, first, last time.Time) {
	if len(acts) == 0 {
		return 0, StatusNever, time.Time{}, time.Time{}
	}
	t := dayNumber(today)
	views := map[int]int{}
	for i, a := range acts {
		if i == 0 || a.Day.Before(first) {
			first = a.Day
		}
		if i == 0 || a.Day.After(last) {
			last = a.Day
		}
		d := dayNumber(a.Day)
		if d < t-(pointsWindowDays-1) {
			continue
		}
		switch a.Kind {
		case "style_view", "post_view":
			views[d]++
		default:
			score += kindPoints[a.Kind]
		}
	}
	for _, n := range views {
		score += min(n, viewCapPerDay)
	}
	return score, statusSince(t-dayNumber(first), t-dayNumber(last)), first, last
}

// statusSince is the status of a client whose first and last activity were that many days ago.
func statusSince(first, last int) Status {
	switch {
	case first < newDays:
		return StatusNew
	case last < newDays:
		return StatusActive
	case last <= fadingDays:
		return StatusFading
	default:
		return StatusLost
	}
}

// StatusesOn is the status acts give on each of days, which are in order, each day counting only what was
// done by then: what Engagement says for each, in one pass over acts.
func StatusesOn(acts []Activity, days []time.Time) []Status {
	type span struct{ first, last int }
	on := make([]int, len(days))
	spans := make([]span, len(days))
	for i, day := range days {
		on[i] = dayNumber(day)
		spans[i] = span{first: math.MaxInt, last: math.MinInt}
	}
	for _, a := range acts {
		d := dayNumber(a.Day)
		for i := len(on) - 1; i >= 0 && d <= on[i]; i-- {
			spans[i] = span{first: min(spans[i].first, d), last: max(spans[i].last, d)}
		}
	}
	out := make([]Status, len(days))
	for i, s := range spans {
		if out[i] = StatusNever; s.first != math.MaxInt {
			out[i] = statusSince(on[i]-s.first, on[i]-s.last)
		}
	}
	return out
}
