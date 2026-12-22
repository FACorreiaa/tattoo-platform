// Command create-studio sets up a new studio: the studio itself, its owner's account and
// the default VIP tiers, styles and style groups. An operator runs it; nothing in the API creates studios. It
// connects as app_runtime (DATABASE_URL), so it runs wherever the server does.
//
//	create-studio -slug casa-negra -name "Casa Negra" -owner owner@example.com
//
// Check the owner's address before running it: whoever reads that mailbox owns the studio,
// and this command cannot change the owner afterwards.
//
// It sends no email: the owner signs in by asking for a link with that address. A run that
// failed half way is finished by running it again with the same slug and owner. It never
// changes a studio that already exists, beyond giving it the default tiers and styles if it has none, the default style groups
// if it has no group, and the photo group (Tipo) with its values if it has groups but not that one.
// After a deploy that adds a default set (styles came with migration 00015), run it once for
// each studio that is already live to give it that set.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // time zones in any image, as in cmd/server
	"unicode/utf8"

	"github.com/caarlos0/env/v11"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/styles"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/db"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/rls"
)

const maxName = 80

var (
	errBadName     = fmt.Errorf("name must be 1 to %d characters", maxName)
	errBadOwner    = errors.New("owner must be an email address")
	errBadLocale   = fmt.Errorf("locale must be one of %s", strings.Join(i18n.Locales, ", "))
	errBadTimeZone = errors.New("time zone must be an IANA name, such as Europe/Lisbon")
	errSlugTaken   = errors.New("slug is taken by a studio this person does not own")
)

type config struct {
	DatabaseURL string `env:"DATABASE_URL,required"`
}

// studio is what the operator asks for.
type studio struct {
	Slug, Name, Owner, Locale, TimeZone string
}

// result is the studio after a run. Created is false when it already existed.
type result struct {
	ID          uuid.UUID
	Slug, Owner string
	Locale      string
	Created     bool
	// Skipped are the default tag values that were not added because the studio already
	// had a value of that name.
	Skipped []string
}

func main() {
	var in studio
	flag.StringVar(&in.Slug, "slug", "", "address of the studio's page, /{slug} (required)")
	flag.StringVar(&in.Name, "name", "", "the studio's name (required)")
	flag.StringVar(&in.Owner, "owner", "", "the owner's email address; whoever reads that mailbox owns the studio, so check it (required)")
	flag.StringVar(&in.Locale, "locale", "pt-PT", "default language: "+strings.Join(i18n.Locales, ", "))
	flag.StringVar(&in.TimeZone, "time-zone", "Europe/Lisbon", "the studio's IANA time zone")
	flag.Parse()
	if flag.NArg() > 0 {
		slog.Error("create studio", "err", "unexpected arguments; quote a name that has spaces", "arguments", flag.Args())
		os.Exit(2)
	}
	if err := run(context.Background(), in); err != nil {
		slog.Error("create studio", "err", err)
		os.Exit(1)
	}
}

// run is main without the exit, so the pool is closed on every path.
func run(ctx context.Context, in studio) error {
	cfg, err := env.ParseAs[config]()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL, 0)
	if err != nil {
		return err
	}
	defer pool.Close()
	got, err := create(ctx, rls.New(pool), in)
	if err != nil {
		return err
	}
	msg := "studio created"
	if !got.Created {
		msg = "studio already existed; only missing default tiers, styles and groups were added"
	}
	if len(got.Skipped) > 0 {
		fmt.Printf("skipped (name taken): %s\n", strings.Join(got.Skipped, ", "))
	}
	slog.Info(msg, "id", got.ID, "slug", got.Slug, "owner", got.Owner)
	slog.Info("no email was sent: tell the owner to ask for a sign-in link with that address")
	return nil
}

// create makes the studio in, its owner, its default tiers and its default styles. The studio and its owner
// are one transaction; the tiers are a second, because tenants is a global table and
// vip_tiers is not. Both steps can be repeated.
func create(ctx context.Context, r *rls.Runner, in studio) (result, error) {
	in, err := in.normalize()
	if err != nil {
		return result{}, err
	}
	out, err := ensureStudio(ctx, r, in)
	if err != nil {
		return result{}, err
	}
	if err := vip.NewService(r, time.Now).EnsureDefaultTiers(ctx, out.ID, out.Locale); err != nil {
		return result{}, fmt.Errorf("studio %s exists, but its tiers failed; run this again: %w", out.Slug, err)
	}
	svc := styles.NewService(r)
	if err := svc.EnsureDefaultStyles(ctx, out.ID, out.Locale); err != nil {
		return result{}, fmt.Errorf("studio %s exists, but its styles failed; run this again: %w", out.Slug, err)
	}
	// All three groups for a studio with none, the photo group alone for one that lacks only
	// that; a re-run changes nothing.
	if out.Skipped, err = svc.EnsureDefaultGroups(ctx, out.ID, out.Locale); err != nil {
		return result{}, fmt.Errorf("studio %s exists, but its style groups failed; run this again: %w", out.Slug, err)
	}
	return out, nil
}

// normalize returns in as it is stored, or the error of its first bad field.
func (in studio) normalize() (studio, error) {
	var err error
	if in.Slug, err = tenancy.NormalizeSlug(in.Slug); err != nil {
		return studio{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(in.Name); n == 0 || n > maxName || !utf8.ValidString(in.Name) {
		return studio{}, errBadName
	}
	owner, ok := contact.NormalizeEmail(in.Owner)
	if !ok {
		return studio{}, errBadOwner
	}
	in.Owner = owner
	if !slices.Contains(i18n.Locales, in.Locale) {
		return studio{}, errBadLocale
	}
	// LoadLocation reads "" as UTC and "Local" as this machine's zone; neither is a name.
	if in.TimeZone == "" || in.TimeZone == "Local" {
		return studio{}, errBadTimeZone
	}
	if _, err := time.LoadLocation(in.TimeZone); err != nil {
		return studio{}, errBadTimeZone
	}
	return in, nil
}

// ensureStudio creates the studio and its owner, or finds the studio when in.Owner already
// owns the slug. Any other owner of the slug is errSlugTaken, and nothing is written.
func ensureStudio(ctx context.Context, r *rls.Runner, in studio) (result, error) {
	out := result{Slug: in.Slug, Owner: in.Owner, Locale: in.Locale}
	err := r.Global(ctx, func(q *sqlc.Queries) error {
		known, err := q.TimeZoneKnown(ctx, in.TimeZone)
		if err != nil {
			return err
		}
		if !known {
			return errBadTimeZone
		}
		userID, err := q.EnsureUserByEmail(ctx, in.Owner)
		if err != nil {
			return err
		}
		out.ID, err = q.CreateStudio(ctx, sqlc.CreateStudioParams{
			Slug: in.Slug, Name: in.Name, DefaultLocale: in.Locale, TimeZone: in.TimeZone,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return findOwned(ctx, q, userID, &out)
		}
		if err != nil {
			return err
		}
		out.Created = true
		return q.EnsureMembership(ctx, sqlc.EnsureMembershipParams{UserID: userID, TenantID: out.ID, Role: "owner"})
	})
	if err != nil {
		return result{}, fmt.Errorf("create studio %s: %w", in.Slug, err)
	}
	return out, nil
}

// findOwned fills out from the existing studio at out.Slug, if userID owns it.
func findOwned(ctx context.Context, q *sqlc.Queries, userID uuid.UUID, out *result) error {
	t, err := q.GetTenantBySlug(ctx, out.Slug)
	if err != nil {
		return err
	}
	role, err := q.GetMembershipRole(ctx, sqlc.GetMembershipRoleParams{UserID: userID, TenantID: t.ID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && role != "owner") {
		return errSlugTaken
	}
	if err != nil {
		return err
	}
	out.ID, out.Locale = t.ID, t.DefaultLocale
	return nil
}
