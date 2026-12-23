// Package agenda is a studio's appointments: who is free, and when.
package agenda

import (
	"cmp"
	"slices"
	"time"
)

// slotStep is the real time between one start and the next inside an opening.
const slotStep = 30 * time.Minute

// Range is a weekly opening: ISO weekday 1–7, minutes from local midnight. EndMin may be
// 1440, the midnight that ends the day.
type Range struct{ Weekday, StartMin, EndMin int }

// Span is a stretch of real time, Start included and End not.
type Span struct{ Start, End time.Time }

// WallTime is the instant of minute min on y-m-d in loc: in a gap, the jump; if it happens
// twice, the first.
//
// It is guestwindow's localMidnight method for any minute, but takes the earlier of two
// readings, where localMidnight takes the later one to match Postgres.
func WallTime(y int, m time.Month, d, min int, loc *time.Location) time.Time {
	wall := time.Date(y, m, d, 0, min, 0, 0, time.UTC)
	// Zone transitions are months apart, so the offsets a day and a half either side are
	// the ones before and after any transition near this time.
	before, after := offsetAt(wall.Add(-36*time.Hour), loc), offsetAt(wall.Add(36*time.Hour), loc)
	early, late := wall.Add(-before), wall.Add(-after)
	if offsetAt(early, loc) == before {
		return early.In(loc) // no transition, before one, or the first of two readings
	}
	if offsetAt(late, loc) == after {
		return late.In(loc) // after the transition
	}
	// A gap: early is past the jump, so the jump is where its zone period starts.
	jump, _ := early.In(loc).ZoneBounds()
	return jump
}

func offsetAt(t time.Time, loc *time.Location) time.Duration {
	_, off := t.In(loc).Zone()
	return time.Duration(off) * time.Second
}

// Slots are the starts, in order, of free spans of length dur inside rules, stepping 30
// minutes of real time from each opening, from ≤ start and start+dur ≤ to. Overlapping
// and touching rules of one day are merged. busy may be unsorted and overlap itself.
// The starts are in loc.
func Slots(loc *time.Location, rules []Range, busy []Span, dur time.Duration, from, to time.Time) []time.Time {
	if !from.Before(to) || dur <= 0 || len(rules) == 0 {
		return nil
	}
	var slots []time.Time
	// The local dates are counted in UTC, where every day exists and lasts 24 hours.
	last := dateIn(to, loc)
	for day := dateIn(from, loc); !day.After(last); day = day.AddDate(0, 0, 1) {
		y, m, d := day.Date()
		for _, r := range openingsOn(rules, day.Weekday()) {
			end := WallTime(y, m, d, r.EndMin, loc)
			for start := WallTime(y, m, d, r.StartMin, loc); !start.Add(dur).After(end); start = start.Add(slotStep) {
				slot := Span{Start: start, End: start.Add(dur)}
				if !start.Before(from) && !slot.End.After(to) && !slices.ContainsFunc(busy, slot.overlaps) {
					slots = append(slots, start)
				}
			}
		}
	}
	return slots
}

// dateIn is the date t falls on in loc, as 00:00 UTC of that date.
func dateIn(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// openingsOn are the rules of a weekday in order, overlapping and touching ones merged.
func openingsOn(rules []Range, weekday time.Weekday) []Range {
	iso := int(weekday)
	if weekday == time.Sunday {
		iso = 7
	}
	var day []Range
	for _, r := range rules {
		if r.Weekday == iso && r.StartMin < r.EndMin {
			day = append(day, r)
		}
	}
	slices.SortFunc(day, func(a, b Range) int { return cmp.Compare(a.StartMin, b.StartMin) })
	merged := day[:0]
	for _, r := range day {
		if n := len(merged); n > 0 && r.StartMin <= merged[n-1].EndMin {
			merged[n-1].EndMin = max(merged[n-1].EndMin, r.EndMin)
			continue
		}
		merged = append(merged, r)
	}
	return merged
}

// inOpening says whether s is wholly inside one of the openings of the day it starts on in
// loc, overlapping and touching ones merged.
func (s Span) inOpening(rules []Range, loc *time.Location) bool {
	day := dateIn(s.Start, loc)
	y, m, d := day.Date()
	return slices.ContainsFunc(openingsOn(rules, day.Weekday()), func(r Range) bool {
		return !s.Start.Before(WallTime(y, m, d, r.StartMin, loc)) && !s.End.After(WallTime(y, m, d, r.EndMin, loc))
	})
}

// overlaps says whether b takes any of s; spans that only touch do not.
func (s Span) overlaps(b Span) bool { return b.Start.Before(s.End) && b.End.After(s.Start) }
