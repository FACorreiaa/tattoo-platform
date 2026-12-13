package consent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/consent"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/httpx"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/token"
)

// studio is a server with two studios, alpha and bravo. In alpha an owner and an active
// guest are signed in; in bravo an owner.
type studio struct {
	fixture
	server               *echo.Echo
	a, b                 uuid.UUID
	owner, guest, ownerB string // sessions
	guestID              uuid.UUID
}

func newStudio(t *testing.T) studio {
	t.Helper()
	f := newFixture(t)
	outbox := mailer.NewOutbox()
	runtime := jobstest.Runner(t, f.d.Runtime)
	idSvc := identity.NewService(runtime, outbox, identity.Config{PublicBaseURL: "http://app.test"}, time.Now)
	s := studio{
		fixture: f,
		server: httpx.NewServer(httpx.Deps{
			Env:      "dev",
			Tenancy:  tenancy.NewService(runtime),
			Identity: idSvc,
			Consent:  consent.NewHandler(consent.NewService(runtime)),
			Outbox:   outbox,
		}),
	}
	s.a, s.b = f.tenant(t, "alpha"), f.tenant(t, "bravo")
	s.member(t, s.a, "owner@alpha.test", "owner")
	s.member(t, s.b, "owner@bravo.test", "owner")
	s.guestID = s.activeGuest(t, s.a, "guest@elsewhere.test")
	signIn := func(email string) string { return identitytest.SignIn(t, f.d, idSvc, outbox, email) }
	s.owner, s.guest, s.ownerB = signIn("owner@alpha.test"), signIn("guest@elsewhere.test"), signIn("owner@bravo.test")
	return s
}

func (s studio) member(t *testing.T, tenantID uuid.UUID, email, role string) uuid.UUID {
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
func (s studio) activeGuest(t *testing.T, tenantID uuid.UUID, email string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	user := s.member(t, tenantID, email, "guest")
	today := time.Now().UTC().Truncate(24 * time.Hour)
	var spot uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		sp, err := q.CreateGuestSpot(ctx, sqlc.CreateGuestSpotParams{
			TenantID: tenantID, UserID: user, GuestName: "Guest", StartsOn: today.AddDate(0, 0, -1), EndsOn: today.AddDate(0, 0, 1),
		})
		spot = sp.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.sys.WithTenant(ctx, rls.Scope{TenantID: tenantID, UserID: user, Role: rls.RoleGuestInactive}, func(q *sqlc.Queries) error {
		_, err := q.AcceptGuestSpot(ctx, spot)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return user
}

// send serves a request with the given body and content type, the session cookie unless
// session is empty, and X-Tp-Tenant unless tenant is uuid.Nil.
func (s studio) send(t *testing.T, method, path, session string, tenant uuid.UUID, contentType string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), method, path, body)
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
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

// call sends body as JSON (none when nil).
func (s studio) call(t *testing.T, method, path, session string, tenant uuid.UUID, body any) *httptest.ResponseRecorder {
	t.Helper()
	if body == nil {
		return s.send(t, method, path, session, tenant, "", nil)
	}
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return s.send(t, method, path, session, tenant, "application/json", bytes.NewReader(b))
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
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

type recordBody struct {
	ID             uuid.UUID  `json:"id"`
	Channel        string     `json:"channel"`
	Status         string     `json:"status"`
	Proof          string     `json:"proof"`
	WordingVersion string     `json:"wordingVersion"`
	RecordedBy     *uuid.UUID `json:"recordedBy"`
	CreatedAt      time.Time  `json:"createdAt"`
}

type consentsBody struct {
	Current map[string]recordBody `json:"current"`
	History struct {
		Items []recordBody `json:"items"`
		Total int          `json:"total"`
	} `json:"history"`
}

type unsubscribeBody struct {
	StudioName string `json:"studioName"`
	Channel    string `json:"channel"`
	Done       bool   `json:"done"`
}

func TestRecordConsent(t *testing.T) {
	s := newStudio(t)
	c := s.client(t, s.a, uuid.Nil)
	path := "/clients/" + c.String() + "/consents"
	in := func(channel, status, proof string) map[string]any {
		return map[string]any{"channel": channel, "status": status, "proof": proof}
	}

	wantError(t, s.call(t, http.MethodPost, path, s.owner, s.a, in("email", "granted", "ab")), http.StatusUnprocessableEntity, "invalid_proof")
	wantError(t, s.call(t, http.MethodPost, path, s.owner, s.a, in("sms", "granted", "Paper form")), http.StatusUnprocessableEntity, "invalid_consent_channel")
	wantError(t, s.call(t, http.MethodPost, path, s.owner, s.a, in("email", "maybe", "Paper form")), http.StatusUnprocessableEntity, "invalid_consent_status")
	wantError(t, s.call(t, http.MethodPost, path, s.owner, uuid.Nil, in("email", "granted", "Paper form")), http.StatusBadRequest, "studio_header_required")
	wantError(t, s.call(t, http.MethodPost, path, "", uuid.Nil, in("email", "granted", "Paper form")), http.StatusUnauthorized, "unauthenticated")

	rec := s.call(t, http.MethodPost, path, s.owner, s.a, in("email", "granted", "Formulário em papel, 10/12"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("record: %d %s", rec.Code, rec.Body)
	}
	if got, want := keysOf(t, rec.Body.Bytes()), []string{"channel", "createdAt", "id", "proof", "recordedBy", "status", "wordingVersion"}; !slices.Equal(got, want) {
		t.Fatalf("record keys = %v, want %v", got, want)
	}
	r := decodeJSON[recordBody](t, rec)
	if r.Channel != "email" || r.Status != "granted" || r.WordingVersion != "consent-v1" || r.RecordedBy == nil {
		t.Fatalf("record = %+v", r)
	}
	if rec := s.call(t, http.MethodPost, path, s.owner, s.a, in("email", "withdrawn", "Asked by phone")); rec.Code != http.StatusCreated {
		t.Fatalf("withdraw: %d %s", rec.Code, rec.Body)
	}

	rec = s.call(t, http.MethodGet, path, s.owner, uuid.Nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	got := decodeJSON[consentsBody](t, rec)
	if len(got.Current) != 1 || got.Current["email"].Status != "withdrawn" || got.Current["email"].Proof != "Asked by phone" {
		t.Fatalf("current = %+v; want only email, withdrawn: the latest record wins", got.Current)
	}
	if got.History.Total != 2 || len(got.History.Items) != 2 || got.History.Items[0].Status != "withdrawn" {
		t.Fatalf("history = %+v; want 2 records, newest first", got.History)
	}

	// A guest on a client not assigned to them: 404, never 403. The same for another
	// studio's owner.
	wantError(t, s.call(t, http.MethodGet, path, s.guest, uuid.Nil, nil), http.StatusNotFound, "client_not_found")
	wantError(t, s.call(t, http.MethodPost, path, s.guest, s.a, in("email", "granted", "Paper form")), http.StatusNotFound, "client_not_found")
	wantError(t, s.call(t, http.MethodGet, path, s.ownerB, uuid.Nil, nil), http.StatusNotFound, "client_not_found")

	mine := s.client(t, s.a, s.guestID)
	minePath := "/clients/" + mine.String() + "/consents"
	if rec := s.call(t, http.MethodPost, minePath, s.guest, s.a, in("whatsapp", "granted", "Paper form")); rec.Code != http.StatusCreated {
		t.Fatalf("guest records on own client: %d %s", rec.Code, rec.Body)
	}
	if rec := s.call(t, http.MethodGet, minePath, s.guest, uuid.Nil, nil); rec.Code != http.StatusOK || decodeJSON[consentsBody](t, rec).Current["whatsapp"].Status != "granted" {
		t.Fatalf("guest reads own client: %d %s", rec.Code, rec.Body)
	}
}

func TestUnsubscribeOverHTTP(t *testing.T) {
	s := newStudio(t)
	c := s.client(t, s.a, uuid.Nil)
	raw := s.mint(t, s.a, c, consent.ChannelEmail)
	path := "/public/unsubscribe/" + raw

	for range 2 {
		rec := s.call(t, http.MethodGet, path, "", uuid.Nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("get: %d %s", rec.Code, rec.Body)
		}
		if got := decodeJSON[unsubscribeBody](t, rec); got != (unsubscribeBody{StudioName: "Studio alpha", Channel: "email", Done: false}) {
			t.Fatalf("get = %+v; want Studio alpha, email, not done", got)
		}
	}
	if n := len(s.withdrawals(t, s.a, c, consent.ChannelEmail)); n != 0 {
		t.Fatalf("%d withdrawn rows after GETs, want 0", n)
	}

	for range 2 {
		rec := s.call(t, http.MethodPost, path, "", uuid.Nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("post: %d %s", rec.Code, rec.Body)
		}
		// The public answer names the studio and the channel, never the client.
		if got, want := keysOf(t, rec.Body.Bytes()), []string{"channel", "done", "studioName"}; !slices.Equal(got, want) {
			t.Fatalf("post keys = %v, want %v", got, want)
		}
		if strings.Contains(rec.Body.String(), "example.test") || strings.Contains(rec.Body.String(), "Client") {
			t.Fatalf("post leaks the client: %s", rec.Body)
		}
		if got := decodeJSON[unsubscribeBody](t, rec); !got.Done {
			t.Fatalf("post = %+v; want done", got)
		}
	}
	if n := len(s.withdrawals(t, s.a, c, consent.ChannelEmail)); n != 1 {
		t.Fatalf("%d withdrawn rows after two POSTs, want 1", n)
	}
	if got := decodeJSON[unsubscribeBody](t, s.call(t, http.MethodGet, path, "", uuid.Nil, nil)); !got.Done {
		t.Fatalf("get after post = %+v; want done", got)
	}
}

func TestUnsubscribeUnknownTokenOverHTTP(t *testing.T) {
	s := newStudio(t)
	unknown, _ := token.New()
	for _, raw := range []string{unknown, "not-a-token"} {
		wantError(t, s.call(t, http.MethodGet, "/public/unsubscribe/"+raw, "", uuid.Nil, nil), http.StatusNotFound, "unsubscribe_not_found")
		wantError(t, s.call(t, http.MethodPost, "/public/unsubscribe/"+raw, "", uuid.Nil, nil), http.StatusNotFound, "unsubscribe_not_found")
	}
}

// TestOneClickForm: RFC 8058 one-click. A mail client POSTs List-Unsubscribe=One-Click,
// urlencoded or as multipart; a browser form may send nothing. The path token is the
// authority, so each body is accepted and ignored.
func TestOneClickForm(t *testing.T) {
	s := newStudio(t)
	multipartBody := func() (string, io.Reader) {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		if err := w.WriteField("List-Unsubscribe", "One-Click"); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return w.FormDataContentType(), &buf
	}
	for _, tc := range []struct {
		name string
		body func() (string, io.Reader)
	}{
		{"empty", func() (string, io.Reader) { return "", nil }},
		{"urlencoded", func() (string, io.Reader) {
			return "application/x-www-form-urlencoded", strings.NewReader("List-Unsubscribe=One-Click")
		}},
		{"multipart", multipartBody},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := s.client(t, s.a, uuid.Nil)
			raw := s.mint(t, s.a, c, consent.ChannelEmail)
			contentType, body := tc.body()
			rec := s.send(t, http.MethodPost, "/public/unsubscribe/"+raw, "", uuid.Nil, contentType, body)
			if rec.Code != http.StatusOK {
				t.Fatalf("post: %d %s", rec.Code, rec.Body)
			}
			if got := decodeJSON[unsubscribeBody](t, rec); !got.Done || got.Channel != "email" {
				t.Fatalf("post = %+v; want done", got)
			}
			if n := len(s.withdrawals(t, s.a, c, consent.ChannelEmail)); n != 1 {
				t.Fatalf("%d withdrawn rows, want 1", n)
			}
		})
	}
}

// TestUnsubscribeIgnoresStaleTab: the studio of an unsubscribe comes from the token, not
// the session, so the stale-tab check does not apply. A member signed in to another
// studio, sending X-Tp-Tenant for it, for this one, or not at all, still unsubscribes.
func TestUnsubscribeIgnoresStaleTab(t *testing.T) {
	s := newStudio(t)
	for name, header := range map[string]uuid.UUID{"no header": uuid.Nil, "own studio": s.b, "token's studio": s.a, "unknown studio": uuid.New()} {
		t.Run(name, func(t *testing.T) {
			c := s.client(t, s.a, uuid.Nil)
			raw := s.mint(t, s.a, c, consent.ChannelEmail)
			if rec := s.call(t, http.MethodGet, "/public/unsubscribe/"+raw, s.ownerB, header, nil); rec.Code != http.StatusOK {
				t.Fatalf("get: %d %s", rec.Code, rec.Body)
			}
			rec := s.call(t, http.MethodPost, "/public/unsubscribe/"+raw, s.ownerB, header, nil)
			if rec.Code != http.StatusOK || !decodeJSON[unsubscribeBody](t, rec).Done {
				t.Fatalf("post: %d %s", rec.Code, rec.Body)
			}
			if n := len(s.withdrawals(t, s.a, c, consent.ChannelEmail)); n != 1 {
				t.Fatalf("%d withdrawn rows, want 1", n)
			}
		})
	}
}

// TestMalformedOneClickBody: a form body that does not parse is refused before the
// handler runs (the generated binder parses it), as a 400, never a 500, and nothing is
// withdrawn.
func TestMalformedOneClickBody(t *testing.T) {
	s := newStudio(t)
	c := s.client(t, s.a, uuid.Nil)
	raw := s.mint(t, s.a, c, consent.ChannelEmail)
	for name, tc := range map[string]struct{ contentType, body string }{
		"multipart without boundary": {"multipart/form-data", "List-Unsubscribe=One-Click"},
		"bad urlencoding":            {"application/x-www-form-urlencoded", "List-Unsubscribe=%zz"},
	} {
		t.Run(name, func(t *testing.T) {
			rec := s.send(t, http.MethodPost, "/public/unsubscribe/"+raw, "", uuid.Nil, tc.contentType, strings.NewReader(tc.body))
			wantError(t, rec, http.StatusBadRequest, "invalid_request")
		})
	}
	if n := len(s.withdrawals(t, s.a, c, consent.ChannelEmail)); n != 0 {
		t.Fatalf("%d withdrawn rows, want 0", n)
	}
}

// syncBuffer is a bytes.Buffer safe for the log handler and the test to share.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// captureLogs sends the default logger to a buffer for the rest of the test.
func captureLogs(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

// TestUnsubscribeTokenNotLogged: the raw token is a capability (whoever holds it can
// withdraw the client's consent), so it never reaches the logs. The request log keeps the
// route template and a redacted path, on success, on 404, and on a 500 (a urlencoded body
// with a semicolon, which the binder refuses with an untyped error).
func TestUnsubscribeTokenNotLogged(t *testing.T) {
	s := newStudio(t)
	c := s.client(t, s.a, uuid.Nil)
	raw := s.mint(t, s.a, c, consent.ChannelEmail)
	unknown, _ := token.New()
	logs := captureLogs(t)

	path := "/public/unsubscribe/" + raw
	if rec := s.call(t, http.MethodGet, path, "", uuid.Nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	if rec := s.call(t, http.MethodPost, path, "", uuid.Nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("post: %d %s", rec.Code, rec.Body)
	}
	wantError(t, s.call(t, http.MethodGet, "/public/unsubscribe/"+unknown, "", uuid.Nil, nil), http.StatusNotFound, "unsubscribe_not_found")
	rec := s.send(t, http.MethodPost, path, "", uuid.Nil, "application/x-www-form-urlencoded", strings.NewReader("a;b=c"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("semicolon body: %d %s; want the 500 this test uses to reach the unhandled-error log", rec.Code, rec.Body)
	}

	out := logs.String()
	for _, tok := range []string{raw, unknown} {
		if strings.Contains(out, tok) {
			t.Fatalf("logs contain a raw unsubscribe token:\n%s", out)
		}
	}
	if n := strings.Count(out, `"route":"/public/unsubscribe/:token"`); n != 4 {
		t.Errorf("%d request logs name the route, want 4:\n%s", n, out)
	}
	if n := strings.Count(out, `"path":"/public/unsubscribe/[redacted]"`); n < 5 {
		t.Errorf("%d logs carry the redacted path, want the 4 requests and the unhandled error:\n%s", n, out)
	}
	if !strings.Contains(out, `"msg":"unhandled error"`) {
		t.Errorf("no unhandled-error log for the 500:\n%s", out)
	}
}
