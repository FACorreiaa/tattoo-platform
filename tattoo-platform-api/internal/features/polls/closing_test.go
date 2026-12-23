package polls

import (
	"errors"
	"testing"
	"time"
)

func TestClosingTime(t *testing.T) {
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct{ zone, day, want string }{
		{"Europe/Lisbon", "2027-03-01", "2027-03-02T00:00:00Z"},
		{"Europe/Lisbon", "2027-07-15", "2027-07-15T23:00:00Z"},
		// The Azores go from 00:00 to 01:00 on 28 March, and from 01:00 back to 00:00 on 31 October.
		{"Atlantic/Azores", "2027-03-27", "2027-03-28T01:00:00Z"},
		{"Atlantic/Azores", "2027-10-30", "2027-10-31T00:00:00Z"},
		{"Atlantic/Azores", "2027-10-31", "2027-11-01T01:00:00Z"},
		{"Europe/Lisbon", "2028-03-01", "2028-03-02T00:00:00Z"}, // a year from today
		{"Europe/Lisbon", "2028-03-02", ""},
		{"Europe/Lisbon", "2027-02-28", ""},
		{"Pacific/Auckland", "2027-03-01", ""}, // already 2 March there
	} {
		loc, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		on, err := time.Parse(time.DateOnly, c.day)
		if err != nil {
			t.Fatal(err)
		}
		at, err := closingTime(&on, loc, now)
		if c.want == "" {
			if !errors.Is(err, ErrBadClosingDay) {
				t.Errorf("%s in %s: %v, %v; want it refused", c.day, c.zone, at, err)
			}
			continue
		}
		if err != nil || at.UTC().Format(time.RFC3339) != c.want {
			t.Errorf("%s in %s ends at %v, %v; want %s", c.day, c.zone, at, err, c.want)
			continue
		}
		if back := closingDay(at, loc); back.Format(time.DateOnly) != c.day {
			t.Errorf("%s in %s reads back as %s", c.day, c.zone, back.Format(time.DateOnly))
		}
	}
}
