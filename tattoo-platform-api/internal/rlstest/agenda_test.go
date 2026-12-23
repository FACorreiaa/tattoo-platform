package rlstest

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// TestAgendaChecks pins the CHECKs on services, artists, weekly hours and agenda settings,
// which hold for a write that is not the service's too.
func TestAgendaChecks(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	tenant := seedTenant(t, d, "studio-a")
	user, err := sqlc.New(d.Owner).CreateUser(ctx, sqlc.CreateUserParams{Email: "artist@studio-a.test"})
	if err != nil {
		t.Fatal(err)
	}
	// run executes sql as the studio; $1 is the tenant.
	run := func(sql string, args ...any) error {
		return inScopeTx(t, d.Owner, rls.System(tenant), func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql, append([]any{tenant}, args...)...)
			return err
		})
	}
	artist := `INSERT INTO agenda_artists (tenant_id, user_id, display_name) VALUES ($1, $2, $3)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET display_name = EXCLUDED.display_name`
	// The weekly hours need an artist who stays: inScopeTx rolls its writes back.
	err = rls.New(d.Runtime).WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
		_, err := q.UpsertAgendaArtist(ctx, sqlc.UpsertAgendaArtistParams{TenantID: tenant, UserID: user.ID, DisplayName: "Rui"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	const service = `INSERT INTO services (tenant_id, name, description, price_cents, duration_minutes, deposit_cents, position)
		VALUES ($1, $2, $3, $4, $5, $6, 0)`
	const hours = `INSERT INTO availability_rules (tenant_id, artist_user_id, weekday, starts_min, ends_min) VALUES ($1, $2, $3, $4, $5)`
	const settings = `INSERT INTO agenda_settings (tenant_id, min_notice_hours, horizon_days, health_retention_months) VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant_id) DO UPDATE SET min_notice_hours = EXCLUDED.min_notice_hours,
		    horizon_days = EXCLUDED.horizon_days, health_retention_months = EXCLUDED.health_retention_months`
	long := func(n int) string { return strings.Repeat("ã", n) }

	cases := []struct {
		name string
		sql  string
		args []any
		want string // the constraint that refuses the row; "" means it is accepted
	}{
		{"the smallest service", service, []any{"a", "", 0, 15, 0}, ""},
		{"the largest service", service, []any{long(80), long(500), 1_000_000, 720, 1_000_000}, ""},
		{"no name", service, []any{"", "", 0, 15, 0}, "services_name_check"},
		{"81 characters of name", service, []any{long(81), "", 0, 15, 0}, "services_name_check"},
		{"501 characters of description", service, []any{"a", long(501), 0, 15, 0}, "services_description_check"},
		// No deposit fits a negative price, and Postgres names the first CHECK by name.
		{"a negative price", service, []any{"a", "", -1, 15, 0}, "services_deposit"},
		{"a price over the most", service, []any{"a", "", 1_000_001, 15, 0}, "services_price_cents_check"},
		{"no minutes", service, []any{"a", "", 0, 0, 0}, "services_duration_minutes_check"},
		{"not a step of 15", service, []any{"a", "", 0, 20, 0}, "services_duration_minutes_check"},
		{"735 minutes", service, []any{"a", "", 0, 735, 0}, "services_duration_minutes_check"},
		{"a negative deposit", service, []any{"a", "", 0, 15, -1}, "services_deposit"},
		{"a deposit over the price", service, []any{"a", "", 100, 15, 101}, "services_deposit"},

		{"60 characters of public name", artist, []any{user.ID, long(60)}, ""},
		{"no public name", artist, []any{user.ID, ""}, "agenda_artists_display_name_check"},
		{"61 characters of public name", artist, []any{user.ID, long(61)}, "agenda_artists_display_name_check"},

		{"the whole of Monday", hours, []any{user.ID, 1, 0, 1440}, ""},
		{"the last minute of Sunday", hours, []any{user.ID, 7, 1439, 1440}, ""},
		{"weekday 0", hours, []any{user.ID, 0, 0, 60}, "availability_rules_weekday_check"},
		{"weekday 8", hours, []any{user.ID, 8, 0, 60}, "availability_rules_weekday_check"},
		{"a negative start", hours, []any{user.ID, 1, -1, 60}, "availability_rules_starts_min_check"},
		// No end that fits comes after it.
		{"a start at 1440", hours, []any{user.ID, 1, 1440, 1440}, "availability_rules_ends_after_start"},
		{"an end over 1440", hours, []any{user.ID, 1, 0, 1441}, "availability_rules_ends_min_check"},
		{"an end at the start", hours, []any{user.ID, 1, 60, 60}, "availability_rules_ends_after_start"},

		{"the least settings", settings, []any{0, 7, 1}, ""},
		{"the most settings", settings, []any{336, 90, 120}, ""},
		{"negative notice", settings, []any{-1, 60, 24}, "agenda_settings_min_notice_hours_check"},
		{"337 hours of notice", settings, []any{337, 60, 24}, "agenda_settings_min_notice_hours_check"},
		{"6 days ahead", settings, []any{24, 6, 24}, "agenda_settings_horizon_days_check"},
		{"91 days ahead", settings, []any{24, 91, 24}, "agenda_settings_horizon_days_check"},
		{"no months of health answers", settings, []any{24, 60, 0}, "agenda_settings_health_retention_months_check"},
		{"121 months of health answers", settings, []any{24, 60, 121}, "agenda_settings_health_retention_months_check"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := run(c.sql, c.args...)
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
