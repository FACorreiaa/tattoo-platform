package main

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/platform/rls"
)

// seedSignal is one thing a demo client did through a personal link: kind, the position of
// the style (in the studio's active styles; -1 for none) and how many days before the run.
type seedSignal struct {
	email   string
	kind    string
	style   int
	daysAgo int
}

// demoSignals give the insights screen something to show. They go to clients with no ledger
// events, so each one's status comes from these rows alone, and the run is the same on every
// day: new (first activity under 30 days ago), active (last under 30), fading (last 30 to 90)
// and lost (over 90). Tiago Carvalho has none and stays never, as do the other clients with
// no activity. The ledger clients' statuses come from their events.
//
//	new     Ana Ferreira, Beatriz Santos, Carmen Navarro
//	active  Carlos Oliveira, Gabriela Nascimento
//	fading  Rafael Cardoso, Larissa Barbosa
//	lost    Emily Carter, Oliver Bennett, Javier Ortega
var demoSignals = []seedSignal{
	{"ana.ferreira@example.test", "link_open", -1, 20},
	{"ana.ferreira@example.test", "style_view", 0, 12},
	{"ana.ferreira@example.test", "style_view", 1, 5},
	{"ana.ferreira@example.test", "style_view", 0, 4},
	{"ana.ferreira@example.test", "intake", -1, 3},
	{"beatriz.santos@example.test", "link_open", -1, 8},
	{"beatriz.santos@example.test", "style_view", 1, 8},
	{"beatriz.santos@example.test", "style_view", 2, 7},
	{"beatriz.santos@example.test", "style_view", 1, 6},
	{"carmen.navarro@example.test", "link_open", -1, 2},
	{"carmen.navarro@example.test", "style_view", 3, 2},
	{"carmen.navarro@example.test", "style_view", 0, 1},
	{"carlos.oliveira@example.test", "link_open", -1, 70},
	{"carlos.oliveira@example.test", "style_view", 0, 40},
	{"carlos.oliveira@example.test", "style_view", 0, 10},
	{"carlos.oliveira@example.test", "link_open", -1, 6},
	{"gabriela.nascimento@example.test", "link_open", -1, 45},
	{"gabriela.nascimento@example.test", "style_view", 2, 20},
	{"gabriela.nascimento@example.test", "style_view", 1, 19},
	{"rafael.cardoso@example.test", "link_open", -1, 100},
	{"rafael.cardoso@example.test", "style_view", 3, 60},
	{"rafael.cardoso@example.test", "link_open", -1, 50},
	{"larissa.barbosa@example.test", "link_open", -1, 75},
	{"larissa.barbosa@example.test", "style_view", 1, 45},
	{"emily.carter@example.test", "link_open", -1, 200},
	{"emily.carter@example.test", "style_view", 0, 150},
	{"emily.carter@example.test", "style_view", 2, 149},
	{"oliver.bennett@example.test", "link_open", -1, 120},
	{"oliver.bennett@example.test", "style_view", 3, 119},
	{"javier.ortega@example.test", "link_open", -1, 300},
}

// insightsConsentProof is the proof of a demo client's insights consent, in the shape
// setInsightsConsent writes (insights.Service.proof): the link, the notice and the time.
func insightsConsentProof(linkDay time.Time, at time.Time) string {
	return fmt.Sprintf("personal link of %s, notice %s, %s",
		linkDay.Format(time.DateOnly), insights.NoticeVersion, at.UTC().Format(time.RFC3339))
}

// withdrawnDemoClient is the lost client who granted the insights consent and withdrew it:
// the seed gives them signals only from before the withdrawal, as the system would.
const withdrawnDemoClient = "oliver.bennett@example.test"

// demoStyleViews are the anonymous views of the demo studio's styles, as style position,
// days before the run and views.
var demoStyleViews = []struct{ style, daysAgo, views int }{
	{0, 3, 9}, {0, 20, 6}, {1, 5, 4}, {1, 35, 3}, {2, 10, 5}, {3, 60, 2}, {0, 80, 4},
}

// seedDemoInsights gives the demo studio its client signals and puts them back on every
// run: client_signals has no key to match a row by, so the studio's signals are all deleted
// (app_owner may; app_runtime may not) and demoSignals are written again, dated from today
// in the studio's zone, each client with signals granting the insights consent first (the
// system never records a signal without it), and the anonymous style views. Then every client's engagement is recomputed, after
// seedDemoActivity, so the ledger counts too.
func seedDemoInsights(ctx context.Context, runner *rls.Runner, demoID uuid.UUID) error {
	today, err := studioToday()
	if err != nil {
		return err
	}
	at := now()
	err = runner.WithTenant(ctx, rls.System(demoID), func(q *sqlc.Queries) error {
		ids, err := demoClientIDs(ctx, q)
		if err != nil {
			return err
		}
		styles, err := q.ListActivePostStyles(ctx)
		if err != nil {
			return err
		}
		if err := q.DeleteClientSignals(ctx, demoID); err != nil {
			return fmt.Errorf("clear signals: %w", err)
		}
		if err := q.DeleteInsightsConsents(ctx, demoID); err != nil {
			return fmt.Errorf("clear insights consents: %w", err)
		}
		if err := q.DeleteStyleViewDaily(ctx, demoID); err != nil {
			return fmt.Errorf("clear style views: %w", err)
		}
		granted := map[string]bool{}
		for _, s := range demoSignals {
			if granted[s.email] {
				continue
			}
			granted[s.email] = true
			cid, err := clientID(ids, s.email)
			if err != nil {
				return err
			}
			if _, err := q.InsertConsent(ctx, sqlc.InsertConsentParams{
				TenantID: demoID, ClientID: cid, Channel: "insights", Status: "granted",
				Proof: insightsConsentProof(today.AddDate(0, 0, -firstSignalDaysAgo(s.email)), at), WordingVersion: insights.NoticeVersion,
			}); err != nil {
				return fmt.Errorf("insights consent of %s: %w", s.email, err)
			}
		}
		for _, v := range demoStyleViews {
			if v.style >= len(styles) {
				return fmt.Errorf("demo style view wants style %d, the studio has %d", v.style, len(styles))
			}
			if err := q.IncrementStyleViewBy(ctx, sqlc.IncrementStyleViewByParams{TenantID: demoID, StyleID: styles[v.style].ID, Day: today.AddDate(0, 0, -v.daysAgo), Views: int64(v.views)}); err != nil {
				return fmt.Errorf("style views: %w", err)
			}
		}
		for _, s := range demoSignals {
			cid, err := clientID(ids, s.email)
			if err != nil {
				return err
			}
			p := sqlc.InsertSignalParams{TenantID: demoID, ClientID: cid, Kind: s.kind, Day: today.AddDate(0, 0, -s.daysAgo)}
			if s.style >= 0 {
				if s.style >= len(styles) {
					return fmt.Errorf("demo signal wants style %d, the studio has %d", s.style, len(styles))
				}
				p.StyleID = &styles[s.style].ID
			}
			if _, err := q.InsertSignal(ctx, p); err != nil {
				return fmt.Errorf("signal of %s: %w", s.email, err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seed demo signals: %w", err)
	}
	// The withdrawal is its own transaction, so that its created_at is later than the grant's.
	err = runner.WithTenant(ctx, rls.System(demoID), func(q *sqlc.Queries) error {
		ids, err := demoClientIDs(ctx, q)
		if err != nil {
			return err
		}
		cid, err := clientID(ids, withdrawnDemoClient)
		if err != nil {
			return err
		}
		_, err = q.InsertConsent(ctx, sqlc.InsertConsentParams{
			TenantID: demoID, ClientID: cid, Channel: "insights", Status: "withdrawn",
			Proof: insightsConsentProof(today.AddDate(0, 0, -firstSignalDaysAgo(withdrawnDemoClient)), at), WordingVersion: insights.NoticeVersion,
		})
		return err
	})
	if err != nil {
		return fmt.Errorf("withdraw demo insights consent: %w", err)
	}
	if err := insights.NewService(runner, now, "").RecomputeTenant(ctx, demoID); err != nil {
		return fmt.Errorf("engagement of demo clients: %w", err)
	}
	return nil
}

// firstSignalDaysAgo is how long before the run a client's first demoSignals row is: the day
// of the link the proof names.
func firstSignalDaysAgo(email string) int {
	for _, s := range demoSignals {
		if s.email == email {
			return s.daysAgo
		}
	}
	return 0
}
