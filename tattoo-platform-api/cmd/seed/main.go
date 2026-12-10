// Command seed creates the demo studio and a second studio, idempotently. It runs as
// app_owner (MIGRATE_DATABASE_URL). The demo studio is what sales demos and the web
// end-to-end tests sign in to; the second one proves, on screen, that studios cannot see
// each other's clients.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/caarlos0/env/v11"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/db"
	"tt-platform-api/internal/platform/rls"
)

type config struct {
	MigrateDatabaseURL string `env:"MIGRATE_DATABASE_URL,required"`
}

func main() {
	if err := run(context.Background()); err != nil {
		slog.Error("seed", "err", err)
		os.Exit(1)
	}
	slog.Info("seed applied", "demo_clients", len(demoClients))
}

// run is main without the exit, so the pool is closed on every path.
func run(ctx context.Context) error {
	cfg, err := env.ParseAs[config]()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	pool, err := db.Open(ctx, cfg.MigrateDatabaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer pool.Close()
	return Run(ctx, pool)
}

type studio struct {
	slug, name, ownerEmail string
	clients                []seedClient
}

var studios = []studio{
	{slug: "demo", name: "Estúdio Tinta Demo", ownerEmail: "demo@estudio.test", clients: demoClients},
	{slug: "outro", name: "Outro Estúdio", ownerEmail: "outro@estudio.test", clients: []seedClient{
		{Name: "Cliente de Outro Estúdio", Email: "cliente@outro.test", Phone: "+351912000201", Instagram: "@cliente.outro"},
	}},
}

// Run upserts both studios, their owners and their clients, then deletes the owners'
// magic links. It is safe to run any number of times: tenants upsert on slug, users on
// email, memberships do nothing on conflict and clients upsert on (tenant_id, email).
// Deleting the links resets the owners' five-an-hour sign-in limit, so the web
// end-to-end suite can sign in repeatedly; their sessions are kept. ownerPool must be
// the app_owner pool.
func Run(ctx context.Context, ownerPool *pgxpool.Pool) error {
	runner := rls.New(ownerPool)
	if err := seedStudios(ctx, runner); err != nil {
		return err
	}
	owners := make([]string, 0, len(studios))
	for _, s := range studios {
		owners = append(owners, s.ownerEmail)
	}
	return runner.Global(ctx, func(q *sqlc.Queries) error {
		if _, err := q.DeleteMagicLinksOfEmails(ctx, owners); err != nil {
			return fmt.Errorf("clear seeded users' magic links: %w", err)
		}
		return nil
	})
}

func seedStudios(ctx context.Context, runner *rls.Runner) error {
	for _, s := range studios {
		slug, err := tenancy.NormalizeSlug(s.slug)
		if err != nil {
			return fmt.Errorf("seed %s: %w", s.slug, err)
		}
		var tenantID uuid.UUID
		err = runner.Global(ctx, func(q *sqlc.Queries) error {
			t, err := q.UpsertTenantBySlug(ctx, sqlc.UpsertTenantBySlugParams{Slug: slug, Name: s.name, DefaultLocale: "pt-PT"})
			if err != nil {
				return err
			}
			tenantID = t.ID
			u, err := q.UpsertUserByEmail(ctx, sqlc.UpsertUserByEmailParams{Email: s.ownerEmail})
			if err != nil {
				return err
			}
			return q.EnsureMembership(ctx, sqlc.EnsureMembershipParams{UserID: u.ID, TenantID: t.ID, Role: "owner"})
		})
		if err != nil {
			return fmt.Errorf("seed studio %s: %w", slug, err)
		}
		// clients has FORCE RLS: even the owner role writes through WithTenant, as the
		// system scope because no signed-in user is doing this.
		err = runner.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
			for _, c := range s.clients {
				_, err := q.UpsertClientByEmail(ctx, sqlc.UpsertClientByEmailParams{
					TenantID: tenantID, Name: c.Name, Email: &c.Email, PhoneE164: &c.Phone, InstagramHandle: &c.Instagram,
				})
				if err != nil {
					return fmt.Errorf("client %s: %w", c.Email, err)
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("seed clients of %s: %w", slug, err)
		}
	}
	return nil
}
