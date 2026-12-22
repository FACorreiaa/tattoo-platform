package polls_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/styles"
	"tt-platform-api/internal/platform/rls"
)

type pollStyles struct {
	tipo, archivedGroup, archived, grouped, ungrouped uuid.UUID
}

// styleValues gives alpha one value of each kind a poll option may or may not name.
func (s site) styleValues(t *testing.T) pollStyles {
	t.Helper()
	ctx := context.Background()
	var out pollStyles
	err := rls.New(s.d.Runtime).WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		group := func(name, target string) (uuid.UUID, error) {
			g, err := q.CreateStyleGroup(ctx, sqlc.CreateStyleGroupParams{TenantID: s.a.ID, Name: name, Target: target})
			return g.ID, err
		}
		value := func(name string, groupID *uuid.UUID) (uuid.UUID, error) {
			st, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: s.a.ID, Name: name, GroupID: groupID})
			return st.ID, err
		}
		photo, err := group("Tipo", styles.TargetPhoto)
		if err != nil {
			return err
		}
		live, err := group("Estilo", styles.TargetPost)
		if err != nil {
			return err
		}
		old, err := group("Antigo", styles.TargetPost)
		if err != nil {
			return err
		}
		if out.tipo, err = value("Cicatrizada", &photo); err != nil {
			return err
		}
		if out.grouped, err = value("Fineline", &live); err != nil {
			return err
		}
		if out.archived, err = value("Tribal", &live); err != nil {
			return err
		}
		if out.archivedGroup, err = value("Dragão", &old); err != nil {
			return err
		}
		if out.ungrouped, err = value("Blackwork", nil); err != nil {
			return err
		}
		if _, err := q.ArchiveStyle(ctx, sqlc.ArchiveStyleParams{ID: out.archived, Archived: true}); err != nil {
			return err
		}
		// The group alone: its value stays unarchived.
		_, err = q.ArchiveStyleGroup(ctx, sqlc.ArchiveStyleGroupParams{ID: old, Archived: true})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func styledOptions(style uuid.UUID) []map[string]any {
	return []map[string]any{{"label": "A"}, {"label": "B", "styleId": style}}
}

// A poll option names a post value: never a photo's Tipo, nor a value that is archived or
// in an archived group. Creating a poll and replacing a draft check the same way.
func TestPollOptionTipoRefused(t *testing.T) {
	s := newSite(t)
	v := s.styleValues(t)
	body := func(style uuid.UUID) map[string]any {
		return map[string]any{"question": "Which?", "options": styledOptions(style)}
	}
	refused := []struct {
		name  string
		style uuid.UUID
	}{{"tipo", v.tipo}, {"archived group", v.archivedGroup}, {"archived value", v.archived}}
	for _, c := range refused {
		t.Run("create "+c.name, func(t *testing.T) {
			wantError(t, s.call(t, http.MethodPost, "/polls", s.owner, body(c.style)), http.StatusUnprocessableEntity, "invalid_style")
		})
		t.Run("update "+c.name, func(t *testing.T) {
			p := s.draft(t, "Q", "Yes", "No")
			wantError(t, s.call(t, http.MethodPut, "/polls/"+p.ID.String(), s.owner, body(c.style)), http.StatusUnprocessableEntity, "invalid_style")
			// The refused update left the draft as it was.
			list := decode[struct{ Items []pollBody }](t, s.call(t, http.MethodGet, "/polls", s.owner, nil), http.StatusOK)
			i := slices.IndexFunc(list.Items, func(q pollBody) bool { return q.ID == p.ID })
			if i < 0 {
				t.Fatalf("draft %s is not listed", p.ID)
			}
			if o := list.Items[i].Options; len(o) != 2 || o[0].Label != "Yes" || o[1].Label != "No" || o[0].StyleID != nil || o[1].StyleID != nil {
				t.Errorf("options kept: %+v", o)
			}
		})
	}
	accepted := []struct {
		name  string
		style uuid.UUID
	}{{"ungrouped", v.ungrouped}, {"post group", v.grouped}}
	for _, c := range accepted {
		t.Run("create "+c.name, func(t *testing.T) {
			p := decode[pollBody](t, s.call(t, http.MethodPost, "/polls", s.owner, body(c.style)), http.StatusCreated)
			if got := p.Options[1].StyleID; got == nil || *got != c.style {
				t.Errorf("style: %v, want %v", got, c.style)
			}
		})
		t.Run("update "+c.name, func(t *testing.T) {
			p := s.draft(t, "Q", "Yes", "No")
			q := decode[pollBody](t, s.call(t, http.MethodPut, "/polls/"+p.ID.String(), s.owner, body(c.style)), http.StatusOK)
			if got := q.Options[1].StyleID; got == nil || *got != c.style {
				t.Errorf("style: %v, want %v", got, c.style)
			}
		})
	}
}
