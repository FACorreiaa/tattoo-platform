package portfolio_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/google/uuid"
)

// galleryPost is a post of a public page: its id, cover and the Tipo of each image.
type galleryPost struct {
	ID     uuid.UUID
	Cover  int
	Tipos  []string // "" for an image with no Tipo
	Styles []string
}

// galleryPage is a page of alpha's public posts with the tags it applied.
type galleryPage struct {
	Posts   []galleryPost
	Applied []uuid.UUID
	Sort    string
	Next    string
	// Filterable is nil when the field is absent.
	Filterable *bool
}

func (g galleryPage) ids() []uuid.UUID {
	out := make([]uuid.UUID, 0, len(g.Posts))
	for _, p := range g.Posts {
		out = append(out, p.ID)
	}
	return out
}

func (g galleryPage) post(t *testing.T, id uuid.UUID) galleryPost {
	t.Helper()
	for _, p := range g.Posts {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("post %s is not on the page %v", id, g.ids())
	return galleryPost{}
}

// gallery is alpha's public list with query, which must be 200.
func (s studio) gallery(t *testing.T, query string) galleryPage {
	t.Helper()
	rec := s.call(t, http.MethodGet, "/public/studios/alpha/posts"+query, "", uuid.Nil, nil)
	wantOK(t, rec, http.StatusOK)
	var body struct {
		Items []struct {
			ID     uuid.UUID `json:"id"`
			Cover  *int      `json:"cover"`
			Images []struct {
				Tag *struct {
					ID   uuid.UUID `json:"id"`
					Name string    `json:"name"`
				} `json:"tag"`
			} `json:"images"`
		} `json:"items"`
		Applied *[]struct {
			ID uuid.UUID `json:"id"`
		} `json:"applied"`
		Sort       string `json:"sort"`
		NextCursor string `json:"nextCursor"`
		Filterable *bool  `json:"filterable"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v: %s", err, rec.Body)
	}
	if body.Applied == nil {
		t.Fatalf("applied is absent or null: %s", rec.Body)
	}
	out := galleryPage{Sort: body.Sort, Next: body.NextCursor, Filterable: body.Filterable}
	for _, a := range *body.Applied {
		out.Applied = append(out.Applied, a.ID)
	}
	for _, it := range body.Items {
		if it.Cover == nil {
			t.Fatalf("cover is absent: %s", rec.Body)
		}
		p := galleryPost{ID: it.ID, Cover: *it.Cover}
		for _, im := range it.Images {
			name := ""
			if im.Tag != nil {
				name = im.Tag.Name
			}
			p.Tipos = append(p.Tipos, name)
		}
		out.Posts = append(out.Posts, p)
	}
	return out
}

// tagQuery is "?tag=a&tag=b" for tags, escaped.
func tagQuery(tags ...string) string {
	q := url.Values{"tag": tags}
	return "?" + q.Encode()
}

// publishTagged publishes a post of alpha with styles and one ready photo for each of
// tipos (nil for a photo with no Tipo), and returns its id.
func (s studio) publishTagged(t *testing.T, styles []uuid.UUID, tipos ...*uuid.UUID) uuid.UUID {
	t.Helper()
	imgs := make([]tipoImage, 0, len(tipos))
	for _, tp := range tipos {
		imgs = append(imgs, tipoImage{MediaID: s.ready(t, s.artistID), PhotoStyleID: tp})
	}
	if styles == nil {
		styles = []uuid.UUID{}
	}
	rec := s.createPostIn(t, s.artist, s.a.ID, map[string]any{"caption": "work", "media": imgs, "publish": true, "styleIds": styles})
	wantOK(t, rec, http.StatusCreated)
	return decodeJSON[postBody](t, rec).ID
}

func sameSet(a, b []uuid.UUID) bool { return slices.Equal(sorted(a), sorted(b)) }

func TestGalleryTagFilter(t *testing.T) {
	s := newStudio(t)
	estilo := s.group(t, s.a.ID, "Estilo", "post")
	tipo := s.group(t, s.a.ID, "Tipo", "photo")
	greek, roman := s.styleIn(t, s.a.ID, estilo, "Greek"), s.styleIn(t, s.a.ID, estilo, "Roman")
	healed := s.styleIn(t, s.a.ID, tipo, "Cicatrizada")

	a := s.publishTagged(t, []uuid.UUID{greek}, nil, &healed) // healed is photo 2
	b := s.publishTagged(t, []uuid.UUID{greek}, nil)
	c := s.publishTagged(t, []uuid.UUID{roman}, &healed)
	d := s.publishTagged(t, nil, nil)

	if got := s.gallery(t, ""); !sameSet(got.ids(), []uuid.UUID{a, b, c, d}) || len(got.Applied) != 0 || got.Sort != "recent" {
		t.Fatalf("no filter: %v applied %v sort %q", got.ids(), got.Applied, got.Sort)
	}
	if got := s.gallery(t, ""); got.post(t, a).Tipos[1] != "Cicatrizada" || got.post(t, a).Tipos[0] != "" {
		t.Errorf("A's image Tipos = %v, want none then Cicatrizada", got.post(t, a).Tipos)
	}

	cases := []struct {
		name    string
		tags    []uuid.UUID
		want    []uuid.UUID
		applied []uuid.UUID
		covers  map[uuid.UUID]int
	}{
		{"one value", []uuid.UUID{greek}, []uuid.UUID{a, b}, []uuid.UUID{greek}, nil},
		{"two values of a group widen", []uuid.UUID{greek, roman}, []uuid.UUID{a, b, c}, []uuid.UUID{greek, roman}, nil},
		{"two groups narrow, with a cover", []uuid.UUID{greek, healed}, []uuid.UUID{a}, []uuid.UUID{greek, healed}, map[uuid.UUID]int{a: 1}},
		{"the photo group alone", []uuid.UUID{healed}, []uuid.UUID{a, c}, []uuid.UUID{healed}, map[uuid.UUID]int{a: 1, c: 0}},
	}
	for _, tc := range cases {
		strs := make([]string, 0, len(tc.tags))
		for _, id := range tc.tags {
			strs = append(strs, id.String())
		}
		got := s.gallery(t, tagQuery(strs...))
		if !sameSet(got.ids(), tc.want) {
			t.Errorf("%s: posts %v, want %v", tc.name, got.ids(), tc.want)
		}
		if !slices.Equal(got.Applied, tc.applied) {
			t.Errorf("%s: applied %v, want %v", tc.name, got.Applied, tc.applied)
		}
		for id, want := range tc.covers {
			if c := got.post(t, id).Cover; c != want {
				t.Errorf("%s: cover of %s = %d, want %d", tc.name, id, c, want)
			}
		}
	}
	// Without a photo value selected, the cover is the first image.
	if got := s.gallery(t, tagQuery(greek.String())); got.post(t, a).Cover != 0 {
		t.Errorf("cover without a Tipo = %d, want 0", got.post(t, a).Cover)
	}
	// The filter keeps the keyset pages.
	first := s.gallery(t, tagQuery(greek.String(), roman.String())+"&limit=2")
	if len(first.Posts) != 2 || first.Next == "" {
		t.Fatalf("first page %v next %q", first.ids(), first.Next)
	}
	second := s.gallery(t, tagQuery(greek.String(), roman.String())+"&limit=2&cursor="+first.Next)
	if !sameSet(append(first.ids(), second.ids()...), []uuid.UUID{a, b, c}) || len(second.Posts) != 1 || second.Next != "" {
		t.Errorf("second page %v next %q", second.ids(), second.Next)
	}
	// One post answers the same shape.
	rec := s.call(t, http.MethodGet, "/public/studios/alpha/posts/"+a.String(), "", uuid.Nil, nil)
	wantOK(t, rec, http.StatusOK)
	one := decodeJSON[struct {
		Cover  *int `json:"cover"`
		Images []struct {
			Tag *struct{ Name string } `json:"tag"`
		} `json:"images"`
	}](t, rec)
	if one.Cover == nil || *one.Cover != 0 || len(one.Images) != 2 || one.Images[0].Tag != nil || one.Images[1].Tag == nil || one.Images[1].Tag.Name != "Cicatrizada" {
		t.Errorf("post page cover/tags: %s", rec.Body)
	}
}

func TestGalleryIgnoresDeadTags(t *testing.T) {
	s := newStudio(t)
	estilo := s.group(t, s.a.ID, "Estilo", "post")
	old := s.group(t, s.a.ID, "Antigo", "post")
	greek, latin := s.styleIn(t, s.a.ID, estilo, "Greek"), s.styleIn(t, s.a.ID, estilo, "Latin")
	inOld := s.styleIn(t, s.a.ID, old, "Viking")
	otherGroup := s.group(t, s.b.ID, "Estilo", "post")
	foreign := s.styleIn(t, s.b.ID, otherGroup, "Greek")

	a := s.publishTagged(t, []uuid.UUID{greek, latin, inOld}, nil)
	b := s.publishTagged(t, []uuid.UUID{latin}, nil)
	c := s.publishTagged(t, nil, nil)
	s.archiveStyle(t, latin)
	s.archiveGroup(t, old)
	all := []uuid.UUID{a, b, c}

	for name, tag := range map[string]string{
		"an archived value":            latin.String(),
		"a value of an archived group": inOld.String(),
		"another studio's id":          foreign.String(),
		"an unknown id":                uuid.NewString(),
		"a malformed string":           "not-a-uuid",
	} {
		got := s.gallery(t, tagQuery(tag))
		if !sameSet(got.ids(), all) || len(got.Applied) != 0 {
			t.Errorf("%s: posts %v applied %v, want all %v and none applied", name, got.ids(), got.Applied, all)
		}
	}
	got := s.gallery(t, tagQuery(latin.String(), "not-a-uuid", greek.String(), foreign.String(), inOld.String()))
	if !sameSet(got.ids(), []uuid.UUID{a}) || !slices.Equal(got.Applied, []uuid.UUID{greek}) {
		t.Errorf("mixed: posts %v applied %v, want Greek's post alone", got.ids(), got.Applied)
	}
	wantError(t, s.call(t, http.MethodGet, "/public/studios/nowhere/posts?tag=not-a-uuid", "", uuid.Nil, nil), http.StatusNotFound, "studio_not_found")

	// 21 distinct tags: the first 20 apply and the 21st is ignored like an unknown id.
	many := make([]uuid.UUID, 0, 21)
	for i := range 21 {
		many = append(many, s.styleIn(t, s.a.ID, estilo, fmt.Sprintf("Many %d", i)))
	}
	first := s.publishTagged(t, []uuid.UUID{many[0]}, nil)
	last := s.publishTagged(t, []uuid.UUID{many[20]}, nil)
	strs := make([]string, 0, 22)
	for _, id := range many {
		strs = append(strs, id.String())
	}
	strs = append(strs[:3], append([]string{many[1].String()}, strs[3:]...)...) // a repeat counts once
	got = s.gallery(t, tagQuery(strs...))
	if !sameSet(got.ids(), []uuid.UUID{first}) || !slices.Equal(got.Applied, many[:20]) {
		t.Errorf("21 tags: posts %v (first %s, last %s) applied %d, want the first 20 applied", got.ids(), first, last, len(got.Applied))
	}
}

func TestVisiblePostsAgree(t *testing.T) {
	s := newStudio(t)
	estilo := s.group(t, s.a.ID, "Estilo", "post")
	tipo := s.group(t, s.a.ID, "Tipo", "photo")
	greek := s.styleIn(t, s.a.ID, estilo, "Greek")
	healed := s.styleIn(t, s.a.ID, tipo, "Cicatrizada")

	var visible []uuid.UUID
	for range 13 {
		visible = append(visible, s.publishTagged(t, []uuid.UUID{greek}, nil))
	}
	// A published post whose only image is processing: a guest's publish can leave one.
	hidden := func(styles []uuid.UUID, keep bool) uuid.UUID {
		t.Helper()
		media := []uuid.UUID{s.mediaRow(t, s.a.ID, s.artistID, "post", "processing")}
		if keep {
			media = append([]uuid.UUID{s.ready(t, s.artistID)}, media...)
		}
		rec := s.createPostIn(t, s.artist, s.a.ID, map[string]any{"caption": "work", "media": images(media...), "styleIds": styles})
		wantOK(t, rec, http.StatusCreated)
		id := decodeJSON[postBody](t, rec).ID
		s.asSystem(t, s.a.ID, `UPDATE posts SET state = 'published', published_at = now() WHERE id = $1`, id)
		s.asSystem(t, s.a.ID, `UPDATE media SET photo_style_id = $1 WHERE id = $2`, healed, media[len(media)-1])
		return id
	}
	hiddenOnly := []uuid.UUID{hidden([]uuid.UUID{greek}, false), hidden([]uuid.UUID{greek}, false), hidden([]uuid.UUID{greek}, false)}
	halfReady := hidden(nil, true) // a ready photo with no Tipo and a processing one with Cicatrizada

	page := s.gallery(t, "?limit=12")
	if len(page.Posts) != 12 || page.Next == "" {
		t.Fatalf("page of 12 has %d posts, next %q; want a full page", len(page.Posts), page.Next)
	}
	rest := s.gallery(t, "?limit=12&cursor="+page.Next)
	got := append(page.ids(), rest.ids()...)
	// halfReady is visible (it has a ready image); the all-processing posts never are.
	want := append(slices.Clone(visible), halfReady)
	if !sameSet(got, want) || len(rest.Posts) != 2 || rest.Next != "" {
		t.Errorf("pages hold %v, want %v", got, want)
	}
	for _, id := range hiddenOnly {
		if slices.Contains(got, id) {
			t.Errorf("post %s has no ready image but is listed", id)
		}
	}
	// A photo value matches through a ready photo only.
	if got := s.gallery(t, tagQuery(healed.String())); len(got.Posts) != 0 {
		t.Errorf("Cicatrizada on a processing photo matches %v", got.ids())
	}

	counts := map[string]int{}
	for _, g := range s.tagFacets(t) {
		for _, v := range g.Values {
			counts[v.Name] = v.Count
		}
	}
	if counts["Greek"] != 13 {
		t.Errorf("Greek counts %d, want 13 (the three all-processing posts are not visible)", counts["Greek"])
	}
	if c, ok := counts["Cicatrizada"]; ok {
		t.Errorf("Cicatrizada counts %d, want it absent: its photo is not ready", c)
	}
}

type facetGroup struct {
	ID     *uuid.UUID `json:"id"`
	Name   *string    `json:"name"`
	Target string     `json:"target"`
	Values []struct {
		ID    uuid.UUID `json:"id"`
		Name  string    `json:"name"`
		Count int       `json:"count"`
	} `json:"values"`
}

// tagFacets is alpha's listPublicTags, which must be 200.
func (s studio) tagFacets(t *testing.T) []facetGroup {
	t.Helper()
	rec := s.call(t, http.MethodGet, "/public/studios/alpha/tags", "", uuid.Nil, nil)
	wantOK(t, rec, http.StatusOK)
	var body struct {
		Groups *[]facetGroup `json:"groups"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Groups == nil {
		t.Fatalf("decode: %v: %s", err, rec.Body)
	}
	return *body.Groups
}

func TestPublicTagFacets(t *testing.T) {
	s := newStudio(t)
	estilo := s.group(t, s.a.ID, "Estilo", "post")
	tipo := s.group(t, s.a.ID, "Tipo", "photo")
	assunto := s.group(t, s.a.ID, "Assunto", "post")
	old := s.group(t, s.a.ID, "Antigo", "post")
	// Positions: Estilo, then Assunto. The photo group has the first position and still
	// comes after the post groups.
	s.asSystem(t, s.a.ID, `UPDATE style_groups SET position = 1 WHERE id = $1`, assunto)
	s.asSystem(t, s.a.ID, `UPDATE style_groups SET position = 2 WHERE id = $1`, old)
	greek, roman, latin := s.styleIn(t, s.a.ID, estilo, "Greek"), s.styleIn(t, s.a.ID, estilo, "Roman"), s.styleIn(t, s.a.ID, estilo, "Latin")
	animals := s.styleIn(t, s.a.ID, assunto, "Animals")
	healed, fresh := s.styleIn(t, s.a.ID, tipo, "Cicatrizada"), s.styleIn(t, s.a.ID, tipo, "Fresca")
	viking := s.styleIn(t, s.a.ID, old, "Viking")
	flash := s.style(t, s.a.ID, "Flash", 0)
	unused := s.style(t, s.a.ID, "Unused", 1)
	_ = fresh
	_ = unused

	s.publishTagged(t, []uuid.UUID{greek, animals}, nil, &healed)
	s.publishTagged(t, []uuid.UUID{greek, roman, flash}, nil)
	s.publishTagged(t, []uuid.UUID{latin, viking}, nil)
	// A draft counts for nothing.
	rec := s.createPostIn(t, s.artist, s.a.ID, map[string]any{"caption": "work", "media": images(s.ready(t, s.artistID)), "styleIds": []uuid.UUID{roman, animals}})
	wantOK(t, rec, http.StatusCreated)
	s.archiveStyle(t, latin)
	s.archiveGroup(t, old)

	type v struct {
		name  string
		count int
	}
	var got []string
	groups := s.tagFacets(t)
	counts := map[string][]v{}
	for _, g := range groups {
		name := "-"
		if g.Name != nil {
			name = *g.Name
		}
		got = append(got, name+":"+g.Target)
		if (g.ID == nil) != (g.Name == nil) {
			t.Errorf("group %q: id %v and name must both be present or both absent", name, g.ID)
		}
		for _, val := range g.Values {
			counts[name] = append(counts[name], v{val.Name, val.Count})
		}
	}
	// Post groups in position order, the photo group after them, ungrouped values last.
	// Antigo is archived, and so is Latin.
	if want := []string{"Estilo:post", "Assunto:post", "Tipo:photo", "-:post"}; !slices.Equal(got, want) {
		t.Fatalf("groups %v, want %v", got, want)
	}
	if want := []v{{"Greek", 2}, {"Roman", 1}}; !slices.Equal(counts["Estilo"], want) {
		t.Errorf("Estilo %v, want %v (Latin is archived)", counts["Estilo"], want)
	}
	if want := []v{{"Animals", 1}}; !slices.Equal(counts["Assunto"], want) {
		t.Errorf("Assunto %v, want %v (the draft does not count)", counts["Assunto"], want)
	}
	if want := []v{{"Cicatrizada", 1}}; !slices.Equal(counts["Tipo"], want) {
		t.Errorf("Tipo %v, want %v (Fresca tags nothing)", counts["Tipo"], want)
	}
	if want := []v{{"Flash", 1}}; !slices.Equal(counts["-"], want) {
		t.Errorf("ungrouped %v, want %v", counts["-"], want)
	}
	wantError(t, s.call(t, http.MethodGet, "/public/studios/nowhere/tags", "", uuid.Nil, nil), http.StatusNotFound, "studio_not_found")
	if got := s.call(t, http.MethodGet, "/public/studios/bravo/tags", "", uuid.Nil, nil); got.Code != http.StatusOK || decodeJSON[struct {
		Groups []facetGroup `json:"groups"`
	}](t, got).Groups == nil {
		t.Errorf("bravo: %d %s, want 200 and an empty array", got.Code, got.Body)
	}
}

// The first page says whether the studio has anything to filter by: exactly when
// listPublicTags would list something, whatever the page shows and whatever the filter is.
func TestGalleryFilterable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, s studio, estilo, tipo uuid.UUID)
		want  bool
	}{
		{"no tag at all", func(*testing.T, studio, uuid.UUID, uuid.UUID) {}, false},
		{"a tagged post beyond the first page", func(t *testing.T, s studio, estilo, _ uuid.UUID) {
			s.publishTagged(t, []uuid.UUID{s.styleIn(t, s.a.ID, estilo, "Greek")}, nil)
		}, true},
		{"only an ungrouped value", func(t *testing.T, s studio, _, _ uuid.UUID) {
			s.publishTagged(t, []uuid.UUID{s.style(t, s.a.ID, "Flash", 0)}, nil)
		}, true},
		{"only a Tipo", func(t *testing.T, s studio, _, tipo uuid.UUID) {
			healed := s.styleIn(t, s.a.ID, tipo, "Cicatrizada")
			s.publishTagged(t, nil, nil, &healed)
		}, true},
		{"only an archived value", func(t *testing.T, s studio, estilo, _ uuid.UUID) {
			greek := s.styleIn(t, s.a.ID, estilo, "Greek")
			s.publishTagged(t, []uuid.UUID{greek}, nil)
			s.archiveStyle(t, greek)
		}, false},
		{"only an archived Tipo", func(t *testing.T, s studio, _, tipo uuid.UUID) {
			healed := s.styleIn(t, s.a.ID, tipo, "Cicatrizada")
			s.publishTagged(t, nil, &healed)
			s.archiveStyle(t, healed)
		}, false},
		{"only a value of an archived group", func(t *testing.T, s studio, estilo, _ uuid.UUID) {
			s.publishTagged(t, []uuid.UUID{s.styleIn(t, s.a.ID, estilo, "Greek")}, nil)
			s.archiveGroup(t, estilo)
		}, false},
		{"only a tagged unpublished post", func(t *testing.T, s studio, estilo, tipo uuid.UUID) {
			healed := s.styleIn(t, s.a.ID, tipo, "Cicatrizada")
			id := s.publishTagged(t, []uuid.UUID{s.styleIn(t, s.a.ID, estilo, "Greek")}, &healed)
			s.asSystem(t, s.a.ID, `UPDATE posts SET state = 'unpublished' WHERE id = $1`, id)
		}, false},
		{"only a tagged post with no ready image", func(t *testing.T, s studio, estilo, _ uuid.UUID) {
			id := s.publishTagged(t, []uuid.UUID{s.styleIn(t, s.a.ID, estilo, "Greek")}, nil)
			s.asSystem(t, s.a.ID, `UPDATE media SET state = 'processing' WHERE id IN (SELECT media_id FROM post_media WHERE post_id = $1)`, id)
		}, false},
		{"only a Tipo on a photo that is not ready", func(t *testing.T, s studio, _, tipo uuid.UUID) {
			healed := s.styleIn(t, s.a.ID, tipo, "Cicatrizada")
			s.publishTagged(t, nil, nil, &healed)
			s.asSystem(t, s.a.ID, `UPDATE media SET state = 'processing' WHERE photo_style_id = $1`, healed)
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStudio(t)
			tc.setup(t, s, s.group(t, s.a.ID, "Estilo", "post"), s.group(t, s.a.ID, "Tipo", "photo"))
			for range 3 { // newer than what setup published, and untagged
				s.publishTagged(t, nil, nil)
			}
			unused := s.styleIn(t, s.a.ID, s.group(t, s.a.ID, "Assunto", "post"), "Unused")
			// Another studio's tags say nothing about this one's.
			s.styleIn(t, s.b.ID, s.group(t, s.b.ID, "Estilo", "post"), "Greek")

			if facets := s.tagFacets(t); (len(facets) > 0) != tc.want {
				t.Fatalf("listPublicTags = %+v, want something listed: %v", facets, tc.want)
			}
			first := s.gallery(t, "?limit=2")
			filtered := s.gallery(t, tagQuery(unused.String())+"&limit=2")
			if len(filtered.Posts) != 0 || len(filtered.Applied) != 1 {
				t.Fatalf("filtered by a value no post carries: posts %v applied %v", filtered.ids(), filtered.Applied)
			}
			for name, page := range map[string]galleryPage{"the first page": first, "a filtered first page with no posts": filtered} {
				if page.Filterable == nil || *page.Filterable != tc.want {
					t.Errorf("%s: filterable = %v, want %v", name, show(page.Filterable), tc.want)
				}
			}
			if first.Next == "" {
				t.Fatal("no second page")
			}
			if later := s.gallery(t, "?limit=2&cursor="+first.Next); later.Filterable != nil {
				t.Errorf("a later page: filterable = %v, want it absent", *later.Filterable)
			}
		})
	}
}

// show is b for a message: its value, or "absent".
func show(b *bool) string {
	if b == nil {
		return "absent"
	}
	return fmt.Sprint(*b)
}
