package rlstest

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// TestIntakeMediaChecks pins the CHECKs that tie a media's kind to who made it: a
// visitor's upload (reference, croqui) has an intake session and no user and is at most
// 10 MiB; every other media has a user and no session. Each refused row breaks one rule
// only, and the constraint is named, so nothing else can be what refused it. It runs on
// the owner pool, in a system scope, since media is FORCE row-level security.
func TestIntakeMediaChecks(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	tenant := seedTenant(t, d, "studio-a")
	var user uuid.UUID
	if err := d.Owner.QueryRow(ctx, `INSERT INTO users (email) VALUES ('uploader@example.test') RETURNING id`).Scan(&user); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	session := uuid.New()
	const maxBytes = 10 << 20

	cases := []struct {
		name      string
		kind      string
		bytes     int64
		createdBy *uuid.UUID
		session   *uuid.UUID
		want      string // the constraint that refuses the row; "" means it is accepted
	}{
		{"reference of 10 MiB", "reference", maxBytes, nil, &session, ""},
		{"croqui of 10 MiB", "croqui", maxBytes, nil, &session, ""},
		{"post of over 10 MiB", "post", maxBytes + 1, &user, nil, ""},
		{"reference with a user", "reference", 1, &user, &session, "media_intake_created_by"},
		{"reference without a session", "reference", 1, nil, nil, "media_intake_session"},
		{"post with a session", "post", 1, &user, &session, "media_intake_session"},
		{"post without a user", "post", 1, nil, nil, "media_intake_created_by"},
		{"reference over 10 MiB", "reference", maxBytes + 1, nil, &session, "media_intake_bytes"},
		{"croqui over 10 MiB", "croqui", maxBytes + 1, nil, &session, "media_intake_bytes"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := inScopeTx(t, d.Owner, rls.System(tenant), func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `
					INSERT INTO media (tenant_id, kind, content_type, bytes, created_by, intake_session_id)
					VALUES ($1, $2, 'image/png', $3, $4, $5)`, tenant, c.kind, c.bytes, c.createdBy, c.session)
				return err
			})
			if c.want == "" {
				if err != nil {
					t.Fatalf("err = %v, want the row accepted", err)
				}
				return
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != c.want {
				t.Fatalf("err = %v, want a check violation of %s", err, c.want)
			}
		})
	}
}

// TestIntakeRulesChecks pins the CHECKs on a studio's budget amounts and privacy text, which
// hold for a write that is not the service's too.
func TestIntakeRulesChecks(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	tenant := seedTenant(t, d, "studio-a")
	const options, text = "intake_rules_budget_options", "intake_rules_privacy_text_check"

	cases := []struct {
		name    string
		minimum int
		options string // as an array literal
		text    *string
		want    string // the constraint that refuses the row; "" means it is accepted
	}{
		{"neither", 6000, "{}", nil, ""},
		{"two amounts from the minimum", 6000, "{6000,6001}", nil, ""},
		{"four amounts, up to the most", 0, "{1,2,3,10000000}", nil, ""},
		{"one amount", 0, "{8000}", nil, options},
		{"five amounts", 0, "{1,2,3,4,5}", nil, options},
		{"the first two not ascending", 0, "{2,1}", nil, options},
		{"the third as the second", 0, "{1,2,2}", nil, options},
		{"the fourth under the third", 0, "{1,2,4,3}", nil, options},
		{"zero", 0, "{0,1}", nil, options},
		{"under the minimum", 6000, "{5999,8000}", nil, options},
		{"over the most", 0, "{1,10000001}", nil, options},
		{"no amount among them", 0, "{1,NULL,3}", nil, options},
		{"5000 characters", 0, "{}", ptr(strings.Repeat("ã", 5000)), ""},
		{"5001 characters", 0, "{}", ptr(strings.Repeat("ã", 5001)), text},
		{"an empty text", 0, "{}", ptr(""), text},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := inScopeTx(t, d.Owner, rls.System(tenant), func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `
					INSERT INTO intake_rules (tenant_id, min_session_cents, budget_options_cents, privacy_text)
					VALUES ($1, $2, $3::text::int[], $4)
					ON CONFLICT (tenant_id) DO UPDATE SET min_session_cents = EXCLUDED.min_session_cents,
					    budget_options_cents = EXCLUDED.budget_options_cents, privacy_text = EXCLUDED.privacy_text`,
					tenant, c.minimum, c.options, c.text)
				return err
			})
			if c.want == "" {
				if err != nil {
					t.Fatalf("err = %v, want the row accepted", err)
				}
				return
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != c.want {
				t.Fatalf("err = %v, want a check violation of %s", err, c.want)
			}
		})
	}
}

// TestSweepableIntakeMedia: a visitor's media goes only once it is in no lead and over 8
// days old, whatever its state; in a lead it never goes. The rules for a studio's own
// media (a pending upload goes after a day, a ready unused one after 7) do not apply.
func TestSweepableIntakeMedia(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	tenant := seedTenant(t, d, "studio-a")
	const day = 24 * time.Hour

	states := []string{"pending", "failed", "ready"}
	young := map[string]uuid.UUID{}
	err := r.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
		for _, state := range states {
			m, err := q.CreateIntakeMedia(ctx, sqlc.CreateIntakeMediaParams{
				TenantID: tenant, Kind: "reference", ContentType: "image/jpeg", Bytes: 1, IntakeSessionID: uuid.New(),
			})
			if err != nil {
				return err
			}
			young[state] = m.ID
		}
		return nil
	})
	if err != nil {
		t.Fatalf("create orphan media: %v", err)
	}
	for state, id := range young {
		err := inScopeTx(t, d.Runtime, rls.System(tenant), func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `
				UPDATE media SET state = $2::text,
				    failure_reason = CASE WHEN $2::text = 'failed' THEN 'unsupported' END,
				    width = 1, height = 1, widths = '{400}', variant_widths = '{1}', variant_heights = '{1}',
				    variant_format = 'jpg'
				WHERE id = $1`, id, state)
			return err
		})
		if err != nil {
			t.Fatalf("set %s: %v", state, err)
		}
	}
	// A reference that is in a lead.
	var inLead uuid.UUID
	err = r.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
		intake, err := fixtureIntake(ctx, q, tenant, uuid.Nil)
		if err != nil {
			return err
		}
		m, err := q.CreateIntakeMedia(ctx, sqlc.CreateIntakeMediaParams{
			TenantID: tenant, Kind: "reference", ContentType: "image/jpeg", Bytes: 1, IntakeSessionID: uuid.New(),
		})
		if err != nil {
			return err
		}
		inLead = m.ID
		return q.AddIntakeAsset(ctx, sqlc.AddIntakeAssetParams{TenantID: tenant, IntakeID: intake, MediaID: m.ID, Kind: "reference"})
	})
	if err != nil {
		t.Fatalf("create lead: %v", err)
	}

	sweepable := func(age time.Duration) []uuid.UUID {
		var ids []uuid.UUID
		err := r.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
			rows, err := q.ListSweepableMedia(ctx, time.Now().Add(age))
			for _, row := range rows {
				ids = append(ids, row.ID)
			}
			return err
		})
		if err != nil {
			t.Fatalf("list sweepable: %v", err)
		}
		return ids
	}
	if ids := sweepable(8*day - time.Hour); len(ids) != 0 {
		t.Errorf("before 8 days the sweep offers %v, want nothing", ids)
	}
	ids := sweepable(8*day + time.Hour)
	for state, id := range young {
		if !slices.Contains(ids, id) {
			t.Errorf("after 8 days the sweep does not offer the %s media in no lead", state)
		}
	}
	if slices.Contains(ids, inLead) {
		t.Error("the sweep offers a media that is in a lead")
	}
}

// TestIntakeNilSlices: a nil Go slice is sent as NULL, and the array columns are NOT NULL,
// so the queries that write them take nil as empty.
func TestIntakeNilSlices(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	tenant := seedTenant(t, d, "studio-a")

	err := r.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
		rules, err := q.UpsertIntakeRules(ctx, sqlc.UpsertIntakeRulesParams{TenantID: tenant})
		if err != nil {
			return fmt.Errorf("rules: %w", err)
		}
		if len(rules.ExcludedStyleIds) != 0 || len(rules.ExcludedZones) != 0 || len(rules.BudgetOptionsCents) != 0 {
			t.Errorf("rules = %+v, want empty lists", rules)
		}
		lead, err := q.CreateIntake(ctx, sqlc.CreateIntakeParams{
			TenantID: tenant, Name: ptr("Nil"), InstagramHandle: ptr("nil"), Locale: "pt-PT",
			Idea: "Nil", View: "front", Zone: "forearm", Side: "left",
			WidthCm: pgtype.Numeric{Int: big.NewInt(100), Exp: -1, Valid: true}, Mode: "form",
		})
		if err != nil {
			return fmt.Errorf("lead: %w", err)
		}
		if len(lead.PreferredDays) != 0 {
			t.Errorf("preferred days = %v, want none", lead.PreferredDays)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
