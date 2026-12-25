package portfolio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
)

// Public list limits (Phase 2a, Global Constraints).
const (
	defaultPageSize = 12
	maxPageSize     = 24
	maxPublicTags   = 20 // the first this many distinct ?tag= values apply (ruling 11)
)

var (
	// ErrStudioNotFound is a slug no studio has.
	ErrStudioNotFound = errors.New("portfolio: studio not found")
	// ErrInvalidCursor is a cursor this API did not give.
	ErrInvalidCursor = errors.New("portfolio: invalid cursor")
)

// PublicImage is one image of a published post, as the studio's page shows it.
type PublicImage struct {
	Width, Height int
	Alt           string
	Sources       []PublicSource
	Tag           *PublicStyle // the photo's active Tipo, nil when it has none
}

// PublicSource is one variant of a public image: its label in the URL and its real size.
type PublicSource struct {
	Box, Width, Height int
	URL                string
}

// PublicPost is a published post, as the studio's page shows it.
type PublicPost struct {
	ID            uuid.UUID
	Title, Credit string // empty when none
	Caption       string
	PublishedAt   time.Time
	Images        []PublicImage
	Styles        []PublicStyle
	Cover         int // the index in Images of the cover: 0 unless the list was filtered by a Tipo
}

// PublicStyle is one active style a published post is tagged with.
type PublicStyle struct {
	ID   uuid.UUID
	Name string
}

// studio resolves a slug the way the public studio lookup does. The tenant always comes
// from here, never from the request.
func (s *Service) studio(ctx context.Context, slug string) (tenancy.Studio, error) {
	st, err := s.studios.PublicStudio(ctx, strings.ToLower(strings.TrimSpace(slug)))
	if errors.Is(err, tenancy.ErrStudioNotFound) {
		return tenancy.Studio{}, ErrStudioNotFound
	}
	if err != nil {
		return tenancy.Studio{}, fmt.Errorf("portfolio: resolve studio: %w", err)
	}
	return st, nil
}

// PublicQuery is a request for a page of the public list.
type PublicQuery struct {
	Cursor, Sort string
	Tags         []string // raw ?tag= values; at most the first 20 distinct ones apply
	Limit        int
}

// PublicPage is a page of the public list.
type PublicPage struct {
	Posts   []PublicPost
	Next    string // empty after the last page
	Sort    string
	Applied []PublicStyle // the tags the filter applied, in the order they were sent
	// Filterable is whether ListPublicTags would list anything, whatever the filter. nil on a
	// page after the first.
	Filterable *bool
}

// ListPublicPosts is a page of a studio's visible posts, newest published_at first, ties
// by id. Limit is clamped to 1..24 (0 means 12); Next is empty after the last page. Of
// in.Tags only the first 20 distinct values count, and one that is malformed, unknown,
// archived, of an archived group or another studio's is ignored, so a shared link never
// fails: the rest filter. Values of one group widen the result (OR) and groups narrow it
// (AND). A post is visible when it is published and has a ready image, which the query
// decides, so a page is full whenever more visible posts remain. The first page also says
// whether the studio has anything to filter by (PublicPage.Filterable).
func (s *Service) ListPublicPosts(ctx context.Context, slug string, in PublicQuery) (PublicPage, error) {
	sort := sortRecent // the only sort of slice 1; another is taken as it
	after, err := decodeCursor(in.Cursor, sort)
	if err != nil {
		return PublicPage{}, err
	}
	limit := in.Limit
	switch {
	case limit <= 0:
		limit = defaultPageSize
	case limit > maxPageSize:
		limit = maxPageSize
	}
	st, err := s.studio(ctx, slug)
	if err != nil {
		return PublicPage{}, err
	}
	wanted := wantedTags(in.Tags)
	page := PublicPage{Sort: sort, Applied: []PublicStyle{}}
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		var tagIDs, photoIDs []uuid.UUID
		if len(wanted) > 0 {
			rows, err := q.ResolvePublicTags(ctx, wanted)
			if err != nil {
				return err
			}
			byID := make(map[uuid.UUID]sqlc.ResolvePublicTagsRow, len(rows))
			for _, r := range rows {
				byID[r.ID] = r
			}
			for _, id := range wanted { // in the order they were sent
				r, ok := byID[id]
				if !ok {
					continue
				}
				tagIDs = append(tagIDs, id)
				page.Applied = append(page.Applied, PublicStyle{ID: id, Name: r.Name})
				if r.Target == targetPhoto {
					photoIDs = append(photoIDs, id)
				}
			}
		}
		params := sqlc.ListVisiblePostsParams{TagIds: tagIDs, RowLimit: int32(limit + 1)} //nolint:gosec // at most 25
		if after != nil {
			params.AfterPublishedAt, params.AfterID = &after.at, &after.id
		} else {
			filterable, err := q.AnyPublicTag(ctx)
			if err != nil {
				return err
			}
			page.Filterable = &filterable
		}
		rows, err := q.ListVisiblePosts(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) > limit {
			rows = rows[:limit]
			last := rows[limit-1]
			page.Next = encodeCursor(cursor{sort: sort, at: *last.PublishedAt, id: last.ID})
		}
		page.Posts, err = publicPosts(ctx, q, st, rows, photoIDs)
		return err
	})
	if err != nil {
		return PublicPage{}, fmt.Errorf("portfolio: list public posts: %w", err)
	}
	return page, nil
}

// wantedTags are the ids among raw that can apply: of the first 20 distinct values, the
// well-formed ones, in order. The bound is on what is read, so a long query costs nothing.
func wantedTags(raw []string) []uuid.UUID {
	seen := make(map[string]struct{}, maxPublicTags)
	var out []uuid.UUID
	for _, r := range raw {
		if _, dup := seen[r]; dup {
			continue
		}
		if len(seen) == maxPublicTags {
			break
		}
		seen[r] = struct{}{}
		if id, ok := parseID(r); ok && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// PublicTagGroup is a group of the public filter with the values that tag a visible post.
// ID is nil and Name empty for the ungrouped values.
type PublicTagGroup struct {
	ID     *uuid.UUID
	Name   string
	Photo  bool // the photo group (Tipo)
	Values []PublicTagValue
}

// PublicTagValue is a value of the public filter and the number of visible posts that
// carry it.
type PublicTagValue struct {
	ID    uuid.UUID
	Name  string
	Count int
}

// ListPublicTags is the facets of a studio's public filter: the post groups in position
// order, then the photo group, then the ungrouped values (a group with no ID and no name).
// Only active values that at least one visible post carries are listed.
func (s *Service) ListPublicTags(ctx context.Context, slug string) ([]PublicTagGroup, error) {
	st, err := s.studio(ctx, slug)
	if err != nil {
		return nil, err
	}
	var rows []sqlc.ListPublicTagFacetsRow
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		var err error
		rows, err = q.ListPublicTagFacets(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("portfolio: list public tags: %w", err)
	}
	// The rows come by group position, ungrouped last; the photo group goes after the
	// post groups, and the ungrouped values after it.
	out := []PublicTagGroup{}
	var photo, ungrouped *PublicTagGroup
	index := map[uuid.UUID]int{}
	for i := range rows {
		r := &rows[i]
		v := PublicTagValue{ID: r.StyleID, Name: r.Name, Count: int(r.Count)}
		switch {
		case r.GroupID == nil:
			if ungrouped == nil {
				ungrouped = &PublicTagGroup{}
			}
			ungrouped.Values = append(ungrouped.Values, v)
		case r.Target == targetPhoto:
			if photo == nil {
				photo = &PublicTagGroup{ID: r.GroupID, Name: deref(r.GroupName), Photo: true}
			}
			photo.Values = append(photo.Values, v)
		default:
			at, ok := index[*r.GroupID]
			if !ok {
				at = len(out)
				index[*r.GroupID] = at
				out = append(out, PublicTagGroup{ID: r.GroupID, Name: deref(r.GroupName)})
			}
			out[at].Values = append(out[at].Values, v)
		}
	}
	if photo != nil {
		out = append(out, *photo)
	}
	if ungrouped != nil {
		out = append(out, *ungrouped)
	}
	return out, nil
}

// GetPublicPost is one published post of a studio.
func (s *Service) GetPublicPost(ctx context.Context, slug string, id uuid.UUID) (PublicPost, error) {
	st, err := s.studio(ctx, slug)
	if err != nil {
		return PublicPost{}, err
	}
	var out PublicPost
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		row, err := q.GetPublishedPost(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPostNotFound
		}
		if err != nil {
			return err
		}
		posts, err := publicPosts(ctx, q, st, []sqlc.Post{row}, nil)
		if err != nil {
			return err
		}
		// As in ListPublicPosts: a post whose images are none of them ready shows nothing.
		if len(posts[0].Images) == 0 {
			return ErrPostNotFound
		}
		out = posts[0]
		return nil
	})
	if err != nil && !errors.Is(err, ErrPostNotFound) {
		return PublicPost{}, fmt.Errorf("portfolio: get public post: %w", err)
	}
	return out, err
}

// OpenPublicMedia opens variant width.ext of a studio's public image; the caller closes
// it. current, when not nil, says whether the caller's copy has a given ETag: if it is
// current, the reader is nil and only the object's description is returned, and nothing
// is downloaded. Every case that is not a public image of the slug's studio is ErrNotFound,
// alike: unknown slug, unknown media, another studio's, a draft's or unpublished post's,
// the original, a width or format it does not have, and a store that is not configured.
// Visibility is decided before the store is reached, so a current ETag never tells that a
// private image exists.
func (s *Service) OpenPublicMedia(ctx context.Context, slug string, mediaID uuid.UUID, width int, ext string, current func(etag string) bool) (io.ReadCloser, storage.Object, error) {
	return s.openPublic(ctx, slug, current, func(q *sqlc.Queries, tenantID uuid.UUID) (string, bool, error) {
		visible, err := q.PublicMediaVisible(ctx, sqlc.PublicMediaVisibleParams{
			TenantID: tenantID, MediaID: mediaID, Width: int32(width), Ext: ext, //nolint:gosec // at most five digits
		})
		return media.VariantKey(tenantID, mediaID, width, ext), visible, err
	})
}

// openPublic opens the object that find names in the slug's studio, if find says that the
// public may see it, as OpenPublicMedia describes.
func (s *Service) openPublic(ctx context.Context, slug string, current func(etag string) bool, find func(q *sqlc.Queries, tenantID uuid.UUID) (key string, visible bool, err error)) (io.ReadCloser, storage.Object, error) {
	st, err := s.studio(ctx, slug)
	if errors.Is(err, ErrStudioNotFound) {
		return nil, storage.Object{}, ErrNotFound
	}
	if err != nil {
		return nil, storage.Object{}, err
	}
	var key string
	var visible bool
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		key, visible, err = find(q, st.ID)
		return err
	})
	if err != nil {
		return nil, storage.Object{}, fmt.Errorf("portfolio: public media: %w", err)
	}
	if !visible {
		return nil, storage.Object{}, ErrNotFound
	}
	if current != nil {
		obj, err := s.store.Stat(ctx, key)
		if err != nil {
			return nil, storage.Object{}, storeError(err)
		}
		if current(obj.ETag) {
			return nil, obj, nil
		}
	}
	rc, obj, err := s.store.Open(ctx, key)
	if err != nil {
		return nil, storage.Object{}, storeError(err)
	}
	return rc, obj, nil
}

// storeError is ErrNotFound for a missing object or a store that is not configured
// (ruling 3: public media then answers 404).
func storeError(err error) error {
	if errors.Is(err, storage.ErrNotFound) || errors.Is(err, storage.ErrUnavailable) {
		return ErrNotFound
	}
	return fmt.Errorf("portfolio: open public media: %w", err)
}

// publicPosts builds the public posts of rows with their ready images, each with its
// active Tipo, and their active styles, in the studio's order. An image's alt falls
// back to the post's title, then to the studio's name (DESIGN.md §9: never a filename).
// With coverTipos (the photo-group values the list is filtered by), a post's cover is its
// first ready photo carrying one of them, else 0.
func publicPosts(ctx context.Context, q *sqlc.Queries, st tenancy.Studio, rows []sqlc.Post, coverTipos []uuid.UUID) ([]PublicPost, error) {
	posts, err := withImages(ctx, q, rows)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].ID)
	}
	tags, err := q.ListPostStyles(ctx, ids)
	if err != nil {
		return nil, err
	}
	styles := make(map[uuid.UUID][]PublicStyle, len(rows))
	for _, t := range tags {
		styles[t.PostID] = append(styles[t.PostID], PublicStyle{ID: t.StyleID, Name: t.Name})
	}
	tipos, err := activeTipos(ctx, q, posts)
	if err != nil {
		return nil, err
	}
	covers := map[uuid.UUID]uuid.UUID{}
	if len(coverTipos) > 0 {
		found, err := q.ListPostCovers(ctx, sqlc.ListPostCoversParams{PostIds: ids, PhotoStyleIds: coverTipos})
		if err != nil {
			return nil, err
		}
		for _, r := range found {
			covers[r.PostID] = r.MediaID
		}
	}
	out := make([]PublicPost, 0, len(posts))
	for i := range posts {
		p := &posts[i]
		pp := PublicPost{ID: p.ID, Title: p.Title, Credit: p.Credit, Caption: p.Caption, Styles: styles[p.ID]}
		if p.PublishedAt != nil {
			pp.PublishedAt = *p.PublishedAt
		}
		for i := range p.Images {
			img := &p.Images[i]
			// Not a guard: a published post can hold an image that is not ready, a staff
			// image the owner placed in a guest's post that the guest's publish could not
			// check (ruling T15). Its file is not served either (PublicMediaVisible).
			if img.State != stateReady || len(img.Variants) == 0 {
				continue
			}
			alt := img.Alt
			if alt == "" {
				alt = p.Title
			}
			if alt == "" {
				alt = st.Name
			}
			pi := PublicImage{Width: img.Width, Height: img.Height, Alt: alt}
			if img.PhotoStyleID != nil {
				if tipo, ok := tipos[*img.PhotoStyleID]; ok {
					pi.Tag = &tipo
				}
			}
			if covers[p.ID] == img.ID {
				pp.Cover = len(pp.Images)
			}
			for _, v := range img.Variants {
				pi.Sources = append(pi.Sources, PublicSource{
					Box: v.Box, Width: v.Width, Height: v.Height, URL: media.PublicPath(st.Slug, img.ID, v.Box, v.Ext),
				})
			}
			pp.Images = append(pp.Images, pi)
		}
		out = append(out, pp)
	}
	return out, nil
}

// activeTipos are the active photo-group values the images of posts carry, by id.
func activeTipos(ctx context.Context, q *sqlc.Queries, posts []Post) (map[uuid.UUID]PublicStyle, error) {
	var ids []uuid.UUID
	for i := range posts {
		for j := range posts[i].Images {
			if id := posts[i].Images[j].PhotoStyleID; id != nil && !slices.Contains(ids, *id) {
				ids = append(ids, *id)
			}
		}
	}
	out := make(map[uuid.UUID]PublicStyle, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.ResolvePublicTags(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.Target == targetPhoto {
			out[r.ID] = PublicStyle{ID: r.ID, Name: r.Name}
		}
	}
	return out, nil
}
