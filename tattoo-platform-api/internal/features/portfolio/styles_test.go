package portfolio_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// style creates an active style at position in tenant and returns its id.
func (s studio) style(t *testing.T, tenant uuid.UUID, name string, position int16) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
		st, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: tenant, Name: name, Position: position})
		id = st.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func (s studio) archiveStyle(t *testing.T, id uuid.UUID) {
	t.Helper()
	s.asSystem(t, s.a.ID, `UPDATE styles SET archived_at = now() WHERE id = $1`, id)
}

// styleIDs is the styleIds of a console post answer, sorted. It fails when the field is
// absent or null: the contract says it is always an array.
func styleIDs(t *testing.T, rec *httptest.ResponseRecorder) []uuid.UUID {
	t.Helper()
	var body struct {
		StyleIDs *[]uuid.UUID `json:"styleIds"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v: %s", err, rec.Body)
	}
	if body.StyleIDs == nil {
		t.Fatalf("styleIds is absent or null: %s", rec.Body)
	}
	return sorted(*body.StyleIDs)
}

func sorted(ids []uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return out
}

func wantStyles(t *testing.T, what string, rec *httptest.ResponseRecorder, status int, want ...uuid.UUID) {
	t.Helper()
	wantOK(t, rec, status)
	if got := styleIDs(t, rec); !slices.Equal(got, sorted(want)) {
		t.Errorf("%s: styleIds = %v, want %v", what, got, sorted(want))
	}
}

// publicStyles are the styles of a public post answer, as "name" strings in order. It
// fails when the field is absent or null.
func publicStyles(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var body struct {
		Styles *[]struct {
			ID   uuid.UUID `json:"id"`
			Name string    `json:"name"`
		} `json:"styles"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode: %v: %s", err, raw)
	}
	if body.Styles == nil {
		t.Fatalf("styles is absent or null: %s", raw)
	}
	out := make([]string, 0, len(*body.Styles))
	for _, st := range *body.Styles {
		if st.ID == uuid.Nil {
			t.Fatalf("a style has no id: %s", raw)
		}
		out = append(out, st.Name)
	}
	return out
}

// publicPage is a page of alpha's public posts with query: each post's id and style names.
type publicPage struct {
	ids    []uuid.UUID
	styles map[uuid.UUID][]string
	next   string
}

func (s studio) publicPage(t *testing.T, query string) publicPage {
	t.Helper()
	rec := s.call(t, http.MethodGet, "/public/studios/alpha/posts"+query, "", uuid.Nil, nil)
	wantOK(t, rec, http.StatusOK)
	var body struct {
		Items      []json.RawMessage `json:"items"`
		NextCursor string            `json:"nextCursor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Items == nil {
		t.Fatalf("items is absent or null: %s", rec.Body)
	}
	page := publicPage{styles: map[uuid.UUID][]string{}, next: body.NextCursor}
	for _, raw := range body.Items {
		var p struct {
			ID uuid.UUID `json:"id"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		page.ids = append(page.ids, p.ID)
		page.styles[p.ID] = publicStyles(t, raw)
	}
	return page
}
