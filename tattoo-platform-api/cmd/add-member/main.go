// Command add-member gives someone a sign-in at a studio that already exists: another owner,
// a resident artist or an assistant. An operator runs it; the console has no screen for it.
// Guest artists are not added here: the console invites them for a guest spot, whose dates
// decide when they have access. It connects as app_runtime (DATABASE_URL), so it runs
// wherever the server does.
//
//	add-member -slug casa-negra -email artist@example.com -role artist
//
// Check the address before running it: whoever reads that mailbox can sign in and see the
// studio's clients. An owner also changes the studio's settings and gets its new requests by
// mail.
//
// It sends no email: they sign in by asking for a link with that address. It never changes the
// role of someone who is already a member, and running it again changes nothing.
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

	"github.com/caarlos0/env/v11"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/db"
	"tt-platform-api/internal/platform/rls"
)

// staffRoles are the roles this command gives.
var staffRoles = []string{"owner", "artist", "assistant"}

var (
	errBadEmail  = errors.New("email must be an email address")
	errBadRole   = fmt.Errorf("role must be one of %s", strings.Join(staffRoles, ", "))
	errNoStudio  = errors.New("no studio has this slug")
	errOtherRole = errors.New("this person is already a member with another role, which this command does not change")
)

type config struct {
	DatabaseURL string `env:"DATABASE_URL,required"`
}

// member is what the operator asks for.
type member struct {
	Slug, Email, Role string
}

// result is the member after a run. Added is false when they already had the role.
type result struct {
	member
	Added bool
}

func main() {
	var in member
	flag.StringVar(&in.Slug, "slug", "", "the studio's address, /{slug} (required)")
	flag.StringVar(&in.Email, "email", "", "the person's email address; whoever reads that mailbox can sign in, so check it (required)")
	flag.StringVar(&in.Role, "role", "", "one of "+strings.Join(staffRoles, ", ")+" (required)")
	flag.Parse()
	if flag.NArg() > 0 {
		slog.Error("add member", "err", "unexpected arguments", "arguments", flag.Args())
		os.Exit(2)
	}
	if err := run(context.Background(), in); err != nil {
		slog.Error("add member", "err", err)
		os.Exit(1)
	}
}

// run is main without the exit, so the pool is closed on every path.
func run(ctx context.Context, in member) error {
	cfg, err := env.ParseAs[config]()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL, 0)
	if err != nil {
		return err
	}
	defer pool.Close()
	got, err := add(ctx, rls.New(pool), in)
	if err != nil {
		return err
	}
	msg := "member added"
	if !got.Added {
		msg = "already a member with this role; nothing changed"
	}
	slog.Info(msg, "slug", got.Slug, "email", got.Email, "role", got.Role)
	slog.Info("no email was sent: tell them to ask for a sign-in link with that address")
	return nil
}

// add gives in.Email the role at the studio, creating their account if they have none, in one
// transaction. A member with another role is errOtherRole, and nothing is written.
func add(ctx context.Context, r *rls.Runner, in member) (result, error) {
	email, ok := contact.NormalizeEmail(in.Email)
	if !ok {
		return result{}, errBadEmail
	}
	if !slices.Contains(staffRoles, in.Role) {
		return result{}, errBadRole
	}
	out := result{member: member{Email: email, Role: in.Role}}
	err := r.Global(ctx, func(q *sqlc.Queries) error {
		studio, err := q.GetTenantBySlug(ctx, strings.TrimSpace(in.Slug))
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoStudio
		}
		if err != nil {
			return err
		}
		out.Slug = studio.Slug
		userID, err := q.EnsureUserByEmail(ctx, email)
		if err != nil {
			return err
		}
		key := sqlc.GetMembershipRoleParams{UserID: userID, TenantID: studio.ID}
		_, err = q.GetMembershipRole(ctx, key)
		out.Added = errors.Is(err, pgx.ErrNoRows)
		if err != nil && !out.Added {
			return err
		}
		// Does nothing for a member. Read back, so a role given meanwhile is noticed too.
		if err := q.EnsureMembership(ctx, sqlc.EnsureMembershipParams{UserID: userID, TenantID: studio.ID, Role: in.Role}); err != nil {
			return err
		}
		role, err := q.GetMembershipRole(ctx, key)
		if err != nil {
			return err
		}
		if role != in.Role {
			return errOtherRole
		}
		return nil
	})
	if err != nil {
		return result{}, fmt.Errorf("add member to %s: %w", in.Slug, err)
	}
	return out, nil
}
