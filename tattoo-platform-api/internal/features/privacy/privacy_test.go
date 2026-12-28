package privacy_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/features/campaigns"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/features/portfolio"
	"tt-platform-api/internal/features/privacy"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
	"tt-platform-api/internal/platform/testdb"
)

const baseURL = "http://app.test"

// The client who asks. No other row of these tests says any of it.
const (
	herName   = "Zulmira Sentinela"
	herEmail  = "zulmira@sentinela.example"
	herPhone  = "+351911222333"
	herHandle = "zulmira.sentinela"
)

type member struct {
	id      uuid.UUID
	session string
	studio  uuid.UUID
}

type site struct {
	d       testdb.DB
	server  *echo.Echo
	store   storage.Store
	mail    *mailer.Outbox
	workers *river.Workers
	a, b    uuid.UUID

	owner, artist, other, bOwner member
	// her is the client who asks, bruno another of the same studio whom she referred, and
	// neighbour one of beta with the same contacts.
	her, bruno, neighbour uuid.UUID
	// images are of her leads: shown and swapped are hers, his is Bruno's.
	shown, swapped, his uuid.UUID
}

func newSite(t *testing.T) *site {
	t.Helper()
	ctx := context.Background()
	d := testdb.New(t)
	runtime := jobstest.Runner(t, d.Runtime)
	signIns, mail := mailer.NewOutbox(), mailer.NewOutbox()
	store, _, err := storage.New(storage.Settings{Dir: t.TempDir()}, "dev", baseURL)
	if err != nil {
		t.Fatal(err)
	}
	idSvc := identity.NewService(runtime, signIns, identity.Config{PublicBaseURL: baseURL}, time.Now)
	tenSvc := tenancy.NewService(runtime)
	pictures := portfolio.NewService(runtime, store, tenSvc, time.Now)
	visitors := insights.NewService(runtime, time.Now, baseURL)
	ledger := vip.NewService(runtime, time.Now)
	leads := intake.NewService(runtime, nil, visitors, mail, intake.Config{PublicBaseURL: baseURL}, time.Now)
	cals := calendars.NewService(runtime, time.Now, mail, calendars.Config{PublicBaseURL: baseURL})
	booking := agenda.NewService(runtime, time.Now, ledger, leads, visitors, cals, mail, agenda.Config{PublicBaseURL: baseURL})
	mailing := campaigns.NewService(runtime, mail, campaigns.Config{PublicBaseURL: baseURL})

	s := &site{d: d, store: store, mail: mail, workers: river.NewWorkers()}
	pictures.AddWorkers(s.workers)
	visitors.AddWorkers(s.workers)
	ledger.AddWorkers(s.workers)
	leads.AddWorkers(s.workers)
	cals.AddWorkers(s.workers)
	booking.AddWorkers(s.workers)
	mailing.AddWorkers(s.workers)
	s.server = httpx.NewServer(httpx.Deps{
		Env: "dev", Tenancy: tenSvc, Identity: idSvc, Outbox: signIns, Agenda: agenda.NewHandler(booking, tenSvc),
		Privacy: privacy.NewHandler(privacy.NewService(runtime, pictures, cals)),
	})
	q := sqlc.New(d.Owner)
	studio := func(slug string) uuid.UUID {
		tn, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "en"})
		if err != nil {
			t.Fatal(err)
		}
		return tn.ID
	}
	s.a, s.b = studio("alpha"), studio("beta")
	join := func(tenant uuid.UUID, email, role string) member {
		id, err := q.EnsureUserByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: tenant, Role: role}); err != nil {
			t.Fatal(err)
		}
		return member{id: id, studio: tenant, session: identitytest.SignIn(t, d, idSvc, signIns, email)}
	}
	s.owner = join(s.a, "owner@alpha.test", "owner")
	s.artist = join(s.a, "artist@alpha.test", "artist")
	s.other = join(s.a, "other@alpha.test", "artist")
	s.bOwner = join(s.b, "owner@beta.test", "owner")
	return s
}

// as runs fn in a transaction of the system role of a studio, on the tables' owner.
func (s *site) as(t *testing.T, tenant uuid.UUID, fn func(ctx context.Context, tx pgx.Tx)) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, tenant.String()); err != nil {
		t.Fatal(err)
	}
	fn(ctx, tx)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func (s *site) call(t *testing.T, m member, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), method, path, http.NoBody)
	r.Header.Set("Cookie", "tp_session="+m.session)
	r.Header.Set("X-Tp-Tenant", m.studio.String())
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var b struct{ Code, Message string }
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Code != code {
		t.Fatalf("got %d %s; want %d %q", rec.Code, rec.Body, status, code)
	}
}

// fill gives her a row in every table that can hold something of a client, and Bruno the same.
func (s *site) fill(t *testing.T) {
	t.Helper()
	s.as(t, s.a, func(ctx context.Context, tx pgx.Tx) {
		id := func(query string, args ...any) uuid.UUID {
			t.Helper()
			var out uuid.UUID
			if err := tx.QueryRow(ctx, query, args...).Scan(&out); err != nil {
				t.Fatalf("%s: %v", query, err)
			}
			return out
		}
		run := func(query string, args ...any) {
			t.Helper()
			if _, err := tx.Exec(ctx, query, args...); err != nil {
				t.Fatalf("%s: %v", query, err)
			}
		}
		style := id(`INSERT INTO styles (tenant_id, name, position) VALUES ($1, 'Fine line', 1) RETURNING id`, s.a)
		tier := id(`INSERT INTO vip_tiers (tenant_id, rank, name, min_score) VALUES ($1, 1, 'Gold', 10) RETURNING id`, s.a)
		campaign := id(`INSERT INTO campaigns (tenant_id, kind, channel, name, audience, subject, body, status, sent_at)
			VALUES ($1, 'promo', 'email', 'Spring', '{}', 'Hi', 'Hello', 'sent', now()) RETURNING id`, s.a)
		poll := id(`INSERT INTO polls (tenant_id, question, state, created_by) VALUES ($1, 'Which one?', 'open', $2) RETURNING id`, s.a, s.owner.id)
		option := id(`INSERT INTO poll_options (tenant_id, poll_id, label, position) VALUES ($1, $2, 'The fern', 1) RETURNING id`, s.a, poll)
		past := id(`INSERT INTO polls (tenant_id, question, state, created_by) VALUES ($1, 'And before?', 'closed', $2) RETURNING id`, s.a, s.owner.id)
		before := id(`INSERT INTO poll_options (tenant_id, poll_id, label, position) VALUES ($1, $2, 'The moth', 1) RETURNING id`, s.a, past)
		connection := id(`INSERT INTO calendar_connections (tenant_id, user_id, status, app_calendar_id) VALUES ($1, $2, 'needs_reauth', 'cal') RETURNING id`, s.a, s.artist.id)

		// one fills in a client: hour keeps their sessions apart in the agenda.
		one := func(name, email, phone, handle string, hour int) (client, shown, swapped uuid.UUID) {
			client = id(`INSERT INTO clients (tenant_id, name, email, phone_e164, instagram_handle, locale, source)
				VALUES ($1, $2, $3, $4, $5, 'pt-PT', 'instagram') RETURNING id`, s.a, name, email, phone, handle)
			run(`INSERT INTO client_artists (tenant_id, client_id, user_id) VALUES ($1, $2, $3)`, s.a, client, s.artist.id)
			event := id(`INSERT INTO client_events (tenant_id, client_id, kind, value_cents, occurred_at, note)
				VALUES ($1, $2, 'session', 25000, now(), 'note of ' || $3::text) RETURNING id`, s.a, client, name)
			run(`INSERT INTO client_events (tenant_id, client_id, kind, occurred_at, voids_event_id) VALUES ($1, $2, 'void', now(), $3)`, s.a, client, event)
			run(`INSERT INTO client_scores (tenant_id, client_id, score, tier_id, components, computed_at) VALUES ($1, $2, 42, $3, '{}', now())`, s.a, client, tier)
			run(`INSERT INTO consents (tenant_id, client_id, channel, status, proof, wording_version) VALUES ($1, $2, 'email', 'granted', 'told ' || $3::text, 'v1')`, s.a, client, name)
			run(`INSERT INTO campaign_messages (tenant_id, campaign_id, client_id, channel, body) VALUES ($1, $2, $3, 'email', 'Hello ' || $4::text)`, s.a, campaign, client, name)
			run(`INSERT INTO client_signals (tenant_id, client_id, kind, style_id, day) VALUES ($1, $2, 'style_view', $3, current_date)`, s.a, client, style)
			run(`INSERT INTO client_engagement (tenant_id, client_id, score, status, computed_at) VALUES ($1, $2, 7, 'active', now())`, s.a, client)
			run(`INSERT INTO poll_votes (tenant_id, poll_id, option_id, client_id, cast_via) VALUES ($1, $2, $3, $4, 'link')`, s.a, poll, option, client)
			run(`INSERT INTO poll_votes (tenant_id, poll_id, option_id, voter_handle, voter_name, cast_via) VALUES ($1, $2, $3, $4, $5, 'handle')`, s.a, past, before, handle, name)
			run(`INSERT INTO unsubscribe_tokens (token_hash, studio_id, client_id, channel) VALUES (sha256($3::text::bytea), $1, $2, 'email')`, s.a, client, "u"+handle)
			run(`INSERT INTO client_links (token_hash, studio_id, client_id) VALUES (sha256($3::text::bytea), $1, $2)`, s.a, client, "c"+handle)

			lead := `INSERT INTO intakes (tenant_id, client_id, name, phone_e164, locale, idea, view, zone, side, width_cm, budget_acknowledged, mode)
				VALUES ($1, $2, $3, $4, 'pt-PT', 'an idea of ' || $5::text, 'front', 'forearm', 'left', 10, true, 'form') RETURNING id`
			linked := id(lead, s.a, client, nil, nil, name)
			loose := id(lead, s.a, nil, name, phone, name)
			draft := uuid.New()
			picture := func() uuid.UUID {
				return id(`INSERT INTO media (tenant_id, kind, content_type, bytes, state, width, height, widths, variant_widths, variant_heights, variant_format, intake_session_id)
					VALUES ($1, 'reference', 'image/jpeg', 10, 'ready', 900, 900, '{400,800}', '{400,800}', '{400,800}', 'jpg', $2) RETURNING id`, s.a, draft)
			}
			shown, swapped = picture(), picture()
			run(`INSERT INTO intake_assets (tenant_id, intake_id, media_id, kind, position) VALUES ($1, $2, $3, 'reference', 0)`, s.a, loose, shown)

			session := `INSERT INTO appointments (tenant_id, artist_user_id, client_id, intake_id, name, email, service_name, price_cents, starts_at, ends_at, status, expires_at, internal_note)
				VALUES ($1, $2, $3, $4, $5, $6, 'Flash', 25000, date_trunc('day', now()) + make_interval(days => $7, hours => $8), date_trunc('day', now()) + make_interval(days => $7, hours => $8 + 1),
				        $9, CASE WHEN $9 = 'requested' THEN now() + interval '1 day' END, 'about ' || $10::text) RETURNING id`
			done := id(session, s.a, s.artist.id, client, linked, nil, nil, -3, hour, "completed", name)
			next := id(session, s.a, s.artist.id, client, nil, nil, nil, 3, hour, "confirmed", name)
			// A visitor's request: only the email says whose it is.
			asked := id(session, s.a, s.other.id, nil, nil, name, email, 4, hour, "requested", name)
			for _, a := range []uuid.UUID{done, next, asked} {
				run(`INSERT INTO appointment_links (tenant_id, token_hash, appointment_id) VALUES ($1, sha256($2::text::bytea), $3)`, s.a, a.String(), a)
			}
			run(`INSERT INTO appointment_reminders (tenant_id, appointment_id, kind, starts_at, state) VALUES ($1, $2, 'h48', now(), 'queued')`, s.a, next)
			run(`INSERT INTO appointment_forms (tenant_id, appointment_id, adult, policy_version, idea, design_notes, submitted_at)
				VALUES ($1, $2, true, 3, 'the form of ' || $3::text, 'drawn for ' || $3::text, now())`, s.a, next, name)
			run(`INSERT INTO calendar_events (tenant_id, appointment_id, connection_id, synced_revision) VALUES ($1, $2, $3, 1)`, s.a, next, connection)
			return client, shown, swapped
		}
		s.her, s.shown, s.swapped = one(herName, herEmail, herPhone, herHandle, 9)
		s.bruno, s.his, _ = one("Bruno Outro", "bruno@outro.example", "+351933444555", "bruno.outro", 12)
		run(`UPDATE clients SET referred_by_client_id = $1 WHERE id = $2`, s.her, s.bruno)
	})
	// The studio next door knows her too, and keeps her.
	s.as(t, s.b, func(ctx context.Context, tx pgx.Tx) {
		if err := tx.QueryRow(ctx, `INSERT INTO clients (tenant_id, name, email, phone_e164, instagram_handle) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			s.b, herName, herEmail, herPhone, herHandle).Scan(&s.neighbour); err != nil {
			t.Fatal(err)
		}
	})
	for _, id := range []uuid.UUID{s.shown, s.swapped, s.his} {
		for _, key := range keysOf(s.a, id) {
			body := "bytes of " + key
			if err := s.store.Put(context.Background(), key, strings.NewReader(body), int64(len(body)), "image/jpeg"); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func keysOf(tenant, id uuid.UUID) []string {
	return []string{media.OriginalKey(tenant, id), media.VariantKey(tenant, id, 400, "jpg"), media.VariantKey(tenant, id, 800, "jpg")}
}

func (s *site) stored(t *testing.T, id uuid.UUID) int {
	t.Helper()
	n := 0
	for _, key := range keysOf(s.a, id) {
		if _, err := s.store.Stat(context.Background(), key); err == nil {
			n++
		}
	}
	return n
}

// rowsWith is how many rows of each table of the database, as alpha's system role sees it, have
// one of the words anywhere in them.
func (s *site) rowsWith(t *testing.T, words ...string) map[string]int {
	t.Helper()
	out := map[string]int{}
	s.as(t, s.a, func(ctx context.Context, tx pgx.Tx) {
		rows, err := tx.Query(ctx, `SELECT quote_ident(relname) FROM pg_class WHERE relkind = 'r' AND relnamespace = 'public'::regnamespace ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if len(tables) < 40 {
			t.Fatalf("only %d tables: %v", len(tables), tables)
		}
		for _, table := range tables {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table+` x WHERE EXISTS (SELECT 1 FROM unnest($1::text[]) w WHERE strpos(lower(x::text), lower(w)) > 0)`,
				words).Scan(&n); err != nil {
				t.Fatalf("%s: %v", table, err)
			}
			if n > 0 {
				out[table] = n
			}
		}
	})
	return out
}

func (s *site) queue(t *testing.T, args ...river.JobArgs) {
	t.Helper()
	ctx := context.Background()
	if err := jobstest.Runner(t, s.d.Runtime).GlobalJobs(ctx, func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		for _, a := range args {
			if err := enq.Enqueue(ctx, a, nil); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func (s *site) count(t *testing.T, tenant uuid.UUID, query string, args ...any) int {
	t.Helper()
	var n int
	s.as(t, tenant, func(ctx context.Context, tx pgx.Tx) {
		if err := tx.QueryRow(ctx, query, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	})
	return n
}

func (s *site) id(t *testing.T, query string, args ...any) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	s.as(t, s.a, func(ctx context.Context, tx pgx.Tx) {
		if err := tx.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	})
	return id
}

func TestEraseLeavesNothing(t *testing.T) {
	s := newSite(t)
	s.fill(t)
	her := []string{herName, herEmail, herPhone, herHandle, s.her.String()}
	him := []string{"Bruno Outro", "bruno@outro.example", "+351933444555", "bruno.outro", s.bruno.String()}
	before, his := s.rowsWith(t, her...), s.rowsWith(t, him...)
	// What the fixture must prove: that her traces were there to begin with.
	for _, table := range []string{
		"clients", "client_artists", "client_events", "client_scores", "consents", "campaign_messages", "client_signals",
		"client_engagement", "poll_votes", "unsubscribe_tokens", "client_links", "intakes", "appointments", "appointment_forms",
	} {
		if before[table] == 0 {
			t.Errorf("nothing of hers in %s before the erase", table)
		}
	}

	// Jobs that were waiting for her must find nothing to do, and not fail: one that gives up
	// raises an alert.
	next := s.id(t, `SELECT id FROM appointments WHERE client_id = $1 AND status = 'confirmed'`, s.her)
	message := s.id(t, `SELECT id FROM campaign_messages WHERE client_id = $1`, s.her)
	lead := s.id(t, `SELECT id FROM intakes WHERE client_id = $1`, s.her)
	s.queue(t, vip.RecomputeClientScoreArgs{TenantID: s.a, ClientID: s.her}, campaigns.SendCampaignEmailArgs{TenantID: s.a, MessageID: message},
		agenda.SendAppointmentEmailArgs{TenantID: s.a, AppointmentID: next, Mail: "confirmed", Revision: 1},
		calendars.SyncEventArgs{TenantID: s.a, AppointmentID: next}, intake.NotifyNewIntakeArgs{TenantID: s.a, IntakeID: lead})

	rec := s.call(t, s.owner, http.MethodDelete, "/clients/"+s.her.String())
	var got struct{ CalendarEventsLeft *int }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.CalendarEventsLeft == nil || *got.CalendarEventsLeft != 1 {
		t.Fatalf("%d %s; want 200 with the one event of the broken connection", rec.Code, rec.Body)
	}

	after := s.rowsWith(t, her...)
	delete(after, "river_job") // the ids of jobs that waited; checked for her contacts below
	if len(after) != 0 {
		t.Errorf("still there: %v", after)
	}
	if left := s.rowsWith(t, her[:4]...); len(left) != 0 {
		t.Errorf("her name or contacts are still in %v", left)
	}
	for table, query := range map[string]string{
		"links":     `SELECT count(*) FROM appointment_links`,
		"reminders": `SELECT count(*) * 3 FROM appointment_reminders`,
		"forms":     `SELECT count(*) * 3 FROM appointment_forms`,
		"events":    `SELECT count(*) * 3 FROM calendar_events`,
		"images":    `SELECT count(*) + 1 FROM media`,
		"assets":    `SELECT count(*) * 3 FROM intake_assets`,
	} {
		if n := s.count(t, s.a, query); n != 3 {
			t.Errorf("%s: %d, want 3, which are Bruno's", table, n)
		}
	}
	if now := s.rowsWith(t, him...); !maps.Equal(now, his) {
		t.Errorf("Bruno had %v and has %v", his, now)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM clients WHERE referred_by_client_id IS NOT NULL`); n != 0 {
		t.Error("Bruno is still referred by her")
	}
	if n := s.count(t, s.b, `SELECT count(*) FROM clients WHERE id = $1 AND name = $2`, s.neighbour, herName); n != 1 {
		t.Error("the other studio's client went too")
	}

	// Five that waited, and the first deletion of her files; the second waits an hour.
	if n := jobstest.WorkAvailable(t, s.d.Runtime, s.workers); n != 6 {
		t.Errorf("worked %d jobs, want 6", n)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM river_job WHERE state::text NOT IN ('completed', 'scheduled')`); n != 0 {
		t.Errorf("%d jobs did not end well", n)
	}
	if sent := s.mail.All(); len(sent) != 0 {
		t.Errorf("%d mails were sent", len(sent))
	}
	if a, b, c := s.stored(t, s.shown), s.stored(t, s.swapped), s.stored(t, s.his); a != 0 || b != 0 || c != 3 {
		t.Errorf("files left: %d and %d of hers, %d of Bruno's; want 0, 0 and 3", a, b, c)
	}

	wantError(t, s.call(t, s.owner, http.MethodDelete, "/clients/"+s.her.String()), http.StatusNotFound, "client_not_found")
	wantError(t, s.call(t, s.owner, http.MethodGet, "/clients/"+s.her.String()+"/export"), http.StatusNotFound, "client_not_found")
}

func TestOnlyTheOwnerOfTheStudio(t *testing.T) {
	s := newSite(t)
	s.fill(t)
	before := s.rowsWith(t, herName, s.her.String())
	for _, c := range []struct {
		who    member
		status int
		code   string
	}{
		{s.artist, http.StatusForbidden, "owner_only"},
		{s.bOwner, http.StatusNotFound, "client_not_found"},
		{member{studio: s.a}, http.StatusUnauthorized, "unauthenticated"},
	} {
		wantError(t, s.call(t, c.who, http.MethodDelete, "/clients/"+s.her.String()), c.status, c.code)
		wantError(t, s.call(t, c.who, http.MethodGet, "/clients/"+s.her.String()+"/export"), c.status, c.code)
	}
	if after := s.rowsWith(t, herName, s.her.String()); !maps.Equal(after, before) {
		t.Errorf("refused, but %v became %v", before, after)
	}
}

func TestExport(t *testing.T) {
	s := newSite(t)
	s.fill(t)
	rec := s.call(t, s.owner, http.MethodGet, "/clients/"+s.her.String()+"/export")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	z, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(b)
	}
	picture := "images/" + s.shown.String() + ".jpg"
	if names := slices.Sorted(maps.Keys(files)); !slices.Equal(names, []string{"data.json", picture}) {
		t.Fatalf("files %v", names)
	}
	if want := "bytes of " + media.VariantKey(s.a, s.shown, 800, "jpg"); files[picture] != want {
		t.Errorf("the image is %q, want %q", files[picture], want)
	}

	data := files["data.json"]
	for _, other := range []string{"Bruno", "outro", "alpha.test", s.a.String(), s.her.String(), s.owner.id.String(), s.artist.id.String()} {
		if strings.Contains(data, other) {
			t.Errorf("the file says %q", other)
		}
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]int{"activity": 1, "sessions": 3, "requests": 2, "messages": 1, "consents": 1, "visits": 1, "votes": 2} {
		var list []map[string]any
		if err := json.Unmarshal(got[key], &list); err != nil || len(list) != want {
			t.Errorf("%s has %d, want %d (%v): %s", key, len(list), want, err, got[key])
		}
	}
	for _, words := range []string{herName, herEmail, herPhone, herHandle, "note of ", "told ", "Hello ", "an idea of ", "about ", "the form of ", "drawn for ", `"policyVersion": 3`, picture, `"tier": "Gold"`, `"status": "active"`, `"wasVoided": true`, "The fern", "The moth", "Fine line", "h48"} {
		if !strings.Contains(data, words) {
			t.Errorf("the file does not say %q", words)
		}
	}
}

// A client with nothing but a name has a file too, with empty lists and not null.
func TestExportOfAlmostNothing(t *testing.T) {
	s := newSite(t)
	id := s.id(t, `INSERT INTO clients (tenant_id, name) VALUES ($1, 'Só Nome') RETURNING id`, s.a)
	// A NULL contact is not a match for another NULL.
	s.id(t, `INSERT INTO intakes (tenant_id, name, phone_e164, locale, idea, view, zone, side, width_cm, budget_acknowledged, mode)
		VALUES ($1, 'Someone', '+351955555555', 'en', 'x', 'front', 'forearm', 'left', 10, true, 'form') RETURNING id`, s.a)
	rec := s.call(t, s.owner, http.MethodGet, "/clients/"+id.String()+"/export")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := s.call(t, s.owner, http.MethodDelete, "/clients/"+id.String()); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if n := s.count(t, s.a, `SELECT count(*) FROM intakes`); n != 1 {
		t.Error("someone else's request went with a client of no contacts")
	}
}

// Every table that points at a client, at a session or at a lead holds something of a person.
// A new one fails here until someone decides whether it belongs in the export; that the erase
// takes it is for TestEraseLeavesNothing, whose fixture it belongs in too.
func TestEveryTableOfAClientIsKnown(t *testing.T) {
	exported := []string{
		"appointment_forms", "appointment_reminders", "appointments", "campaign_messages", "client_engagement", "client_events", "client_scores",
		"client_signals", "clients", "consents", "intake_assets", "intakes", "poll_votes",
	}
	leftOut := []string{
		"appointment_links", "client_links", "unsubscribe_tokens", // hashes of links
		"calendar_events", // which of our writes a calendar has
		"client_artists",  // who of the studio looks after them
	}
	s := newSite(t)
	var got []string
	s.as(t, s.a, func(ctx context.Context, tx pgx.Tx) {
		rows, err := tx.Query(ctx, `SELECT DISTINCT conrelid::regclass::text FROM pg_constraint
			WHERE contype = 'f' AND confrelid IN ('clients'::regclass, 'appointments'::regclass, 'intakes'::regclass)`)
		if err != nil {
			t.Fatal(err)
		}
		if got, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			t.Fatal(err)
		}
	})
	slices.Sort(got) // the database's collation is not Go's
	want := slices.Sorted(slices.Values(slices.Concat(exported, leftOut)))
	if !slices.Equal(got, want) {
		t.Errorf("tables of a client:\n%v\nknown here:\n%v", got, want)
	}
}

// open starts a transaction of alpha's system role that the test ends itself.
func (s *site) open(t *testing.T) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, s.a.String()); err != nil {
		t.Fatal(err)
	}
	return tx
}

// eraseWhile starts the erase and returns once it waits for a lock that another transaction has.
func (s *site) eraseWhile(t *testing.T) (answer <-chan *httptest.ResponseRecorder) {
	t.Helper()
	out := make(chan *httptest.ResponseRecorder, 1)
	go func() { out <- s.call(t, s.owner, http.MethodDelete, "/clients/"+s.her.String()) }()
	for start := time.Now(); time.Since(start) < 10*time.Second; time.Sleep(5 * time.Millisecond) {
		var n int
		if err := s.d.Owner.QueryRow(context.Background(), `SELECT count(*) FROM pg_locks l JOIN pg_database d ON d.datname = current_database()
			WHERE NOT l.granted AND (l.database = d.oid OR l.locktype = 'transactionid')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return out
		}
	}
	t.Fatal("the erase waits for nothing")
	return nil
}

// wantGone fails unless the erase ends well, leaves nothing of hers and says that events of her
// sessions may stay in a calendar.
func (s *site) wantGone(t *testing.T, answer <-chan *httptest.ResponseRecorder, events int) {
	t.Helper()
	select {
	case rec := <-answer:
		var got api.ClientErased
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.CalendarEventsLeft != events {
			t.Fatalf("%d %s; want 200 with %d events left", rec.Code, rec.Body, events)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the erase did not end")
	}
	if left := s.rowsWith(t, herName, herEmail, herPhone, herHandle); len(left) != 0 {
		t.Errorf("still there: %v", left)
	}
}

// An artist whose agenda the erase does not hold books her while it is under way. The session
// would go with her in any case, by the foreign key; that the erase starts over is what makes it
// count the session's event too.
func TestEraseMeetsABooking(t *testing.T) {
	s := newSite(t)
	s.fill(t)
	ctx := context.Background()
	tx := s.open(t)
	if _, err := tx.Exec(ctx, `WITH booked AS (
			INSERT INTO appointments (tenant_id, artist_user_id, client_id, service_name, starts_at, ends_at, status, internal_note)
			VALUES ($1, $2, $3, 'Flash', now() + interval '9 days', now() + interval '10 days', 'confirmed', $4) RETURNING id)
		INSERT INTO calendar_events (tenant_id, appointment_id, connection_id, synced_revision)
		SELECT $1, booked.id, c.id, 1 FROM booked, calendar_connections c`, s.a, s.owner.id, s.her, herName); err != nil {
		t.Fatal(err)
	}
	answer := s.eraseWhile(t)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	s.wantGone(t, answer, 2)
}

// The reminders' tick takes no agenda: with two of her sessions due it holds one while the erase
// holds the other. Postgres ends the erase, which waited first, and it starts over.
func TestEraseMeetsTheReminders(t *testing.T) {
	s := newSite(t)
	s.fill(t)
	ctx := context.Background()
	var sessions []uuid.UUID
	s.as(t, s.a, func(ctx context.Context, tx pgx.Tx) {
		rows, err := tx.Query(ctx, `SELECT id FROM appointments WHERE client_id = $1 ORDER BY id`, s.her)
		if err != nil {
			t.Fatal(err)
		}
		if sessions, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil || len(sessions) != 2 {
			t.Fatal(sessions, err)
		}
	})
	tx := s.open(t)
	remind := func(id uuid.UUID) {
		t.Helper()
		if _, err := tx.Exec(ctx, `INSERT INTO appointment_reminders (tenant_id, appointment_id, kind, starts_at, state) VALUES ($1, $2, 'aftercare', now(), 'queued')`, s.a, id); err != nil {
			t.Fatal(err)
		}
	}
	remind(sessions[1]) // the erase takes the first, then waits for this
	answer := s.eraseWhile(t)
	remind(sessions[0])
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	s.wantGone(t, answer, 1)
}
