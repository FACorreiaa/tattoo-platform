package main

import (
	"context"
	"fmt"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/platform/rls"
)

// demoIntakeRules are the demo studio's hard no's: no fingers, and nothing under 60 €.
var demoIntakeRules = intake.Rules{
	ExcludedZones:   []string{"fingers"},
	AcceptsCoverUps: true,
	MinSessionCents: 60_00,
}

// seedDemoIntake deletes the demo studio's leads and open intake sessions and puts its
// rules back, so the web end-to-end journeys start from an empty inbox. The rules go
// through the service the API uses; the leads need the owner pool, because app_runtime
// cannot delete them.
func seedDemoIntake(ctx context.Context, runner *rls.Runner) error {
	owner, err := demoOwner(ctx, runner)
	if err != nil {
		return err
	}
	err = runner.WithTenant(ctx, rls.System(owner.TenantID), func(q *sqlc.Queries) error {
		if _, err := q.DeleteIntakesOfTenant(ctx, owner.TenantID); err != nil {
			return err
		}
		_, err := q.DeleteIntakeSessionsOfTenant(ctx, owner.TenantID)
		return err
	})
	if err != nil {
		return fmt.Errorf("reset the demo intakes: %w", err)
	}
	// Only the rules are touched: no uploads, visitors or mail to wire in.
	service := intake.NewService(runner, nil, nil, nil, intake.Config{}, now)
	if _, err := service.UpdateRules(ctx, owner, demoIntakeRules); err != nil {
		return fmt.Errorf("demo intake rules: %w", err)
	}
	return nil
}
