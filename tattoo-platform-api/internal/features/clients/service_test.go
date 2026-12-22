package clients_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/clients"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// now is the service clock in these tests: inside the active guest's window.
var now = time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)

// world is two studios over a migrated database. Studio A has an owner, an artist, an
// assistant and a guest whose confirmed spot is active at now; B has an owner.
type world struct {
	d                                testdb.DB
	svc                              *clients.Service
	a, b                             uuid.UUID
	owner, artist, assistant, guest  tenancy.Principal
	ownerB                           tenancy.Principal
	ownerEmail, artistEmail, guestEm string
}

func newWorld(t *testing.T) world {
	t.Helper()
	d := testdb.New(t)
	w := world{d: d, svc: clients.NewService(rls.New(d.Runtime), func() time.Time { return now })}
	w.a, w.b = w.tenant(t, "alpha"), w.tenant(t, "bravo")
	w.ownerEmail, w.artistEmail, w.guestEm = "owner@alpha.test", "artist@alpha.test", "guest@elsewhere.test"
	w.owner = w.member(t, w.a, w.ownerEmail, "owner")
	w.artist = w.member(t, w.a, w.artistEmail, "artist")
	w.assistant = w.member(t, w.a, "assistant@alpha.test", "assistant")
	w.guest = w.member(t, w.a, w.guestEm, "guest")
	w.guest.GuestActive = true
	w.spot(t, w.a, w.guest.UserID, "2026-10-12", "2026-10-20", true)
	w.ownerB = w.member(t, w.b, "owner@bravo.test", "owner")
	return w
}

func (w world) tenant(t *testing.T, slug string) uuid.UUID {
	t.Helper()
	tn, err := sqlc.New(w.d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{Slug: slug, Name: slug, DefaultLocale: "pt-PT"})
	if err != nil {
		t.Fatal(err)
	}
	return tn.ID
}

// member creates a user with email (or reuses it) and makes them role at tenant.
func (w world) member(t *testing.T, tenant uuid.UUID, email, role string) tenancy.Principal {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(w.d.Owner)
	id, err := q.EnsureUserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: tenant, Role: role}); err != nil {
		t.Fatal(err)
	}
	return tenancy.Principal{UserID: id, TenantID: tenant, Role: role}
}

// spot gives user a spot at tenant from startsOn to endsOn, confirmed by the guest
// themselves when confirmed is true.
func (w world) spot(t *testing.T, tenant, user uuid.UUID, startsOn, endsOn string, confirmed bool) {
	t.Helper()
	ctx := context.Background()
	r := rls.New(w.d.Owner)
	var id uuid.UUID
	err := r.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
		s, err := q.CreateGuestSpot(ctx, sqlc.CreateGuestSpotParams{
			TenantID: tenant, UserID: user, GuestName: "Guest", StartsOn: day(t, startsOn), EndsOn: day(t, endsOn),
		})
		id = s.ID
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !confirmed {
		return
	}
	err = r.WithTenant(ctx, rls.Scope{TenantID: tenant, UserID: user, Role: rls.RoleGuestInactive}, func(q *sqlc.Queries) error {
		_, err := q.AcceptGuestSpot(ctx, id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func day(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (w world) create(t *testing.T, p tenancy.Principal, in clients.ClientInput) clients.Client {
	t.Helper()
	c, err := w.svc.Create(context.Background(), p, in)
	if err != nil {
		t.Fatalf("create %q as %s: %v", in.Name, p.Role, err)
	}
	return c
}

// assignees reads client_artists for client in the system scope.
func (w world) assignees(t *testing.T, tenant, client uuid.UUID) []uuid.UUID {
	t.Helper()
	var out []uuid.UUID
	err := rls.New(w.d.Owner).WithTenant(context.Background(), rls.System(tenant), func(q *sqlc.Queries) error {
		rows, err := q.ListClientArtists(context.Background(), client)
		for _, r := range rows {
			out = append(out, r.UserID)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func names(cs []clients.Client) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

func isInvalid(err error, field string) bool {
	var inv clients.ErrInvalid
	return errors.As(err, &inv) && inv.Field == field
}

// TestCreateNormalisesContact pins Review Focus 5 end to end: the stored form, blank
// optional fields stored as none, and a 422-worthy error naming each bad field.
func TestCreateNormalisesContact(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	c := w.create(t, w.owner, clients.ClientInput{
		Name: "  Ana Sousa ", Email: ptr(" Ana@Example.COM "), Phone: ptr("+351 912 345 678"),
		Instagram: ptr("@Ana.Tattoo"), Locale: ptr("en"), Source: ptr("walk_in"),
	})
	if c.Name != "Ana Sousa" || str(c.Email) != "ana@example.com" || str(c.Phone) != "+351912345678" ||
		str(c.Instagram) != "ana.tattoo" || str(c.Locale) != "en" || str(c.Source) != "walk_in" || c.CreatedAt.IsZero() {
		t.Fatalf("stored %+v", c)
	}
	c = w.create(t, w.owner, clients.ClientInput{Name: "Bea", Phone: ptr("(+44) 7700-900123"), Email: ptr("  "), Instagram: ptr(""), Locale: ptr(""), Source: ptr("")})
	if str(c.Phone) != "+447700900123" || c.Email != nil || c.Instagram != nil || c.Locale != nil || c.Source != nil {
		t.Fatalf("blank optional fields: %+v", c)
	}

	for _, tc := range []struct {
		field string
		in    clients.ClientInput
	}{
		{"name", clients.ClientInput{Name: "   "}},
		{"email", clients.ClientInput{Name: "X", Email: ptr("a b@c.com")}},
		{"phone", clients.ClientInput{Name: "X", Phone: ptr("912345678")}},
		{"instagramHandle", clients.ClientInput{Name: "X", Instagram: ptr("ana-tattoo")}},
		{"locale", clients.ClientInput{Name: "X", Locale: ptr("pt-BR")}},
		{"source", clients.ClientInput{Name: "X", Source: ptr("tiktok")}},
	} {
		if _, err := w.svc.Create(ctx, w.owner, tc.in); !isInvalid(err, tc.field) {
			t.Errorf("%s: err = %v, want ErrInvalid{%s}", tc.field, err, tc.field)
		}
	}
	if _, n, _ := w.svc.List(ctx, w.owner, ""); n != 2 {
		t.Fatalf("%d clients after the invalid creates, want 2", n)
	}
}

func TestCreateClientDuplicateEmailCaseInsensitive(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	w.create(t, w.owner, clients.ClientInput{Name: "Ana", Email: ptr("ana@example.com")})

	if _, err := w.svc.Create(ctx, w.artist, clients.ClientInput{Name: "Ana 2", Email: ptr(" ANA@Example.com")}); !errors.Is(err, clients.ErrEmailTaken) {
		t.Fatalf("create: err = %v, want ErrEmailTaken", err)
	}
	// Ruling 5: a guest gets the same answer.
	if _, err := w.svc.Create(ctx, w.guest, clients.ClientInput{Name: "Ana 3", Email: ptr("Ana@example.COM")}); !errors.Is(err, clients.ErrEmailTaken) {
		t.Fatalf("guest create: err = %v, want ErrEmailTaken", err)
	}
	bea := w.create(t, w.owner, clients.ClientInput{Name: "Bea", Email: ptr("bea@example.com")})
	if _, err := w.svc.Update(ctx, w.owner, bea.ID, clients.ClientInput{Name: "Bea", Email: ptr("ANA@example.com")}); !errors.Is(err, clients.ErrEmailTaken) {
		t.Fatalf("update: err = %v, want ErrEmailTaken", err)
	}
	// Another studio may have the same client.
	w.create(t, w.ownerB, clients.ClientInput{Name: "Ana", Email: ptr("ana@example.com")})

	if _, n, _ := w.svc.List(ctx, w.owner, ""); n != 2 {
		t.Fatalf("studio A has %d clients, want 2", n)
	}
	if got, _ := w.svc.Get(ctx, w.owner, bea.ID); str(got.Email) != "bea@example.com" {
		t.Fatalf("Bea's email is %s after the refused update", str(got.Email))
	}
}

func TestGuestCreatesOwnClient(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	c := w.create(t, w.guest, clients.ClientInput{Name: "Guest's Client", Email: ptr("gc@example.com")})

	if got := w.assignees(t, w.a, c.ID); len(got) != 1 || got[0] != w.guest.UserID {
		t.Fatalf("client_artists = %v, want only the guest %s", got, w.guest.UserID)
	}
	for _, p := range []tenancy.Principal{w.guest, w.owner} {
		d, err := w.svc.Get(ctx, p, c.ID)
		if err != nil || d.Name != "Guest's Client" {
			t.Fatalf("%s: Get = %+v, %v", p.Role, d, err)
		}
		if len(d.Artists) != 1 || d.Artists[0].UserID != w.guest.UserID || d.Artists[0].Role != "guest" {
			t.Fatalf("%s: artists %+v, want the guest", p.Role, d.Artists)
		}
		items, n, err := w.svc.List(ctx, p, "")
		if err != nil || n != 1 || items[0].ID != c.ID {
			t.Fatalf("%s: List = %v, %d, %v", p.Role, names(items), n, err)
		}
	}
	// The guest edits their own client.
	u, err := w.svc.Update(ctx, w.guest, c.ID, clients.ClientInput{Name: "Renamed", Phone: ptr("00351912345678")})
	if err != nil || u.Name != "Renamed" || str(u.Phone) != "+351912345678" || u.Email != nil {
		t.Fatalf("guest update = %+v, %v", u, err)
	}
}

func TestGuestCannotSeeUnassigned(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	other := w.create(t, w.owner, clients.ClientInput{Name: "Studio Client", Email: ptr("sc@example.com")})
	mine := w.create(t, w.guest, clients.ClientInput{Name: "Mine"})

	if _, err := w.svc.Get(ctx, w.guest, other.ID); !errors.Is(err, clients.ErrNotFound) {
		t.Fatalf("Get: err = %v, want ErrNotFound", err)
	}
	items, n, err := w.svc.List(ctx, w.guest, "")
	if err != nil || n != 1 || items[0].ID != mine.ID {
		t.Fatalf("List = %v, %d, %v; want only Mine", names(items), n, err)
	}
	if items, _, _ := w.svc.List(ctx, w.guest, "studio"); len(items) != 0 {
		t.Fatalf("search finds %v, want nothing", names(items))
	}
	if _, err := w.svc.Update(ctx, w.guest, other.ID, clients.ClientInput{Name: "Hijacked"}); !errors.Is(err, clients.ErrNotFound) {
		t.Fatalf("Update: err = %v, want ErrNotFound", err)
	}
	if got, _ := w.svc.Get(ctx, w.owner, other.ID); got.Name != "Studio Client" {
		t.Fatalf("the studio's client is now %q", got.Name)
	}
	// Outside their window the guest reads nothing, assigned or not.
	inactive := w.guest
	inactive.GuestActive = false
	if _, err := w.svc.Get(ctx, inactive, mine.ID); !errors.Is(err, clients.ErrNotFound) {
		t.Fatalf("inactive guest Get: err = %v, want ErrNotFound", err)
	}
}

func TestAssistantCreateNotAssigned(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	byAssistant := w.create(t, w.assistant, clients.ClientInput{Name: "From the desk"})
	if got := w.assignees(t, w.a, byAssistant.ID); len(got) != 0 {
		t.Fatalf("assistant's client is assigned to %v, want nobody", got)
	}
	if d, err := w.svc.Get(ctx, w.owner, byAssistant.ID); err != nil || len(d.Artists) != 0 {
		t.Fatalf("Get = %+v, %v", d, err)
	}
	// Owner and artist are assigned to what they create.
	for _, p := range []tenancy.Principal{w.owner, w.artist} {
		c := w.create(t, p, clients.ClientInput{Name: "By " + p.Role})
		if got := w.assignees(t, w.a, c.ID); len(got) != 1 || got[0] != p.UserID {
			t.Fatalf("%s's client is assigned to %v", p.Role, got)
		}
	}
}

func TestAssignRequiresMember(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	c := w.create(t, w.assistant, clients.ClientInput{Name: "Unassigned"})

	// A user of another studio, and an id that is nobody.
	for _, u := range []uuid.UUID{w.ownerB.UserID, uuid.New()} {
		if err := w.svc.Assign(ctx, w.owner, c.ID, u); !errors.Is(err, clients.ErrNotAMember) {
			t.Fatalf("assign %s: err = %v, want ErrNotAMember", u, err)
		}
	}
	if err := w.svc.Assign(ctx, w.owner, uuid.New(), w.artist.UserID); !errors.Is(err, clients.ErrNotFound) {
		t.Fatalf("assign to an unknown client: err = %v, want ErrNotFound", err)
	}
	bClient := w.create(t, w.ownerB, clients.ClientInput{Name: "Bravo's"})
	if err := w.svc.Assign(ctx, w.owner, bClient.ID, w.artist.UserID); !errors.Is(err, clients.ErrNotFound) {
		t.Fatalf("assign to another studio's client: err = %v, want ErrNotFound", err)
	}
	if got := w.assignees(t, w.b, bClient.ID); len(got) != 1 || got[0] != w.ownerB.UserID {
		t.Fatalf("bravo's client is assigned to %v", got)
	}

	// The guest is a member: staff assign them, twice, which changes nothing the second time.
	for range 2 {
		if err := w.svc.Assign(ctx, w.artist, c.ID, w.guest.UserID); err != nil {
			t.Fatalf("assign the guest: %v", err)
		}
	}
	if got := w.assignees(t, w.a, c.ID); len(got) != 1 || got[0] != w.guest.UserID {
		t.Fatalf("assignees %v, want the guest", got)
	}
	if _, err := w.svc.Get(ctx, w.guest, c.ID); err != nil {
		t.Fatalf("the guest cannot see the client assigned to them: %v", err)
	}

	// Only staff assign and unassign.
	if err := w.svc.Assign(ctx, w.guest, c.ID, w.artist.UserID); !errors.Is(err, clients.ErrStaffOnly) {
		t.Fatalf("guest assigning: err = %v, want ErrStaffOnly", err)
	}
	if err := w.svc.Unassign(ctx, w.guest, c.ID, w.guest.UserID); !errors.Is(err, clients.ErrStaffOnly) {
		t.Fatalf("guest unassigning: err = %v, want ErrStaffOnly", err)
	}

	for range 2 { // removing twice is fine too
		if err := w.svc.Unassign(ctx, w.owner, c.ID, w.guest.UserID); err != nil {
			t.Fatalf("unassign: %v", err)
		}
	}
	if got := w.assignees(t, w.a, c.ID); len(got) != 0 {
		t.Fatalf("assignees %v after unassign", got)
	}
	if _, err := w.svc.Get(ctx, w.guest, c.ID); !errors.Is(err, clients.ErrNotFound) {
		t.Fatalf("guest after unassign: err = %v, want ErrNotFound", err)
	}
	if err := w.svc.Unassign(ctx, w.owner, bClient.ID, w.ownerB.UserID); !errors.Is(err, clients.ErrNotFound) {
		t.Fatalf("unassign on another studio's client: err = %v, want ErrNotFound", err)
	}
	if got := w.assignees(t, w.b, bClient.ID); len(got) != 1 {
		t.Fatalf("bravo's assignment is gone: %v", got)
	}
}

// TestCrossTenantUpdate closes the Phase 0 deferred minor: an update in tenant A's scope
// cannot reach tenant B's row, even by id.
func TestCrossTenantUpdate(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	bc := w.create(t, w.ownerB, clients.ClientInput{Name: "Bravo's Client", Email: ptr("b@example.com")})

	if _, err := w.svc.Update(ctx, w.owner, bc.ID, clients.ClientInput{Name: "Taken over", Email: ptr("evil@example.com")}); !errors.Is(err, clients.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	got, err := w.svc.Get(ctx, w.ownerB, bc.ID)
	if err != nil || got.Name != "Bravo's Client" || str(got.Email) != "b@example.com" {
		t.Fatalf("B's row is now %+v, %v", got, err)
	}
	if _, err := w.svc.Get(ctx, w.owner, bc.ID); !errors.Is(err, clients.ErrNotFound) {
		t.Fatalf("A reads B's client: err = %v", err)
	}
}

func TestUnknownReferrer(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	ana := w.create(t, w.owner, clients.ClientInput{Name: "Ana"})
	bc := w.create(t, w.ownerB, clients.ClientInput{Name: "Bravo's"})

	for _, ref := range []uuid.UUID{bc.ID, uuid.New()} {
		if _, err := w.svc.Create(ctx, w.owner, clients.ClientInput{Name: "X", ReferredBy: &ref}); !errors.Is(err, clients.ErrUnknownReferrer) {
			t.Fatalf("referrer %s: err = %v, want ErrUnknownReferrer", ref, err)
		}
	}
	// A guest cannot name a client that is not assigned to them.
	if _, err := w.svc.Create(ctx, w.guest, clients.ClientInput{Name: "X", ReferredBy: &ana.ID}); !errors.Is(err, clients.ErrUnknownReferrer) {
		t.Fatalf("guest: err = %v, want ErrUnknownReferrer", err)
	}
	if _, n, _ := w.svc.List(ctx, w.owner, ""); n != 1 {
		t.Fatalf("%d clients, want only Ana", n)
	}

	bea := w.create(t, w.owner, clients.ClientInput{Name: "Bea", Source: ptr("referral"), ReferredBy: &ana.ID})
	d, err := w.svc.Get(ctx, w.owner, bea.ID)
	if err != nil || d.ReferredBy == nil || d.ReferredBy.ID != ana.ID || d.ReferredBy.Name != "Ana" {
		t.Fatalf("Get = %+v, %v; want referred by Ana", d, err)
	}
	if _, err := w.svc.Update(ctx, w.owner, bea.ID, clients.ClientInput{Name: "Bea", ReferredBy: &bc.ID}); !errors.Is(err, clients.ErrUnknownReferrer) {
		t.Fatalf("update to B's client: err = %v, want ErrUnknownReferrer", err)
	}
	if _, err := w.svc.Update(ctx, w.owner, bea.ID, clients.ClientInput{Name: "Bea", ReferredBy: &bea.ID}); !isInvalid(err, "referredBy") {
		t.Fatalf("self-referral: err = %v, want ErrInvalid{referredBy}", err)
	}
	if u, err := w.svc.Update(ctx, w.owner, bea.ID, clients.ClientInput{Name: "Bea"}); err != nil || u.ReferredByID != nil {
		t.Fatalf("clearing the referrer: %+v, %v", u, err)
	}
}

// TestGuestUpdateKeepsHiddenReferrer: a guest's full replace cannot clear a referrer
// they are not allowed to see, and Get does not show it to them.
func TestGuestUpdateKeepsHiddenReferrer(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	ana := w.create(t, w.owner, clients.ClientInput{Name: "Ana"})
	bea := w.create(t, w.owner, clients.ClientInput{Name: "Bea", ReferredBy: &ana.ID})
	if err := w.svc.Assign(ctx, w.owner, bea.ID, w.guest.UserID); err != nil {
		t.Fatal(err)
	}
	d, err := w.svc.Get(ctx, w.guest, bea.ID)
	if err != nil || d.ReferredBy != nil {
		t.Fatalf("guest Get = %+v, %v; want no referrer shown", d, err)
	}
	if _, err := w.svc.Update(ctx, w.guest, bea.ID, clients.ClientInput{Name: "Bea Lima"}); err != nil {
		t.Fatal(err)
	}
	// Naming the hidden referrer is refused like any client the guest cannot see.
	if _, err := w.svc.Update(ctx, w.guest, bea.ID, clients.ClientInput{Name: "Bea Lima", ReferredBy: &ana.ID}); !errors.Is(err, clients.ErrUnknownReferrer) {
		t.Fatalf("guest naming the hidden referrer: err = %v, want ErrUnknownReferrer", err)
	}
	d, err = w.svc.Get(ctx, w.owner, bea.ID)
	if err != nil || d.Name != "Bea Lima" || d.ReferredBy == nil || d.ReferredBy.ID != ana.ID {
		t.Fatalf("owner Get = %+v, %v; want renamed and still referred by Ana", d, err)
	}
}

func TestListSearch(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	w.create(t, w.owner, clients.ClientInput{Name: "Inês Rodrigues", Email: ptr("ines@example.com"), Phone: ptr("+351912000105"), Instagram: ptr("ines_linework")})
	w.create(t, w.owner, clients.ClientInput{Name: "Bruno 100%", Email: ptr("bruno@example.org")})
	w.create(t, w.owner, clients.ClientInput{Name: "Ana", Phone: ptr("+44 7700 900123")})
	w.create(t, w.ownerB, clients.ClientInput{Name: "Inês de Bravo"})

	for _, tc := range []struct {
		q    string
		want []string
	}{
		{"", []string{"Ana", "Bruno 100%", "Inês Rodrigues"}},
		{"  ", []string{"Ana", "Bruno 100%", "Inês Rodrigues"}},
		{"INÊS", []string{"Inês Rodrigues"}},
		{"EXAMPLE.ORG", []string{"Bruno 100%"}},
		{"912 000", []string{"Inês Rodrigues"}},
		{"7700-900", []string{"Ana"}},
		{"@Ines_Line", []string{"Inês Rodrigues"}},
		{"%", []string{"Bruno 100%"}},
		{"_", []string{"Inês Rodrigues"}},
		{"nobody", []string{}},
	} {
		items, n, err := w.svc.List(ctx, w.owner, tc.q)
		got := names(items)
		if err != nil || n != len(tc.want) || len(got) != len(tc.want) {
			t.Errorf("q=%q: %v (%d), %v; want %v", tc.q, got, n, err, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("q=%q: %v; want %v", tc.q, got, tc.want)
				break
			}
		}
	}
}

// TestListSearchIgnoresAccents finds a name by its letters alone, whichever side carries the
// accents, in whichever case, and however they are encoded: "e\u0301" is the e and combining
// accent a Mac file name or paste can hold, where a keyboard types the single letter "é".
func TestListSearchIgnoresAccents(t *testing.T) {
	w := newWorld(t)
	const decomposed = "Jose\u0301 Decomposto"
	for _, name := range []string{"José Muñoz", "Jose Lima", decomposed, "MARIA DA CONCEIÇÃO", "ÉRICA ÂNGELO", "Erica Angelo"} {
		w.create(t, w.owner, clients.ClientInput{Name: name})
	}
	w.create(t, w.ownerB, clients.ClientInput{Name: "José de Bravo"})

	joses := []string{decomposed, "Jose Lima", "José Muñoz"}
	ericas := []string{"ÉRICA ÂNGELO", "Erica Angelo"}
	for _, tc := range []struct {
		q    string
		want []string
	}{
		{"jose", joses},
		{"JOSÉ", joses},
		{"josé", joses},
		{"jose\u0301", joses},
		{"munoz", []string{"José Muñoz"}},
		{"conceicao", []string{"MARIA DA CONCEIÇÃO"}},
		{"Conceição", []string{"MARIA DA CONCEIÇÃO"}},
		{"érica", ericas},
		{"ERICA ANGELO", ericas},
		{"ângelo", ericas},
		// Nothing is left of a lone accent once accents are ignored: it matches no one,
		// where an empty search matches everyone.
		{"\u0301", nil},
		{"josefa", nil},
	} {
		items, n, err := w.svc.List(context.Background(), w.owner, tc.q)
		// The order of names that differ only in accents is the collation's business.
		got, want := names(items), slices.Clone(tc.want)
		slices.Sort(got)
		slices.Sort(want)
		if err != nil || n != len(want) || !slices.Equal(got, want) {
			t.Errorf("q=%+q: %+q (%d), %v; want %+q", tc.q, got, n, err, want)
		}
	}
}

func TestMembers(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	upcoming := w.member(t, w.a, "upcoming@guest.test", "guest")
	w.spot(t, w.a, upcoming.UserID, "2026-08-01", "2026-08-03", true) // ended
	w.spot(t, w.a, upcoming.UserID, "2027-01-10", "2027-01-12", true) // the later of two upcoming
	w.spot(t, w.a, upcoming.UserID, "2026-12-01", "2026-12-05", false)
	ended := w.member(t, w.a, "ended@guest.test", "guest")
	w.spot(t, w.a, ended.UserID, "2026-08-01", "2026-08-03", true)
	cancelledOnly := w.member(t, w.a, "zz@guest.test", "guest")
	// The active guest also has a spot elsewhere, which A must not show.
	w.member(t, w.b, w.guestEm, "guest")
	w.spot(t, w.b, w.guest.UserID, "2026-10-01", "2026-10-30", true)

	ms, err := w.svc.Members(ctx, w.artist)
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ email, role, starts, ends string }
	var got []row
	for _, m := range ms {
		r := row{email: m.Email, role: m.Role}
		if m.Spot != nil {
			r.starts, r.ends = m.Spot.StartsOn.Format(time.DateOnly), m.Spot.EndsOn.Format(time.DateOnly)
		}
		got = append(got, r)
	}
	want := []row{
		{"artist@alpha.test", "artist", "", ""},
		{"assistant@alpha.test", "assistant", "", ""},
		{"ended@guest.test", "guest", "", ""},
		{w.guestEm, "guest", "2026-10-12", "2026-10-20"},
		{"owner@alpha.test", "owner", "", ""},
		{"upcoming@guest.test", "guest", "2026-12-01", "2026-12-05"},
		{"zz@guest.test", "guest", "", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("members %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("members %+v, want %+v", got, want)
		}
	}
	if ms[6].UserID != cancelledOnly.UserID {
		t.Fatalf("user id %s, want %s", ms[6].UserID, cancelledOnly.UserID)
	}

	if _, err := w.svc.Members(ctx, w.guest); !errors.Is(err, clients.ErrStaffOnly) {
		t.Fatalf("guest: err = %v, want ErrStaffOnly", err)
	}
}
