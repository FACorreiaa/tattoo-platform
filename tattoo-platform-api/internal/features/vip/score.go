package vip

import (
	"math"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/platform/i18n"
)

// Event kinds. A void cancels an earlier event; it is never activity itself.
const (
	KindSession      = "session"
	KindBookingKept  = "booking_kept"
	KindShopPurchase = "shop_purchase"
	KindReply        = "reply"
	KindVoid         = "void"
)

// Points per counted thing (Phase 1b Global Constraints).
const (
	pointsSession      = 40
	pointsBookingKept  = 10
	pointsShopPurchase = 15
	pointsReferral     = 25
	pointsReply        = 2
	centsPerSpendPoint = 1000 // one point per €10 of sessions and shop purchases
)

// windowMonths is the rolling window: an event counts if it happened after
// now.AddDate(0, -windowMonths, 0), exclusive.
const windowMonths = 24

// day is 24 hours (planning decision 4), not a calendar day.
const day = 24 * time.Hour

// Event is one ledger event as scoring sees it. Voided events and void rows are removed
// by the caller.
type Event struct {
	ID         uuid.UUID // the ledger row, set by RecordEvent; Compute ignores it
	Kind       string
	ValueCents int64
	OccurredAt time.Time
}

// Components are a score and what it is made of, as stored in client_scores.components.
type Components struct {
	Sessions           int        `json:"sessions"`
	SpendPoints        int        `json:"spend_points"`
	BookingsKept       int        `json:"bookings_kept"`
	ShopPurchases      int        `json:"shop_purchases"`
	ReferralsConverted int        `json:"referrals_converted"`
	Replies            int        `json:"replies"`
	Raw                int        `json:"raw"`
	Recency            float64    `json:"recency"` // 0 when nothing counted
	LastActivity       *time.Time `json:"last_activity"`
	Score              int        `json:"score"`
}

// Compute scores a client from their counted events and the dates their referrals
// converted (each referred client's latest session), at now.
//
// Only what happened after now.AddDate(0, -24, 0) counts. Raw is
// 40·sessions + spend points + 10·bookings kept + 15·shop purchases + 25·referrals +
// 2·replies, where spend points are the session and shop-purchase cents, summed, per
// €10, rounded down. Recency comes from the latest counted activity, a referral
// included: 1.0 under 90 days old, 0.75 under 180, 0.5 under 365, 0.3 beyond. The score
// is RoundScore(Raw, Recency). Unknown kinds and void rows are ignored.
func Compute(events []Event, referralDates []time.Time, now time.Time) Components {
	cutoff := now.AddDate(0, -windowMonths, 0)
	var c Components
	var spend int64
	var last time.Time
	seen := false
	touch := func(t time.Time) {
		if !seen || t.After(last) {
			last = t
		}
		seen = true
	}

	for _, e := range events {
		if !e.OccurredAt.After(cutoff) {
			continue
		}
		switch e.Kind {
		case KindSession:
			c.Sessions++
			spend += e.ValueCents
		case KindShopPurchase:
			c.ShopPurchases++
			spend += e.ValueCents
		case KindBookingKept:
			c.BookingsKept++
		case KindReply:
			c.Replies++
		default:
			continue
		}
		touch(e.OccurredAt)
	}
	for _, d := range referralDates {
		if d.After(cutoff) {
			c.ReferralsConverted++
			touch(d)
		}
	}
	if !seen {
		return Components{}
	}

	c.SpendPoints = int(spend / centsPerSpendPoint)
	c.Raw = pointsSession*c.Sessions + c.SpendPoints + pointsBookingKept*c.BookingsKept +
		pointsShopPurchase*c.ShopPurchases + pointsReferral*c.ReferralsConverted + pointsReply*c.Replies
	c.Recency = recency(now.Sub(last))
	c.LastActivity = &last
	c.Score = RoundScore(c.Raw, c.Recency)
	return c
}

// recency is the multiplier for the age of the latest activity. A future activity (up
// to a day ahead is accepted) is recent.
func recency(age time.Duration) float64 {
	switch {
	case age < 90*day:
		return 1.0
	case age < 180*day:
		return 0.75
	case age < 365*day:
		return 0.5
	default:
		return 0.3
	}
}

// RoundScore is raw × recency rounded half away from zero, math.Round as planning
// decision 4 says.
func RoundScore(raw int, recency float64) int {
	return int(math.Round(float64(raw) * recency))
}

// Tier is a studio's VIP tier.
type Tier struct {
	ID          uuid.UUID // uuid.Nil until stored
	Rank        int
	Name        string
	MinScore    int
	DiscountPct int
	Perks       string
}

// TierFor returns the highest tier whose MinScore score reaches, or nil when it is
// below them all. tiers may be in any order.
func TierFor(score int, tiers []Tier) *Tier {
	var best *Tier
	for i := range tiers {
		t := &tiers[i]
		if score >= t.MinScore && (best == nil || t.MinScore > best.MinScore) {
			best = t
		}
	}
	return best
}

// DefaultTiers are the tiers a studio starts with (Phase 1b Global Constraints). Names
// are the same in every locale (planning decision 8); perks are in locale, or pt-PT for
// a locale the app does not have.
func DefaultTiers(locale string) []Tier {
	return []Tier{
		{Rank: 1, Name: "Bronze", MinScore: 50, DiscountPct: 0},
		{Rank: 2, Name: "Silver", MinScore: 150, DiscountPct: 5},
		{Rank: 3, Name: "Gold", MinScore: 350, DiscountPct: 10, Perks: perks(locale, "vip.perks.gold")},
		{Rank: 4, Name: "Black", MinScore: 700, DiscountPct: 15, Perks: perks(locale, "vip.perks.black")},
	}
}

// perks is the message for key, or "" if a catalog lacks it. Every catalog has both keys
// (TestDefaultTiers, and TestMessageKeyParity in i18n), so "" is never stored in practice.
func perks(locale, key string) string {
	s, err := i18n.Message(locale, key)
	if err != nil {
		return ""
	}
	return s
}
