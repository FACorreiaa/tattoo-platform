package vip_test

import (
	"fmt"
	"testing"
	"time"

	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/i18n"
)

var scoreNow = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

func session(cents int64, at time.Time) vip.Event {
	return vip.Event{Kind: "session", ValueCents: cents, OccurredAt: at}
}

func TestCompute(t *testing.T) {
	now := scoreNow
	referral := now.Add(-5 * day)
	every := now.Add(-20 * day)

	tests := []struct {
		name      string
		events    []vip.Event
		referrals []time.Time
		want      vip.Components
	}{
		{
			name: "(a) no events",
			want: vip.Components{},
		},
		{
			name:   "(b) one session 10 days ago",
			events: []vip.Event{session(12000, now.Add(-10*day))},
			want:   vip.Components{Sessions: 1, SpendPoints: 12, Raw: 52, Recency: 1.0, LastActivity: ptr(now.Add(-10 * day)), Score: 52},
		},
		{
			name:   "(c) exactly 90 days ago",
			events: []vip.Event{session(12000, now.Add(-90*day))},
			want:   vip.Components{Sessions: 1, SpendPoints: 12, Raw: 52, Recency: 0.75, LastActivity: ptr(now.Add(-90 * day)), Score: 39},
		},
		{
			name:   "(d) one second under 90 days",
			events: []vip.Event{session(12000, now.Add(-90*day+time.Second))},
			want:   vip.Components{Sessions: 1, SpendPoints: 12, Raw: 52, Recency: 1.0, LastActivity: ptr(now.Add(-90*day + time.Second)), Score: 52},
		},
		{
			name:   "(e) exactly 180 days ago",
			events: []vip.Event{session(12000, now.Add(-180*day))},
			want:   vip.Components{Sessions: 1, SpendPoints: 12, Raw: 52, Recency: 0.5, LastActivity: ptr(now.Add(-180 * day)), Score: 26},
		},
		{
			name:   "(e) exactly 365 days ago",
			events: []vip.Event{session(12000, now.Add(-365*day))},
			want:   vip.Components{Sessions: 1, SpendPoints: 12, Raw: 52, Recency: 0.3, LastActivity: ptr(now.Add(-365 * day)), Score: 16},
		},
		{
			name:   "(f) exactly 24 months ago is outside the window",
			events: []vip.Event{session(12000, now.AddDate(0, -24, 0))},
			want:   vip.Components{},
		},
		{
			name:   "(f) one second inside the window",
			events: []vip.Event{session(12000, now.AddDate(0, -24, 0).Add(time.Second))},
			want:   vip.Components{Sessions: 1, SpendPoints: 12, Raw: 52, Recency: 0.3, LastActivity: ptr(now.AddDate(0, -24, 0).Add(time.Second)), Score: 16},
		},
		{
			name:   "(g) 1999 cents is one spend point",
			events: []vip.Event{session(1999, now.Add(-day))},
			want:   vip.Components{Sessions: 1, SpendPoints: 1, Raw: 41, Recency: 1.0, LastActivity: ptr(now.Add(-day)), Score: 41},
		},
		{
			name: "(h) an odd raw rounds half away from zero",
			events: []vip.Event{
				{Kind: "reply", OccurredAt: now.Add(-100 * day)},
				{Kind: "shop_purchase", ValueCents: 1000, OccurredAt: now.Add(-100 * day)},
			},
			// 2 + 15 + 1 = 18, × 0.75 = 13.5, rounds to 14.
			want: vip.Components{SpendPoints: 1, ShopPurchases: 1, Replies: 1, Raw: 18, Recency: 0.75, LastActivity: ptr(now.Add(-100 * day)), Score: 14},
		},
		{
			name:      "(i) a referral alone",
			referrals: []time.Time{referral},
			want:      vip.Components{ReferralsConverted: 1, Raw: 25, Recency: 1.0, LastActivity: ptr(referral), Score: 25},
		},
		{
			name:      "(i) a referral outside the window is not counted",
			referrals: []time.Time{now.AddDate(0, -24, 0)},
			want:      vip.Components{},
		},
		{
			name: "(j) every component at once",
			events: []vip.Event{
				session(30000, now.Add(-200*day)),
				session(25050, every),
				{Kind: "booking_kept", OccurredAt: now.Add(-300 * day)},
				{Kind: "booking_kept", OccurredAt: now.Add(-30 * day)},
				{Kind: "shop_purchase", ValueCents: 4500, OccurredAt: now.Add(-40 * day)},
				{Kind: "reply", OccurredAt: now.Add(-50 * day)},
				{Kind: "reply", OccurredAt: now.Add(-60 * day)},
				{Kind: "reply", OccurredAt: now.Add(-70 * day)},
				{Kind: "void", OccurredAt: now}, // a void row is not activity
			},
			referrals: []time.Time{now.Add(-400 * day), now.Add(-25 * day)},
			// sessions 2 → 80; spend floor(59550/1000) = 59; kept 2 → 20; shop 1 → 15;
			// referrals 2 → 50; replies 3 → 6. Raw 230, last activity 20 days ago.
			want: vip.Components{
				Sessions: 2, SpendPoints: 59, BookingsKept: 2, ShopPurchases: 1, ReferralsConverted: 2, Replies: 3,
				Raw: 230, Recency: 1.0, LastActivity: ptr(every), Score: 230,
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := vip.Compute(tc.events, tc.referrals, now)
			if !sameComponents(got, tc.want) {
				t.Errorf("Compute = %s\nwant      %s", show(got), show(tc.want))
			}
		})
	}
}

// RoundScore is raw × recency rounded half away from zero (planning decision 4), checked
// directly where Compute cannot reach the input.
func TestRoundScore(t *testing.T) {
	for _, tc := range []struct {
		raw     int
		recency float64
		want    int
	}{
		{51, 0.75, 38},
		{3, 0.5, 2},
		{18, 0.75, 14},
		{5, 0.3, 2}, // 1.5 rounds up
		{0, 1.0, 0},
	} {
		if got := vip.RoundScore(tc.raw, tc.recency); got != tc.want {
			t.Errorf("RoundScore(%d, %v) = %d, want %d", tc.raw, tc.recency, got, tc.want)
		}
	}
}

func TestTierFor(t *testing.T) {
	tiers := vip.DefaultTiers("en")
	// Out of order on purpose.
	shuffled := []vip.Tier{tiers[2], tiers[0], tiers[3], tiers[1]}
	for _, ts := range [][]vip.Tier{tiers, shuffled} {
		for _, tc := range []struct {
			score int
			want  string // "" for no tier
		}{
			{0, ""},
			{49, ""},
			{50, "Bronze"},
			{149, "Bronze"},
			{150, "Silver"},
			{349, "Silver"},
			{350, "Gold"},
			{699, "Gold"},
			{700, "Black"},
			{5000, "Black"},
		} {
			got := vip.TierFor(tc.score, ts)
			switch {
			case tc.want == "" && got != nil:
				t.Errorf("TierFor(%d) = %s, want no tier", tc.score, got.Name)
			case tc.want != "" && (got == nil || got.Name != tc.want):
				t.Errorf("TierFor(%d) = %v, want %s", tc.score, got, tc.want)
			}
		}
	}
	if got := vip.TierFor(1000, nil); got != nil {
		t.Errorf("TierFor with no tiers = %v, want nil", got)
	}
}

// The default tiers are the planning table's, with names the same in every locale and
// perks in the studio's locale.
func TestDefaultTiers(t *testing.T) {
	type row struct {
		rank     int
		name     string
		min, pct int
	}
	want := []row{{1, "Bronze", 50, 0}, {2, "Silver", 150, 5}, {3, "Gold", 350, 10}, {4, "Black", 700, 15}}
	perks := map[string][2]string{}
	for _, loc := range append(append([]string{}, i18n.Locales...), "xx") {
		tiers := vip.DefaultTiers(loc)
		if len(tiers) != len(want) {
			t.Fatalf("%s: %d tiers, want %d", loc, len(tiers), len(want))
		}
		for i, w := range want {
			got := tiers[i]
			if got.Rank != w.rank || got.Name != w.name || got.MinScore != w.min || got.DiscountPct != w.pct {
				t.Errorf("%s: tier %d = %+v, want %+v", loc, i, got, w)
			}
		}
		if tiers[0].Perks != "" || tiers[1].Perks != "" || tiers[2].Perks == "" || tiers[3].Perks == "" {
			t.Errorf("%s: perks = %q, want only Gold and Black to have perks", loc,
				[]string{tiers[0].Perks, tiers[1].Perks, tiers[2].Perks, tiers[3].Perks})
		}
		perks[loc] = [2]string{tiers[2].Perks, tiers[3].Perks}
	}
	if got := perks["en"]; got != [2]string{"priority booking", "first refusal on exclusives"} {
		t.Errorf("en perks = %q", got)
	}
	if perks["pt-PT"] == perks["en"] || perks["es"] == perks["en"] {
		t.Errorf("perks are not translated: %q", perks)
	}
	if perks["xx"] != perks["pt-PT"] {
		t.Errorf("unknown locale perks = %q, want the pt-PT ones %q", perks["xx"], perks["pt-PT"])
	}
}

func ptr(t time.Time) *time.Time { return &t }

func sameComponents(a, b vip.Components) bool {
	la, lb := a.LastActivity, b.LastActivity
	a.LastActivity, b.LastActivity = nil, nil
	if a != b {
		return false
	}
	if la == nil || lb == nil {
		return la == nil && lb == nil
	}
	return la.Equal(*lb)
}

func show(c vip.Components) string {
	last := "nil"
	if c.LastActivity != nil {
		last = c.LastActivity.UTC().Format(time.RFC3339)
	}
	c.LastActivity = nil
	return fmt.Sprintf("%+v", c) + " last=" + last
}
