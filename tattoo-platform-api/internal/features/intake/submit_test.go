package intake_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/insights"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/token"
)

// visitors is the intake.Visitors of these tests: the real insights service, which a test
// can hold up or break.
type visitors struct {
	*insights.Service
	onKnown   func()
	recordErr error
}

func (v *visitors) Known(ctx context.Context, studioID uuid.UUID, cookie string) (uuid.UUID, string, bool, bool, error) {
	if v.onKnown != nil {
		v.onKnown()
	}
	return v.Service.Known(ctx, studioID, cookie)
}

func (v *visitors) RecordIntake(ctx context.Context, studioID, clientID uuid.UUID) error {
	if v.recordErr != nil {
		return v.recordErr
	}
	return v.Service.RecordIntake(ctx, studioID, clientID)
}

type body = map[string]any

const (
	ideaText  = "Uma andorinha-azul sobre a clavicula"
	phoneRaw  = "+351 912-345-678"
	phoneE164 = "+351912345678"
)

// form is a submission every studio with no rules takes.
func form() body {
	return body{
		"source": "instagram", "coverUp": false, "idea": ideaText,
		"placement": body{"view": "front", "zone": "forearm", "side": "left"},
		"widthCm":   12.5, "referenceMediaIds": []any{}, "budgetAcknowledged": false,
		"asKnownClient": false, "name": "Ana Segredo", "phone": phoneRaw,
		"preferredDays": []string{}, "locale": "pt-PT", "mode": "form",
	}
}

// with is form() changed by the pairs; a nil value removes the field.
func with(pairs ...any) body {
	b := form()
	for i := 0; i < len(pairs); i += 2 {
		if k := pairs[i].(string); pairs[i+1] == nil {
			delete(b, k)
		} else {
			b[k] = pairs[i+1]
		}
	}
	return b
}

var addresses struct {
	sync.Mutex
	n int
}

// address is a caller no other request of the tests came from, so that one test's submits
// never meet the rate limit.
func address() string {
	addresses.Lock()
	defer addresses.Unlock()
	addresses.n++
	return "203.0." + strconv.Itoa(addresses.n/250) + "." + strconv.Itoa(addresses.n%250+1) + ":1000"
}

// submit posts b to the studio slug from remote, with the session raw and, unless empty,
// the personal link cookie.
func (s site) submit(t *testing.T, slug, raw, cookie, remote string, b body) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(b)
	if err != nil {
		t.Error(err)
	}
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		"/public/studios/"+slug+"/intakes", strings.NewReader(string(data)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Tp-Intake", raw)
	if cookie != "" {
		r.Header.Set("Cookie", "tp_c="+cookie)
	}
	r.RemoteAddr = remote
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

// send201 submits b to alpha and wants it stored.
func (s site) send201(t *testing.T, raw, cookie string, b body) *httptest.ResponseRecorder {
	t.Helper()
	rec := s.submit(t, "alpha", raw, cookie, address(), b)
	if rec.Code != http.StatusCreated {
		t.Fatalf("submit: %d %s; want 201", rec.Code, rec.Body)
	}
	return rec
}

// leads is alpha's intakes, newest first.
func (s site) leads(t *testing.T) []sqlc.ListIntakesRow {
	t.Helper()
	ctx := context.Background()
	var rows []sqlc.ListIntakesRow
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		var err error
		rows, err = q.ListIntakes(ctx, sqlc.ListIntakesParams{RowLimit: 100})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return rows
}

func (s site) lead(t *testing.T) sqlc.Intake {
	t.Helper()
	rows := s.leads(t)
	if len(rows) != 1 {
		t.Fatalf("%d intakes, want 1", len(rows))
	}
	return rows[0].Intake
}

func (s site) assets(t *testing.T, id uuid.UUID) []string {
	t.Helper()
	ctx := context.Background()
	var out []string
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		rows, err := q.ListIntakeAssets(ctx, id)
		for i := range rows {
			r := &rows[i]
			out = append(out, r.Kind+" "+strconv.Itoa(int(r.Position))+" "+r.MediaID.String())
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// text is a one-column query as alpha's system scope.
func (s site) text(t *testing.T, query string, args ...any) string {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, s.a.ID.String()); err != nil {
		t.Fatal(err)
	}
	var out string
	if err := tx.QueryRow(ctx, query, args...).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (s site) signals(t *testing.T) string {
	t.Helper()
	return s.text(t, `SELECT count(*)::text FROM client_signals WHERE kind = 'intake'`)
}

// mails is the new-lead mails, by recipient.
func (s site) mails(t *testing.T) map[string]mailer.Message {
	t.Helper()
	out := map[string]mailer.Message{}
	for _, m := range s.outbox.All() {
		if m.Purpose == "new_intake" {
			if _, again := out[m.To]; again {
				t.Fatalf("two new-lead mails to %s", m.To)
			}
			out[m.To] = m
		}
	}
	return out
}

func (s site) member(t *testing.T, email, role string) {
	t.Helper()
	ctx := context.Background()
	q := sqlc.New(s.d.Owner)
	id, err := q.EnsureUserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateMembership(ctx, sqlc.CreateMembershipParams{UserID: id, TenantID: s.a.ID, Role: role}); err != nil {
		t.Fatal(err)
	}
}

func (s site) alphaStyles(t *testing.T) []uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var ids []uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		rows, err := q.ListActivePostStyles(ctx)
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return ids
}

// rules saves alpha's rules as the owner.
func (s site) rules(t *testing.T, excluded []uuid.UUID, zones []string, coverUps bool, minimum int) {
	t.Helper()
	rec := s.call(t, http.MethodPut, "/intake/rules", s.owner, body{
		"excludedStyleIds": excluded, "excludedZones": zones, "acceptsCoverUps": coverUps,
		"minSessionCents": minimum, "replyDays": 3, "budgetOptionsCents": []int{},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("rules: %d %s", rec.Code, rec.Body)
	}
}

// client is a client of alpha with a personal link, whose cookie it returns.
func (s site) client(t *testing.T, name string, consent bool) (uuid.UUID, string) {
	t.Helper()
	ctx := context.Background()
	raw, hash := token.New()
	phone, email := "+351900000001", "maria@client.test"
	var id uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		c, err := q.CreateClientFromIntake(ctx, sqlc.CreateClientFromIntakeParams{
			TenantID: s.a.ID, Name: name, PhoneE164: &phone, Email: &email,
		})
		if err != nil {
			return err
		}
		id = c.ID
		if consent {
			if _, err := q.InsertConsent(ctx, sqlc.InsertConsentParams{
				TenantID: s.a.ID, ClientID: id, Channel: "insights", Status: "granted", Proof: "test",
				WordingVersion: insights.NoticeVersion,
			}); err != nil {
				return err
			}
		}
		return q.InsertClientLink(ctx, sqlc.InsertClientLinkParams{TokenHash: hash, StudioID: s.a.ID, ClientID: id})
	}); err != nil {
		t.Fatal(err)
	}
	return id, raw
}

func TestSubmitCreatesLead(t *testing.T) {
	s := newSite(t)
	s.member(t, "owner2@alpha.test", "owner")
	style := s.alphaStyles(t)[0]
	styleName := s.text(t, `SELECT name FROM styles WHERE id = $1`, style)
	s.rules(t, []uuid.UUID{}, []string{}, true, 0)
	raw := s.session(t)
	first := s.send(t, raw, "reference", "image/jpeg", photo(t, 64, 64))
	second := s.send(t, raw, "reference", "image/jpeg", photo(t, 64, 64))
	s.work(t, 2)

	rec := s.send201(t, raw, "", with(
		"styleId", style, "name", "  D'Ana Segredo ", "instagram", "@Ana.Tattoo", "email", " Ana@Example.PT ",
		"referrerName", " Rita ", "firstTattoo", true, "heightCm", 8, "budgetMaxCents", 15000,
		"preferredDays", []string{"mon", "sat", "mon"}, "availabilityNote", "depois das 18h",
		// The visitor's order, not the upload order.
		"referenceMediaIds", []uuid.UUID{second, first},
	))
	if got := strings.TrimSpace(rec.Body.String()); got != `{"replyDays":3}` {
		t.Errorf("body %s, want only replyDays", got)
	}

	in := s.lead(t)
	str := func(p *string) string {
		if p == nil {
			return "<nil>"
		}
		return *p
	}
	got := []string{
		in.Status, str(in.Name), str(in.PhoneE164), str(in.InstagramHandle), str(in.Email), str(in.Source),
		str(in.ReferrerName), str(in.AvailabilityNote), in.Idea, in.View, in.Zone, in.Side, in.Locale, in.Mode,
		strings.Join(in.PreferredDays, ","),
	}
	want := []string{
		"new", "D'Ana Segredo", phoneE164, "ana.tattoo", "ana@example.pt", "instagram",
		"Rita", "depois das 18h", ideaText, "front", "forearm", "left", "pt-PT", "form", "mon,sat",
	}
	if !slices.Equal(got, want) {
		t.Errorf("lead\n got %q\nwant %q", got, want)
	}
	if in.ClientID != nil || in.StyleID == nil || *in.StyleID != style || in.FirstTattoo == nil || !*in.FirstTattoo ||
		in.BudgetMaxCents == nil || *in.BudgetMaxCents != 15000 || in.Croqui != nil {
		t.Errorf("lead %+v", in)
	}
	if size := s.text(t, `SELECT width_cm::text || 'x' || height_cm::text FROM intakes`); size != "12.5x8.0" {
		t.Errorf("size %s, want 12.5x8.0", size)
	}
	wantAssets := []string{"reference 0 " + second.String(), "reference 1 " + first.String()}
	if got := s.assets(t, in.ID); !slices.Equal(got, wantAssets) {
		t.Errorf("assets %q, want %q", got, wantAssets)
	}
	if _, ok := s.stored(t, raw); ok {
		t.Error("the session outlived the submit")
	}

	if args := s.text(t, `SELECT string_agg(args::text, ';') FROM river_job WHERE kind = 'notify_new_intake' AND queue = 'email'`); args != `{"intake_id": "`+in.ID.String()+`", "tenant_id": "`+s.a.ID.String()+`"}` {
		t.Errorf("job args %s, want the two ids only", args)
	}
	s.work(t, 1)
	mails := s.mails(t)
	if len(mails) != 2 {
		t.Fatalf("%d mails, want one per owner", len(mails))
	}
	link := baseURL + "/app/intakes/" + in.ID.String()
	for _, to := range []string{"owner@alpha.test", "owner2@alpha.test"} {
		m, ok := mails[to]
		if !ok {
			t.Fatalf("no mail to %s", to)
		}
		// The studio's locale (en), not the visitor's.
		if m.Subject != "New tattoo request" {
			t.Errorf("subject %q", m.Subject)
		}
		for _, has := range []string{"D'Ana", styleName, "Forearm", "12.5 × 8 cm", link} {
			if !strings.Contains(m.Text, has) {
				t.Errorf("text lacks %q:\n%s", has, m.Text)
			}
		}
		if !strings.Contains(m.HTML, "D&#39;Ana") || strings.Contains(m.HTML, "D'Ana") || !strings.Contains(m.HTML, link) {
			t.Errorf("html does not escape the name or lacks the link:\n%s", m.HTML)
		}
		for _, all := range []string{m.Subject, m.Text, m.HTML} {
			for _, private := range []string{"Segredo", "912345678", "912-345", "ana.tattoo", "ana@example", "andorinha", "Rita", "18h"} {
				if strings.Contains(strings.ToLower(all), strings.ToLower(private)) {
					t.Errorf("mail holds %q:\n%s", private, all)
				}
			}
		}
	}
}

func TestSubmitCroqui(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)
	art := s.send(t, raw, "reference", "image/jpeg", photo(t, 64, 64))
	// Completed is enough: these are still processing at submit. Of two drawings the lead
	// keeps the one it names.
	s.send(t, raw, "croqui", "image/png", drawing(t))
	sketch := s.send(t, raw, "croqui", "image/png", drawing(t))
	croqui := body{"x": 0, "y": 1, "scale": 0.4, "rotation": -180, "opacity": 0.1, "flipped": true, "artworkMediaId": art}
	s.send201(t, raw, "", with("referenceMediaIds", []uuid.UUID{art}, "croqui", croqui, "croquiMediaId", sketch))

	in := s.lead(t)
	var got body
	if err := json.Unmarshal(in.Croqui, &got); err != nil {
		t.Fatalf("croqui %q: %v", in.Croqui, err)
	}
	if len(got) != 7 || got["y"] != 1.0 || got["rotation"] != -180.0 || got["flipped"] != true || got["artworkMediaId"] != art.String() {
		t.Errorf("croqui %v", got)
	}
	want := []string{"croqui 0 " + sketch.String(), "reference 0 " + art.String()}
	if a := s.assets(t, in.ID); !slices.Equal(a, want) {
		t.Errorf("assets %q, want %q", a, want)
	}
}

func TestSubmitDeclinedLeavesNoRow(t *testing.T) {
	s := newSite(t)
	excluded := s.alphaStyles(t)[0]
	s.rules(t, []uuid.UUID{excluded}, []string{"hand"}, false, 8000)
	raw := s.session(t)
	taken := func(pairs ...any) body {
		return with(append([]any{"budgetAcknowledged", true}, pairs...)...)
	}
	hand := body{"view": "front", "zone": "hand", "side": "left"}
	for code, b := range map[string]body{
		"declined_style":         taken("styleId", excluded),
		"declined_placement":     taken("placement", hand),
		"declined_cover_up":      taken("coverUp", true),
		"declined_below_minimum": taken("budgetMaxCents", 7999),
	} {
		wantError(t, s.submit(t, "alpha", raw, "", address(), b), 422, code)
	}
	// A hard no comes before the acknowledgement of the minimum, and after the fields.
	wantError(t, s.submit(t, "alpha", raw, "", address(), with("coverUp", true)), 422, "declined_cover_up")
	wantError(t, s.submit(t, "alpha", raw, "", address(), taken("coverUp", true, "idea", "")), 422, "invalid_idea")

	if n := len(s.leads(t)); n != 0 {
		t.Fatalf("%d intakes after declines, want none", n)
	}
	s.work(t, 0)
	// The session is still good: the visitor changes the answer. At the minimum is enough.
	s.send201(t, raw, "", taken("budgetMaxCents", 8000))
}

func TestSubmitValidates(t *testing.T) {
	s := newSite(t)
	s.rules(t, []uuid.UUID{}, []string{}, true, 8000)
	raw := s.session(t)
	foreign := s.send(t, s.session(t), "reference", "image/jpeg", photo(t, 64, 64))
	mine := s.send(t, raw, "reference", "image/jpeg", photo(t, 64, 64))
	sketch := s.send(t, raw, "croqui", "image/png", drawing(t))
	unsent := started(t, s.createUpload(t, "alpha", raw, "reference", "image/jpeg", 10)).MediaID
	s.work(t, 3)

	ack := func(pairs ...any) body {
		return with(append([]any{"budgetAcknowledged", true, "referenceMediaIds", []uuid.UUID{mine}}, pairs...)...)
	}
	place := func(view, zone, side string) body {
		return body{"view": view, "zone": zone, "side": side}
	}
	croqui := func(key string, v any) body {
		c := body{"x": 0.5, "y": 0.5, "scale": 1, "rotation": 0, "opacity": 1, "flipped": false, "artworkMediaId": mine}
		c[key] = v
		return c
	}
	refs := func(ids ...uuid.UUID) body { return ack("referenceMediaIds", ids) }
	long := func(n int) string { return strings.Repeat("é", n) }
	cases := []struct {
		name string
		code string
		body body
	}{
		{"unknown style", "invalid_style", ack("styleId", uuid.New())},
		{"idea of 1001 runes", "invalid_idea", ack("idea", long(1001))},
		{"blank idea", "invalid_idea", ack("idea", "   ")},
		{"idea with a control character", "invalid_idea", ack("idea", "a\x00b")},
		{"idea with an escape character", "invalid_idea", ack("idea", "a\x1bb")},
		{"idea with a tab", "invalid_idea", ack("idea", "a\tb")},
		{"idea of only line breaks", "invalid_idea", ack("idea", " \r\n\n\r ")},
		{"idea of 1001 runes with a line break", "invalid_idea", ack("idea", long(999)+"\r\nb")},
		{"name with a lone return", "invalid_name", ack("name", "Ana\rBcc")},
		{"unknown view", "invalid_placement", ack("placement", place("top", "forearm", "left"))},
		{"unknown zone", "invalid_placement", ack("placement", place("front", "tail", "left"))},
		{"unknown side", "invalid_placement", ack("placement", place("front", "forearm", "up"))},
		{"croqui x", "invalid_placement", ack("croqui", croqui("x", 1.01))},
		{"croqui y", "invalid_placement", ack("croqui", croqui("y", -0.01))},
		{"croqui scale", "invalid_placement", ack("croqui", croqui("scale", 0))},
		{"croqui rotation 180", "invalid_placement", ack("croqui", croqui("rotation", 180))},
		{"croqui rotation", "invalid_placement", ack("croqui", croqui("rotation", -180.5))},
		{"croqui opacity", "invalid_placement", ack("croqui", croqui("opacity", 0.05))},
		{"croqui artwork not a reference of the lead", "invalid_placement", ack("croqui", croqui("artworkMediaId", foreign))},
		{"width 0", "invalid_size", ack("widthCm", 0)},
		{"width 0.9", "invalid_size", ack("widthCm", 0.9)},
		{"width 200.1", "invalid_size", ack("widthCm", 200.1)},
		{"width of two decimals", "invalid_size", ack("widthCm", 12.55)},
		{"height 0", "invalid_size", ack("heightCm", 0)},
		{"height of two decimals", "invalid_size", ack("heightCm", 1.01)},
		{"negative budget", "invalid_budget", ack("budgetMaxCents", -1)},
		{"minimum not acknowledged", "minimum_not_acknowledged", with()},
		{"no name", "invalid_name", ack("name", nil)},
		{"name of 81 runes", "invalid_name", ack("name", long(81))},
		{"name with a newline", "invalid_name", ack("name", "Ana\nBcc")},
		{"phone of another country without its code", "invalid_phone", ack("phone", "612345678")},
		{"handle with a space", "invalid_instagram", ack("instagram", "ana tattoo")},
		{"email", "invalid_email", ack("email", "ana@nowhere")},
		{"neither phone nor handle", "contact_required", ack("phone", nil)},
		{"known with no link and no contacts", "contact_required", ack("asKnownClient", true, "name", nil, "phone", nil)},
		{"another session's reference", "reference_not_found", refs(foreign)},
		{"never completed reference", "reference_not_found", refs(unsent)},
		{"unknown reference", "reference_not_found", refs(uuid.New())},
		{"a reference twice", "reference_not_found", refs(mine, mine)},
		{"a croqui as a reference", "reference_not_found", refs(sketch)},
		{"a reference as the croqui", "reference_not_found", ack("croquiMediaId", mine)},
		{"another's croqui", "reference_not_found", ack("croquiMediaId", uuid.New())},
	}
	for _, c := range cases {
		rec := s.submit(t, "alpha", raw, "", address(), c.body)
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), `"`+c.code+`"`) {
			t.Errorf("%s: %d %s; want 422 %s", c.name, rec.Code, rec.Body, c.code)
		}
	}
	for name, b := range map[string]body{
		"source":            ack("source", "tiktok"),
		"locale":            ack("locale", "fr"),
		"mode":              ack("mode", "voice"),
		"preferred day":     ack("preferredDays", []string{"monday"}),
		"referrer of 81":    ack("referrerName", long(81)),
		"note of 201 runes": ack("availabilityNote", long(201)),
	} {
		rec := s.submit(t, "alpha", raw, "", address(), b)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"invalid_request"`) {
			t.Errorf("%s: %d %s; want 400 invalid_request", name, rec.Code, rec.Body)
		}
	}
	if n := len(s.leads(t)); n != 0 {
		t.Fatalf("%d intakes after refused submits, want none", n)
	}
	s.work(t, 0)
	// A session may upload more than a lead keeps.
	four := s.session(t)
	ids := []uuid.UUID{}
	for range 4 {
		ids = append(ids, s.send(t, four, "reference", "image/jpeg", photo(t, 64, 64)))
	}
	s.work(t, 4)
	wantError(t, s.submit(t, "alpha", four, "", address(), refs(ids...)), 422, "reference_not_found")
	if n := len(s.leads(t)); n != 0 {
		t.Fatalf("%d intakes after four references, want none", n)
	}
	// Every limit, met exactly.
	s.send201(t, raw, "", ack("idea", long(1000), "widthCm", 1, "heightCm", 200, "name", long(80),
		"referrerName", long(80), "availabilityNote", long(200), "phone", nil, "instagram", "ana"))
}

// A number without its code is one of the studio's country, which the form is told; a studio
// in a zone we have no country for asks for the code.
func TestSubmitPhoneOfStudioCountry(t *testing.T) {
	s := newSite(t)
	for _, c := range []struct {
		zone, prefix, typed, stored string
	}{
		{"Europe/Lisbon", "+351", "912 345 678", "+351912345678"},
		{"Europe/Madrid", "+34", "600 000 117", "+34600000117"},
		{"Europe/Madrid", "+34", "+351 912 345 678", "+351912345678"},
		{"Europe/London", "", "912 345 678", ""},
	} {
		if _, err := s.d.Owner.Exec(t.Context(), `UPDATE tenants SET time_zone = $2 WHERE id = $1`, s.a.ID, c.zone); err != nil {
			t.Fatal(err)
		}
		public := s.call(t, http.MethodGet, "/public/studios/alpha/intake", "", nil).Body.String()
		if told := strings.Contains(public, `"phoneCountry":{`); told != (c.prefix != "") ||
			told && !strings.Contains(public, `"prefix":"`+c.prefix+`"`) {
			t.Errorf("%s: the form is told %s; want the prefix %q", c.zone, public, c.prefix)
		}
		b := with("phone", c.typed)
		if c.stored == "" {
			wantError(t, s.submit(t, "alpha", s.session(t), "", address(), b), 422, "invalid_phone")
			continue
		}
		s.send201(t, s.session(t), "", b)
		if got := s.text(t, `SELECT phone_e164 FROM intakes ORDER BY created_at DESC LIMIT 1`); got != c.stored {
			t.Errorf("%s: %q is stored as %s; want %s", c.zone, c.typed, got, c.stored)
		}
	}
}

// The idea comes from a multi-line box: its line breaks are kept, as "\n".
func TestSubmitIdeaLineBreaks(t *testing.T) {
	s := newSite(t)
	s.send201(t, s.session(t), "", with("idea", "\r\n Uma andorinha.\r\nPequena.\rA preto.\n\nSem sombra. \r\n"))
	if got, want := s.lead(t).Idea, "Uma andorinha.\nPequena.\nA preto.\n\nSem sombra."; got != want {
		t.Errorf("idea %q, want %q", got, want)
	}
}

// "\r\n" is one rune of the 1000.
func TestSubmitIdeaLineBreakAtLimit(t *testing.T) {
	s := newSite(t)
	s.send201(t, s.session(t), "", with("idea", strings.Repeat("é", 998)+"\r\nb"))
	if got := utf8.RuneCountInString(s.lead(t).Idea); got != 1000 {
		t.Errorf("%d runes stored, want 1000", got)
	}
}

// A number no column type holds is the caller's mistake, not ours.
func TestSubmitNumberOverflow(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)
	for field, v := range map[string]json.Number{
		"budgetMaxCents": "2147483648", "widthCm": "1e400", "heightCm": "1e400",
	} {
		rec := s.submit(t, "alpha", raw, "", address(), with(field, v))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"invalid_request"`) {
			t.Errorf("%s %s: %d %s; want 400 invalid_request", field, v, rec.Code, rec.Body)
		}
	}
	if n := len(s.leads(t)); n != 0 {
		t.Fatalf("%d intakes, want none", n)
	}
	s.send201(t, raw, "", with("budgetMaxCents", 2147483647))
}

func TestSubmitFailedVariantsAccepted(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)
	ref := s.send(t, raw, "reference", "image/jpeg", []byte("not a picture"))
	s.work(t, 1)
	if state := s.text(t, `SELECT state FROM media WHERE id = $1`, ref); state != "failed" {
		t.Fatalf("media is %s, want failed", state)
	}
	s.send201(t, raw, "", with("referenceMediaIds", []uuid.UUID{ref}))
}

func TestSubmitOnce(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)
	s.send201(t, raw, "", form())
	wantError(t, s.submit(t, "alpha", raw, "", address(), form()), 401, "intake_session_invalid")
	// Nor at another studio, nor without one.
	wantError(t, s.submit(t, "bravo", s.session(t), "", address(), form()), 401, "intake_session_invalid")
	wantError(t, s.submit(t, "alpha", "", "", address(), form()), 401, "intake_session_invalid")
	wantError(t, s.submit(t, "nobody", raw, "", address(), form()), 404, "studio_not_found")
	s.lead(t)
	s.work(t, 1)
}

// Every submit is past the session check before any of them writes, so only the delete
// inside the transaction can keep the others out.
func TestSubmitConcurrentlyOnce(t *testing.T) {
	s := newSite(t)
	raw := s.session(t)
	ref := s.send(t, raw, "reference", "image/jpeg", photo(t, 64, 64))
	s.work(t, 1)
	const n = 3
	var arrived sync.WaitGroup
	arrived.Add(n)
	s.visitors.onKnown = func() { arrived.Done(); arrived.Wait() }
	b := with("asKnownClient", true, "referenceMediaIds", []uuid.UUID{ref})
	codes := make(chan string, n)
	for range n {
		remote := address()
		go func() {
			rec := s.submit(t, "alpha", raw, "", remote, b)
			var e api.Error
			_ = json.Unmarshal(rec.Body.Bytes(), &e)
			codes <- strconv.Itoa(rec.Code) + " " + e.Code
		}()
	}
	var got []string
	for range n {
		select {
		case c := <-codes:
			got = append(got, c)
		case <-time.After(30 * time.Second):
			t.Fatalf("only %q answered", got)
		}
	}
	slices.Sort(got)
	want := []string{"201 ", "401 intake_session_invalid", "401 intake_session_invalid"}
	if !slices.Equal(got, want) {
		t.Fatalf("answers %q, want %q", got, want)
	}
	s.lead(t)
	s.work(t, 1)
}

func TestKnownVisitorPrefill(t *testing.T) {
	// Contacts a forwarded link's holder might send, which must not be kept.
	known := func() body {
		return with("asKnownClient", true, "name", "Mallory", "phone", "+351911111111",
			"instagram", "mallory", "email", "mallory@evil.test")
	}
	for name, consent := range map[string]bool{"with consent": true, "without consent": false} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			id, cookie := s.client(t, "Maria Sobrenome", consent)
			rec := s.send201(t, s.session(t), cookie, known())
			if got := strings.TrimSpace(rec.Body.String()); got != `{}` {
				t.Errorf("body %s, want nothing about the client", got)
			}
			in := s.lead(t)
			if in.ClientID == nil || *in.ClientID != id || in.Name != nil || in.PhoneE164 != nil ||
				in.InstagramHandle != nil || in.Email != nil {
				t.Errorf("lead %+v, want the client and no contacts", in)
			}
			if got, want := s.signals(t), map[bool]string{true: "1", false: "0"}[consent]; got != want {
				t.Errorf("%s intake signals, want %s", got, want)
			}
			s.work(t, 1)
			m := s.mails(t)["owner@alpha.test"]
			if !strings.Contains(m.Text, "Maria") || strings.Contains(m.Text, "Sobrenome") || strings.Contains(m.Text, "Mallory") {
				t.Errorf("mail names the wrong person:\n%s", m.Text)
			}
		})
	}
	t.Run("asKnownClient with no contacts", func(t *testing.T) {
		s := newSite(t)
		_, cookie := s.client(t, "Maria", false)
		s.send201(t, s.session(t), cookie, with("asKnownClient", true, "name", nil, "phone", nil))
	})
	t.Run("revoked link", func(t *testing.T) {
		s := newSite(t)
		id, cookie := s.client(t, "Maria", true)
		ctx := context.Background()
		if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
			return q.RevokeClientLinks(ctx, sqlc.RevokeClientLinksParams{StudioID: s.a.ID, ClientID: id})
		}); err != nil {
			t.Fatal(err)
		}
		raw := s.session(t)
		wantError(t, s.submit(t, "alpha", raw, cookie, address(), with("asKnownClient", true, "name", nil, "phone", nil)),
			422, "contact_required")
		// With contacts they are used, for nobody's client.
		s.send201(t, raw, cookie, known())
		if in := s.lead(t); in.ClientID != nil || in.Name == nil || *in.Name != "Mallory" {
			t.Errorf("lead %+v, want the typed contacts and no client", in)
		}
		if got := s.signals(t); got != "0" {
			t.Errorf("%s intake signals, want none", got)
		}
	})
	t.Run("not the client", func(t *testing.T) {
		s := newSite(t)
		_, cookie := s.client(t, "Maria", true)
		s.send201(t, s.session(t), cookie, form())
		if in := s.lead(t); in.ClientID != nil || in.PhoneE164 == nil {
			t.Errorf("lead %+v, want the typed contacts and no client", in)
		}
		if got := s.signals(t); got != "0" {
			t.Errorf("%s intake signals, want none", got)
		}
	})
}

func TestSubmitSignalBestEffort(t *testing.T) {
	s := newSite(t)
	_, cookie := s.client(t, "Maria", true)
	s.visitors.recordErr = errors.New("signals are down")
	s.send201(t, s.session(t), cookie, with("asKnownClient", true))
	s.lead(t)
	s.work(t, 1)
}

func TestSubmitRateLimited(t *testing.T) {
	s := newSite(t)
	const remote = "198.51.100.9:1000"
	raw := s.session(t)
	stored := func(when string) {
		t.Helper()
		if rec := s.submit(t, "alpha", s.sessionAt(t, "alpha"), "", remote, form()); rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s; want 201", when, rec.Code, rec.Body)
		}
	}
	// Refused submits, of every kind, leave the five as they were.
	for range 2 {
		wantError(t, s.submit(t, "alpha", raw, "", remote, with("idea", "")), 422, "invalid_idea")
		wantError(t, s.submit(t, "alpha", raw, "", remote, with("source", "tiktok")), 400, "invalid_request")
		wantError(t, s.submit(t, "alpha", "", "", remote, form()), 401, "intake_session_invalid")
	}
	for range 5 {
		stored("after refused ones")
	}
	wantError(t, s.submit(t, "alpha", raw, "", remote, form()), 429, "too_many_intakes")
	// Another address has its own five.
	s.send201(t, raw, "", form())
	s.offset.Store(int64(61 * time.Minute))
	stored("an hour later")
}

func TestSubmitAttemptsLimited(t *testing.T) {
	s := newSite(t)
	const remote = "198.51.100.10:1000"
	raw := s.session(t)
	for range 30 {
		wantError(t, s.submit(t, "alpha", raw, "", remote, with("idea", "")), 422, "invalid_idea")
	}
	// The same answer as over the five, though nothing was stored.
	wantError(t, s.submit(t, "alpha", raw, "", remote, form()), 429, "too_many_intakes")
	s.offset.Store(int64(61 * time.Minute))
	if rec := s.submit(t, "alpha", raw, "", remote, form()); rec.Code != http.StatusCreated {
		t.Fatalf("an hour later: %d %s", rec.Code, rec.Body)
	}
}

// Five submits of one address are on their way, none of them stored yet: a sixth is
// refused. One of the five is refused in the end, and its place is free again.
func TestSubmitRateLimitParallel(t *testing.T) {
	s := newSite(t)
	const remote = "198.51.100.11:1000"
	arrived, gate := make(chan struct{}, 5), make(chan struct{})
	s.visitors.onKnown = func() { arrived <- struct{}{}; <-gate }
	codes := make(chan int, 5)
	for i := range 5 {
		raw, b := s.sessionAt(t, "alpha"), with("asKnownClient", true)
		if i == 0 {
			b["idea"] = ""
		}
		go func() { codes <- s.submit(t, "alpha", raw, "", remote, b).Code }()
	}
	timeout := time.After(30 * time.Second)
	for range 5 {
		select {
		case <-arrived:
		case <-timeout:
			t.Fatal("the five did not get past the limit")
		}
	}
	for range 3 {
		wantError(t, s.submit(t, "alpha", s.sessionAt(t, "alpha"), "", remote, form()), 429, "too_many_intakes")
	}
	close(gate)
	var got []int
	for range 5 {
		select {
		case c := <-codes:
			got = append(got, c)
		case <-timeout:
			t.Fatalf("only %d answered", got)
		}
	}
	slices.Sort(got)
	if want := []int{201, 201, 201, 201, 422}; !slices.Equal(got, want) {
		t.Fatalf("answers %d, want %d", got, want)
	}
	if rec := s.submit(t, "alpha", s.sessionAt(t, "alpha"), "", remote, form()); rec.Code != http.StatusCreated {
		t.Fatalf("in the refused one's place: %d %s", rec.Code, rec.Body)
	}
	wantError(t, s.submit(t, "alpha", s.sessionAt(t, "alpha"), "", remote, form()), 429, "too_many_intakes")
	if n := len(s.leads(t)); n != 5 {
		t.Fatalf("%d leads, want 5", n)
	}
}

// sessionAt starts a session of the studio slug from an address of its own, so that a test
// may start as many as it needs.
func (s site) sessionAt(t *testing.T, slug string) string {
	t.Helper()
	rec := s.startSession(t, slug, address())
	var b sessionBody
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Token == "" {
		t.Fatalf("start session: %d %s", rec.Code, rec.Body)
	}
	return b.Token
}

// storeLeads submits n leads to the studio slug, each from its own address.
func (s site) storeLeads(t *testing.T, slug string, n int) {
	t.Helper()
	for range n {
		if rec := s.submit(t, slug, s.sessionAt(t, slug), "", address(), form()); rec.Code != http.StatusCreated {
			t.Fatalf("submit: %d %s; want 201", rec.Code, rec.Body)
		}
	}
}

// wantMailJobs says how many leads alpha has and for how many of them the owners' mail was
// enqueued, worked or not.
func (s site) wantMailJobs(t *testing.T, when string, leads, jobs int) {
	t.Helper()
	got := s.text(t, `SELECT (SELECT count(*) FROM intakes) || ' leads, ' || count(*) || ' mails'
		FROM river_job WHERE kind = 'notify_new_intake' AND args->>'tenant_id' = $1`, s.a.ID.String())
	if want := strconv.Itoa(leads) + " leads, " + strconv.Itoa(jobs) + " mails"; got != want {
		t.Fatalf("%s: %s; want %s", when, got, want)
	}
}

// age makes alpha's leads older by an interval. Their time is the database's, so the test's
// clock does not move it.
func (s site) age(t *testing.T, by string) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, s.a.ID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE intakes SET created_at = created_at - $1::text::interval`, by); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestNewLeadMailHourlyCap(t *testing.T) {
	s := newSite(t)
	s.storeLeads(t, "alpha", 5)
	s.wantMailJobs(t, "the first five", 5, 5)
	s.storeLeads(t, "alpha", 2)
	s.wantMailJobs(t, "over the hour's five", 7, 5)
	// Another studio is told of its own.
	s.storeLeads(t, "bravo", 1)
	s.work(t, 6)
	s.age(t, "61 minutes")
	s.storeLeads(t, "alpha", 1)
	s.wantMailJobs(t, "an hour later", 8, 6)
	s.work(t, 1)
}

func TestNewLeadMailDailyCap(t *testing.T) {
	s := newSite(t)
	for range 4 {
		s.storeLeads(t, "alpha", 5)
		s.age(t, "61 minutes")
	}
	s.wantMailJobs(t, "twenty in five hours", 20, 20)
	// The hour has none, so this is the day's limit alone.
	s.storeLeads(t, "alpha", 1)
	s.wantMailJobs(t, "the twenty-first", 21, 20)
	s.work(t, 20)
	s.age(t, "24 hours")
	s.storeLeads(t, "alpha", 1)
	s.wantMailJobs(t, "a day later", 22, 21)
	s.work(t, 1)
}

// Leads sent at the same moment, each from its own address, do not get past the cap by not
// seeing each other.
func TestNewLeadMailCapParallel(t *testing.T) {
	s := newSite(t)
	const n = 12
	var arrived sync.WaitGroup
	arrived.Add(n)
	s.visitors.onKnown = func() { arrived.Done(); arrived.Wait() }
	codes := make(chan int, n)
	for range n {
		raw, remote := s.sessionAt(t, "alpha"), address()
		go func() { codes <- s.submit(t, "alpha", raw, "", remote, with("asKnownClient", true)).Code }()
	}
	timeout := time.After(30 * time.Second)
	for range n {
		select {
		case c := <-codes:
			if c != http.StatusCreated {
				t.Errorf("answer %d, want 201", c)
			}
		case <-timeout:
			t.Fatal("not every submit was answered")
		}
	}
	s.wantMailJobs(t, "all at once", n, 5)
	s.work(t, 5)
}

// job is the state of the one notify_new_intake job.
func (s site) job(t *testing.T) string {
	t.Helper()
	return s.text(t, `SELECT state::text FROM river_job WHERE kind = 'notify_new_intake'`)
}

func TestNotifyRateLimitSnoozes(t *testing.T) {
	s := newSite(t)
	s.send201(t, s.session(t), "", form())
	s.outbox.RateLimitNext(1, time.Minute)
	s.work(t, 1)
	if state := s.job(t); state != "scheduled" || len(s.mails(t)) != 0 {
		t.Fatalf("job %s with %d mails, want it snoozed and nothing sent", state, len(s.mails(t)))
	}
}

type brokenMail struct{}

func (brokenMail) Send(context.Context, mailer.Message) error { return errors.New("provider down") }

func TestNotifyFailedSendRetries(t *testing.T) {
	s := newSite(t)
	s.send201(t, s.session(t), "", form())
	w := river.NewWorkers()
	intake.NewService(jobstest.Runner(t, s.d.Runtime), nil, nil, brokenMail{}, intake.Config{PublicBaseURL: baseURL}, time.Now).AddWorkers(w)
	if n := jobstest.WorkAvailable(t, s.d.Runtime, w); n != 1 {
		t.Fatalf("worked %d jobs, want 1", n)
	}
	if state := s.job(t); state != "retryable" {
		t.Fatalf("job %s, want retryable", state)
	}
}

func TestNotifyIntakeGone(t *testing.T) {
	s := newSite(t)
	ctx := context.Background()
	if err := jobstest.Runner(t, s.d.Runtime).GlobalJobs(ctx, func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, intake.NotifyNewIntakeArgs{TenantID: s.a.ID, IntakeID: uuid.New()}, nil)
	}); err != nil {
		t.Fatal(err)
	}
	s.work(t, 1)
	if state := s.job(t); state != "completed" || len(s.mails(t)) != 0 {
		t.Fatalf("job %s with %d mails, want completed and nothing sent", state, len(s.mails(t)))
	}
}

// A first word that does not look like a name is not mailed, and a pt-PT studio reads its
// sizes with a decimal comma.
func TestNotifyNameAndDecimal(t *testing.T) {
	for _, c := range []struct{ locale, name, greeting, size string }{
		{"pt-PT", "https://evil.example/login", "Alguém enviou um pedido", "12,5 cm"},
		{"en", "+351912345678", "Someone sent a request", "12.5 cm"},
		{"es", "evil.example", "Alguien ha enviado una solicitud", "12,5 cm"},
		{"pt-PT", "João Segredo", "João enviou um pedido", "12,5 cm"},
	} {
		t.Run(c.locale+" "+c.name, func(t *testing.T) {
			s := newSite(t)
			s.studioLocale(t, c.locale)
			s.send201(t, s.session(t), "", with("name", c.name))
			s.work(t, 1)
			m := s.mails(t)["owner@alpha.test"]
			for _, has := range []string{c.greeting, c.size} {
				if !strings.Contains(m.Text, has) || !strings.Contains(m.HTML, has) {
					t.Errorf("mail lacks %q:\n%s", has, m.Text)
				}
			}
			for _, all := range []string{m.Subject, m.Text, m.HTML} {
				if strings.Contains(all, "evil") || strings.Contains(all, "912345678") {
					t.Errorf("mail holds what the visitor typed as a name:\n%s", all)
				}
			}
		})
	}
}

func (s site) studioLocale(t *testing.T, locale string) {
	t.Helper()
	if _, err := s.d.Owner.Exec(context.Background(),
		`UPDATE tenants SET default_locale = $1 WHERE id = $2`, locale, s.a.ID); err != nil {
		t.Fatal(err)
	}
}

// Every zone and locale the mail can be asked for has its words.
func TestNewIntakeMailLocales(t *testing.T) {
	zones := []api.Zone{
		"head_neck", "chest", "stomach", "ribs", "upper_back", "lower_back", "shoulder", "upper_arm",
		"forearm", "hand", "fingers", "hip", "thigh", "calf", "ankle_foot", "other",
	}
	subjects := map[string]string{"pt-PT": "Novo pedido de tatuagem", "en": "New tattoo request", "es": "Nueva solicitud de tatuaje"}
	for locale, want := range subjects {
		for _, z := range zones {
			if !z.Valid() {
				t.Fatalf("%s is not a zone", z)
			}
			subject, text, html, err := i18n.Render(locale, "new_intake", i18n.NewIntakeData{
				FirstName: "Ana", Zone: string(z), Size: "12 cm", URL: "https://x.test/app/intakes/1",
			})
			if err != nil || subject != want || !strings.Contains(text, "Ana") || html == "" {
				t.Fatalf("%s %s: %q %v\n%s", locale, z, subject, err, text)
			}
			if strings.Contains(text, "zone.") {
				t.Fatalf("%s %s has no label:\n%s", locale, z, text)
			}
		}
	}
}
