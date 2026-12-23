package intake_test

import (
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/features/intake"
)

func TestDecline(t *testing.T) {
	fineline, blackwork := uuid.New(), uuid.New()
	rules := intake.Rules{
		ExcludedStyleIDs: []uuid.UUID{fineline}, ExcludedZones: []string{"fingers"}, MinSessionCents: 8000,
	}
	cents := func(n int32) *int32 { return &n }
	cases := []struct {
		name  string
		rules intake.Rules
		req   intake.Request
		want  string // "" is not declined
	}{
		{"nothing refused", rules, intake.Request{StyleID: &blackwork, Zone: "forearm", BudgetMaxCents: cents(9000)}, ""},
		{"excluded style", rules, intake.Request{StyleID: &fineline, Zone: "forearm"}, "declined_style"},
		{"no style", rules, intake.Request{Zone: "forearm"}, ""},
		{"excluded zone", rules, intake.Request{Zone: "fingers"}, "declined_placement"},
		{"cover-up refused", rules, intake.Request{Zone: "forearm", CoverUp: true}, "declined_cover_up"},
		{"cover-up accepted", intake.Rules{AcceptsCoverUps: true}, intake.Request{Zone: "forearm", CoverUp: true}, ""},
		{"budget under the minimum", rules, intake.Request{Zone: "forearm", BudgetMaxCents: cents(5000)}, "declined_below_minimum"},
		{"budget at the minimum", rules, intake.Request{Zone: "forearm", BudgetMaxCents: cents(8000)}, ""},
		{"budget not known", rules, intake.Request{Zone: "forearm"}, ""},
		{"style before zone", rules, intake.Request{StyleID: &fineline, Zone: "fingers", CoverUp: true, BudgetMaxCents: cents(1)}, "declined_style"},
		{"zone before cover-up", rules, intake.Request{Zone: "fingers", CoverUp: true, BudgetMaxCents: cents(1)}, "declined_placement"},
		{"cover-up before budget", rules, intake.Request{Zone: "forearm", CoverUp: true, BudgetMaxCents: cents(1)}, "declined_cover_up"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, declined := intake.Decline(c.rules, c.req)
			if code != c.want || declined != (c.want != "") {
				t.Fatalf("Decline = %q, %v; want %q", code, declined, c.want)
			}
		})
	}
}
