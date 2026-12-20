package portfolio

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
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

// ListPublicPosts is a page of a studio's published posts, newest published_at first, ties
// by id. limit is clamped to 1..24 (0 means 12); next is empty after the last page. With
// style, only the posts tagged with that active style: an id that is malformed, unknown,
// archived or another studio's matches none.
func (s *Service) ListPublicPosts(ctx context.Context, slug, cursor, style string, limit int) (posts []PublicPost, next string, err error) {
	after, err := decodeCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	switch {
	case limit <= 0:
		limit = defaultPageSize
	case limit > maxPageSize:
		limit = maxPageSize
	}
	st, err := s.studio(ctx, slug)
	if err != nil {
		return nil, "", err
	}
	var styleID *uuid.UUID
	if style != "" {
		// A malformed id is a style no studio has; the slug is resolved first, so an
		// unknown studio still says so.
		id, ok := parseID(style)
		if !ok {
			return nil, "", nil
		}
		styleID = &id
	}
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		params := sqlc.ListPublishedPostsParams{RowLimit: int32(limit + 1), StyleID: styleID} //nolint:gosec // at most 25
		if after != nil {
			params.AfterPublishedAt, params.AfterID = &after.at, &after.id
		}
		rows, err := q.ListPublishedPosts(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) > limit {
			rows = rows[:limit]
			last := rows[limit-1]
			next = encodeCursor(*last.PublishedAt, last.ID)
		}
		posts, err = publicPosts(ctx, q, st, rows)
		// A post with no ready image has nothing to show. This can happen: a guest's
		// publish checks only the images the guest can see, not a staff image the owner
		// placed in their post (ruling T15).
		posts = slices.DeleteFunc(posts, func(p PublicPost) bool { return len(p.Images) == 0 })
		return err
	})
	if err != nil {
		return nil, "", fmt.Errorf("portfolio: list public posts: %w", err)
	}
	return posts, next, nil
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
		posts, err := publicPosts(ctx, q, st, []sqlc.Post{row})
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
	st, err := s.studio(ctx, slug)
	if errors.Is(err, ErrStudioNotFound) {
		return nil, storage.Object{}, ErrNotFound
	}
	if err != nil {
		return nil, storage.Object{}, err
	}
	var visible bool
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		visible, err = q.PublicMediaVisible(ctx, sqlc.PublicMediaVisibleParams{
			TenantID: st.ID, MediaID: mediaID, Width: int32(width), Ext: ext, //nolint:gosec // at most five digits
		})
		return err
	})
	if err != nil {
		return nil, storage.Object{}, fmt.Errorf("portfolio: public media: %w", err)
	}
	if !visible {
		return nil, storage.Object{}, ErrNotFound
	}
	key := media.VariantKey(st.ID, mediaID, width, ext)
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

// publicPosts builds the public posts of rows with their ready images and their active
// styles, in the studio's order. An image's alt falls
// back to the post's title, then to the studio's name (DESIGN.md §9: never a filename).
func publicPosts(ctx context.Context, q *sqlc.Queries, st tenancy.Studio, rows []sqlc.Post) ([]PublicPost, error) {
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

// cursorAt is the last post of a page: its published_at, to the microsecond Postgres keeps,
// and its id.
type cursorAt struct {
	at time.Time
	id uuid.UUID
}

func encodeCursor(at time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(at.UnixMicro(), 10) + "." + id.String()))
}

// decodeCursor reads a cursor; empty is the first page.
func decodeCursor(c string) (*cursorAt, error) {
	if c == "" {
		return nil, nil //nolint:nilnil // no cursor: the first page
	}
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	micros, idText, ok := strings.Cut(string(raw), ".")
	if !ok {
		return nil, ErrInvalidCursor
	}
	n, err := strconv.ParseInt(micros, 10, 64)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	id, err := uuid.Parse(idText)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	return &cursorAt{at: time.UnixMicro(n), id: id}, nil
}
