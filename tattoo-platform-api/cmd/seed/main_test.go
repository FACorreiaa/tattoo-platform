package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

func count(t *testing.T, d testdb.DB, sql string) int {
	t.Helper()
	var n int
	if err := d.Owner.QueryRow(context.Background(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// clientsOf counts a studio's clients. clients is FORCE RLS, so even the owner role
// needs the tenant setting, and the guest policy needs a staff role; both are set
// transaction-locally.
func clientsOf(t *testing.T, d testdb.DB, slug string) (n int, names []string) {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', (SELECT id::text FROM tenants WHERE slug = $1), true),
		set_config('app.role', 'system', true)`, slug); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, `SELECT name FROM clients ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	return len(names), names
}

func TestSeedIsIdempotent(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	for range 2 {
		if err := Run(ctx, d.Owner); err != nil {
			t.Fatal(err)
		}
	}

	if n, _ := clientsOf(t, d, "demo"); n != 25 {
		t.Errorf("demo has %d clients, want 25", n)
	}
	if n := count(t, d, `SELECT count(*) FROM memberships m JOIN users u ON u.id = m.user_id JOIN tenants t ON t.id = m.tenant_id
		WHERE u.email = 'demo@estudio.test' AND t.slug = 'demo' AND m.role = 'owner'`); n != 1 {
		t.Errorf("demo owner memberships = %d, want 1", n)
	}
	if n := count(t, d, `SELECT count(*) FROM memberships`); n != 4 {
		t.Errorf("memberships = %d, want 4 (two owners, the guest at demo, the guest as owner of guest-studio)", n)
	}
	n, names := clientsOf(t, d, "outro")
	if n != 1 || names[0] != "Cliente de Outro Estúdio" {
		t.Errorf("outro clients = %v, want [Cliente de Outro Estúdio]", names)
	}
	var demoName, locale string
	if err := d.Owner.QueryRow(ctx, `SELECT name, default_locale FROM tenants WHERE slug = 'demo'`).Scan(&demoName, &locale); err != nil {
		t.Fatal(err)
	}
	if demoName != "Estúdio Tinta Demo" || locale != "pt-PT" {
		t.Errorf("demo tenant = %q %q", demoName, locale)
	}
	if n := count(t, d, `SELECT count(*) FROM tenants WHERE slug = 'outro' AND name = 'Outro Estúdio'`); n != 1 {
		t.Errorf("outro tenant missing or misnamed")
	}
	if n := count(t, d, `SELECT count(*) FROM users WHERE email IN ('demo@estudio.test','outro@estudio.test') AND locale IS NULL`); n != 2 {
		t.Errorf("seed owners = %d, want 2 with null locale", n)
	}
}

// The web end-to-end suite signs in as the seeded owners several times a run, and each
// request counts towards the five-links-an-hour limit. Reseeding clears their links so
// every run starts under it; other users' links are left alone.
func TestSeedClearsSeededUsersMagicLinks(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, `INSERT INTO users (email) VALUES ('other@example.test')`); err != nil {
		t.Fatal(err)
	}
	for i, email := range []string{"demo@estudio.test", "demo@estudio.test", "outro@estudio.test", "other@example.test"} {
		if _, err := d.Owner.Exec(ctx, `INSERT INTO magic_links (token_hash, user_id, expires_at)
			SELECT sha256(convert_to($1, 'UTF8')), id, now() + interval '15 minutes' FROM users WHERE email = $2`,
			fmt.Sprintf("token-%d", i), email); err != nil {
			t.Fatal(err)
		}
	}

	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}

	if n := count(t, d, `SELECT count(*) FROM magic_links ml JOIN users u ON u.id = ml.user_id
		WHERE u.email IN ('demo@estudio.test', 'outro@estudio.test')`); n != 0 {
		t.Errorf("seeded users have %d magic links after Run, want 0", n)
	}
	if n := count(t, d, `SELECT count(*) FROM magic_links ml JOIN users u ON u.id = ml.user_id
		WHERE u.email = 'other@example.test'`); n != 1 {
		t.Errorf("other user has %d magic links after Run, want 1", n)
	}
}

func TestSeedDemoClientsAreWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range demoClients {
		if seen[c.Email] {
			t.Errorf("duplicate email %s", c.Email)
		}
		seen[c.Email] = true
	}
	if len(demoClients) != 24 {
		t.Fatalf("%d demo clients, want 24", len(demoClients))
	}
}

// tenantCount counts a tenant table's rows in one studio, as the system role.
func tenantCount(t *testing.T, d testdb.DB, slug, table string) int {
	t.Helper()
	return tenantCountWhere(t, d, slug, table, "true")
}

func tenantCountWhere(t *testing.T, d testdb.DB, slug, table, where string) int {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var n int
	err = tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)) s,
		LATERAL (SELECT 1 FROM `+table+` WHERE `+where+`) r`, tenantID(t, d, slug).String()).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// tenantID is the id of a seeded studio.
func tenantID(t *testing.T, d testdb.DB, slug string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := d.Owner.QueryRow(context.Background(), `SELECT id FROM tenants WHERE slug = $1`, slug).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// snapshot is every seeded row count the second run must leave alone.
func snapshot(t *testing.T, d testdb.DB) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, s := range []string{"demo", "outro", "guest-studio"} {
		out["clients:"+s], _ = clientsOf(t, d, s)
	}
	for table, sql := range map[string]string{
		"tenants":     `SELECT count(*) FROM tenants`,
		"users":       `SELECT count(*) FROM users`,
		"memberships": `SELECT count(*) FROM memberships`,
	} {
		out[table] = count(t, d, sql)
	}
	// The rest are tenant tables: counted per studio, as system.
	for _, table := range []string{
		"guest_spots", "client_artists", "vip_tiers", "client_events", "client_scores",
		"consents", "campaigns", "campaign_messages", "intake_rules", "intakes", "intake_sessions",
		"services", "agenda_artists", "availability_rules", "appointments", "busy_blocks", "agenda_settings",
		"studio_policies", "appointment_links", "appointment_reminders", "calendar_connections",
		"social_connections", "crossposts",
	} {
		for _, s := range []string{"demo", "outro", "guest-studio"} {
			out[table+":"+s] = tenantCount(t, d, s, table)
		}
	}
	return out
}

func TestSeedIsFictionalAndIdempotent(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	first := snapshot(t, d)
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	second := snapshot(t, d)
	for k, v := range first {
		if second[k] != v {
			t.Errorf("%s changed on the second run: %d -> %d", k, v, second[k])
		}
	}
	if first["clients:guest-studio"] != 2 || first["guest_spots:demo"] != 2 || first["client_artists:demo"] != 3 {
		t.Errorf("snapshot = %v, want 2 guest-studio clients, 2 spots, 3 assignments", first)
	}

	phone := regexp.MustCompile(`^\+447700900\d{3}$`)
	ctxTx := context.Background()
	for _, slug := range []string{"demo", "outro", "guest-studio"} {
		err := rls.New(d.Owner).WithTenant(ctxTx, rls.System(tenantID(t, d, slug)), func(q *sqlc.Queries) error {
			cs, err := q.ListClients(ctxTx)
			if err != nil {
				return err
			}
			for _, c := range cs {
				if c.PhoneE164 == nil || !phone.MatchString(*c.PhoneE164) {
					t.Errorf("%s: %s phone = %q, want +447700900xxx", slug, c.Name, deref(c.PhoneE164))
				}
				if c.InstagramHandle == nil || !strings.HasPrefix(*c.InstagramHandle, "tp.demo.") {
					t.Errorf("%s: %s handle = %q, want tp.demo. prefix", slug, c.Name, deref(c.InstagramHandle))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	var guestID uuid.UUID
	if err := d.Owner.QueryRow(ctx, `SELECT id FROM users WHERE email = 'guest@estudio.test'`).Scan(&guestID); err != nil {
		t.Fatal(err)
	}
	var active bool
	err := rls.New(d.Owner).WithTenant(ctx, rls.Scope{TenantID: tenantID(t, d, "demo"), UserID: guestID, Role: rls.RoleGuestInactive}, func(q *sqlc.Queries) error {
		var err error
		active, err = q.GuestAccessActive(ctx, time.Now())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Error("GuestAccessActive for the guest at the demo studio = false, want true")
	}
	if n := count(t, d, `SELECT count(*) FROM memberships m JOIN tenants t ON t.id = m.tenant_id
		WHERE m.user_id = '`+guestID.String()+`' AND ((t.slug = 'demo' AND m.role = 'guest') OR (t.slug = 'guest-studio' AND m.role = 'owner'))`); n != 2 {
		t.Errorf("guest memberships = %d, want guest at demo and owner of guest-studio", n)
	}
}

// The demo guest keeps an active and an upcoming spot however late the seed runs again:
// ten days on, the first spot has ended and a new confirmed one is added, the invited one
// is still upcoming and stays, and a same-day re-run adds nothing.
func TestSeedKeepsGuestSpotCurrent(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	real := now
	t.Cleanup(func() { now = real })
	day0 := time.Now()
	spots := func(status string) int {
		return tenantCountWhere(t, d, "demo", "guest_spots", "status = '"+status+"'")
	}

	now = func() time.Time { return day0 }
	for range 2 {
		if err := Run(ctx, d.Owner); err != nil {
			t.Fatal(err)
		}
	}
	if spots("confirmed") != 1 || spots("invited") != 1 {
		t.Fatalf("after day D: confirmed %d, invited %d, want 1 and 1", spots("confirmed"), spots("invited"))
	}

	later := day0.AddDate(0, 0, 10)
	now = func() time.Time { return later }
	for range 2 {
		if err := Run(ctx, d.Owner); err != nil {
			t.Fatal(err)
		}
	}
	if spots("confirmed") != 2 || spots("invited") != 1 {
		t.Errorf("after D+10: confirmed %d, invited %d, want 2 and 1", spots("confirmed"), spots("invited"))
	}
	var guestID uuid.UUID
	if err := d.Owner.QueryRow(ctx, `SELECT id FROM users WHERE email = 'guest@estudio.test'`).Scan(&guestID); err != nil {
		t.Fatal(err)
	}
	var active bool
	err := rls.New(d.Owner).WithTenant(ctx, rls.Scope{TenantID: tenantID(t, d, "demo"), UserID: guestID, Role: rls.RoleGuestInactive}, func(q *sqlc.Queries) error {
		var err error
		active, err = q.GuestAccessActive(ctx, later)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Error("GuestAccessActive at D+10 = false, want true")
	}
	// The guest-spot draft follows the spot that covers the new day. (Re-dating the events
	// is TestSeedRedatesEvents: ten days is still inside the full recency band.)
	if n := demoCount(t, d, `SELECT count(*) FROM campaigns c JOIN guest_spots g ON g.tenant_id = c.tenant_id AND g.id = c.guest_spot_id
		WHERE c.status = 'draft' AND g.starts_on > '`+day0.Format(time.DateOnly)+`'`); n != 1 {
		t.Errorf("guest-spot drafts on the D+10 spot = %d, want 1", n)
	}
}

// demoSpread is how many demo clients hold each tier, by name, and how many hold none, as
// GET /vip/distribution counts them.
func demoSpread(t *testing.T, d testdb.DB) (tiers map[string]int, untiered int) {
	t.Helper()
	ctx := context.Background()
	tiers = map[string]int{}
	err := rls.New(d.Owner).WithTenant(ctx, rls.System(tenantID(t, d, "demo")), func(q *sqlc.Queries) error {
		rows, err := q.VipTierCounts(ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			tiers[r.Name] = int(r.Clients)
		}
		n, err := q.CountUntieredClients(ctx)
		untiered = int(n)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return tiers, untiered
}

// demoCount runs a count query in the demo studio, as the system role. The settings are
// made first, in their own statement: a join may scan its tables before a set_config in
// the same statement has run, and row security would then hide every row.
func demoCount(t *testing.T, d testdb.DB, query string) int {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`,
		tenantID(t, d, "demo").String()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(ctx, query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// currentConsents counts the demo clients whose current consent for channel is granted,
// and those of them holding one of the tiers named.
func currentConsents(t *testing.T, d testdb.DB, channel string, tierNames ...string) (granted, tiered int) {
	t.Helper()
	query := `SELECT count(*) FROM (SELECT DISTINCT ON (client_id, channel) * FROM consents
		ORDER BY client_id, channel, created_at DESC, id DESC) c
		LEFT JOIN client_scores cs ON cs.tenant_id = c.tenant_id AND cs.client_id = c.client_id
		LEFT JOIN vip_tiers vt ON vt.tenant_id = cs.tenant_id AND vt.id = cs.tier_id
		WHERE c.channel = '` + channel + `' AND c.status = 'granted'`
	granted = demoCount(t, d, query)
	if len(tierNames) > 0 {
		tiered = demoCount(t, d, query+" AND vt.name IN ('"+strings.Join(tierNames, "','")+"')")
	}
	return granted, tiered
}

var wantSpread = map[string]int{"Bronze": 4, "Silver": 3, "Gold": 2, "Black": 1}

// The demo studio opens on a believable VIP picture: the default tiers, a spread of
// Black 1, Gold 2, Silver 3, Bronze 4 and 15 untiered from events dated relative to the
// seed, email consent for all but one Silver client (so a Gold and Black email reaches 3),
// WhatsApp consent for four tiered clients, one sent email campaign and one guest-spot
// draft. A second run adds no events and leaves the spread alone.
func TestSeedTierSpread(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	tiers, untiered := demoSpread(t, d)
	if !maps.Equal(tiers, wantSpread) || untiered != 15 {
		t.Fatalf("spread = %v, untiered %d; want %v, untiered 15", tiers, untiered, wantSpread)
	}
	if n := tenantCount(t, d, "demo", "vip_tiers"); n != 4 {
		t.Errorf("demo has %d tiers, want the 4 defaults", n)
	}
	if n := demoCount(t, d, `SELECT count(*) FROM client_scores s JOIN clients c ON c.tenant_id = s.tenant_id AND c.id = s.client_id
		WHERE c.name = 'Tiago Carvalho' AND s.tier_id IS NOT NULL`); n != 0 {
		t.Error("Tiago Carvalho has a tier; vip.spec.ts needs him untiered")
	}
	if n := tenantCountWhere(t, d, "demo", "client_events", "note IS NULL OR note NOT LIKE 'seed:%' OR created_by IS NOT NULL"); n != 0 {
		t.Errorf("%d seed events without a seed:<n> note", n)
	}

	if email, goldBlack := currentConsents(t, d, "email", "Gold", "Black"); email != 23 || goldBlack != 3 {
		t.Errorf("email consent: %d clients, %d Gold or Black; want 23 and 3", email, goldBlack)
	}
	if _, silver := currentConsents(t, d, "email", "Silver"); silver != 2 {
		t.Errorf("%d Silver clients with email consent, want 2 (one Silver client has none)", silver)
	}
	if wa, tiered := currentConsents(t, d, "whatsapp", "Bronze", "Silver", "Gold", "Black"); wa != 4 || tiered != 4 {
		t.Errorf("WhatsApp consent: %d clients, %d tiered; want 4 and 4", wa, tiered)
	}

	if n := tenantCountWhere(t, d, "demo", "campaigns", "status = 'sent' AND channel = 'email'"); n != 1 {
		t.Errorf("%d sent email campaigns, want 1", n)
	}
	if n := tenantCountWhere(t, d, "demo", "campaign_messages", "status = 'sent'"); n != 3 {
		t.Errorf("the sent campaign has %d sent messages, want 3 (Gold and Black with email consent)", n)
	}
	if n := demoCount(t, d, `SELECT count(*) FROM campaigns c JOIN guest_spots g ON g.tenant_id = c.tenant_id AND g.id = c.guest_spot_id
		WHERE c.status = 'draft' AND c.kind = 'guest_spot' AND g.status = 'confirmed' AND g.announce`); n != 1 {
		t.Errorf("%d guest-spot drafts on a confirmed, announced spot, want 1", n)
	}

	events := tenantCount(t, d, "demo", "client_events")
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	if n := tenantCount(t, d, "demo", "client_events"); n != events {
		t.Errorf("events %d -> %d on the second run, want unchanged", events, n)
	}
	if tiers, untiered := demoSpread(t, d); !maps.Equal(tiers, wantSpread) || untiered != 15 {
		t.Errorf("second run: spread = %v, untiered %d", tiers, untiered)
	}
}

// Each run puts the demo studio's VIP and campaign state back where the seed left it, so
// the end-to-end journeys start from the same place: events the seed did not write go
// (voids included, which also resets Tiago Carvalho), campaigns it did not create go with
// their messages, and a seeded consent withdrawn since is granted again.
func TestSeedResetsDemoActivity(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	first := snapshot(t, d)
	demo := tenantID(t, d, "demo")
	var owner uuid.UUID
	if err := d.Owner.QueryRow(ctx, `SELECT id FROM users WHERE email = 'demo@estudio.test'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	err := rls.New(d.Owner).WithTenant(ctx, rls.System(demo), func(q *sqlc.Queries) error {
		cs, err := q.ListClients(ctx)
		if err != nil {
			return err
		}
		ids := map[string]uuid.UUID{}
		for _, c := range cs {
			ids[c.Name] = c.ID
		}
		authored, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{
			TenantID: demo, ClientID: ids["Tiago Carvalho"], Kind: "session", ValueCents: 400_00,
			OccurredAt: time.Now(), CreatedBy: &owner,
		})
		if err != nil {
			return err
		}
		// A void and the authored event it names go in the same delete.
		if _, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{
			TenantID: demo, ClientID: ids["Tiago Carvalho"], Kind: "void", OccurredAt: time.Now(),
			VoidsEventID: &authored.ID, CreatedBy: &owner,
		}); err != nil {
			return err
		}
		rows, err := q.ListClientEvents(ctx, ids["Marta Costa"])
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return fmt.Errorf("Marta Costa has no seed events")
		}
		seeded := rows[0].ID
		if _, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{
			TenantID: demo, ClientID: ids["Marta Costa"], Kind: "void", OccurredAt: time.Now(),
			VoidsEventID: &seeded, CreatedBy: &owner,
		}); err != nil {
			return err
		}
		if _, err := q.InsertConsent(ctx, sqlc.InsertConsentParams{
			TenantID: demo, ClientID: ids["Inês Rodrigues"], Channel: "email", Status: "withdrawn",
			Proof: "unsubscribe_link", WordingVersion: "consent-v1",
		}); err != nil {
			return err
		}
		subject := "Teste"
		_, err = q.InsertCampaign(ctx, sqlc.InsertCampaignParams{
			TenantID: demo, Kind: "promo", Channel: "email", Name: "Campanha de um teste",
			Audience: []byte(`{"tierIds":[],"includeUntiered":true}`), Subject: &subject, Body: "Olá {name}", CreatedBy: &owner,
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// The reset is the demo studio's alone: another studio's events and campaigns stay.
	outro := tenantID(t, d, "outro")
	err = rls.New(d.Owner).WithTenant(ctx, rls.System(outro), func(q *sqlc.Queries) error {
		cs, err := q.ListClients(ctx)
		if err != nil {
			return err
		}
		if _, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{
			TenantID: outro, ClientID: cs[0].ID, Kind: "session", ValueCents: 100_00, OccurredAt: time.Now(),
		}); err != nil {
			return err
		}
		subject := "Outro"
		_, err = q.InsertCampaign(ctx, sqlc.InsertCampaignParams{
			TenantID: outro, Kind: "promo", Channel: "email", Name: "Campanha do outro estúdio",
			Audience: []byte(`{"tierIds":[],"includeUntiered":true}`), Subject: &subject, Body: "Olá {name}",
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	if n := tenantCount(t, d, "outro", "client_events"); n != 1 {
		t.Errorf("outro has %d events after the demo reset, want its 1", n)
	}
	if n := tenantCount(t, d, "outro", "campaigns"); n != 1 {
		t.Errorf("outro has %d campaigns after the demo reset, want its 1", n)
	}
	second := snapshot(t, d)
	for k, v := range first {
		if k == "client_events:outro" || k == "campaigns:outro" {
			continue // the rows added to outro above, checked on their own
		}
		// The withdrawal and the grant that undoes it stay: consents are append-only history.
		if k == "consents:demo" {
			if second[k] != v+2 {
				t.Errorf("consents:demo %d -> %d, want +2 (the withdrawal and the new grant)", v, second[k])
			}
			continue
		}
		if second[k] != v {
			t.Errorf("%s changed: %d -> %d", k, v, second[k])
		}
	}
	if tiers, untiered := demoSpread(t, d); !maps.Equal(tiers, wantSpread) || untiered != 15 {
		t.Errorf("after the reset: spread = %v, untiered %d", tiers, untiered)
	}
	if email, goldBlack := currentConsents(t, d, "email", "Gold", "Black"); email != 23 || goldBlack != 3 {
		t.Errorf("after the reset: email consent %d, Gold or Black %d; want 23 and 3", email, goldBlack)
	}
	if n := tenantCountWhere(t, d, "demo", "campaigns", "name = 'Campanha de um teste'"); n != 0 {
		t.Error("the test's campaign survived the reseed")
	}
}

// addIntake stores a lead with an image, an open session and rules nobody seeded, as a
// visitor and a studio owner would leave them.
func addIntake(t *testing.T, d testdb.DB, tenant uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	name, phone, source := "Visitante", "+447700900399", "instagram"
	err := rls.New(d.Owner).WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
		hash := sha256.Sum256([]byte(tenant.String()))
		if _, err := q.CreateIntakeSession(ctx, sqlc.CreateIntakeSessionParams{
			TenantID: tenant, TokenHash: hash[:], ExpiresAt: time.Now().Add(time.Hour),
		}); err != nil {
			return err
		}
		if _, err := q.CreateIntake(ctx, sqlc.CreateIntakeParams{
			TenantID: tenant, Name: &name, PhoneE164: &phone, Locale: "pt-PT", Source: &source, Idea: "Uma rosa",
			View: "front", Zone: "forearm", Side: "left", WidthCm: pgtype.Numeric{Int: big.NewInt(10), Valid: true}, Mode: "form",
		}); err != nil {
			return err
		}
		_, err := q.UpsertIntakeRules(ctx, sqlc.UpsertIntakeRulesParams{
			TenantID: tenant, ExcludedZones: []string{"hand"}, AcceptsCoverUps: false, MinSessionCents: 1_00,
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func intakeRules(t *testing.T, d testdb.DB, tenant uuid.UUID) intake.Rules {
	t.Helper()
	svc := intake.NewService(rls.New(d.Owner), nil, nil, nil, intake.Config{}, time.Now)
	rules, err := svc.Rules(context.Background(), tenancy.Principal{TenantID: tenant, Role: string(rls.RoleOwner), UserID: uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

// The demo studio's leads and sessions go and its rules come back on every run, so an e2e
// journey can count on them; another studio's stay as they are.
func TestSeedResetsDemoIntake(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	demo, outro := tenantID(t, d, "demo"), tenantID(t, d, "outro")
	checkDemo := func() {
		t.Helper()
		rules := intakeRules(t, d, demo)
		if !slices.Equal(rules.ExcludedZones, []string{"fingers"}) || rules.MinSessionCents != 60_00 ||
			!rules.AcceptsCoverUps || len(rules.ExcludedStyleIDs) != 0 || rules.ReplyDays != nil {
			t.Errorf("demo intake rules = %+v, want fingers excluded and a 6000 minimum", rules)
		}
		if want := []int32{80_00, 150_00, 300_00, 600_00}; !slices.Equal(rules.BudgetOptionsCents, want) {
			t.Errorf("demo budget amounts = %v, want %v", rules.BudgetOptionsCents, want)
		}
		if rules.PrivacyText == nil || !strings.Contains(*rules.PrivacyText, "demonstração") {
			t.Errorf("demo privacy text = %v, want one that says it is a demo", rules.PrivacyText)
		}
		for _, table := range []string{"intakes", "intake_sessions"} {
			if n := tenantCount(t, d, "demo", table); n != 0 {
				t.Errorf("demo %s = %d, want 0", table, n)
			}
		}
	}
	checkDemo()
	addIntake(t, d, demo)
	addIntake(t, d, outro)
	if n := tenantCount(t, d, "demo", "intakes"); n != 1 {
		t.Fatalf("demo intakes before the reset = %d, want 1", n)
	}
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	checkDemo()
	for _, table := range []string{"intakes", "intake_sessions"} {
		if n := tenantCount(t, d, "outro", table); n != 1 {
			t.Errorf("outro %s = %d, want 1", table, n)
		}
	}
	if rules := intakeRules(t, d, outro); !slices.Equal(rules.ExcludedZones, []string{"hand"}) {
		t.Errorf("outro excluded zones = %v, want its own", rules.ExcludedZones)
	}
}

// Seed events are dated from each run, so a reseed months later gives the same spread. 200
// days on, events left at their first dates would put every client's latest activity past
// 180 days (recency 0.5): Marta Costa's 819 would fall to Gold and most tiers would empty.
func TestSeedRedatesEvents(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	real := now
	t.Cleanup(func() { now = real })
	day0 := time.Now()

	now = func() time.Time { return day0 }
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	events := tenantCount(t, d, "demo", "client_events")

	later := day0.AddDate(0, 0, 200)
	now = func() time.Time { return later }
	if err := Run(ctx, d.Owner); err != nil {
		t.Fatal(err)
	}
	if tiers, untiered := demoSpread(t, d); !maps.Equal(tiers, wantSpread) || untiered != 15 {
		t.Errorf("at D+200: spread = %v, untiered %d; want %v, untiered 15", tiers, untiered, wantSpread)
	}
	if n := tenantCount(t, d, "demo", "client_events"); n != events {
		t.Errorf("events %d -> %d at D+200, want unchanged", events, n)
	}
	if n := tenantCountWhere(t, d, "demo", "client_events",
		"occurred_at < '"+later.AddDate(0, 0, -90).Format(time.RFC3339)+"' AND note IN ('seed:0', 'seed:14')"); n != 0 {
		t.Errorf("%d of the latest Black and Gold events were not re-dated from D+200", n)
	}
}

// Every seeded studio gets the ten default styles, grouped, once, however often the seed runs.
func TestSeedAddsStyles(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	for range 2 {
		if err := Run(ctx, d.Owner); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := studioIDs(ctx, rls.New(d.Owner))
	if err != nil {
		t.Fatal(err)
	}
	for slug, id := range ids {
		counts := map[string]int{}
		var ungrouped int
		err := rls.New(d.Owner).WithTenant(ctx, rls.System(id), func(q *sqlc.Queries) error {
			groups, err := q.ListStyleGroups(ctx)
			if err != nil {
				return err
			}
			byID := map[uuid.UUID]string{}
			for _, g := range groups {
				byID[g.ID] = g.Name
			}
			rows, err := q.ListStyles(ctx)
			for _, s := range rows {
				if s.GroupID == nil {
					ungrouped++
					continue
				}
				counts[byID[*s.GroupID]]++
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]int{"Estilo": 8, "Assunto": 3, "Tipo": 4}
		if ungrouped != 0 || !maps.Equal(counts, want) {
			t.Errorf("%s: %d ungrouped, groups %v, want none ungrouped and %v", slug, ungrouped, counts, want)
		}
	}
}

// TestSeedEngagementSpread pins the demo studio's engagement statuses: the signals the seed
// writes spread ten clients over new, active, fading and lost, and the ledger clients take
// their status from their events. The clock is fixed at noon so that no event sits on a
// day boundary.
func TestSeedEngagementSpread(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	real := now
	t.Cleanup(func() { now = real })
	now = func() time.Time { return time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC) }
	for range 2 {
		if err := Run(ctx, d.Owner); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := studioIDs(ctx, rls.New(d.Owner))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	byName := map[string]string{}
	err = rls.New(d.Owner).WithTenant(ctx, rls.System(ids["demo"]), func(q *sqlc.Queries) error {
		rows, err := q.ListEngagement(ctx, sqlc.ListEngagementParams{Sort: "score_desc", RowLimit: 100})
		for _, r := range rows {
			got[r.Status]++
			byName[r.Name] = r.Status
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// 10 clients from demoSignals (new 3, active 2, fading 2, lost 3), 13 from the ledger, and
	// Tiago Carvalho and reminded, who have nothing.
	want := map[string]int{"new": 7, "active": 6, "fading": 7, "lost": 3, "never": 2}
	if !maps.Equal(got, want) {
		t.Errorf("statuses = %v, want %v", got, want)
	}
	if n := tenantCount(t, d, "demo", "client_signals"); n != len(demoSignals) {
		t.Errorf("demo has %d signals after two runs, want %d", n, len(demoSignals))
	}
	// Consent beside signals: every client with signals granted, the withdrawn one has
	// withdrawn since, and no signal is dated after that.
	today, err := studioToday()
	if err != nil {
		t.Fatal(err)
	}
	consentOf := map[string]string{}
	var anon, topWithAnon int
	err = rls.New(d.Owner).WithTenant(ctx, rls.System(ids["demo"]), func(q *sqlc.Queries) error {
		cs, err := q.ListClients(ctx)
		if err != nil {
			return err
		}
		for i := range cs {
			c, err := q.LatestInsightsConsent(ctx, cs[i].ID)
			if err == nil {
				consentOf[cs[i].Name] = c.Status
				if c.Proof == "" || c.WordingVersion != insights.NoticeVersion {
					t.Errorf("%s: odd consent %+v", cs[i].Name, c)
				}
			}
		}
		top, err := q.TopStyles(ctx, today)
		for _, s := range top {
			anon += int(s.Anonymous)
			if s.Anonymous > 0 {
				topWithAnon++
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(consentOf) != 10 {
		t.Errorf("%d clients have an insights consent, want the 10 with signals: %v", len(consentOf), consentOf)
	}
	for name, st := range consentOf {
		want := "granted"
		if name == "Oliver Bennett" {
			want = "withdrawn"
		}
		if st != want {
			t.Errorf("insights consent of %s is %s, want %s", name, st, want)
		}
	}
	if topWithAnon == 0 || anon == 0 {
		t.Errorf("no anonymous views in the top styles")
	}
	if n := tenantCountWhere(t, d, "demo", "style_view_daily", "true"); n != len(demoStyleViews) {
		t.Errorf("style_view_daily has %d rows after two runs, want %d", n, len(demoStyleViews))
	}
	if n := tenantCountWhere(t, d, "demo", "consents", "channel = 'insights'"); n != 11 {
		t.Errorf("%d insights consent rows after two runs, want 11 (10 grants and 1 withdrawal)", n)
	}
	if n := tenantCountWhere(t, d, "demo", "consents", "channel = 'email'"); n == 0 {
		t.Errorf("email consents were lost")
	}
	for name, status := range map[string]string{
		"Tiago Carvalho": "never", "Ana Ferreira": "new", "Carlos Oliveira": "active", "Gabriela Nascimento": "active",
		"Rafael Cardoso": "fading", "Larissa Barbosa": "fading", "Emily Carter": "lost", "Javier Ortega": "lost",
	} {
		if byName[name] != status {
			t.Errorf("%s is %q, want %s", name, byName[name], status)
		}
	}
}
