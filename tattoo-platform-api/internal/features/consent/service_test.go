package consent_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/consent"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
	"tt-platform-api/internal/platform/token"
)

type fixture struct {
	d   testdb.DB
	sys *rls.Runner // the owner pool, for setup as the system scope
	svc *consent.Service
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	d := testdb.New(t)
	return fixture{d: d, sys: rls.New(d.Owner), svc: consent.NewService(rls.New(d.Runtime))}
}

func (f fixture) tenant(t *testing.T, slug string) uuid.UUID {
	t.Helper()
	tn, err := sqlc.New(f.d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{Slug: slug, Name: "Studio " + slug, DefaultLocale: "pt-PT"})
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

// client creates a client of tenantID, assigned to assignee unless it is uuid.Nil.
func (f fixture) client(t *testing.T, tenantID, assignee uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id := uuid.New()
	if err := f.sys.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		if assignee != uuid.Nil {
			if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: tenantID, ClientID: id, UserID: assignee}); err != nil {
				return err
			}
		}
		_, err := q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{TenantID: tenantID, ID: id, Name: "Client", Email: ptr("client-" + id.String() + "@example.test")})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// mint mints an unsubscribe token for client's channel, as a campaign send would, in the
// studio's system scope, and returns the raw token.
func (f fixture) mint(t *testing.T, tenantID, clientID uuid.UUID, channel consent.Channel) string {
	t.Helper()
	ctx := context.Background()
	var raw string
	if err := rls.New(f.d.Runtime).WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		var err error
		raw, err = consent.MintUnsubscribe(ctx, q, tenantID, clientID, channel)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return raw
}

// withdrawals returns client's withdrawn rows for channel, as the system scope.
func (f fixture) withdrawals(t *testing.T, tenantID, clientID uuid.UUID, channel consent.Channel) []sqlc.Consent {
	t.Helper()
	ctx := context.Background()
	var out []sqlc.Consent
	if err := f.sys.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		rows, err := q.ListClientConsents(ctx, clientID)
		for i := range rows {
			if rows[i].Channel == string(channel) && rows[i].Status == string(consent.StatusWithdrawn) {
				out = append(out, rows[i])
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// usedAt is the token's used_at, read on the owner pool (unsubscribe_tokens is global).
func (f fixture) usedAt(t *testing.T, raw string) *time.Time {
	t.Helper()
	var at *time.Time
	if err := f.d.Owner.QueryRow(context.Background(), `SELECT used_at FROM unsubscribe_tokens WHERE token_hash = $1`, token.Hash(raw)).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

func ptr(s string) *string { return &s }

func TestRecordValidation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha")
	owner := f.member(t, a, "owner")
	c := f.client(t, a, uuid.Nil)

	for _, tc := range []struct {
		name                   string
		channel, status, proof string
		want                   error
	}{
		{"bad channel", "sms", "granted", "Paper form", consent.ErrBadChannel},
		{"empty channel", "", "granted", "Paper form", consent.ErrBadChannel},
		{"bad status", "email", "maybe", "Paper form", consent.ErrBadStatus},
		{"short proof", "email", "granted", "ab", consent.ErrBadProof},
		{"padded short proof", "email", "granted", "   ab   ", consent.ErrBadProof},
		{"long proof", "email", "granted", strings.Repeat("é", 501), consent.ErrBadProof},
		{"invalid UTF-8", "email", "granted", "ab\xff", consent.ErrBadProof},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.svc.Record(ctx, owner, c, tc.channel, tc.status, tc.proof); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
	if h, err := f.svc.History(ctx, owner, c); err != nil || len(h) != 0 {
		t.Fatalf("history after refusals: %d records, err %v; want none", len(h), err)
	}

	// The limits themselves pass: 3 and 500 characters, counted after trimming.
	r, err := f.svc.Record(ctx, owner, c, "email", "granted", "  abc  ")
	if err != nil {
		t.Fatal(err)
	}
	if r.Proof != "abc" || r.WordingVersion != consent.WordingVersion || r.RecordedBy == nil || *r.RecordedBy != owner.UserID {
		t.Fatalf("record = %+v; want proof abc, wording %s, recorded by the owner", r, consent.WordingVersion)
	}
	if _, err := f.svc.Record(ctx, owner, c, "whatsapp", "granted", strings.Repeat("é", 500)); err != nil {
		t.Fatalf("500-character proof: %v", err)
	}
}

func TestCurrentLatestWins(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha")
	owner := f.member(t, a, "owner")
	c := f.client(t, a, uuid.Nil)

	cur, err := f.svc.Current(ctx, owner, c)
	if err != nil || len(cur) != 0 {
		t.Fatalf("current before any record: %v, err %v; want none", cur, err)
	}
	// Each Record is its own transaction, so each row has its own created_at.
	for _, step := range []struct{ channel, status string }{
		{"email", "granted"}, {"whatsapp", "granted"}, {"email", "withdrawn"},
	} {
		if _, err := f.svc.Record(ctx, owner, c, step.channel, step.status, "Paper form, 10/12"); err != nil {
			t.Fatal(err)
		}
	}
	cur, err = f.svc.Current(ctx, owner, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(cur) != 2 || cur[consent.ChannelEmail].Status != consent.StatusWithdrawn || cur[consent.ChannelWhatsApp].Status != consent.StatusGranted {
		t.Fatalf("current = %+v; want email withdrawn, whatsapp granted", cur)
	}
	if _, err := f.svc.Record(ctx, owner, c, "email", "granted", "Asked again at the desk"); err != nil {
		t.Fatal(err)
	}
	if cur, err = f.svc.Current(ctx, owner, c); err != nil || cur[consent.ChannelEmail].Status != consent.StatusGranted {
		t.Fatalf("current email after a new grant = %+v (err %v); want granted", cur[consent.ChannelEmail], err)
	}

	h, err := f.svc.History(ctx, owner, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 4 || h[0].Proof != "Asked again at the desk" || h[3].Channel != consent.ChannelEmail || h[3].Status != consent.StatusGranted {
		t.Fatalf("history = %+v; want 4 records, newest first", h)
	}
	for i := 1; i < len(h); i++ {
		if h[i].CreatedAt.After(h[i-1].CreatedAt) {
			t.Fatalf("history is not newest first: %v after %v", h[i].CreatedAt, h[i-1].CreatedAt)
		}
	}
}

func TestConsentGuestScope(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a, b := f.tenant(t, "alpha"), f.tenant(t, "bravo")
	guest := f.member(t, a, "guest")
	ownerB := f.member(t, b, "owner")
	mine := f.client(t, a, guest.UserID)
	theirs := f.client(t, a, uuid.Nil)

	for name, c := range map[string]uuid.UUID{"unassigned": theirs, "unknown": uuid.New()} {
		if _, err := f.svc.Record(ctx, guest, c, "email", "granted", "Paper form"); !errors.Is(err, consent.ErrNotFound) {
			t.Errorf("guest records on %s client: err = %v, want ErrNotFound", name, err)
		}
		if _, err := f.svc.Current(ctx, guest, c); !errors.Is(err, consent.ErrNotFound) {
			t.Errorf("guest reads current of %s client: err = %v, want ErrNotFound", name, err)
		}
		if _, err := f.svc.History(ctx, guest, c); !errors.Is(err, consent.ErrNotFound) {
			t.Errorf("guest reads history of %s client: err = %v, want ErrNotFound", name, err)
		}
	}
	if _, err := f.svc.Record(ctx, ownerB, mine, "email", "granted", "Paper form"); !errors.Is(err, consent.ErrNotFound) {
		t.Errorf("another studio records on this studio's client: err = %v, want ErrNotFound", err)
	}

	r, err := f.svc.Record(ctx, guest, mine, "email", "granted", "Paper form")
	if err != nil {
		t.Fatalf("guest records on their own client: %v", err)
	}
	if r.RecordedBy == nil || *r.RecordedBy != guest.UserID {
		t.Fatalf("recordedBy = %v, want the guest", r.RecordedBy)
	}
	if cur, err := f.svc.Current(ctx, guest, mine); err != nil || cur[consent.ChannelEmail].Status != consent.StatusGranted {
		t.Fatalf("guest reads current of own client: %+v, err %v", cur, err)
	}
}

func TestUnsubscribeGetDoesNotAct(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha")
	c := f.client(t, a, uuid.Nil)
	raw := f.mint(t, a, c, consent.ChannelEmail)

	for range 2 {
		u, err := f.svc.LookupUnsubscribe(ctx, raw)
		if err != nil {
			t.Fatal(err)
		}
		if u != (consent.Unsubscribe{StudioName: "Studio alpha", Channel: consent.ChannelEmail, Done: false}) {
			t.Fatalf("lookup = %+v; want Studio alpha, email, not done", u)
		}
	}
	if n := len(f.withdrawals(t, a, c, consent.ChannelEmail)); n != 0 {
		t.Fatalf("%d withdrawn rows after two GETs, want 0", n)
	}
	if at := f.usedAt(t, raw); at != nil {
		t.Fatalf("used_at = %v after two GETs, want null", at)
	}
}

func TestUnsubscribeIdempotent(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha")
	owner := f.member(t, a, "owner")
	c := f.client(t, a, uuid.Nil)
	if _, err := f.svc.Record(ctx, owner, c, "email", "granted", "Paper form"); err != nil {
		t.Fatal(err)
	}
	raw := f.mint(t, a, c, consent.ChannelEmail)

	for i := range 2 {
		u, err := f.svc.Unsubscribe(ctx, raw)
		if err != nil {
			t.Fatal(err)
		}
		if !u.Done || u.StudioName != "Studio alpha" || u.Channel != consent.ChannelEmail {
			t.Fatalf("unsubscribe %d = %+v; want done", i+1, u)
		}
	}
	rows := f.withdrawals(t, a, c, consent.ChannelEmail)
	if len(rows) != 1 {
		t.Fatalf("%d withdrawn rows after two POSTs, want 1", len(rows))
	}
	w := rows[0]
	if w.Proof != consent.ProofUnsubscribeLink || w.RecordedBy != nil || w.WordingVersion != consent.WordingVersion {
		t.Fatalf("withdrawn row = %+v; want proof %s, no recorder, wording %s", w, consent.ProofUnsubscribeLink, consent.WordingVersion)
	}
	if f.usedAt(t, raw) == nil {
		t.Fatal("used_at is null after unsubscribing")
	}
	if u, err := f.svc.LookupUnsubscribe(ctx, raw); err != nil || !u.Done {
		t.Fatalf("lookup after unsubscribe = %+v (err %v); want done", u, err)
	}
	// Only that channel.
	if cur, err := f.svc.Current(ctx, owner, c); err != nil || len(cur) != 1 || cur[consent.ChannelEmail].Status != consent.StatusWithdrawn {
		t.Fatalf("current = %+v (err %v); want only email, withdrawn", cur, err)
	}
}

// TestUnsubscribeIsPerChannel: a link withdraws its own channel's consent and no other.
func TestUnsubscribeIsPerChannel(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha")
	owner := f.member(t, a, "owner")
	c := f.client(t, a, uuid.Nil)
	for _, ch := range []string{"email", "whatsapp"} {
		if _, err := f.svc.Record(ctx, owner, c, ch, "granted", "Paper form"); err != nil {
			t.Fatal(err)
		}
	}
	email, whatsapp := f.mint(t, a, c, consent.ChannelEmail), f.mint(t, a, c, consent.ChannelWhatsApp)

	u, err := f.svc.Unsubscribe(ctx, whatsapp)
	if err != nil || !u.Done || u.Channel != consent.ChannelWhatsApp {
		t.Fatalf("unsubscribe whatsapp = %+v (err %v); want whatsapp, done", u, err)
	}
	if n := len(f.withdrawals(t, a, c, consent.ChannelWhatsApp)); n != 1 {
		t.Fatalf("%d whatsapp withdrawals, want 1", n)
	}
	if n := len(f.withdrawals(t, a, c, consent.ChannelEmail)); n != 0 {
		t.Fatalf("%d email withdrawals, want 0", n)
	}
	if u, err := f.svc.LookupUnsubscribe(ctx, email); err != nil || u.Done {
		t.Fatalf("lookup email = %+v (err %v); want not done", u, err)
	}
	if cur, err := f.svc.Current(ctx, owner, c); err != nil || cur[consent.ChannelEmail].Status != consent.StatusGranted {
		t.Fatalf("current = %+v (err %v); want email still granted", cur, err)
	}
}

// TestUnsubscribeConcurrent: two POSTs of one token at once write one withdrawn row. The
// token row is locked first, so both POSTs queue on it and run one after the other; the
// second then reads the first one's withdrawal. A POST that read the current consent
// before taking the lock would write a second row here.
func TestUnsubscribeConcurrent(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha")
	c := f.client(t, a, uuid.Nil)
	raw := f.mint(t, a, c, consent.ChannelEmail)

	lock, err := f.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback(ctx) }()
	if _, err := lock.Exec(ctx, `SELECT 1 FROM unsubscribe_tokens WHERE token_hash = $1 FOR UPDATE`, token.Hash(raw)); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	results := make([]consent.Unsubscribe, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Go(func() { results[i], errs[i] = f.svc.Unsubscribe(ctx, raw) })
	}
	// Wait until both POSTs are queued on the lock, then release it.
	deadline := time.Now().Add(30 * time.Second)
	for {
		var waiting int
		if err := f.d.Owner.QueryRow(ctx, `SELECT count(*) FROM pg_locks l JOIN pg_stat_activity a ON a.pid = l.pid
			WHERE NOT l.granted AND a.datname = current_database()`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting >= 2 {
			break
		}
		if time.Now().After(deadline) {
			_ = lock.Rollback(ctx)
			wg.Wait()
			t.Fatalf("only %d POSTs waiting on the token lock after 30s", waiting)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()

	for i := range 2 {
		if errs[i] != nil || !results[i].Done {
			t.Fatalf("POST %d: %+v, err %v; want done", i+1, results[i], errs[i])
		}
	}
	if n := len(f.withdrawals(t, a, c, consent.ChannelEmail)); n != 1 {
		t.Fatalf("%d withdrawn rows after two concurrent POSTs, want 1", n)
	}
}

// TestUnsubscribeAfterRegrant: done follows the client's current consent, not the token.
// A client who unsubscribed and then granted consent again sees an old link as not done,
// and following it withdraws again.
func TestUnsubscribeAfterRegrant(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha")
	owner := f.member(t, a, "owner")
	c := f.client(t, a, uuid.Nil)
	raw := f.mint(t, a, c, consent.ChannelEmail)

	if _, err := f.svc.Unsubscribe(ctx, raw); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Record(ctx, owner, c, "email", "granted", "Asked again at the desk"); err != nil {
		t.Fatal(err)
	}
	if u, err := f.svc.LookupUnsubscribe(ctx, raw); err != nil || u.Done {
		t.Fatalf("lookup after a new grant = %+v (err %v); want not done", u, err)
	}
	if u, err := f.svc.Unsubscribe(ctx, raw); err != nil || !u.Done {
		t.Fatalf("unsubscribe after a new grant = %+v (err %v); want done", u, err)
	}
	if n := len(f.withdrawals(t, a, c, consent.ChannelEmail)); n != 2 {
		t.Fatalf("%d withdrawn rows, want 2 (before and after the new grant)", n)
	}
	if cur, err := f.svc.Current(ctx, owner, c); err != nil || cur[consent.ChannelEmail].Status != consent.StatusWithdrawn {
		t.Fatalf("current = %+v (err %v); want email withdrawn", cur, err)
	}
}

func TestUnsubscribeUnknownToken(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	unknown, _ := token.New()
	for _, raw := range []string{unknown, "", "not-a-token", strings.Repeat("A", 500)} {
		if _, err := f.svc.LookupUnsubscribe(ctx, raw); !errors.Is(err, consent.ErrTokenNotFound) {
			t.Errorf("lookup %q: err = %v, want ErrTokenNotFound", raw, err)
		}
		if _, err := f.svc.Unsubscribe(ctx, raw); !errors.Is(err, consent.ErrTokenNotFound) {
			t.Errorf("unsubscribe %q: err = %v, want ErrTokenNotFound", raw, err)
		}
	}
}

// TestMintUnsubscribeRefusesAnotherStudiosClient: a token names a client of its own studio.
func TestMintUnsubscribeRefusesAnotherStudiosClient(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a, b := f.tenant(t, "alpha"), f.tenant(t, "bravo")
	c := f.client(t, a, uuid.Nil)
	err := rls.New(f.d.Runtime).WithTenant(ctx, rls.System(b), func(q *sqlc.Queries) error {
		_, err := consent.MintUnsubscribe(ctx, q, b, c, consent.ChannelEmail)
		return err
	})
	if err == nil {
		t.Fatal("minted a bravo token for an alpha client, want an error")
	}
}

// An insights consent row (the visitor's own, written by the insights feature) is not the
// consent feature's: its staff lists name email and whatsapp only, as the API enum does.
func TestInsightsConsentNotListed(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.tenant(t, "alpha")
	owner := f.member(t, a, "owner")
	c := f.client(t, a, uuid.Nil)
	if _, err := f.svc.Record(ctx, owner, c, "email", "granted", "Paper form, 10/12"); err != nil {
		t.Fatal(err)
	}
	if err := f.sys.WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
		_, err := q.InsertConsent(ctx, sqlc.InsertConsentParams{
			TenantID: a, ClientID: c, Channel: "insights", Status: "granted",
			Proof: "personal link of 2026-12-17, notice insights-v1, 2026-12-17T10:00:00Z", WordingVersion: "insights-v1",
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	cur, err := f.svc.Current(ctx, owner, c)
	if err != nil || len(cur) != 1 || cur[consent.ChannelEmail].Status != consent.StatusGranted {
		t.Fatalf("current = %+v, err %v; want email only", cur, err)
	}
	h, err := f.svc.History(ctx, owner, c)
	if err != nil || len(h) != 1 || h[0].Channel != consent.ChannelEmail {
		t.Fatalf("history = %+v, err %v; want the email record only", h, err)
	}
}
