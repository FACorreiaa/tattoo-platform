package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
)

func TestEveryOperationHasAccess(t *testing.T) {
	spec, err := api.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	inSpec := map[string]bool{}
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			if op.OperationID == "" {
				t.Errorf("%s %s has no operationId", method, path)
				continue
			}
			inSpec[op.OperationID] = true
			if _, ok := operationAccess[op.OperationID]; !ok {
				t.Errorf("operation %s is not in operationAccess", op.OperationID)
			}
		}
	}
	for id := range operationAccess {
		if !inSpec[id] {
			t.Errorf("operationAccess has %s, which is not in the spec", id)
		}
	}
	for id := range staleTabOps {
		if !inSpec[id] {
			t.Errorf("staleTabOps has %s, which is not in the spec", id)
		}
	}
}

var tenantA = uuid.MustParse("00000000-0000-0000-0000-00000000000a")

// guarded serves one route through the guard, as op, and says whether the handler ran.
func guarded(t *testing.T, levels map[string]access, stale map[string]bool, op string, p *tenancy.Principal, method, header string) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	ran := false
	h := accessGuard(levels, stale, nil)(func(c *echo.Context, _ any) (any, error) {
		ran = true
		return nil, c.NoContent(http.StatusNoContent)
	}, op)
	e := echo.New()
	e.Any("/x", func(c *echo.Context) error {
		_, err := h(c, nil)
		return err
	})
	req := httptest.NewRequestWithContext(context.Background(), method, "/x", nil)
	if p != nil {
		req = req.WithContext(tenancy.WithPrincipal(req.Context(), *p))
	}
	if header != "" {
		req.Header.Set("X-Tp-Tenant", header)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec, ran
}

func codeOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var b struct{ Code, Message string }
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	if b.Message == "" {
		t.Errorf("body %q has no message", rec.Body.String())
	}
	return b.Code
}

func TestAccessLevels(t *testing.T) {
	levels := map[string]access{"open": accessOpen, "member": accessMember, "memberItem": accessMemberItem, "staff": accessStaff, "owner": accessOwner}
	type who struct {
		name string
		p    tenancy.Principal
	}
	people := []who{
		{"owner", tenancy.Principal{TenantID: tenantA, Role: "owner"}},
		{"artist", tenancy.Principal{TenantID: tenantA, Role: "artist"}},
		{"assistant", tenancy.Principal{TenantID: tenantA, Role: "assistant"}},
		{"guest active", tenancy.Principal{TenantID: tenantA, Role: "guest", GuestActive: true}},
		{"guest inactive", tenancy.Principal{TenantID: tenantA, Role: "guest"}},
	}
	const (
		ok  = http.StatusNoContent
		no  = http.StatusForbidden
		any = ""
	)
	// level -> expected per person, in people's order: status and code.
	type want struct {
		status int
		code   string
	}
	table := map[string][]want{
		"open":   {{ok, any}, {ok, any}, {ok, any}, {ok, any}, {ok, any}},
		"member": {{ok, any}, {ok, any}, {ok, any}, {ok, any}, {no, "guest_spot_inactive"}},
		// The handler answers an inactive guest the item's 404 (ruling T3).
		"memberItem": {{ok, any}, {ok, any}, {ok, any}, {ok, any}, {ok, any}},
		"staff":      {{ok, any}, {ok, any}, {ok, any}, {no, "forbidden_for_guest"}, {no, "guest_spot_inactive"}},
		"owner":      {{ok, any}, {no, "owner_only"}, {no, "owner_only"}, {no, "owner_only"}, {no, "guest_spot_inactive"}},
	}
	for op, wants := range table {
		for i, w := range people {
			t.Run(op+"/"+w.name, func(t *testing.T) {
				rec, ran := guarded(t, levels, nil, op, &w.p, http.MethodGet, "")
				if rec.Code != wants[i].status {
					t.Fatalf("status = %d, want %d (%s)", rec.Code, wants[i].status, rec.Body.String())
				}
				if ran != (wants[i].status == ok) {
					t.Fatalf("handler ran = %v", ran)
				}
				if wants[i].code != "" && codeOf(t, rec) != wants[i].code {
					t.Fatalf("code = %s, want %s", codeOf(t, rec), wants[i].code)
				}
			})
		}
	}
}

func TestUnknownOperationIsStaffOnly(t *testing.T) {
	logs := captureLogs(t)
	owner := tenancy.Principal{TenantID: tenantA, Role: "owner"}
	guest := tenancy.Principal{TenantID: tenantA, Role: "guest", GuestActive: true}

	if rec, ran := guarded(t, nil, nil, "mystery", &guest, http.MethodGet, ""); rec.Code != http.StatusForbidden || ran || codeOf(t, rec) != "forbidden_for_guest" {
		t.Fatalf("guest: status %d ran %v", rec.Code, ran)
	}
	if rec, ran := guarded(t, nil, nil, "mystery", &owner, http.MethodGet, ""); rec.Code != http.StatusNoContent || !ran {
		t.Fatalf("owner: status %d ran %v", rec.Code, ran)
	}
	if !strings.Contains(logs.String(), `"level":"ERROR"`) || !strings.Contains(logs.String(), "mystery") {
		t.Fatalf("no error log naming the operation: %s", logs)
	}
}

// captureLogs points slog's default logger at a buffer for the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestStaleTabWriteRejected(t *testing.T) {
	levels := map[string]access{"member": accessMember, "open": accessOpen, "openWrite": accessOpen}
	stale := map[string]bool{"openWrite": true}
	p := tenancy.Principal{TenantID: tenantA, Role: "owner"}
	other := uuid.New().String()

	cases := []struct {
		name, op, method, header string
		status                   int
		code                     string
		ran                      bool
	}{
		{"mismatch", "member", http.MethodPost, other, http.StatusConflict, "studio_changed", false},
		{"missing", "member", http.MethodPost, "", http.StatusBadRequest, "studio_header_required", false},
		{"garbage", "member", http.MethodDelete, "nope", http.StatusConflict, "studio_changed", false},
		{"match", "member", http.MethodPut, tenantA.String(), http.StatusNoContent, "", true},
		{"match upper case", "member", http.MethodPatch, "00000000-0000-0000-0000-00000000000A", http.StatusNoContent, "", true},
		{"get needs no header", "member", http.MethodGet, "", http.StatusNoContent, "", true},
		{"open write is exempt", "open", http.MethodPost, "", http.StatusNoContent, "", true},
		{"listed open write is checked", "openWrite", http.MethodPost, other, http.StatusConflict, "studio_changed", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, ran := guarded(t, levels, stale, tc.op, &p, tc.method, tc.header)
			if rec.Code != tc.status || ran != tc.ran {
				t.Fatalf("status %d ran %v, want %d %v", rec.Code, ran, tc.status, tc.ran)
			}
			if tc.code != "" && codeOf(t, rec) != tc.code {
				t.Fatalf("code = %s, want %s", codeOf(t, rec), tc.code)
			}
		})
	}
}

func TestStaleTabBeatsRoleDenial(t *testing.T) {
	levels := map[string]access{"staff": accessStaff, "owner": accessOwner}
	// The session now says guest at studio A; the tab still believes it is in studio B.
	for _, active := range []bool{true, false} {
		p := tenancy.Principal{TenantID: tenantA, Role: "guest", GuestActive: active}
		for op := range levels {
			rec, ran := guarded(t, levels, nil, op, &p, http.MethodPost, uuid.New().String())
			if rec.Code != http.StatusConflict || ran || codeOf(t, rec) != "studio_changed" {
				t.Fatalf("%s active=%v: status %d ran %v body %s", op, active, rec.Code, ran, rec.Body)
			}
		}
	}
}

func TestNoPrincipalLeavesTheAnswerToTheHandler(t *testing.T) {
	levels := map[string]access{"member": accessMember}
	if rec, ran := guarded(t, levels, nil, "member", nil, http.MethodPost, ""); rec.Code != http.StatusNoContent || !ran {
		t.Fatalf("status %d ran %v", rec.Code, ran)
	}
}

// TestStaleTabReadRejected runs the real tables: a studio read from a stale tab is refused when the
// tab names its studio, allowed when it names none, and the session's own operations never check.
func TestStaleTabReadRejected(t *testing.T) {
	p := tenancy.Principal{TenantID: tenantA, Role: "owner"}
	other := uuid.New().String()

	for _, op := range []string{"ListClients", "GetClient", "ListStudioMembers", "GetStudioSettings", "ListGuestSpots"} {
		t.Run(op+"/stale", func(t *testing.T) {
			rec, ran := guarded(t, operationAccess, staleTabOps, op, &p, http.MethodGet, other)
			if rec.Code != http.StatusConflict || ran || codeOf(t, rec) != "studio_changed" {
				t.Fatalf("status %d ran %v body %s", rec.Code, ran, rec.Body)
			}
		})
		t.Run(op+"/no header", func(t *testing.T) {
			if rec, ran := guarded(t, operationAccess, staleTabOps, op, &p, http.MethodGet, ""); rec.Code != http.StatusNoContent || !ran {
				t.Fatalf("status %d ran %v", rec.Code, ran)
			}
		})
		t.Run(op+"/same studio", func(t *testing.T) {
			if rec, ran := guarded(t, operationAccess, staleTabOps, op, &p, http.MethodGet, tenantA.String()); rec.Code != http.StatusNoContent || !ran {
				t.Fatalf("status %d ran %v", rec.Code, ran)
			}
		})
	}
	// GetMe is how a stale tab finds out: a 409 there would loop the recheck.
	exempt := []struct{ op, method string }{
		{"GetMe", http.MethodGet}, {"Logout", http.MethodPost}, {"SetActiveTenant", http.MethodPut},
	}
	for _, tc := range exempt {
		t.Run(tc.op+"/exempt", func(t *testing.T) {
			if rec, ran := guarded(t, operationAccess, staleTabOps, tc.op, &p, tc.method, other); rec.Code != http.StatusNoContent || !ran {
				t.Fatalf("status %d ran %v", rec.Code, ran)
			}
		})
	}
}

// TestStaleTabReadBeatsRoleDenial: an inactive guest's stale tab is told the studio changed, so it
// rechecks /me, rather than being told its spot is inactive in a studio it no longer shows.
func TestStaleTabReadBeatsRoleDenial(t *testing.T) {
	p := tenancy.Principal{TenantID: tenantA, Role: "guest"}
	rec, ran := guarded(t, operationAccess, staleTabOps, "ListClients", &p, http.MethodGet, uuid.New().String())
	if rec.Code != http.StatusConflict || ran || codeOf(t, rec) != "studio_changed" {
		t.Fatalf("status %d ran %v body %s", rec.Code, ran, rec.Body)
	}
}

// Using the console is a studio operation that was let through: not what every page asks, signed
// in or not, and not what was refused.
func TestGuardReportsConsoleUse(t *testing.T) {
	levels := map[string]access{"Open": accessOpen, "Member": accessMember, "Staff": accessStaff, "Owner": accessOwner}
	artist := &tenancy.Principal{UserID: uuid.New(), TenantID: tenantA, Role: "artist"}
	for name, tc := range map[string]struct {
		op     string
		p      *tenancy.Principal
		method string
		want   int
	}{
		"a read":              {"Staff", artist, http.MethodGet, 1},
		"a member read":       {"Member", artist, http.MethodGet, 1},
		"an open operation":   {"Open", artist, http.MethodGet, 0},
		"refused by role":     {"Owner", artist, http.MethodGet, 0},
		"refused as stale":    {"Staff", artist, http.MethodPost, 0}, // no X-Tp-Tenant
		"nobody signed in":    {"Staff", nil, http.MethodGet, 0},
		"no studio is active": {"Staff", &tenancy.Principal{UserID: uuid.New()}, http.MethodGet, 0},
	} {
		var used []tenancy.Principal
		h := accessGuard(levels, nil, func(_ context.Context, p tenancy.Principal) { used = append(used, p) })(
			func(c *echo.Context, _ any) (any, error) { return nil, c.NoContent(http.StatusNoContent) }, tc.op)
		e := echo.New()
		e.Any("/x", func(c *echo.Context) error {
			_, err := h(c, nil)
			return err
		})
		req := httptest.NewRequestWithContext(context.Background(), tc.method, "/x", nil)
		if tc.p != nil {
			req = req.WithContext(tenancy.WithPrincipal(req.Context(), *tc.p))
		}
		e.ServeHTTP(httptest.NewRecorder(), req)
		if len(used) != tc.want || (tc.want == 1 && used[0] != *tc.p) {
			t.Errorf("%s: reported %v, want %d", name, used, tc.want)
		}
	}
}
