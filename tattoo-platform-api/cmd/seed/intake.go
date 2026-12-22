package main

import (
	"context"
	"fmt"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/platform/rls"
)

// demoPrivacyText says it is a sample: a real studio writes its own.
const demoPrivacyText = `Texto de exemplo de um estúdio de demonstração. Um estúdio real escreve aqui o seu.

Usamos os dados deste pedido só para te responder e combinar a tatuagem.

Queres que os apaguemos? Basta dizeres.`

// demoIntakeRules are the demo studio's hard no's (no fingers, and nothing under 60 €), its
// own budgets to choose from and its privacy text.
var demoIntakeRules = intake.Rules{
	ExcludedZones:   []string{"fingers"},
	AcceptsCoverUps: true,
	MinSessionCents: 60_00,

	BudgetOptionsCents: []int32{80_00, 150_00, 300_00, 600_00},
	PrivacyText:        new(demoPrivacyText),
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
