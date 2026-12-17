package campaigns_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/campaigns"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
	"tt-platform-api/internal/platform/token"
)

type fixture struct {
	d      testdb.DB
	sys    *rls.Runner // the owner pool, for setup as the system scope
	svc    *campaigns.Service
	outbox *mailer.Outbox // where svc's campaign emails go
}

// testConfig is the service configuration of the tests: the default public base URL.
var testConfig = campaigns.Config{PublicBaseURL: "http://localhost:5173"}

func newFixture(t *testing.T) fixture {
	t.Helper()
	d := testdb.New(t)
	outbox := mailer.NewOutbox()
	return fixture{d: d, sys: rls.New(d.Owner), svc: campaigns.NewService(jobstest.Runner(t, d.Runtime), outbox, testConfig), outbox: outbox}
}

func (f fixture) tenant(t *testing.T, slug, locale string) uuid.UUID {
	t.Helper()
	tn, err := sqlc.New(f.d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{Slug: slug, Name: "Studio " + slug, DefaultLocale: locale})
	if err != nil {
		t.Fatal(err)
	}
	return tn.ID
}

// member creates a user with role in tenantID and returns the principal it signs in as.
func (f fixture) member(t *testing.T, tenantID uuid.UUID, role string) tenancy.Principal {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(f.d.Owner)
	u, err := q.CreateUser(ctx, sqlc.CreateUserParams{Email: role + "-" + uuid.NewString() + "@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: u.ID, TenantID: tenantID, Role: role}); err != nil {
		t.Fatal(err)
	}
	return tenancy.Principal{UserID: u.ID, TenantID: tenantID, Role: role, GuestActive: role == "guest"}
}

// tier creates a VIP tier of tenantID.
func (f fixture) tier(t *testing.T, tenantID uuid.UUID, rank int, name string, discount int) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	f.as(t, tenantID, func(q *sqlc.Queries) error {
		tr, err := q.CreateVipTier(context.Background(), sqlc.CreateVipTierParams{
			TenantID: tenantID, Rank: int16(rank), Name: name, MinScore: int32(rank * 100), DiscountPct: int16(discount),
		})
		id = tr.ID
		return err
	})
	return id
}

// person is a client to create: tier is uuid.Nil for none; consents are the channels
// with current granted consent.
type person struct {
	name, email, phone string
	tier               uuid.UUID
	consents           []string
}

// client creates p in tenantID, with its score row naming p.tier and its consents, as
// the system scope.
func (f fixture) client(t *testing.T, tenantID uuid.UUID, p person) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	f.as(t, tenantID, func(q *sqlc.Queries) error {
		c, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tenantID, Name: p.name, Email: opt(p.email), PhoneE164: opt(p.phone)})
		if err != nil {
			return err
		}
		id = c.ID
		var tier *uuid.UUID
		if p.tier != uuid.Nil {
			tier = &p.tier
		}
		if err := q.UpsertClientScore(ctx, sqlc.UpsertClientScoreParams{
			TenantID: tenantID, ClientID: c.ID, Score: 1, TierID: tier, Components: []byte(`{}`), ComputedAt: time.Now(),
		}); err != nil {
			return err
		}
		for _, ch := range p.consents {
			if err := insertConsent(ctx, q, tenantID, c.ID, ch, "granted"); err != nil {
				return err
			}
		}
		return nil
	})
	return id
}

// consent appends a consent decision for a client's channel.
func (f fixture) consent(t *testing.T, tenantID, clientID uuid.UUID, channel, status string) {
	t.Helper()
	f.as(t, tenantID, func(q *sqlc.Queries) error {
		return insertConsent(context.Background(), q, tenantID, clientID, channel, status)
	})
}

func insertConsent(ctx context.Context, q *sqlc.Queries, tenantID, clientID uuid.UUID, channel, status string) error {
	_, err := q.InsertConsent(ctx, sqlc.InsertConsentParams{
		TenantID: tenantID, ClientID: clientID, Channel: channel, Status: status, Proof: "Paper form", WordingVersion: "consent-v1",
	})
	return err
}

// spot creates a guest spot of tenantID in the given status.
func (f fixture) spot(t *testing.T, tenantID uuid.UUID, guest, status string, announce bool, starts, ends time.Time) uuid.UUID {
	t.Helper()
	user := f.member(t, tenantID, "guest").UserID
	var id uuid.UUID
	f.as(t, tenantID, func(q *sqlc.Queries) error {
		var err error
		id, err = q.SeedGuestSpot(context.Background(), sqlc.SeedGuestSpotParams{
			TenantID: tenantID, UserID: user, GuestName: guest, StartsOn: starts, EndsOn: ends, Announce: announce, Status: status,
		})
		return err
	})
	return id
}

func (f fixture) as(t *testing.T, tenantID uuid.UUID, fn func(q *sqlc.Queries) error) {
	t.Helper()
	if err := f.sys.WithTenant(context.Background(), rls.System(tenantID), fn); err != nil {
		t.Fatal(err)
	}
}

// emailJobs returns the arguments of every send_campaign_email job, read from River's
// table on the owner pool.
func (f fixture) emailJobs(t *testing.T) []campaigns.SendCampaignEmailArgs {
	t.Helper()
	rows, err := f.d.Owner.Query(context.Background(), `SELECT args, queue FROM river_job WHERE kind = 'send_campaign_email' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []campaigns.SendCampaignEmailArgs
	for rows.Next() {
		var raw []byte
		var queue string
		if err := rows.Scan(&raw, &queue); err != nil {
			t.Fatal(err)
		}
		if queue != "email" {
			t.Errorf("send_campaign_email on queue %q, want email", queue)
		}
		var a campaigns.SendCampaignEmailArgs
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// message is a campaign_messages row as the tests read it.
type message struct {
	id, client                    uuid.UUID
	status                        string
	subject, body, waLink, reason *string
	sentAt                        *time.Time
}

// messages reads a campaign's messages as the system scope, by client name.
func (f fixture) messages(t *testing.T, tenantID, campaignID uuid.UUID) []message {
	t.Helper()
	ctx := context.Background()
	tx, err := f.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, tenantID.String()); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, `SELECT m.id, m.client_id, m.status, m.subject, m.body, m.wa_link, m.reason, m.sent_at
		FROM campaign_messages m JOIN clients c ON c.tenant_id = m.tenant_id AND c.id = m.client_id
		WHERE m.campaign_id = $1 ORDER BY c.name`, campaignID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []message
	for rows.Next() {
		var m message
		if err := rows.Scan(&m.id, &m.client, &m.status, &m.subject, &m.body, &m.waLink, &m.reason, &m.sentAt); err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func audience(tiers ...uuid.UUID) campaigns.Audience { return campaigns.Audience{TierIDs: tiers} }

func promoEmail(a campaigns.Audience) campaigns.Input {
	return campaigns.Input{
		Kind: "promo", Channel: "email", Name: "Promo de inverno", Audience: a,
		Subject: "Para ti, {name}", Body: "Olá {name}, como cliente {tier} tens {discount} de desconto. {studio}",
	}
}

func TestAudienceExclusions(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold, silver := f.tier(t, a, 3, "Gold", 10), f.tier(t, a, 2, "Silver", 5)

	f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	f.client(t, a, person{name: "Bruno", email: "bruno@x.test", tier: gold})                             // no consent
	f.client(t, a, person{name: "Carla", tier: gold, consents: []string{"email"}})                       // no email
	f.client(t, a, person{name: "Duarte", tier: gold})                                                   // neither: no consent first
	f.client(t, a, person{name: "Eva", email: "eva@x.test", tier: gold, consents: []string{"whatsapp"}}) // another channel's consent
	withdrew := f.client(t, a, person{name: "Filipa", email: "f@x.test", tier: gold, consents: []string{"email"}})
	f.consent(t, a, withdrew, "email", "withdrawn")                                                     // the latest decision wins
	f.client(t, a, person{name: "Gil", email: "gil@x.test", tier: silver, consents: []string{"email"}}) // outside the audience
	f.client(t, a, person{name: "Abel", email: "abel@x.test", consents: []string{"email"}})             // untiered, outside

	c, err := f.svc.Create(ctx, owner, promoEmail(audience(gold)))
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.svc.Preview(ctx, owner, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Eligible != 1 || p.Excluded.NoConsent != 4 || p.Excluded.NoContact != 1 {
		t.Fatalf("preview = eligible %d, excluded %+v; want 1, {NoConsent:4 NoContact:1}", p.Eligible, p.Excluded)
	}
	if p.Sample == nil || p.Sample.ClientName != "Ana" ||
		p.Sample.Subject != "Para ti, Ana" || p.Sample.Body != "Olá Ana, como cliente Gold tens 10% de desconto. Studio alpha" {
		t.Fatalf("sample = %+v", p.Sample)
	}
	if len(p.MissingTierIDs) != 0 {
		t.Fatalf("missing tiers = %v, want none", p.MissingTierIDs)
	}

	// Untiered clients join the audience only when asked for, and Abel sorts first.
	in := promoEmail(campaigns.Audience{TierIDs: []uuid.UUID{gold}, IncludeUntiered: true})
	in.Body, in.Subject = "Olá {name}", "Olá"
	c2, err := f.svc.Create(ctx, owner, in)
	if err != nil {
		t.Fatal(err)
	}
	p, err = f.svc.Preview(ctx, owner, c2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Eligible != 2 || p.Sample == nil || p.Sample.ClientName != "Abel" {
		t.Fatalf("with untiered: eligible %d, sample %+v; want 2, Abel", p.Eligible, p.Sample)
	}
}

func TestPreviewWithNoEligibleClient(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Bruno", email: "bruno@x.test", tier: gold})
	c, err := f.svc.Create(ctx, owner, promoEmail(audience(gold)))
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.svc.Preview(ctx, owner, c.ID)
	if err != nil || p.Eligible != 0 || p.Sample != nil || p.Excluded.NoConsent != 1 {
		t.Fatalf("preview = %+v, %v; want nobody eligible, no sample", p, err)
	}
	// Sending to nobody is allowed: the campaign is sent with no messages.
	s, err := f.svc.Send(ctx, owner, c.ID)
	if err != nil || s.Status != campaigns.StatusSent || s.Counts != (campaigns.Counts{}) {
		t.Fatalf("send = %+v, %v", s, err)
	}
}

// TestPreviewIgnoresMissingTiers: a draft naming a tier that was deleted since targets the
// tiers that remain, and Preview names the missing one (C22).
func TestPreviewIgnoresMissingTiers(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	silver, gold := f.tier(t, a, 2, "Silver", 5), f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	f.client(t, a, person{name: "Gil", email: "gil@x.test", tier: silver, consents: []string{"email"}})
	c, err := f.svc.Create(ctx, owner, promoEmail(audience(silver, gold)))
	if err != nil {
		t.Fatal(err)
	}
	f.as(t, a, func(q *sqlc.Queries) error { return q.DeleteVipTiersAbove(ctx, 2) }) // Gold goes

	p, err := f.svc.Preview(ctx, owner, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.MissingTierIDs) != 1 || p.MissingTierIDs[0] != gold {
		t.Fatalf("missing tiers = %v, want [%s]", p.MissingTierIDs, gold)
	}
	// Ana lost her tier with it (SET NULL), so only Gil is left.
	if p.Eligible != 1 || p.Sample == nil || p.Sample.ClientName != "Gil" {
		t.Fatalf("preview = eligible %d, sample %+v; want 1, Gil", p.Eligible, p.Sample)
	}
	s, err := f.svc.Send(ctx, owner, c.ID)
	if err != nil || s.Counts.Queued != 1 {
		t.Fatalf("send = %+v, %v; want one queued", s, err)
	}
	// A new draft naming the deleted tier is refused.
	if _, err := f.svc.Create(ctx, owner, promoEmail(audience(gold))); !errors.Is(err, campaigns.ErrBadAudience) {
		t.Fatalf("create with a deleted tier: %v, want ErrBadAudience", err)
	}
}

func TestSendEmailMaterialises(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	ana := f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	bea := f.client(t, a, person{name: "Bea", email: "bea@x.test", tier: gold, consents: []string{"email"}})
	f.client(t, a, person{name: "Bruno", email: "bruno@x.test", tier: gold}) // no consent

	c, err := f.svc.Create(ctx, owner, promoEmail(audience(gold)))
	if err != nil {
		t.Fatal(err)
	}
	s, err := f.svc.Send(ctx, owner, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != campaigns.StatusSent || s.SentAt == nil || s.Counts != (campaigns.Counts{Queued: 2}) {
		t.Fatalf("send = status %s, sentAt %v, counts %+v", s.Status, s.SentAt, s.Counts)
	}

	msgs := f.messages(t, a, c.ID)
	if len(msgs) != 2 || msgs[0].client != ana || msgs[1].client != bea {
		t.Fatalf("messages = %+v, want Ana's and Bea's", msgs)
	}
	m := msgs[0]
	if m.status != "queued" || m.subject == nil || *m.subject != "Para ti, Ana" ||
		m.body == nil || *m.body != "Olá Ana, como cliente Gold tens 10% de desconto. Studio alpha" || m.waLink != nil {
		t.Fatalf("Ana's message = %+v", m)
	}
	jobs := f.emailJobs(t)
	if len(jobs) != 2 {
		t.Fatalf("%d send_campaign_email jobs, want 2", len(jobs))
	}
	want := map[uuid.UUID]bool{msgs[0].id: true, msgs[1].id: true}
	for _, j := range jobs {
		if j.TenantID != a || !want[j.MessageID] {
			t.Errorf("job %+v does not name a message of studio %s", j, a)
		}
		delete(want, j.MessageID)
	}

	// A second send changes nothing.
	if _, err := f.svc.Send(ctx, owner, c.ID); !errors.Is(err, campaigns.ErrAlreadySent) {
		t.Fatalf("second send: %v, want ErrAlreadySent", err)
	}
	if n, j := len(f.messages(t, a, c.ID)), len(f.emailJobs(t)); n != 2 || j != 2 {
		t.Fatalf("after a second send: %d messages, %d jobs; want 2 and 2", n, j)
	}
	// Nor can a sent campaign be edited.
	if _, err := f.svc.Update(ctx, owner, c.ID, promoEmail(audience(gold))); !errors.Is(err, campaigns.ErrAlreadySent) {
		t.Fatalf("update after send: %v, want ErrAlreadySent", err)
	}
	// An email message is never in the WhatsApp queue, and cannot be marked.
	if err := f.svc.MarkMessage(ctx, owner, m.id, "sent"); !errors.Is(err, campaigns.ErrMessageNotQueued) {
		t.Fatalf("mark an email message: %v, want ErrMessageNotQueued", err)
	}
}

// TestConcurrentSendsSendOnce: two sends at once produce one set of messages and jobs.
func TestConcurrentSendsSendOnce(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	for _, n := range []string{"Ana", "Bea", "Cris"} {
		f.client(t, a, person{name: n, email: strings.ToLower(n) + "@x.test", tier: gold, consents: []string{"email"}})
	}
	c, err := f.svc.Create(ctx, owner, promoEmail(audience(gold)))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() { _, errs[i] = f.svc.Send(ctx, owner, c.ID) })
	}
	wg.Wait()
	ok, sent := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, campaigns.ErrAlreadySent):
			sent++
		default:
			t.Fatalf("send: %v", err)
		}
	}
	if ok != 1 || sent != 1 {
		t.Fatalf("%d sends succeeded and %d were already sent; want 1 and 1", ok, sent)
	}
	if n, j := len(f.messages(t, a, c.ID)), len(f.emailJobs(t)); n != 3 || j != 3 {
		t.Fatalf("%d messages, %d jobs; want 3 and 3", n, j)
	}
}

func TestSendWhatsAppQueue(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Bruno", phone: "+351912345678", tier: gold, consents: []string{"whatsapp"}})
	ana := f.client(t, a, person{name: "Ana", phone: "+447700900111", tier: gold, consents: []string{"whatsapp"}})
	f.client(t, a, person{name: "Carla", email: "carla@x.test", tier: gold, consents: []string{"whatsapp"}}) // no phone

	c, err := f.svc.Create(ctx, owner, campaigns.Input{
		Kind: "promo", Channel: "whatsapp", Name: "WhatsApp", Audience: audience(gold),
		Subject: "ignored for WhatsApp", Body: "Olá {name} & co",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Subject != "" {
		t.Fatalf("a WhatsApp campaign kept the subject %q", c.Subject)
	}
	p, err := f.svc.Preview(ctx, owner, c.ID)
	if err != nil || p.Eligible != 2 || p.Excluded.NoContact != 1 {
		t.Fatalf("preview = %+v, %v", p, err)
	}
	if p.Sample == nil || p.Sample.WaLink != "https://wa.me/447700900111?text=Ol%C3%A1%20Ana%20%26%20co" {
		t.Fatalf("sample = %+v", p.Sample)
	}
	s, err := f.svc.Send(ctx, owner, c.ID)
	if err != nil || s.Counts != (campaigns.Counts{Queued: 2}) {
		t.Fatalf("send = %+v, %v", s, err)
	}
	if j := f.emailJobs(t); len(j) != 0 {
		t.Fatalf("a WhatsApp send enqueued %d email jobs", len(j))
	}

	queue, err := f.svc.Queue(ctx, owner, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(queue) != 2 || queue[0].ClientName != "Ana" || queue[1].ClientName != "Bruno" {
		t.Fatalf("queue = %+v, want Ana then Bruno", queue)
	}
	first := queue[0]
	if first.ClientID != ana || first.Body != "Olá Ana & co" || first.Status != "queued" ||
		first.WaLink != "https://wa.me/447700900111?text=Ol%C3%A1%20Ana%20%26%20co" {
		t.Fatalf("Ana's queued message = %+v", first)
	}

	if err := f.svc.MarkMessage(ctx, owner, first.ID, "sent"); err != nil {
		t.Fatal(err)
	}
	queue, err = f.svc.Queue(ctx, owner, c.ID)
	if err != nil || len(queue) != 1 || queue[0].ClientName != "Bruno" {
		t.Fatalf("queue after marking Ana = %+v, %v", queue, err)
	}
	if err := f.svc.MarkMessage(ctx, owner, first.ID, "sent"); !errors.Is(err, campaigns.ErrMessageNotQueued) {
		t.Fatalf("marking again: %v, want ErrMessageNotQueued", err)
	}
	if err := f.svc.MarkMessage(ctx, owner, queue[0].ID, "failed"); !errors.Is(err, campaigns.ErrBadMessageStatus) {
		t.Fatalf("mark failed: %v, want ErrBadMessageStatus", err)
	}
	if err := f.svc.MarkMessage(ctx, owner, queue[0].ID, "skipped"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.MarkMessage(ctx, owner, uuid.New(), "sent"); !errors.Is(err, campaigns.ErrMessageNotFound) {
		t.Fatalf("mark an unknown message: %v, want ErrMessageNotFound", err)
	}
	g, err := f.svc.Get(ctx, owner, c.ID)
	if err != nil || g.Counts != (campaigns.Counts{Sent: 1, Skipped: 1}) {
		t.Fatalf("get = %+v, %v; want one sent, one skipped", g.Counts, err)
	}

	// Another studio sees neither the queue nor the messages.
	b := f.tenant(t, "bravo", "pt-PT")
	ownerB := f.member(t, b, "owner")
	if _, err := f.svc.Queue(ctx, ownerB, c.ID); !errors.Is(err, campaigns.ErrNotFound) {
		t.Fatalf("queue from bravo: %v, want ErrNotFound", err)
	}
	if err := f.svc.MarkMessage(ctx, ownerB, queue[0].ID, "sent"); !errors.Is(err, campaigns.ErrMessageNotFound) {
		t.Fatalf("mark from bravo: %v, want ErrMessageNotFound", err)
	}
}

// TestQueueDropsWithdrawnConsent: the queue is worked by hand, maybe days after the send.
// A client who withdrew WhatsApp consent in between is not shown, cannot be marked sent,
// can still be marked skipped, and is back after granting consent again.
func TestQueueDropsWithdrawnConsent(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	ana := f.client(t, a, person{name: "Ana", phone: "+447700900111", tier: gold, consents: []string{"whatsapp"}})
	bruno := f.client(t, a, person{name: "Bruno", phone: "+351912345678", tier: gold, consents: []string{"whatsapp"}})
	c, err := f.svc.Create(ctx, owner, campaigns.Input{Kind: "promo", Channel: "whatsapp", Name: "WhatsApp", Audience: audience(gold), Body: "Olá {name}"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Send(ctx, owner, c.ID); err != nil {
		t.Fatal(err)
	}
	queue, err := f.svc.Queue(ctx, owner, c.ID)
	if err != nil || len(queue) != 2 {
		t.Fatalf("queue = %+v, %v; want Ana and Bruno", queue, err)
	}
	anaMsg, brunoMsg := queue[0].ID, queue[1].ID

	f.consent(t, a, ana, "whatsapp", "withdrawn")
	f.consent(t, a, bruno, "whatsapp", "withdrawn")
	f.consent(t, a, bruno, "email", "granted") // another channel's consent changes nothing
	if queue, err = f.svc.Queue(ctx, owner, c.ID); err != nil || len(queue) != 0 {
		t.Fatalf("queue after withdrawals = %+v, %v; want empty", queue, err)
	}
	if err := f.svc.MarkMessage(ctx, owner, anaMsg, "sent"); !errors.Is(err, campaigns.ErrConsentWithdrawn) {
		t.Fatalf("mark sent after a withdrawal: %v, want ErrConsentWithdrawn", err)
	}
	if g, err := f.svc.Get(ctx, owner, c.ID); err != nil || g.Counts != (campaigns.Counts{Queued: 2}) {
		t.Fatalf("a refused mark wrote: counts %+v, %v", g.Counts, err)
	}
	if err := f.svc.MarkMessage(ctx, owner, brunoMsg, "skipped"); err != nil {
		t.Fatalf("mark skipped after a withdrawal: %v", err)
	}

	f.consent(t, a, ana, "whatsapp", "granted")
	queue, err = f.svc.Queue(ctx, owner, c.ID)
	if err != nil || len(queue) != 1 || queue[0].ID != anaMsg {
		t.Fatalf("queue after Ana granted again = %+v, %v; want Ana", queue, err)
	}
	if err := f.svc.MarkMessage(ctx, owner, anaMsg, "sent"); err != nil {
		t.Fatal(err)
	}
}

func TestGuestSpotCampaign(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	f.client(t, a, person{name: "Ana", email: "ana@x.test", tier: gold, consents: []string{"email"}})
	jan := func(d int) time.Time { return time.Date(2027, 1, d, 0, 0, 0, 0, time.UTC) }
	announced := f.spot(t, a, "Rui Tinta", "confirmed", true, jan(12), jan(20))
	quiet := f.spot(t, a, "Sara", "confirmed", false, jan(12), jan(20))

	in := campaigns.Input{
		Kind: "guest_spot", Channel: "email", Name: "Guest", Audience: audience(gold),
		Subject: "{guest} em guest spot", Body: "{guest} vem ao estúdio ({dates})", GuestSpotID: &announced,
	}
	c, err := f.svc.Create(ctx, owner, in)
	if err != nil {
		t.Fatal(err)
	}
	if c.GuestSpotID == nil || *c.GuestSpotID != announced {
		t.Fatalf("guest spot = %v, want %s", c.GuestSpotID, announced)
	}
	p, err := f.svc.Preview(ctx, owner, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Sample == nil || p.Sample.Subject != "Rui Tinta em guest spot" || p.Sample.Body != "Rui Tinta vem ao estúdio (12–20 jan.)" {
		t.Fatalf("sample = %+v", p.Sample)
	}

	in.GuestSpotID = &quiet
	if _, err := f.svc.Create(ctx, owner, in); !errors.Is(err, campaigns.ErrSpotNotAnnounceable) {
		t.Fatalf("a spot that is not announced: %v, want ErrSpotNotAnnounceable", err)
	}
	unknown := uuid.New()
	in.GuestSpotID = &unknown
	if _, err := f.svc.Create(ctx, owner, in); !errors.Is(err, campaigns.ErrSpotNotAnnounceable) {
		t.Fatalf("an unknown spot: %v, want ErrSpotNotAnnounceable", err)
	}
	in.GuestSpotID = nil
	if _, err := f.svc.Create(ctx, owner, in); !errors.Is(err, campaigns.ErrSpotNotAnnounceable) {
		t.Fatalf("no spot: %v, want ErrSpotNotAnnounceable", err)
	}

	// A spot cancelled after the draft was saved can no longer be sent.
	f.as(t, a, func(q *sqlc.Queries) error {
		_, err := q.CancelGuestSpot(ctx, announced)
		return err
	})
	if _, err := f.svc.Send(ctx, owner, c.ID); !errors.Is(err, campaigns.ErrSpotNotAnnounceable) {
		t.Fatalf("send with a cancelled spot: %v, want ErrSpotNotAnnounceable", err)
	}
	if g, err := f.svc.Get(ctx, owner, c.ID); err != nil || g.Status != campaigns.StatusDraft {
		t.Fatalf("after a refused send: %+v, %v; want a draft", g, err)
	}
}

func TestCreateValidation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a, b := f.tenant(t, "alpha", "pt-PT"), f.tenant(t, "bravo", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	foreign := f.tier(t, b, 3, "Gold", 10)

	for _, tc := range []struct {
		name string
		edit func(in *campaigns.Input)
		want error
	}{
		{"bad kind", func(in *campaigns.Input) { in.Kind = "flash" }, campaigns.ErrBadKind},
		{"bad channel", func(in *campaigns.Input) { in.Channel = "sms" }, campaigns.ErrBadChannel},
		{"blank name", func(in *campaigns.Input) { in.Name = "   " }, campaigns.ErrBadName},
		{"long name", func(in *campaigns.Input) { in.Name = strings.Repeat("é", 81) }, campaigns.ErrBadName},
		{"NUL in name", func(in *campaigns.Input) { in.Name = "a\x00b" }, campaigns.ErrBadName},
		{"newline in name", func(in *campaigns.Input) { in.Name = "a\nb" }, campaigns.ErrBadName},
		{"newline in subject", func(in *campaigns.Input) { in.Subject = "a\r\nBcc: x@y.test" }, campaigns.ErrBadSubject},
		{"NUL in body", func(in *campaigns.Input) { in.Body = "a\x00b" }, campaigns.ErrBadBody},
		{"email without subject", func(in *campaigns.Input) { in.Subject = "" }, campaigns.ErrBadSubject},
		{"long subject", func(in *campaigns.Input) { in.Subject = strings.Repeat("é", 201) }, campaigns.ErrBadSubject},
		{"blank body", func(in *campaigns.Input) { in.Body = " \n " }, campaigns.ErrBadBody},
		{"long body", func(in *campaigns.Input) { in.Body = strings.Repeat("é", 2001) }, campaigns.ErrBadBody},
		{"http link", func(in *campaigns.Input) { in.LinkURL = "http://x.test" }, campaigns.ErrBadLink},
		{"link without host", func(in *campaigns.Input) { in.LinkURL = "https://" }, campaigns.ErrBadLink},
		{"empty audience", func(in *campaigns.Input) { in.Audience = campaigns.Audience{} }, campaigns.ErrBadAudience},
		{"another studio's tier", func(in *campaigns.Input) { in.Audience = audience(foreign) }, campaigns.ErrBadAudience},
		{"unknown placeholder", func(in *campaigns.Input) { in.Body = "Olá {nome}" }, campaigns.ErrUnknownPlaceholder{Name: "nome"}},
		{"tier with untiered", func(in *campaigns.Input) { in.Audience.IncludeUntiered = true }, campaigns.ErrTierPlaceholderNeedsTiers},
		{"guest outside guest_spot", func(in *campaigns.Input) { in.Body = "{guest}" }, campaigns.ErrGuestPlaceholderNeedsSpot},
		{"link placeholder without link", func(in *campaigns.Input) { in.Body = "{link}" }, campaigns.ErrLinkNeeded},
		{"new_post without link", func(in *campaigns.Input) { in.Kind = "new_post" }, campaigns.ErrLinkNeeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := promoEmail(audience(gold))
			tc.edit(&in)
			if _, err := f.svc.Create(ctx, owner, in); !errors.Is(err, tc.want) {
				t.Fatalf("Create: %v, want %v", err, tc.want)
			}
		})
	}

	// Untiered alone is an audience; the name and fields are trimmed.
	in := promoEmail(campaigns.Audience{IncludeUntiered: true})
	in.Name, in.Subject, in.Body, in.LinkURL = "  Olá  ", " Olá ", " Olá {name}\r\n\n\tAté já ", " https://x.test/p "
	c, err := f.svc.Create(ctx, owner, in)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Olá" || c.Subject != "Olá" || c.Body != "Olá {name}\r\n\n\tAté já" || c.LinkURL != "https://x.test/p" || c.Status != campaigns.StatusDraft {
		t.Fatalf("created = %+v", c)
	}
}

// {discount} needs every tier of the audience, as stored, to give a discount: a 0% tier
// would read "0% de desconto". Create and update refuse it; preview and send check the
// tiers again, so a tier set to 0% after the save refuses there too. A tier deleted since
// the save reaches no one and is not held against the campaign.
func TestDiscountPlaceholderNeedsDiscount(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	bronze := f.tier(t, a, 1, "Bronze", 0)
	silver := f.tier(t, a, 2, "Silver", 5)
	gold := f.tier(t, a, 3, "Gold", 10)
	black := f.tier(t, a, 4, "Black", 15)

	if _, err := f.svc.Create(ctx, owner, promoEmail(audience(bronze, gold))); !errors.Is(err, campaigns.ErrDiscountPlaceholderNeedsDiscount) {
		t.Fatalf("create with Bronze (0%%) and {discount}: %v, want ErrDiscountPlaceholderNeedsDiscount", err)
	}
	subjectOnly := promoEmail(audience(bronze))
	subjectOnly.Subject, subjectOnly.Body = "{discount} para ti", "Olá {name}"
	if _, err := f.svc.Create(ctx, owner, subjectOnly); !errors.Is(err, campaigns.ErrDiscountPlaceholderNeedsDiscount) {
		t.Fatalf("create with {discount} in the subject: %v, want ErrDiscountPlaceholderNeedsDiscount", err)
	}
	tierOnly := promoEmail(audience(bronze, gold))
	tierOnly.Body = "Olá {name}, como cliente {tier} tens novidades."
	if _, err := f.svc.Create(ctx, owner, tierOnly); err != nil {
		t.Fatalf("create with Bronze and {tier} only: %v", err)
	}
	ok, err := f.svc.Create(ctx, owner, promoEmail(audience(gold, black)))
	if err != nil {
		t.Fatalf("create with Gold and Black: %v", err)
	}
	if _, err := f.svc.Update(ctx, owner, ok.ID, promoEmail(audience(bronze, gold))); !errors.Is(err, campaigns.ErrDiscountPlaceholderNeedsDiscount) {
		t.Fatalf("update to Bronze and Gold: %v, want ErrDiscountPlaceholderNeedsDiscount", err)
	}

	// Black is deleted after the save: it reaches no one, so nothing is refused.
	withSilver, err := f.svc.Create(ctx, owner, promoEmail(audience(silver, black)))
	if err != nil {
		t.Fatal(err)
	}
	f.as(t, a, func(q *sqlc.Queries) error { return q.DeleteVipTiersAbove(ctx, 3) })
	if _, err := f.svc.Preview(ctx, owner, withSilver.ID); err != nil {
		t.Fatalf("preview with a deleted tier: %v", err)
	}

	// Gold drops to 0% after the save: preview and send refuse, and nothing is enqueued.
	tx, err := f.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, a.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE vip_tiers SET discount_pct = 0 WHERE id = $1`, gold); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Preview(ctx, owner, ok.ID); !errors.Is(err, campaigns.ErrDiscountPlaceholderNeedsDiscount) {
		t.Fatalf("preview after Gold went to 0%%: %v, want ErrDiscountPlaceholderNeedsDiscount", err)
	}
	if _, err := f.svc.Send(ctx, owner, ok.ID); !errors.Is(err, campaigns.ErrDiscountPlaceholderNeedsDiscount) {
		t.Fatalf("send after Gold went to 0%%: %v, want ErrDiscountPlaceholderNeedsDiscount", err)
	}
	if n := len(f.emailJobs(t)); n != 0 {
		t.Fatalf("%d email jobs after a refused send, want 0", n)
	}
}

func TestUpdateListGet(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a, b := f.tenant(t, "alpha", "pt-PT"), f.tenant(t, "bravo", "pt-PT")
	owner, ownerB := f.member(t, a, "owner"), f.member(t, b, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)

	first, err := f.svc.Create(ctx, owner, promoEmail(audience(gold)))
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.svc.Create(ctx, owner, promoEmail(audience(gold)))
	if err != nil {
		t.Fatal(err)
	}
	in := promoEmail(audience(gold))
	in.Name, in.Channel = "Renamed", "whatsapp"
	u, err := f.svc.Update(ctx, owner, first.ID, in)
	if err != nil || u.Name != "Renamed" || u.Channel != campaigns.ChannelWhatsApp || u.Subject != "" {
		t.Fatalf("update = %+v, %v", u, err)
	}
	if _, err := f.svc.Update(ctx, owner, first.ID, campaigns.Input{Kind: "promo"}); !errors.Is(err, campaigns.ErrBadChannel) {
		t.Fatalf("update with a bad input: %v", err)
	}

	list, err := f.svc.List(ctx, owner)
	if err != nil || len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID || list[1].Name != "Renamed" {
		t.Fatalf("list = %+v, %v; want newest first", list, err)
	}
	g, err := f.svc.Get(ctx, owner, first.ID)
	if err != nil || g.Name != "Renamed" || len(g.Audience.TierIDs) != 1 || g.Audience.TierIDs[0] != gold {
		t.Fatalf("get = %+v, %v", g, err)
	}

	// Another studio: nothing exists.
	if l, err := f.svc.List(ctx, ownerB); err != nil || len(l) != 0 {
		t.Fatalf("bravo's list = %+v, %v", l, err)
	}
	if _, err := f.svc.Get(ctx, ownerB, first.ID); !errors.Is(err, campaigns.ErrNotFound) {
		t.Fatalf("get from bravo: %v, want ErrNotFound", err)
	}
	if _, err := f.svc.Update(ctx, ownerB, first.ID, promoEmail(campaigns.Audience{IncludeUntiered: true})); !errors.Is(err, campaigns.ErrNotFound) {
		t.Fatalf("update from bravo: %v, want ErrNotFound", err)
	}
	for name, fn := range map[string]func() error{
		"preview": func() error { _, err := f.svc.Preview(ctx, ownerB, first.ID); return err },
		"send":    func() error { _, err := f.svc.Send(ctx, ownerB, first.ID); return err },
	} {
		if err := fn(); !errors.Is(err, campaigns.ErrNotFound) {
			t.Fatalf("%s from bravo: %v, want ErrNotFound", name, err)
		}
	}
	if _, err := f.svc.Get(ctx, owner, uuid.New()); !errors.Is(err, campaigns.ErrNotFound) {
		t.Fatalf("get unknown: %v", err)
	}
}

func TestDefaults(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	pt, en := f.tenant(t, "alpha", "pt-PT"), f.tenant(t, "bravo", "en")
	ownerPT, ownerEN := f.member(t, pt, "owner"), f.member(t, en, "owner")

	tp, err := f.svc.Defaults(ctx, ownerPT, "promo", "email")
	if err != nil || tp.Subject == "" || !strings.Contains(tp.Body, "{discount}") {
		t.Fatalf("pt-PT promo email = %+v, %v", tp, err)
	}
	te, err := f.svc.Defaults(ctx, ownerEN, "promo", "email")
	if err != nil || te.Body == tp.Body {
		t.Fatalf("en promo email = %+v, %v; want English, not the pt-PT text", te, err)
	}
	tw, err := f.svc.Defaults(ctx, ownerPT, "guest_spot", "whatsapp")
	if err != nil || tw.Subject != "" || !strings.Contains(tw.Body, "{guest}") {
		t.Fatalf("pt-PT guest_spot whatsapp = %+v, %v", tw, err)
	}
	if _, err := f.svc.Defaults(ctx, ownerPT, "flash", "email"); !errors.Is(err, campaigns.ErrBadKind) {
		t.Fatalf("bad kind: %v", err)
	}
	if _, err := f.svc.Defaults(ctx, ownerPT, "promo", "sms"); !errors.Is(err, campaigns.ErrBadChannel) {
		t.Fatalf("bad channel: %v", err)
	}
}

// waCampaign creates and sends a WhatsApp campaign to tier whose body is body.
func (f fixture) waCampaign(t *testing.T, owner tenancy.Principal, tier uuid.UUID, body string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	c, err := f.svc.Create(ctx, owner, campaigns.Input{Kind: "promo", Channel: "whatsapp", Name: "WhatsApp", Audience: audience(tier), Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Send(ctx, owner, c.ID); err != nil {
		t.Fatal(err)
	}
	return c.ID
}

func (f fixture) linkRows(t *testing.T, clientID uuid.UUID) int {
	t.Helper()
	var n int
	if err := f.d.Owner.QueryRow(context.Background(), `SELECT count(*) FROM client_links WHERE client_id = $1`, clientID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestWhatsAppBodyKeepsPlaceholder: sending mints nothing; the stored body, the queue and
// the stored wa.me link never carry a token.
func TestWhatsAppBodyKeepsPlaceholder(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	ana := f.client(t, a, person{name: "Ana", phone: "+447700900111", tier: gold, consents: []string{"whatsapp"}})
	id := f.waCampaign(t, owner, gold, "Olá {name}, a tua página: {page}")

	msgs := f.messages(t, a, id)
	if len(msgs) != 1 || msgs[0].body == nil || *msgs[0].body != "Olá Ana, a tua página: {page}" {
		t.Fatalf("messages = %+v, want the body with {page} unrendered", msgs)
	}
	if msgs[0].waLink != nil && strings.Contains(*msgs[0].waLink, "/c/") {
		t.Errorf("stored wa_link %q carries a link", *msgs[0].waLink)
	}
	q, err := f.svc.Queue(ctx, owner, id)
	if err != nil || len(q) != 1 || q[0].Body != "Olá Ana, a tua página: {page}" {
		t.Fatalf("queue = %+v, %v", q, err)
	}
	if n := f.linkRows(t, ana); n != 0 {
		t.Errorf("sending minted %d links, want 0", n)
	}
}

// waText is the text a wa.me link opens the chat with.
func waText(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil || u.Host != "wa.me" {
		t.Fatalf("waLink %q: %v", link, err)
	}
	return u.Query().Get("text")
}

func TestOpenMessageMintsEachTime(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	ana := f.client(t, a, person{name: "Ana", phone: "+447700900111", tier: gold, consents: []string{"whatsapp"}})
	id := f.waCampaign(t, owner, gold, "Olá {name}, {page}")
	other := f.waCampaign(t, owner, gold, "Outra")
	msg := f.messages(t, a, id)[0].id

	var tokens []string
	for range 2 {
		link, err := f.svc.OpenMessage(ctx, owner, id, msg)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(link, "https://wa.me/447700900111?text=") || strings.Contains(link, "+") || strings.Contains(link, "{page}") || strings.Contains(link, "%7Bpage%7D") {
			t.Fatalf("waLink = %q", link)
		}
		text := waText(t, link)
		g := pageLink.FindStringSubmatch(text)
		if g == nil || !strings.HasPrefix(text, "Olá Ana, http://localhost:5173/c/") {
			t.Fatalf("text = %q, want the personal link", text)
		}
		var client uuid.UUID
		if err := f.d.Owner.QueryRow(ctx, `SELECT client_id FROM client_links WHERE token_hash = $1`, token.Hash(g[1])).Scan(&client); err != nil || client != ana {
			t.Fatalf("link row: client %s, %v; want Ana", client, err)
		}
		tokens = append(tokens, g[1])
	}
	if tokens[0] == tokens[1] {
		t.Error("two opens returned the same token")
	}
	if n := f.linkRows(t, ana); n != 2 {
		t.Errorf("client_links rows = %d, want 2", n)
	}
	if m := f.messages(t, a, id)[0]; *m.body != "Olá Ana, {page}" || (m.waLink != nil && strings.Contains(*m.waLink, tokens[0])) {
		t.Errorf("stored message changed: %+v", m)
	}
	for _, tok := range tokens {
		var n int
		if err := f.d.Owner.QueryRow(ctx, `SELECT count(*) FROM campaign_messages WHERE body LIKE '%'||$1||'%' OR wa_link LIKE '%'||$1||'%'`, tok).Scan(&n); err != nil || n != 0 {
			t.Errorf("raw token stored in campaign_messages (%d, %v)", n, err)
		}
	}

	// Another campaign of the studio, another studio, an unknown message.
	if _, err := f.svc.OpenMessage(ctx, owner, other, msg); !errors.Is(err, campaigns.ErrMessageNotFound) {
		t.Errorf("another campaign's message: %v, want ErrMessageNotFound", err)
	}
	b := f.tenant(t, "bravo", "pt-PT")
	ownerB := f.member(t, b, "owner")
	if _, err := f.svc.OpenMessage(ctx, ownerB, id, msg); !errors.Is(err, campaigns.ErrNotFound) {
		t.Errorf("another studio's campaign: %v, want ErrNotFound", err)
	}
	cb := f.waCampaign(t, ownerB, f.tier(t, b, 3, "Gold", 10), "x")
	if _, err := f.svc.OpenMessage(ctx, ownerB, cb, msg); !errors.Is(err, campaigns.ErrMessageNotFound) {
		t.Errorf("another studio's message: %v, want ErrMessageNotFound", err)
	}
	if _, err := f.svc.OpenMessage(ctx, owner, id, uuid.New()); !errors.Is(err, campaigns.ErrMessageNotFound) {
		t.Errorf("unknown message: %v, want ErrMessageNotFound", err)
	}
	if n := f.linkRows(t, ana); n != 2 {
		t.Errorf("failed opens minted links: %d rows, want 2", n)
	}
	// Withdrawn consent: no link, no wa.me.
	f.consent(t, a, ana, "whatsapp", "withdrawn")
	if _, err := f.svc.OpenMessage(ctx, owner, id, msg); !errors.Is(err, campaigns.ErrConsentWithdrawn) {
		t.Errorf("withdrawn: %v, want ErrConsentWithdrawn", err)
	}
	if n := f.linkRows(t, ana); n != 2 {
		t.Errorf("withdrawn open minted a link: %d rows", n)
	}
}

// A message that is not a queued WhatsApp message with a phone is refused as
// ErrMessageNotQueued, and mints no link.
func TestOpenMessageNotQueuedMintsNothing(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha", "pt-PT")
	owner := f.member(t, a, "owner")
	gold := f.tier(t, a, 3, "Gold", 10)
	ana := f.client(t, a, person{name: "Ana", phone: "+447700900111", tier: gold, consents: []string{"whatsapp"}})
	bia := f.client(t, a, person{name: "Bia", phone: "+447700900222", tier: gold, consents: []string{"whatsapp"}})
	id := f.waCampaign(t, owner, gold, "Olá {name}, {page}")
	var anaMsg, biaMsg uuid.UUID
	for _, m := range f.messages(t, a, id) {
		switch m.client {
		case ana:
			anaMsg = m.id
		case bia:
			biaMsg = m.id
		}
	}
	// Already sent: the message is no longer queued.
	if err := f.svc.MarkMessage(ctx, owner, anaMsg, campaigns.MessageSent); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.OpenMessage(ctx, owner, id, anaMsg); !errors.Is(err, campaigns.ErrMessageNotQueued) {
		t.Errorf("sent message: %v, want ErrMessageNotQueued", err)
	}
	// The client has no phone (any more).
	tx, err := f.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, a.String()); err != nil {
		t.Fatal(err)
	}
	if tag, err := tx.Exec(ctx, `UPDATE clients SET phone_e164 = NULL WHERE id = $1`, bia); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("clear phone: %v, %v", tag, err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.OpenMessage(ctx, owner, id, biaMsg); !errors.Is(err, campaigns.ErrMessageNotQueued) {
		t.Errorf("message with no phone: %v, want ErrMessageNotQueued", err)
	}
	if n := f.linkRows(t, ana) + f.linkRows(t, bia); n != 0 {
		t.Errorf("refused opens minted %d links, want 0", n)
	}
}
