package campaigns_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/campaigns"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
)

// studio is a server with two studios, alpha and bravo. In alpha an owner and an active
// guest are signed in; in bravo an owner. Everyone signs in here, before any campaign is
// sent: signing in works the queued jobs, which would include campaign emails.
type studio struct {
	fixture
	server               *echo.Echo
	a, b                 uuid.UUID
	owner, guest, ownerB string // sessions
}

func newStudio(t *testing.T) studio {
	t.Helper()
	f := newFixture(t)
	outbox := mailer.NewOutbox()
	runtime := jobstest.Runner(t, f.d.Runtime)
	idSvc := identity.NewService(runtime, outbox, identity.Config{PublicBaseURL: "http://app.test"}, time.Now)
	s := studio{
		fixture: f,
		server:  httpxServer(runtime, idSvc, outbox),
	}
	s.a, s.b = f.tenant(t, "alpha", "pt-PT"), f.tenant(t, "bravo", "pt-PT")
	s.memberByEmail(t, s.a, "owner@alpha.test", "owner")
	s.memberByEmail(t, s.b, "owner@bravo.test", "owner")
	s.activeGuest(t, s.a, "guest@elsewhere.test")
	signIn := func(email string) string { return identitytest.SignIn(t, f.d, idSvc, outbox, email) }
	s.owner, s.guest, s.ownerB = signIn("owner@alpha.test"), signIn("guest@elsewhere.test"), signIn("owner@bravo.test")
	return s
}

func (s studio) memberByEmail(t *testing.T, tenantID uuid.UUID, email, role string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(s.d.Owner)
	id, err := q.EnsureUserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: tenantID, Role: role}); err != nil {
		t.Fatal(err)
	}
	return id
}

// activeGuest makes email a guest of tenantID with a confirmed spot from yesterday to
// tomorrow.
func (s studio) activeGuest(t *testing.T, tenantID uuid.UUID, email string) {
	t.Helper()
	user := s.memberByEmail(t, tenantID, email, "guest")
	today := time.Now().UTC().Truncate(24 * time.Hour)
	s.as(t, tenantID, func(q *sqlc.Queries) error {
		_, err := q.SeedGuestSpot(context.Background(), sqlc.SeedGuestSpotParams{
			TenantID: tenantID, UserID: user, GuestName: "Guest", StartsOn: today.AddDate(0, 0, -1), EndsOn: today.AddDate(0, 0, 1), Status: "confirmed",
		})
		return err
	})
}

// call serves a JSON request (no body when body is nil) with the session cookie unless
// session is empty, and X-Tp-Tenant unless tenant is uuid.Nil.
func (s studio) call(t *testing.T, method, path, session string, tenant uuid.UUID, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == nil {
		r = httptest.NewRequestWithContext(context.Background(), method, path, http.NoBody)
	} else {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = httptest.NewRequestWithContext(context.Background(), method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
	}
	if session != "" {
		r.Header.Set("Cookie", "tp_session="+session)
	}
	if tenant != uuid.Nil {
		r.Header.Set("X-Tp-Tenant", tenant.String())
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("got %d %s; want %d", rec.Code, rec.Body, status)
	}
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var b struct{ Code, Message string }
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Code != code || b.Message == "" {
		t.Fatalf("got %d %s; want %d %q", rec.Code, rec.Body, status, code)
	}
}

// keysOf returns the sorted keys of the JSON object in raw.
func keysOf(t *testing.T, raw []byte) []string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

type campaignBody struct {
	ID       uuid.UUID `json:"id"`
	Kind     string    `json:"kind"`
	Channel  string    `json:"channel"`
	Name     string    `json:"name"`
	Audience struct {
		TierIDs         []uuid.UUID `json:"tierIds"`
		IncludeUntiered bool        `json:"includeUntiered"`
	} `json:"audience"`
	Subject *string    `json:"subject"`
	Body    string     `json:"body"`
	Status  string     `json:"status"`
	SentAt  *time.Time `json:"sentAt"`
	Counts  struct {
		Queued, Sent, Skipped, Failed int
	} `json:"counts"`
}

type queueBody struct {
	Items []struct {
		ID         uuid.UUID `json:"id"`
		ClientName string    `json:"clientName"`
		Body       string    `json:"body"`
		WaLink     string    `json:"waLink"`
		Phone      *string   `json:"phone"`
		Status     string    `json:"status"`
	} `json:"items"`
	Total int `json:"total"`
}

func campaignInput(kind, channel string, tiers []uuid.UUID, untiered bool, subject, body string) map[string]any {
	in := map[string]any{
		"kind": kind, "channel": channel, "name": "Campanha", "body": body,
		"audience": map[string]any{"tierIds": tiers, "includeUntiered": untiered},
	}
	if subject != "" {
		in["subject"] = subject
	}
	return in
}

func TestGuestForbidden(t *testing.T) {
	s := newStudio(t)
	wantError(t, s.call(t, http.MethodGet, "/campaigns", s.guest, uuid.Nil, nil), http.StatusForbidden, "forbidden_for_guest")
	wantError(t, s.call(t, http.MethodPost, "/campaigns", s.guest, s.a, campaignInput("promo", "whatsapp", nil, true, "", "Olá")),
		http.StatusForbidden, "forbidden_for_guest")
	wantError(t, s.call(t, http.MethodGet, "/campaigns", "", uuid.Nil, nil), http.StatusUnauthorized, "unauthenticated")
}

func TestCampaignOverHTTP(t *testing.T) {
	s := newStudio(t)
	gold := s.tier(t, s.a, 3, "Gold", 10)
	ana := s.client(t, s.a, person{name: "Ana", phone: "+447700900111", tier: gold, consents: []string{"whatsapp"}})
	s.client(t, s.a, person{name: "Bruno", tier: gold})

	// Defaults, in the studio's language.
	rec := s.call(t, http.MethodGet, "/campaigns/defaults?kind=promo&channel=whatsapp", s.owner, uuid.Nil, nil)
	wantStatus(t, rec, http.StatusOK)
	if tpl := decodeJSON[map[string]string](t, rec); tpl["body"] == "" || tpl["subject"] != "" {
		t.Fatalf("defaults = %v", tpl)
	}

	// A write needs the studio header.
	in := campaignInput("promo", "whatsapp", []uuid.UUID{gold}, false, "", "Olá {name} & co")
	wantError(t, s.call(t, http.MethodPost, "/campaigns", s.owner, uuid.Nil, in), http.StatusBadRequest, "studio_header_required")

	rec = s.call(t, http.MethodPost, "/campaigns", s.owner, s.a, in)
	wantStatus(t, rec, http.StatusCreated)
	if got, want := keysOf(t, rec.Body.Bytes()), []string{"audience", "body", "channel", "counts", "createdAt", "id", "kind", "name", "status"}; !slices.Equal(got, want) {
		t.Fatalf("campaign keys = %v, want %v", got, want)
	}
	c := decodeJSON[campaignBody](t, rec)
	if c.Status != "draft" || c.Kind != "promo" || c.Channel != "whatsapp" || len(c.Audience.TierIDs) != 1 || c.Audience.TierIDs[0] != gold {
		t.Fatalf("created = %+v", c)
	}
	path := "/campaigns/" + c.ID.String()

	in["name"] = "Renomeada"
	rec = s.call(t, http.MethodPut, path, s.owner, s.a, in)
	wantStatus(t, rec, http.StatusOK)
	if u := decodeJSON[campaignBody](t, rec); u.Name != "Renomeada" {
		t.Fatalf("updated = %+v", u)
	}

	rec = s.call(t, http.MethodGet, path+"/preview", s.owner, uuid.Nil, nil)
	wantStatus(t, rec, http.StatusOK)
	var p struct {
		Eligible int `json:"eligible"`
		Excluded struct {
			NoConsent int `json:"noConsent"`
			NoContact int `json:"noContact"`
		} `json:"excluded"`
		Sample *struct {
			ClientName string `json:"clientName"`
			Body       string `json:"body"`
			WaLink     string `json:"waLink"`
		} `json:"sample"`
		MissingTierIDs []uuid.UUID `json:"missingTierIds"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.Eligible != 1 || p.Excluded.NoConsent != 1 || p.Excluded.NoContact != 0 || p.Sample == nil ||
		p.Sample.WaLink != "https://wa.me/447700900111?text=Ol%C3%A1%20Ana%20%26%20co" || p.MissingTierIDs == nil {
		t.Fatalf("preview = %s", rec.Body)
	}

	rec = s.call(t, http.MethodPost, path+"/send", s.owner, s.a, nil)
	wantStatus(t, rec, http.StatusOK)
	if sent := decodeJSON[campaignBody](t, rec); sent.Status != "sent" || sent.SentAt == nil || sent.Counts.Queued != 1 {
		t.Fatalf("sent = %s", rec.Body)
	}
	wantError(t, s.call(t, http.MethodPost, path+"/send", s.owner, s.a, nil), http.StatusConflict, "campaign_already_sent")
	wantError(t, s.call(t, http.MethodPut, path, s.owner, s.a, in), http.StatusConflict, "campaign_already_sent")

	rec = s.call(t, http.MethodGet, "/campaigns", s.owner, uuid.Nil, nil)
	wantStatus(t, rec, http.StatusOK)
	if l := decodeJSON[struct {
		Items []campaignBody `json:"items"`
		Total int            `json:"total"`
	}](t, rec); l.Total != 1 || len(l.Items) != 1 || l.Items[0].ID != c.ID {
		t.Fatalf("list = %s", rec.Body)
	}

	rec = s.call(t, http.MethodGet, path+"/queue", s.owner, uuid.Nil, nil)
	wantStatus(t, rec, http.StatusOK)
	q := decodeJSON[queueBody](t, rec)
	if q.Total != 1 || q.Items[0].ClientName != "Ana" || q.Items[0].Body != "Olá Ana & co" || q.Items[0].Status != "queued" ||
		q.Items[0].WaLink != "https://wa.me/447700900111?text=Ol%C3%A1%20Ana%20%26%20co" {
		t.Fatalf("queue = %s", rec.Body)
	}
	msg := "/campaign-messages/" + q.Items[0].ID.String() + "/status"
	// Ana withdraws WhatsApp consent: she leaves the queue and cannot be marked sent.
	s.consent(t, s.a, ana, "whatsapp", "withdrawn")
	if q := decodeJSON[queueBody](t, s.call(t, http.MethodGet, path+"/queue", s.owner, uuid.Nil, nil)); q.Total != 0 {
		t.Fatalf("queue after a withdrawal = %+v", q)
	}
	wantError(t, s.call(t, http.MethodPost, msg, s.owner, s.a, map[string]string{"status": "sent"}), http.StatusConflict, "consent_withdrawn")
	s.consent(t, s.a, ana, "whatsapp", "granted")
	wantError(t, s.call(t, http.MethodPost, msg, s.owner, s.a, map[string]string{"status": "failed"}), http.StatusUnprocessableEntity, "invalid_message_status")
	wantError(t, s.call(t, http.MethodPost, msg, s.ownerB, s.b, map[string]string{"status": "sent"}), http.StatusNotFound, "message_not_found")
	wantStatus(t, s.call(t, http.MethodPost, msg, s.owner, s.a, map[string]string{"status": "sent"}), http.StatusNoContent)
	wantError(t, s.call(t, http.MethodPost, msg, s.owner, s.a, map[string]string{"status": "sent"}), http.StatusConflict, "message_not_queued")
	wantError(t, s.call(t, http.MethodPost, "/campaign-messages/"+uuid.NewString()+"/status", s.owner, s.a, map[string]string{"status": "sent"}),
		http.StatusNotFound, "message_not_found")
	if q := decodeJSON[queueBody](t, s.call(t, http.MethodGet, path+"/queue", s.owner, uuid.Nil, nil)); q.Total != 0 || q.Items == nil {
		t.Fatalf("queue after marking = %+v", q)
	}

	// Bravo sees none of it.
	for _, p := range []string{path, path + "/preview", path + "/queue"} {
		wantError(t, s.call(t, http.MethodGet, p, s.ownerB, uuid.Nil, nil), http.StatusNotFound, "campaign_not_found")
	}
	wantError(t, s.call(t, http.MethodPost, path+"/send", s.ownerB, s.b, nil), http.StatusNotFound, "campaign_not_found")
	wantError(t, s.call(t, http.MethodPut, path, s.ownerB, s.b, campaignInput("promo", "whatsapp", nil, true, "", "Olá")), http.StatusNotFound, "campaign_not_found")
	if l := decodeJSON[struct {
		Total int `json:"total"`
	}](t, s.call(t, http.MethodGet, "/campaigns", s.ownerB, uuid.Nil, nil)); l.Total != 0 {
		t.Fatalf("bravo's list has %d campaigns", l.Total)
	}
}

func TestCampaignErrorsOverHTTP(t *testing.T) {
	s := newStudio(t)
	gold := s.tier(t, s.a, 3, "Gold", 10)
	bronze := s.tier(t, s.a, 1, "Bronze", 0)
	foreign := s.tier(t, s.b, 3, "Gold", 10)
	quiet := s.spot(t, s.a, "Sara", "confirmed", false, time.Date(2027, 1, 12, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC))
	tiers := []uuid.UUID{gold}

	withLink := campaignInput("promo", "email", tiers, false, "Olá", "Olá")
	withLink["linkUrl"] = "http://x.test"
	longName := campaignInput("promo", "email", tiers, false, "Olá", "Olá")
	longName["name"] = strings.Repeat("a", 81)
	spot := campaignInput("guest_spot", "email", tiers, false, "Olá", "{guest}")
	spot["guestSpotId"] = quiet

	for _, tc := range []struct {
		name string
		body map[string]any
		code string
	}{
		{"unknown placeholder", campaignInput("promo", "email", tiers, false, "Olá", "Olá {nome}"), "unknown_placeholder"},
		{"tier with untiered", campaignInput("promo", "email", tiers, true, "Olá", "Como {tier}"), "tier_placeholder_needs_tiers"},
		{"discount with a 0% tier", campaignInput("promo", "email", []uuid.UUID{gold, bronze}, false, "Olá", "Tens {discount} de desconto"), "discount_placeholder_needs_discount"},
		{"guest outside guest_spot", campaignInput("promo", "email", tiers, false, "Olá", "{guest}"), "guest_placeholder_needs_spot"},
		{"link needed", campaignInput("new_post", "email", tiers, false, "Olá", "Novo"), "link_needed"},
		{"spot not announceable", spot, "spot_not_announceable"},
		{"bad kind", campaignInput("flash", "email", tiers, false, "Olá", "Olá"), "invalid_campaign_kind"},
		{"bad channel", campaignInput("promo", "sms", tiers, false, "Olá", "Olá"), "invalid_campaign_channel"},
		{"bad name", longName, "invalid_name"},
		{"no subject", campaignInput("promo", "email", tiers, false, "", "Olá"), "invalid_subject"},
		{"blank body", campaignInput("promo", "email", tiers, false, "Olá", " "), "invalid_body"},
		{"bad link", withLink, "invalid_link"},
		{"empty audience", campaignInput("promo", "email", nil, false, "Olá", "Olá"), "invalid_audience"},
		{"another studio's tier", campaignInput("promo", "email", []uuid.UUID{foreign}, false, "Olá", "Olá"), "invalid_audience"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, s.call(t, http.MethodPost, "/campaigns", s.owner, s.a, tc.body), http.StatusUnprocessableEntity, tc.code)
		})
	}

	// The unknown placeholder is named in the message, for developers.
	rec := s.call(t, http.MethodPost, "/campaigns", s.owner, s.a, campaignInput("promo", "email", tiers, false, "Olá", "Olá {nome}"))
	if e := decodeJSON[map[string]string](t, rec); !strings.Contains(e["message"], "{nome}") {
		t.Fatalf("unknown_placeholder message = %q, want it to name {nome}", e["message"])
	}

	wantError(t, s.call(t, http.MethodGet, "/campaigns/defaults?kind=flash&channel=email", s.owner, uuid.Nil, nil), http.StatusUnprocessableEntity, "invalid_campaign_kind")
	wantError(t, s.call(t, http.MethodGet, "/campaigns/defaults?kind=promo&channel=sms", s.owner, uuid.Nil, nil), http.StatusUnprocessableEntity, "invalid_campaign_channel")
	wantError(t, s.call(t, http.MethodGet, "/campaigns/"+uuid.NewString(), s.owner, uuid.Nil, nil), http.StatusNotFound, "campaign_not_found")
}

// httpxServer is the server with the identity and campaign handlers, as cmd/server wires
// them.
func httpxServer(runtime *rls.Runner, idSvc *identity.Service, outbox *mailer.Outbox) *echo.Echo {
	return httpx.NewServer(httpx.Deps{
		Env:       "dev",
		Tenancy:   tenancy.NewService(runtime),
		Identity:  idSvc,
		Campaigns: campaigns.NewHandler(campaigns.NewService(runtime, outbox, testConfig)),
		Outbox:    outbox,
	})
}

// TestQueueMessageHasPhone: every queued WhatsApp message lists with the client's phone,
// so a {page} message, whose waLink is empty until it is opened, still says whom it is for.
func TestQueueMessageHasPhone(t *testing.T) {
	s := newStudio(t)
	gold := s.tier(t, s.a, 3, "Gold", 10)
	s.client(t, s.a, person{name: "Ana", phone: "+447700900111", tier: gold, consents: []string{"whatsapp"}})
	for body, wantLink := range map[string]string{
		"Olá {name}, {page}": "",
		"Olá {name}":         "https://wa.me/447700900111?text=Ol%C3%A1%20Ana",
	} {
		rec := s.call(t, http.MethodPost, "/campaigns", s.owner, s.a, campaignInput("promo", "whatsapp", []uuid.UUID{gold}, false, "", body))
		wantStatus(t, rec, http.StatusCreated)
		path := "/campaigns/" + decodeJSON[campaignBody](t, rec).ID.String()
		wantStatus(t, s.call(t, http.MethodPost, path+"/send", s.owner, s.a, nil), http.StatusOK)
		rec = s.call(t, http.MethodGet, path+"/queue", s.owner, uuid.Nil, nil)
		wantStatus(t, rec, http.StatusOK)
		q := decodeJSON[queueBody](t, rec)
		if len(q.Items) != 1 || q.Items[0].Phone == nil || *q.Items[0].Phone != "+447700900111" || q.Items[0].WaLink != wantLink {
			t.Errorf("%q: queue = %s, want phone +447700900111 and waLink %q", body, rec.Body, wantLink)
		}
	}
}

func TestOpenCampaignMessageOverHTTP(t *testing.T) {
	s := newStudio(t)
	gold := s.tier(t, s.a, 3, "Gold", 10)
	s.client(t, s.a, person{name: "Ana", phone: "+447700900111", tier: gold, consents: []string{"whatsapp"}})
	rec := s.call(t, http.MethodPost, "/campaigns", s.owner, s.a, campaignInput("promo", "whatsapp", []uuid.UUID{gold}, false, "", "Olá {name}, {page}"))
	wantStatus(t, rec, http.StatusCreated)
	c := decodeJSON[campaignBody](t, rec)
	path := "/campaigns/" + c.ID.String()
	wantStatus(t, s.call(t, http.MethodPost, path+"/send", s.owner, s.a, nil), http.StatusOK)
	q := decodeJSON[queueBody](t, s.call(t, http.MethodGet, path+"/queue", s.owner, uuid.Nil, nil))
	open := path + "/messages/" + q.Items[0].ID.String() + "/open"

	rec = s.call(t, http.MethodPost, open, s.owner, s.a, nil)
	wantStatus(t, rec, http.StatusOK)
	if b := decodeJSON[map[string]string](t, rec); !strings.HasPrefix(b["waLink"], "https://wa.me/447700900111?text=Ol%C3%A1%20Ana%2C%20http") {
		t.Fatalf("open = %s", rec.Body)
	}
	wantError(t, s.call(t, http.MethodPost, open, s.owner, uuid.Nil, nil), http.StatusBadRequest, "studio_header_required")
	wantError(t, s.call(t, http.MethodPost, open, s.guest, s.a, nil), http.StatusForbidden, "forbidden_for_guest")
	wantError(t, s.call(t, http.MethodPost, open, "", s.a, nil), http.StatusUnauthorized, "unauthenticated")
	wantError(t, s.call(t, http.MethodPost, open, s.ownerB, s.b, nil), http.StatusNotFound, "campaign_not_found")
	wantError(t, s.call(t, http.MethodPost, path+"/messages/"+uuid.NewString()+"/open", s.owner, s.a, nil), http.StatusNotFound, "message_not_found")
}
