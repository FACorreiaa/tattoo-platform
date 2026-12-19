package portfolio

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

// Post limits (Phase 2a, Global Constraints). Lengths count runes.
const (
	maxTitle   = 120
	maxCaption = 2200 // Instagram's, for Phase 2c's cross-post
	maxCredit  = 80
	maxAlt     = 300
	minImages  = 1
	maxImages  = 20
	maxStyles  = 3
)

// Post states, as the posts table spells them.
const (
	postDraft       = "draft"
	postPublished   = "published"
	postUnpublished = "unpublished"
)

var (
	// ErrPostNotFound is a post the caller's scope cannot see, or one that does not exist.
	ErrPostNotFound = errors.New("portfolio: post not found")
	// ErrNotPostArtist is a change by staff who are neither the post's artist nor the owner
	// (ruling 10).
	ErrNotPostArtist = errors.New("portfolio: not the post's artist")
	// ErrMediaNotReady is publishing, or changing a published post, with an image that is
	// not ready.
	ErrMediaNotReady = errors.New("portfolio: media not ready")
)

// ErrInvalidField names the first bad field of a post: title, caption, credit, alt,
// media_count, media or style. The API's code is "invalid_" + Field.
type ErrInvalidField struct{ Field string }

func (e ErrInvalidField) Error() string { return "portfolio: invalid " + e.Field }

// ImageInput is one image of a post, in order.
type ImageInput struct {
	MediaID uuid.UUID
	Alt     string
}

// PostInput is a post's fields. On update a nil field is kept; an empty title or credit
// clears it. Images replaces the whole list when not nil, and StyleIDs the style tags.
type PostInput struct {
	Title, Caption, Credit *string
	Images                 *[]ImageInput
	StyleIDs               *[]uuid.UUID
	Publish                bool // create only
}

// Image is one image of a post as the console sees it.
type Image struct {
	Alt string
	Media
}

// Post is a post as the console sees it.
type Post struct {
	ID            uuid.UUID
	Title, Credit string // empty when none
	Caption       string
	State         string
	PublishedAt   *time.Time
	ArtistUserID  uuid.UUID
	Images        []Image
	StyleIDs      []uuid.UUID // its style tags, archived styles included
}

// fields is a post's text, validated and in stored form.
type fields struct {
	title, credit *string
	caption       string
}

// ListPosts lists the posts the caller may see, most recently changed first; only those in
// state when it is not empty.
func (s *Service) ListPosts(ctx context.Context, p tenancy.Principal, state string) ([]Post, error) {
	var out []Post
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var filter *string
		if state != "" {
			filter = &state
		}
		rows, err := q.ListPosts(ctx, filter)
		if err != nil {
			return err
		}
		out, err = withImages(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("portfolio: list posts: %w", err)
	}
	return out, nil
}

// GetPost returns one post the caller may see.
func (s *Service) GetPost(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Post, error) {
	var out Post
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := getPost(ctx, q, id)
		if err != nil {
			return err
		}
		out, err = withImage(ctx, q, row)
		return err
	})
	return out, wrap("get post", err)
}

// CreatePost creates a post by the caller, as a draft or, with in.Publish, published.
func (s *Service) CreatePost(ctx context.Context, p tenancy.Principal, in PostInput) (Post, error) {
	caption := ""
	if in.Caption != nil {
		caption = *in.Caption
	}
	f, err := validate(in.Title, &caption, in.Credit)
	if err != nil {
		return Post{}, err
	}
	if in.Publish && uncredited(p, f.credit) {
		return Post{}, ErrInvalidField{Field: "credit"}
	}
	if in.Images == nil {
		return Post{}, ErrInvalidField{Field: "media_count"}
	}
	images := *in.Images
	if err := validateImages(images); err != nil {
		return Post{}, err
	}
	active, err := s.activeStyles(ctx, p.TenantID, in.StyleIDs)
	if err != nil {
		return Post{}, err
	}
	var out Post
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.CreatePost(ctx, sqlc.CreatePostParams{
			TenantID: p.TenantID, ArtistUserID: p.UserID, Title: f.title, Caption: f.caption, Credit: f.credit,
		})
		if err != nil {
			return err
		}
		if err := setImages(ctx, q, p.TenantID, row.ID, images, in.Publish); err != nil {
			return err
		}
		if in.StyleIDs != nil {
			if err := setStyles(ctx, q, p.TenantID, row.ID, *in.StyleIDs, active); err != nil {
				return err
			}
		}
		if in.Publish {
			if row, err = q.SetPostState(ctx, sqlc.SetPostStateParams{State: postPublished, ID: row.ID}); err != nil {
				return err
			}
		}
		out, err = withImage(ctx, q, row)
		return err
	})
	return out, wrap("create post", err)
}

// UpdatePost changes a post's text or images, as its artist or the owner. The post is
// found first: a caller who may not change it (another artist, or a guest who cannot see
// it) learns nothing about whether the rest of the request was valid.
func (s *Service) UpdatePost(ctx context.Context, p tenancy.Principal, id uuid.UUID, in PostInput) (Post, error) {
	// Read before the post is found, judged only after it: see activeStyles.
	active, err := s.activeStyles(ctx, p.TenantID, in.StyleIDs)
	if err != nil {
		return Post{}, err
	}
	var out Post
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := s.changeable(ctx, q, p, id)
		if err != nil {
			return err
		}
		if in.Images != nil {
			if err := validateImages(*in.Images); err != nil {
				return err
			}
		}
		f, err := validate(keep(in.Title, row.Title), keep(in.Caption, &row.Caption), keep(in.Credit, row.Credit))
		if err != nil {
			return err
		}
		if row.State == postPublished && uncredited(p, f.credit) {
			return ErrInvalidField{Field: "credit"}
		}
		if row, err = q.UpdatePost(ctx, sqlc.UpdatePostParams{Title: f.title, Caption: f.caption, Credit: f.credit, ID: id}); err != nil {
			return err
		}
		if in.Images != nil {
			if err := setImages(ctx, q, p.TenantID, id, *in.Images, row.State == postPublished); err != nil {
				return err
			}
		}
		if in.StyleIDs != nil {
			if err := setStyles(ctx, q, p.TenantID, id, *in.StyleIDs, active); err != nil {
				return err
			}
		}
		out, err = withImage(ctx, q, row)
		return err
	})
	return out, wrap("update post", err)
}

// PublishPost publishes a post, as its artist or the owner. Every image must be ready. The
// first publish stamps publishedAt; a re-publish keeps it.
func (s *Service) PublishPost(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Post, error) {
	var out Post
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := s.changeable(ctx, q, p, id)
		if err != nil {
			return err
		}
		if uncredited(p, row.Credit) {
			return ErrInvalidField{Field: "credit"}
		}
		images, err := q.ListPostMedia(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		if len(images) == 0 || slices.ContainsFunc(images, func(r sqlc.ListPostMediaRow) bool { return r.State != stateReady }) {
			return ErrMediaNotReady
		}
		row, err = q.SetPostState(ctx, sqlc.SetPostStateParams{State: postPublished, ID: id})
		if err != nil {
			return err
		}
		out, err = withImage(ctx, q, row)
		return err
	})
	return out, wrap("publish post", err)
}

// UnpublishPost takes a published post off the studio's page, as its artist or the owner.
// A post that is not published is answered as it is. The owner can do this to a guest's
// post after the guest's spot (spec, "Leaving").
func (s *Service) UnpublishPost(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Post, error) {
	var out Post
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := s.changeable(ctx, q, p, id)
		if err != nil {
			return err
		}
		if row.State == postPublished {
			if row, err = q.SetPostState(ctx, sqlc.SetPostStateParams{State: postUnpublished, ID: id}); err != nil {
				return err
			}
		}
		out, err = withImage(ctx, q, row)
		return err
	})
	return out, wrap("unpublish post", err)
}

// DeletePost deletes a post and its media rows, as its artist or the owner, and queues the
// deletion of their objects in the same transaction: the objects go only with the rows.
func (s *Service) DeletePost(ctx context.Context, p tenancy.Principal, id uuid.UUID) error {
	err := s.db.WithTenantJobs(ctx, p.Scope(), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		if _, err := s.changeable(ctx, q, p, id); err != nil {
			return err
		}
		images, err := q.ListPostMedia(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		if _, err := q.DeletePost(ctx, id); err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(images))
		for i := range images {
			ids = append(ids, images[i].MediaID)
		}
		if len(ids) == 0 {
			return nil
		}
		deleted, err := q.DeleteMedia(ctx, ids)
		if err != nil {
			return err
		}
		var keys []string
		for _, d := range deleted {
			keys = append(keys, objectKeys(p.TenantID, d.ID, d.Widths, d.VariantFormat)...)
		}
		return enq.Enqueue(ctx, DeleteObjectsArgs{TenantID: p.TenantID, Keys: keys}, nil)
	})
	return wrap("delete post", err)
}

// uncredited reports whether a post the caller is about to make or keep public lacks the
// credit it needs: a guest's post shows the guest's credit (ruling 9 with P1), so a guest
// may not publish with none. credit is in stored form, nil when empty. Staff may: no
// credit shows then. Drafts are never checked.
func uncredited(p tenancy.Principal, credit *string) bool {
	return p.Role == string(rls.RoleGuest) && credit == nil
}

// changeable reads and locks a post the caller may change: its artist's, or any as the
// owner (ruling 10). The lock holds until the transaction ends, so a publish and a change
// of images cannot interleave. A guest outside their window reads nothing, so gets
// ErrPostNotFound.
func (s *Service) changeable(ctx context.Context, q *sqlc.Queries, p tenancy.Principal, id uuid.UUID) (sqlc.Post, error) {
	row, err := q.GetPostForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Post{}, ErrPostNotFound
	}
	if err != nil {
		return sqlc.Post{}, err
	}
	if p.Role != string(rls.RoleOwner) && row.ArtistUserID != p.UserID {
		return sqlc.Post{}, ErrNotPostArtist
	}
	return row, nil
}

func getPost(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (sqlc.Post, error) {
	row, err := q.GetPost(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Post{}, ErrPostNotFound
	}
	return row, err
}

// mediaKey is post_media's one-post-per-media key: an image already in another post.
const mediaKey = "post_media_tenant_id_media_id_key"

// setImages makes images the post's images, in order, by changing only what differs
// (ruling T10): links no longer listed are deleted, new ones inserted, and kept ones whose
// position or alt changed are updated, all positions in one statement. A link the
// caller's scope cannot see the media of (a staff image the owner put in a guest's post,
// edited by that guest) is neither listed nor touched: it keeps its position, and the
// listed images take the free positions around it.
//
// A new image must be a post upload the caller can see (ErrNotFound otherwise), and every
// listed image must be ready when needReady. An image in another post is invalid_media.
func setImages(ctx context.Context, q *sqlc.Queries, tenantID, postID uuid.UUID, images []ImageInput, needReady bool) error {
	links, err := q.ListPostLinks(ctx, postID)
	if err != nil {
		return err
	}
	current := make(map[uuid.UUID]sqlc.ListPostLinksRow, len(links))
	held := make(map[int16]bool) // positions of links the caller cannot see
	for _, l := range links {
		if l.Visible {
			current[l.MediaID] = l
		} else {
			held[l.Position] = true
		}
	}
	if len(images)+len(held) > maxImages {
		return ErrInvalidField{Field: "media_count"}
	}
	for _, in := range images {
		_, linked := current[in.MediaID]
		if linked && !needReady {
			continue
		}
		m, err := q.GetMedia(ctx, in.MediaID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if m.Kind != KindPost {
			return ErrInvalidField{Field: "media"}
		}
		if needReady && m.State != stateReady {
			return ErrMediaNotReady
		}
	}

	var moved, added linkChanges
	listed := make(map[uuid.UUID]bool, len(images))
	pos := int16(0)
	for _, in := range images {
		for held[pos] {
			pos++
		}
		listed[in.MediaID] = true
		alt := strings.TrimSpace(in.Alt)
		if l, ok := current[in.MediaID]; !ok {
			added.add(in.MediaID, pos, alt)
		} else if l.Position != pos || deref(l.Alt) != alt {
			moved.add(in.MediaID, pos, alt)
		}
		pos++
	}
	var removed []uuid.UUID
	for _, l := range links {
		if l.Visible && !listed[l.MediaID] {
			removed = append(removed, l.MediaID)
		}
	}
	if len(removed) > 0 {
		if err := q.DeletePostLinks(ctx, sqlc.DeletePostLinksParams{PostID: postID, MediaIds: removed}); err != nil {
			return err
		}
	}
	if len(moved.ids) > 0 {
		if err := q.MovePostLinks(ctx, sqlc.MovePostLinksParams{
			Positions: moved.positions, Alts: moved.alts, MediaIds: moved.ids, PostID: postID,
		}); err != nil {
			return err
		}
	}
	if len(added.ids) > 0 {
		err := q.InsertPostLinks(ctx, sqlc.InsertPostLinksParams{
			TenantID: tenantID, PostID: postID, Positions: added.positions, Alts: added.alts, MediaIds: added.ids,
		})
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
			switch {
			case pgErr.Code == "23505" && pgErr.ConstraintName == mediaKey:
				return ErrInvalidField{Field: "media"}
			case pgErr.Code == "42501":
				// post_media_guest refused a media that is not the guest's own (ruling
				// T8). The read above catches it first; this is the same answer if the
				// media changed hands in between.
				return ErrNotFound
			}
		}
		return err
	}
	return nil
}

// activeStyles reads the ids of the studio's active styles, for setStyles to check ids
// against. It reads as the system scope, in its own transaction before the write's: styles
// is hidden from a guest (00015), who tags posts all the same, and a second transaction
// inside the write's would hold two connections at once. It reads nothing when ids names
// no style, and it judges nothing: the caller's right to change the post comes first. A
// style archived between the two transactions is still accepted; the tag is then an
// archived one, as if it had been archived a moment later.
func (s *Service) activeStyles(ctx context.Context, tenantID uuid.UUID, ids *[]uuid.UUID) (map[uuid.UUID]bool, error) {
	if ids == nil || len(*ids) == 0 {
		return nil, nil //nolint:nilnil // no style to check
	}
	active := make(map[uuid.UUID]bool)
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		rows, err := q.ListActiveStyles(ctx)
		for i := range rows {
			active[rows[i].ID] = true
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("portfolio: active styles: %w", err)
	}
	return active, nil
}

// setStyles makes ids the post's style tags: at most three, none twice, and each either
// on the post already or in active (activeStyles). So a style archived after the post was
// tagged may stay, and an unknown, archived or other studio's style cannot be added.
func setStyles(ctx context.Context, q *sqlc.Queries, tenantID, postID uuid.UUID, ids []uuid.UUID, active map[uuid.UUID]bool) error {
	if len(ids) > maxStyles {
		return ErrInvalidField{Field: "style"}
	}
	current, err := q.ListPostStyleIDs(ctx, []uuid.UUID{postID})
	if err != nil {
		return err
	}
	tagged := make(map[uuid.UUID]bool, len(current))
	for _, c := range current {
		tagged[c.StyleID] = true
	}
	keep := make([]uuid.UUID, 0, len(ids)) // never nil: a NULL array would delete nothing
	for _, id := range ids {
		if slices.Contains(keep, id) || (!tagged[id] && !active[id]) {
			return ErrInvalidField{Field: "style"}
		}
		keep = append(keep, id)
	}
	if err := q.DeletePostStylesExcept(ctx, sqlc.DeletePostStylesExceptParams{PostID: postID, Keep: keep}); err != nil {
		return err
	}
	if len(keep) == 0 {
		return nil
	}
	return q.InsertPostStyles(ctx, sqlc.InsertPostStylesParams{TenantID: tenantID, PostID: postID, StyleIds: keep})
}

// linkChanges are post_media rows to write, as the parallel arrays the queries take.
type linkChanges struct {
	ids       []uuid.UUID
	positions []int16
	alts      []string
}

func (c *linkChanges) add(id uuid.UUID, pos int16, alt string) {
	c.ids = append(c.ids, id)
	c.positions = append(c.positions, pos)
	c.alts = append(c.alts, alt)
}

// validateImages checks the count, each alt, and that no image is listed twice.
func validateImages(images []ImageInput) error {
	if len(images) < minImages || len(images) > maxImages {
		return ErrInvalidField{Field: "media_count"}
	}
	seen := make(map[uuid.UUID]bool, len(images))
	for _, in := range images {
		if seen[in.MediaID] {
			return ErrInvalidField{Field: "media"}
		}
		seen[in.MediaID] = true
		if !validText(strings.TrimSpace(in.Alt), maxAlt, false) {
			return ErrInvalidField{Field: "alt"}
		}
	}
	return nil
}

// validate checks a post's text and returns it in stored form. Title and credit are
// trimmed, and empty means none; the caption is trimmed and keeps its line breaks (as
// "\n"). No field holds another control character: Postgres refuses a NUL in text, and the
// rest have no place in them.
func validate(title, caption, credit *string) (fields, error) {
	var f fields
	for _, c := range []struct {
		field string
		in    *string
		out   **string
		max   int
	}{
		{"title", title, &f.title, maxTitle},
		{"credit", credit, &f.credit, maxCredit},
	} {
		if c.in == nil {
			continue
		}
		v := strings.TrimSpace(*c.in)
		if !validText(v, c.max, false) {
			return fields{}, ErrInvalidField{Field: c.field}
		}
		if v != "" {
			*c.out = &v
		}
	}
	if caption != nil {
		f.caption = strings.TrimSpace(strings.ReplaceAll(*caption, "\r\n", "\n"))
	}
	if !validText(f.caption, maxCaption, true) {
		return fields{}, ErrInvalidField{Field: "caption"}
	}
	return f, nil
}

// validText reports whether s is valid UTF-8 of at most limit runes with no control
// character, a line break excepted when newlines.
func validText(s string, limit int, newlines bool) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > limit {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && (r != '\n' || !newlines) })
}

// keep is in when given, else the stored value.
func keep(in, stored *string) *string {
	if in != nil {
		return in
	}
	return stored
}

// withImage is withImages for one post.
func withImage(ctx context.Context, q *sqlc.Queries, row sqlc.Post) (Post, error) {
	out, err := withImages(ctx, q, []sqlc.Post{row})
	if err != nil {
		return Post{}, err
	}
	return out[0], nil
}

// withImages builds the console posts of rows with their images and their style tags,
// each read in one query.
func withImages(ctx context.Context, q *sqlc.Queries, rows []sqlc.Post) ([]Post, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].ID)
	}
	images, err := q.ListPostMedia(ctx, ids)
	if err != nil {
		return nil, err
	}
	byPost := make(map[uuid.UUID][]Image, len(rows))
	for i := range images {
		r := &images[i]
		byPost[r.PostID] = append(byPost[r.PostID], Image{Alt: deref(r.Alt), Media: mediaOf(r)})
	}
	tags, err := q.ListPostStyleIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	styles := make(map[uuid.UUID][]uuid.UUID, len(rows))
	for _, t := range tags {
		styles[t.PostID] = append(styles[t.PostID], t.StyleID)
	}
	out := make([]Post, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		out = append(out, Post{
			ID: r.ID, Title: deref(r.Title), Caption: r.Caption, Credit: deref(r.Credit), State: r.State,
			PublishedAt: r.PublishedAt, ArtistUserID: r.ArtistUserID, Images: byPost[r.ID], StyleIDs: styles[r.ID],
		})
	}
	return out, nil
}

// mediaOf is the media of a post's image row, as toMedia builds it.
func mediaOf(r *sqlc.ListPostMediaRow) Media {
	return toMedia(sqlc.Media{
		ID: r.MediaID, Kind: r.Kind, State: r.State, Width: r.Width, Height: r.Height,
		Widths: r.Widths, VariantWidths: r.VariantWidths, VariantHeights: r.VariantHeights,
		VariantFormat: r.VariantFormat,
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// wrap adds the operation to an error that is not one of the package's own answers.
func wrap(op string, err error) error {
	var field ErrInvalidField
	switch {
	case err == nil, errors.Is(err, ErrPostNotFound), errors.Is(err, ErrNotPostArtist),
		errors.Is(err, ErrMediaNotReady), errors.Is(err, ErrNotFound), errors.As(err, &field):
		return err
	}
	return fmt.Errorf("portfolio: %s: %w", op, err)
}
