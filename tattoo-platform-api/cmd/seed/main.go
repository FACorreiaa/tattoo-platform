// Command seed creates the demo studio, a second studio and a guest artist, idempotently. It runs as
// app_owner (MIGRATE_DATABASE_URL). The demo studio is what sales demos and the web
// end-to-end tests sign in to; the second one proves, on screen, that studios cannot see
// each other's clients.
//
// With -media-dir <dir> it also publishes one post per JPEG, PNG or WebP image in that
// folder, as the demo studio's owner (task seed -- -media-dir ~/demo-photos), into the
// store the server uses: the dev disk store under ENV=dev, R2 when it is configured.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/styles"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/db"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
)

type config struct {
	MigrateDatabaseURL string `env:"MIGRATE_DATABASE_URL,required"`
	// The store, as the server reads it; only -media-dir uses it.
	Env           string `env:"ENV"`
	PublicBaseURL string `env:"PUBLIC_BASE_URL" envDefault:"http://localhost:5173"`
	Storage       storage.Settings
}

func main() {
	if err := run(context.Background()); err != nil {
		slog.Error("seed", "err", err)
		os.Exit(1)
	}
	slog.Info("seed applied", "demo_clients", len(demoClients)+1) // and reminded
}

// run is main without the exit, so the pool is closed on every path.
func run(ctx context.Context) error {
	mediaDir := flag.String("media-dir", "", "also publish one post per JPEG, PNG or WebP image in this folder, as the demo studio's owner")
	flag.Parse()
	cfg, err := env.ParseAs[config]()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	pool, err := db.Open(ctx, cfg.MigrateDatabaseURL, 0)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer pool.Close()
	if err := Run(ctx, pool); err != nil {
		return err
	}
	if *mediaDir == "" {
		return nil
	}
	store, kind, err := storage.New(cfg.Storage, cfg.Env, cfg.PublicBaseURL)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if kind == "disabled" {
		return errors.New("-media-dir needs a store: ENV=dev for the disk store, or the four R2_* settings")
	}
	n, err := PublishMediaDir(ctx, pool, store, *mediaDir)
	if err != nil {
		return err
	}
	slog.Info("media dir published", "posts", n, "blob_store", kind)
	return nil
}

type studio struct {
	slug, name, ownerEmail string
	clients                []seedClient
}

var studios = []studio{
	{slug: "demo", name: "Estúdio Tinta Demo", ownerEmail: "demo@estudio.test", clients: demoClients},
	{slug: "outro", name: "Outro Estúdio", ownerEmail: "outro@estudio.test", clients: []seedClient{
		{Name: "Cliente de Outro Estúdio", Email: "cliente@outro.test", Phone: "+447700900201", Instagram: "tp.demo.cliente.outro"},
	}},
}

// Run upserts both studios, their owners and their clients, the guest, every studio's
// default tiers, the demo studio's VIP and campaign state (seedDemoActivity), its bio and
// links (seedDemoProfile), its intake rules, with no leads (seedDemoIntake), and its
// agenda (seedDemoAgenda), then deletes the seeded users' magic links. It is safe to run
// any number of times: tenants upsert on slug, users on email, memberships do nothing on
// conflict, clients upsert on (tenant_id, email), the one without an email (seedReminded) is
// found by phone, tiers are added only to a studio with none, and seed events are keyed on
// their note. Each run also resets the demo studio's
// activity, so the web end-to-end journeys start from the same place. Deleting the links
// resets the users' five-an-hour sign-in limit, so the suite can sign in repeatedly; their
// sessions are kept. ownerPool must be the app_owner pool.
func Run(ctx context.Context, ownerPool *pgxpool.Pool) error {
	runner := rls.New(ownerPool)
	if err := seedStudios(ctx, runner); err != nil {
		return err
	}
	if err := seedGuest(ctx, runner); err != nil {
		return err
	}
	ids, err := studioIDs(ctx, runner)
	if err != nil {
		return err
	}
	tiers := vip.NewService(runner, now)
	for slug, id := range ids {
		if err := tiers.EnsureDefaultTiers(ctx, id, demoLocale); err != nil {
			return fmt.Errorf("default tiers of %s: %w", slug, err)
		}
		if err := styles.NewService(runner).EnsureDefaultStyles(ctx, id, demoLocale); err != nil {
			return fmt.Errorf("default styles of %s: %w", slug, err)
		}
		if _, err := styles.NewService(runner).EnsureDefaultGroups(ctx, id, demoLocale); err != nil {
			return fmt.Errorf("default style groups of %s: %w", slug, err)
		}
	}
	// Before the scores are computed, so that the first run gives this client one too.
	if err := seedReminded(ctx, runner, ids["demo"]); err != nil {
		return err
	}
	if err := seedDemoActivity(ctx, runner, ids["demo"]); err != nil {
		return err
	}
	if err := seedDemoInsights(ctx, runner, ids["demo"]); err != nil {
		return err
	}
	if err := seedDemoProfile(ctx, runner); err != nil {
		return err
	}
	if err := seedDemoIntake(ctx, runner); err != nil {
		return err
	}
	if err := seedDemoAgenda(ctx, ownerPool); err != nil {
		return err
	}
	owners := make([]string, 0, len(studios)+1)
	owners = append(owners, guestEmail)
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

const (
	guestEmail      = "guest@estudio.test"
	guestName       = "@tp.demo.guest"
	guestStudioSlug = "guest-studio"
	demoTimeZone    = "Europe/Lisbon"
)

// guestStudioClients are the guest's own studio's two clients, in the fictional ranges.
var guestStudioClients = []seedClient{
	{Name: "Helena Duarte", Email: "helena.duarte@guest.test", Phone: "+447700900301", Instagram: "tp.demo.helena.duarte"},
	{Name: "Nuno Prata", Email: "nuno.prata@guest.test", Phone: "+447700900302", Instagram: "tp.demo.nuno.prata"},
}

// assignedToGuest is how many of the demo studio's clients (the first ones in
// demoClients) the guest is assigned.
const assignedToGuest = 3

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

// now is the clock the spot and event dates and the scores come from; tests move it.
var now = time.Now

// studioToday is the seed day in the demo studio's time zone, as a calendar date (midnight
// UTC), the way guest spot days are stored.
func studioToday() (time.Time, error) {
	loc, err := time.LoadLocation(demoTimeZone)
	if err != nil {
		return time.Time{}, fmt.Errorf("load %s: %w", demoTimeZone, err)
	}
	y, mo, d := now().In(loc).Date()
	return time.Date(y, mo, d, 0, 0, 0, 0, time.UTC), nil
}

// studioIDs are the seeded studios' ids, by slug.
func studioIDs(ctx context.Context, runner *rls.Runner) (map[string]uuid.UUID, error) {
	ids := map[string]uuid.UUID{}
	err := runner.Global(ctx, func(q *sqlc.Queries) error {
		for _, slug := range []string{studios[0].slug, studios[1].slug, guestStudioSlug} {
			t, err := q.GetTenantBySlug(ctx, slug)
			if err != nil {
				return fmt.Errorf("%s: %w", slug, err)
			}
			ids[slug] = t.ID
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("seeded studios: %w", err)
	}
	return ids, nil
}

// seedGuest makes guest@estudio.test a guest artist at the demo studio, with three of its
// clients assigned and two spots, and the owner of their own studio, guest-studio, with
// two clients. Everything but the spots is keyed on a natural key (user, membership,
// client email, assignment), so a re-run changes nothing.
//
// Spots are dated from the seed day in the demo studio's time zone, and each is decided
// on its own: if the guest has no confirmed spot at the demo studio covering today, one
// is inserted from today-3 to today+4 (inside the access window); if the guest has no
// invited spot starting after today, one is inserted from today+40 to today+44. Existing
// spots stay, so history accumulates but a run on any day leaves the guest an active and
// an upcoming spot, and a second run on the same day inserts nothing.
func seedGuest(ctx context.Context, runner *rls.Runner) error {
	var guestID, demoID, ownID uuid.UUID
	err := runner.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		if guestID, err = q.EnsureUserByEmail(ctx, guestEmail); err != nil {
			return err
		}
		d, err := q.GetTenantBySlug(ctx, "demo")
		if err != nil {
			return err
		}
		demoID = d.ID
		own, err := q.UpsertTenantBySlug(ctx, sqlc.UpsertTenantBySlugParams{Slug: guestStudioSlug, Name: "Estúdio Convidado", DefaultLocale: "pt-PT"})
		if err != nil {
			return err
		}
		ownID = own.ID
		if err := q.EnsureMembership(ctx, sqlc.EnsureMembershipParams{UserID: guestID, TenantID: demoID, Role: "guest"}); err != nil {
			return err
		}
		return q.EnsureMembership(ctx, sqlc.EnsureMembershipParams{UserID: guestID, TenantID: ownID, Role: "owner"})
	})
	if err != nil {
		return fmt.Errorf("seed guest: %w", err)
	}

	today, err := studioToday()
	if err != nil {
		return err
	}
	day := func(offset int) time.Time { return today.AddDate(0, 0, offset) }

	err = runner.WithTenant(ctx, rls.System(demoID), func(q *sqlc.Queries) error {
		for _, c := range demoClients[:assignedToGuest] {
			cl, err := q.UpsertClientByEmail(ctx, sqlc.UpsertClientByEmailParams{
				TenantID: demoID, Name: c.Name, Email: &c.Email, PhoneE164: &c.Phone, InstagramHandle: &c.Instagram,
			})
			if err != nil {
				return fmt.Errorf("client %s: %w", c.Email, err)
			}
			if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: demoID, ClientID: cl.ID, UserID: guestID}); err != nil {
				return fmt.Errorf("assign %s: %w", c.Email, err)
			}
		}
		spots, err := q.ListGuestSpots(ctx)
		if err != nil {
			return err
		}
		var hasActive, hasUpcoming bool
		for i := range spots {
			s := &spots[i]
			if s.UserID != guestID {
				continue
			}
			if s.Status == "confirmed" && !s.StartsOn.After(today) && !s.EndsOn.Before(today) {
				hasActive = true
			}
			if s.Status == "invited" && s.StartsOn.After(today) {
				hasUpcoming = true
			}
		}
		for _, sp := range []struct {
			skip     bool
			from, to int
			status   string
		}{{hasActive, -3, 4, "confirmed"}, {hasUpcoming, 40, 44, "invited"}} {
			if sp.skip {
				continue
			}
			if _, err := q.SeedGuestSpot(ctx, sqlc.SeedGuestSpotParams{
				TenantID: demoID, UserID: guestID, GuestName: guestName,
				StartsOn: day(sp.from), EndsOn: day(sp.to), Announce: true, Status: sp.status,
			}); err != nil {
				return fmt.Errorf("spot: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("seed guest at demo: %w", err)
	}

	return runner.WithTenant(ctx, rls.System(ownID), func(q *sqlc.Queries) error {
		for _, c := range guestStudioClients {
			if _, err := q.UpsertClientByEmail(ctx, sqlc.UpsertClientByEmailParams{
				TenantID: ownID, Name: c.Name, Email: &c.Email, PhoneE164: &c.Phone, InstagramHandle: &c.Instagram,
			}); err != nil {
				return fmt.Errorf("client %s: %w", c.Email, err)
			}
		}
		return nil
	})
}
