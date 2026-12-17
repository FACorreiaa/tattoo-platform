package insights_test

import (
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
