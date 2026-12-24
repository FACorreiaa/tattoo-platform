package agenda

import (
	"context"
	"slices"
	"testing"
	"time"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	return loc
}

// wallTimes formats instants as the wall time the studio reads, date included.
func wallTimes(ts []time.Time) []string {
	out := make([]string, len(ts))
	for i, s := range ts {
		out[i] = s.Format("2006-01-02 15:04")
	}
	return out
}

func utcTimes(ts []time.Time) []string {
	out := make([]string, len(ts))
	for i, s := range ts {
		out[i] = s.UTC().Format("01-02 15:04")
	}
	return out
}

// on is the times of day hhmm on date.
func on(date string, hhmm ...string) []string {
	out := []string{}
	for _, h := range hhmm {
		out = append(out, date+" "+h)
	}
	return out
}

func TestSlots(t *testing.T) {
	loc := zone(t, "Europe/Lisbon")
	// Monday 2027-01-11.
	when := func(day, hour, minute int) time.Time { return time.Date(2027, 1, day, hour, minute, 0, 0, loc) }
	span := func(fromHour, fromMin, toHour, toMin int) Span {
		return Span{Start: when(11, fromHour, fromMin), End: when(11, toHour, toMin)}
	}
	morning := []Range{{Weekday: 1, StartMin: 9 * 60, EndMin: 12 * 60}}
	all := on("2027-01-11", "09:00", "09:30", "10:00", "10:30", "11:00")

	for _, c := range []struct {
		name     string
		rules    []Range
		busy     []Span
		dur      time.Duration
		from, to time.Time
		want     []string
	}{
		{name: "a morning", rules: morning, want: all},
		{
			name: "busy removes what it overlaps, and a slot may touch it", rules: morning,
			busy: []Span{span(10, 0, 10, 30)}, want: on("2027-01-11", "09:00", "10:30", "11:00"),
		},
		{
			name: "busy unsorted and over itself", rules: morning,
			busy: []Span{span(11, 0, 11, 15), span(9, 0, 10, 0), span(9, 15, 9, 45)},
			dur:  30 * time.Minute, want: on("2027-01-11", "10:00", "10:30", "11:30"),
		},
		{name: "overlapping rules give no duplicates", rules: []Range{
			{Weekday: 1, StartMin: 10 * 60, EndMin: 12 * 60}, {Weekday: 1, StartMin: 9 * 60, EndMin: 11 * 60},
		}, want: all},
		{name: "touching rules are one opening", rules: []Range{
			{Weekday: 1, StartMin: 10 * 60, EndMin: 12 * 60}, {Weekday: 1, StartMin: 9 * 60, EndMin: 10 * 60},
		}, want: all},
		{name: "dur longer than the range", rules: morning, dur: 4 * time.Hour},
		{name: "from off the grid", rules: morning, from: when(11, 9, 10), want: all[1:]},
		{name: "a slot must end by to", rules: morning, to: when(11, 11, 0), want: all[:3]},
		{name: "another weekday", rules: []Range{{Weekday: 2, StartMin: 540, EndMin: 720}}},
		{
			name: "rules meeting at midnight stay two openings", rules: []Range{
				{Weekday: 1, StartMin: 23 * 60, EndMin: 1440}, {Weekday: 2, StartMin: 0, EndMin: 60},
			},
			to: when(13, 0, 0), want: []string{"2027-01-11 23:00", "2027-01-12 00:00"},
		},
		{
			name: "every date touched", rules: []Range{{Weekday: 1, StartMin: 540, EndMin: 600}},
			from: when(11, 9, 0), to: when(18, 10, 0), want: []string{"2027-01-11 09:00", "2027-01-18 09:00"},
		},
		// Monday 00:00–00:59 in Lisbon's summer is wholly Sunday in UTC.
		{
			name: "the dates are loc's", rules: []Range{{Weekday: 1, StartMin: 0, EndMin: 60}}, dur: 30 * time.Minute,
			from: time.Date(2027, 7, 5, 0, 0, 0, 0, loc), to: time.Date(2027, 7, 5, 0, 59, 0, 0, loc),
			want: []string{"2027-07-05 00:00"},
		},
		{name: "from equals to", rules: morning, from: when(11, 9, 0), to: when(11, 9, 0)},
		{name: "from after to", rules: morning, from: when(12, 0, 0), to: when(11, 0, 0)},
		{name: "no duration", rules: morning, dur: -1},
		{name: "no rules"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.dur == 0 {
				c.dur = time.Hour
			}
			if c.from.IsZero() {
				c.from = when(11, 0, 0)
			}
			if c.to.IsZero() {
				c.to = when(12, 0, 0)
			}
			// from and to arrive in UTC: the answer is still in loc.
			got := Slots(loc, c.rules, c.busy, c.dur, c.from.UTC(), c.to.UTC())
			if !slices.Equal(wallTimes(got), c.want) {
				t.Errorf("got %v, want %v", wallTimes(got), c.want)
			}
			for _, s := range got {
				if s.Location() != loc {
					t.Errorf("%v is in %v, want %v", s, s.Location(), loc)
				}
			}
		})
	}
}

func TestSlotsClockChange(t *testing.T) {
	loc := zone(t, "Europe/Lisbon")
	day := func(m time.Month, d int) time.Time { return time.Date(2027, m, d, 0, 0, 0, 0, loc) }
	// Both changes are on a Sunday.
	slotsOn := func(m time.Month, d, weekday, startMin, endMin int, dur time.Duration) []time.Time {
		return Slots(loc, []Range{{Weekday: weekday, StartMin: startMin, EndMin: endMin}}, nil, dur,
			day(m, d), day(m, d+1))
	}
	clock := func(ts []time.Time) []string {
		out := make([]string, len(ts))
		for i, s := range ts {
			out[i] = s.Format("15:04")
		}
		return out
	}

	for _, change := range []struct {
		month time.Month
		day   int
	}{{time.March, 28}, {time.October, 31}} {
		before := slotsOn(change.month, change.day-1, 6, 10*60, 18*60, time.Hour)
		got := slotsOn(change.month, change.day, 7, 10*60, 18*60, time.Hour)
		if len(got) != 15 || !slices.Equal(clock(got), clock(before)) {
			t.Errorf("%v %d: got %v, want the 15 of the day before %v", change.month, change.day, clock(got), clock(before))
		}
	}

	for _, c := range []struct {
		name             string
		month            time.Month
		day              int
		startMin, endMin int
		dur              time.Duration // half an hour when not given
		want             []string      // UTC
	}{
		{
			name: "an hour less", month: time.March, day: 28, startMin: 30, endMin: 150,
			want: []string{"03-28 00:30", "03-28 01:00"},
		},
		{
			name: "an hour more", month: time.October, day: 31, startMin: 30, endMin: 150,
			want: []string{"10-30 23:30", "10-31 00:00", "10-31 00:30", "10-31 01:00", "10-31 01:30", "10-31 02:00"},
		},
		{
			name: "an hour's slot across the jump", month: time.March, day: 28, startMin: 30, endMin: 150, dur: time.Hour,
			want: []string{"03-28 00:30"},
		},
		{
			name: "an opening inside the gap is empty", month: time.March, day: 28, startMin: 75, endMin: 105,
			want: []string{},
		},
		{
			name: "a repeated start is the first", month: time.October, day: 31, startMin: 90, endMin: 150,
			want: []string{"10-31 00:30", "10-31 01:00", "10-31 01:30", "10-31 02:00"},
		},
	} {
		if c.dur == 0 {
			c.dur = 30 * time.Minute
		}
		got := slotsOn(c.month, c.day, 7, c.startMin, c.endMin, c.dur)
		if !slices.Equal(utcTimes(got), c.want) {
			t.Errorf("%s: got %v, want %v", c.name, utcTimes(got), c.want)
		}
	}
}

func TestWallTimeMidnightGap(t *testing.T) {
	// Havana's clocks jumped from 00:00 to 01:00 on 2026-03-08, which is 05:00 UTC. Not
	// 2027: tzdata releases disagree about that spring.
	havana := zone(t, "America/Havana")
	jump := time.Date(2026, 3, 8, 5, 0, 0, 0, time.UTC)
	for _, minute := range []int{0, 30, 60} {
		if got := WallTime(2026, 3, 8, minute, havana); !got.Equal(jump) || got.Location() != havana {
			t.Errorf("minute %d: got %v, want %v in Havana", minute, got, jump)
		}
	}
	// 1440 of the day before is the same midnight.
	if got := WallTime(2026, 3, 7, 1440, havana); !got.Equal(jump) {
		t.Errorf("minute 1440: got %v, want %v", got, jump)
	}
	// Lisbon skips 01:00–02:00 on 2027-03-28: a minute inside the gap is the jump too.
	lisbon := zone(t, "Europe/Lisbon")
	if got, want := WallTime(2027, 3, 28, 90, lisbon), time.Date(2027, 3, 28, 1, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Lisbon 01:30 in the gap: got %v, want %v", got, want)
	}
}

// A wall time that happens twice is its first reading, on either side of the equator.
func TestWallTimeTwice(t *testing.T) {
	for _, c := range []struct {
		zone              string
		month             time.Month
		day, hour, minute int
		first             time.Time
	}{
		// 02:00–03:00 is first at UTC+11, then at UTC+10.
		{"Australia/Sydney", time.April, 4, 2, 30, time.Date(2027, 4, 3, 15, 30, 0, 0, time.UTC)},
		// 01:00–02:00 is first at UTC-4, then at UTC-5.
		{"America/New_York", time.November, 7, 1, 30, time.Date(2027, 11, 7, 5, 30, 0, 0, time.UTC)},
	} {
		if got := WallTime(2027, c.month, c.day, c.hour*60+c.minute, zone(t, c.zone)); !got.Equal(c.first) {
			t.Errorf("%s: got %v, want %v", c.zone, got.UTC(), c.first)
		}
	}
}

func TestInOpening(t *testing.T) {
	loc := zone(t, "Europe/Lisbon")
	at := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2027, month, day, hour, minute, 0, 0, loc)
	}
	week := []Range{{1, 540, 720}, {1, 720, 840}, {1, 1320, 1440}, {2, 0, 120}, {7, 0, 180}}
	for _, c := range []struct {
		name       string
		start, end time.Time
		want       bool
	}{
		{"the whole of two that touch", at(1, 11, 9, 0), at(1, 11, 14, 0), true},
		{"a minute early", at(1, 11, 8, 59), at(1, 11, 10, 0), false},
		{"a minute late", at(1, 11, 13, 0), at(1, 11, 14, 1), false},
		{"until midnight", at(1, 11, 22, 0), at(1, 12, 0, 0), true},
		{"past midnight, into the next day's opening", at(1, 11, 23, 0), at(1, 12, 1, 0), false},
		{"a day with no opening", at(1, 13, 9, 0), at(1, 13, 10, 0), false},
		{"until 03:00 the night the clocks go forward", at(3, 28, 0, 0), at(3, 28, 0, 0).Add(2 * time.Hour), true},
		{"an hour more that night", at(3, 28, 0, 0), at(3, 28, 0, 0).Add(3 * time.Hour), false},
	} {
		if got := (Span{c.start, c.end}).inOpening(week, loc); got != c.want {
			t.Errorf("%s: %t, want %t", c.name, got, c.want)
		}
	}
}

// TestSlotsOnDayOf: in summer an instant of 23:30 UTC is the next day in Lisbon, so the day it
// falls on is not the one its own date says.
func TestSlotsOnDayOf(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	tenant, artist := newTenant(t, d, "studio-a"), newUser(t, d, "artist")
	// The 2nd of July 2027 is a Friday, the only day with hours.
	b := bookable{
		service: StudioService{DurationMinutes: 60}, settings: defaultSettings, loc: zone(t, "Europe/Lisbon"),
		artist: Artist{UserID: artist, Rules: []Range{{Weekday: 5, StartMin: 0, EndMin: 120}}},
	}
	now := time.Date(2027, 6, 28, 12, 0, 0, 0, time.UTC)
	midnight := time.Date(2027, 7, 1, 23, 0, 0, 0, time.UTC) // of the 2nd, in Lisbon
	for _, c := range []struct {
		name string
		at   time.Time
		want int
	}{
		{"just before midnight", midnight.Add(-time.Second), 0},
		{"midnight", midnight, 3},
		{"half past midnight", midnight.Add(30 * time.Minute), 3},
		{"half past midnight, written in Tokyo", midnight.Add(30 * time.Minute).In(time.FixedZone("", 9*3600)), 3},
		{"the end of the day", midnight.Add(24*time.Hour - time.Second), 3},
		{"the next midnight", midnight.Add(24 * time.Hour), 0},
	} {
		var got []time.Time
		if err := rls.New(d.Runtime).WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
			var err error
			got, err = b.slotsOnDayOf(ctx, q, now, c.at)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if len(got) != c.want || (c.want > 0 && !got[0].Equal(midnight)) {
			t.Errorf("%s: %v, want %d starts from midnight", c.name, got, c.want)
		}
	}
}
