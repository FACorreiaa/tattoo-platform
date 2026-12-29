package insights_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"tt-platform-api/internal/features/insights"
)

func TestEngagementTable(t *testing.T) {
	today := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	ago := func(kind string, days int) insights.Activity {
		return insights.Activity{Kind: kind, Day: today.AddDate(0, 0, -days)}
	}
	many := func(kind string, days, n int) []insights.Activity {
		var out []insights.Activity
		for range n {
			out = append(out, ago(kind, days))
		}
		return out
	}
	cases := []struct {
		name   string
		acts   []insights.Activity
		score  int
		status insights.Status
	}{
		{"none", nil, 0, insights.StatusNever},
		{"first 29 days ago is new", []insights.Activity{ago("link_open", 29)}, 2, insights.StatusNew},
		{"first 30 days ago, last 30: fading", []insights.Activity{ago("link_open", 30)}, 2, insights.StatusFading},
		{"old first, last 29: active", []insights.Activity{ago("link_open", 200), ago("link_open", 29)}, 2, insights.StatusActive},
		{"old first, last 30: fading", []insights.Activity{ago("link_open", 200), ago("link_open", 30)}, 2, insights.StatusFading},
		{"last 89: fading", []insights.Activity{ago("reply", 89)}, 3, insights.StatusFading},
		{"last 90: fading", []insights.Activity{ago("reply", 90)}, 0, insights.StatusFading},
		{"last 91: lost", []insights.Activity{ago("reply", 91)}, 0, insights.StatusLost},
		{"first 10 days ago is new though recent", []insights.Activity{ago("link_open", 10), ago("link_open", 1)}, 4, insights.StatusNew},
		{"all kinds", []insights.Activity{ago("poll_vote", 5), ago("intake", 5), ago("link_open", 5), ago("session", 5), ago("reply", 5), ago("style_view", 5), ago("post_view", 4)}, 5 + 20 + 2 + 10 + 3 + 1 + 1, insights.StatusNew},
		{"zero-point ledger kinds are activity", []insights.Activity{ago("booking_kept", 100), ago("shop_purchase", 3)}, 0, insights.StatusActive},
		{"window includes day 89", []insights.Activity{ago("session", 89), ago("session", 90)}, 10, insights.StatusFading},
		{"views capped at 10 a day together", append(many("style_view", 3, 8), many("post_view", 3, 7)...), 10, insights.StatusNew},
		{"cap is per day", append(many("style_view", 3, 10), many("style_view", 4, 10)...), 20, insights.StatusNew},
		{"views of 100 days ago give no points", append(many("style_view", 100, 3), ago("link_open", 1)), 2, insights.StatusActive},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			score, status, first, last := insights.Engagement(c.acts, today)
			if score != c.score || status != c.status {
				t.Fatalf("score %d status %s, want %d %s", score, status, c.score, c.status)
			}
			if (status == insights.StatusNever) != (first.IsZero() && last.IsZero()) {
				t.Fatalf("first %v last %v do not match status %s", first, last, status)
			}
		})
	}
}

func TestEngagementFirstAndLast(t *testing.T) {
	today := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	a := insights.Activity{Kind: "reply", Day: today.AddDate(0, 0, -40)}
	b := insights.Activity{Kind: "reply", Day: today.AddDate(0, 0, -2)}
	_, _, first, last := insights.Engagement([]insights.Activity{b, a}, today)
	if !first.Equal(a.Day) || !last.Equal(b.Day) {
		t.Fatalf("first %v last %v, want %v %v", first, last, a.Day, b.Day)
	}
}

// The overview works out twelve statuses of a client in one pass; each must be the one Engagement gives.
func TestStatusesOnAgreesWithEngagement(t *testing.T) {
	today := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	days := make([]time.Time, 0, 12)
	for i := range 11 {
		days = append(days, time.Date(2026, time.Month(i+2), 0, 0, 0, 0, 0, time.UTC))
	}
	days = append(days, today)
	rnd := rand.New(rand.NewPCG(1, 2)) // the same cases on every run
	seen := map[insights.Status]int{}
	for range 500 {
		acts := make([]insights.Activity, rnd.IntN(4))
		for i := range acts {
			// Up to 500 days back, and up to 10 days ahead: a session dated tomorrow counts tomorrow.
			acts[i] = insights.Activity{Kind: "session", Day: today.AddDate(0, 0, 10-rnd.IntN(510))}
		}
		got := insights.StatusesOn(acts, days)
		for i, day := range days {
			var upTo []insights.Activity
			for _, a := range acts {
				if !a.Day.After(day) {
					upTo = append(upTo, a)
				}
			}
			_, want, _, _ := insights.Engagement(upTo, day)
			if got[i] != want {
				t.Fatalf("on %s: %s, want %s for %v", day.Format(time.DateOnly), got[i], want, acts)
			}
			seen[want]++
		}
	}
	if len(seen) != 5 {
		t.Errorf("the cases cover %v, want all five statuses", seen)
	}
}
