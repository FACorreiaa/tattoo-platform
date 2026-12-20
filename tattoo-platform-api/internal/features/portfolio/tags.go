package portfolio

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
)

// maxTags is the most tags a post carries, across all its post groups (Global Constraints).
const maxTags = 10

// targetPhoto is the target of the photo group, the one that holds the Tipo values.
const targetPhoto = "photo"

// ErrTooManyTags is more than maxTags tags on a post.
var ErrTooManyTags = errors.New("portfolio: too many tags")

// tagInfo is what a write needs to know of one style: whether it is a value of the photo
// group, and whether the value and its group are both not archived.
type tagInfo struct{ photo, active bool }

// taggable is the studio's styles by id, read in the write's own transaction (ruling 4):
// styles is readable by a guest since 00019, so no separate system-scope read is needed.
type taggable map[uuid.UUID]tagInfo

// loadTaggable reads every style of the studio the scope can see.
func loadTaggable(ctx context.Context, q *sqlc.Queries) (taggable, error) {
	rows, err := q.ListTaggableStyles(ctx)
	if err != nil {
		return nil, fmt.Errorf("portfolio: taggable styles: %w", err)
	}
	t := make(taggable, len(rows))
	for _, r := range rows {
		t[r.ID] = tagInfo{photo: r.Target == targetPhoto, active: r.Active}
	}
	return t, nil
}

// setStyles makes ids the post's tags: at most maxTags (ErrTooManyTags), none twice, and
// each a post-group value in t that is active or one the post already has (have), an
// archived tag staying until it is sent without. A duplicate, unknown, photo-group or
// newly added inactive id is ErrInvalidField{"style"}. have is nil for a new post.
func setStyles(ctx context.Context, q *sqlc.Queries, tenantID, postID uuid.UUID, ids, have []uuid.UUID, t taggable) error {
	if len(ids) > maxTags {
		return ErrTooManyTags
	}
	keep := make([]uuid.UUID, 0, len(ids)) // never nil: a NULL array would delete nothing
	for _, id := range ids {
		info, ok := t[id]
		if slices.Contains(keep, id) || !ok || info.photo || (!info.active && !slices.Contains(have, id)) {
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

// setPhotoStyles gives each of images the Tipo it lists, none when it lists none, by
// changing only what differs from have, the Tipo each image the scope can see has now
// (nil or absent: none). A Tipo must be a photo-group value in t, active or the one the
// photo already has, else ErrInvalidField{"photo_style"}. An image the scope cannot see is
// not in have and is never written: setImages refuses a new one, and the update itself is
// one statement in the caller's scope, which RLS limits to the caller's own media.
func setPhotoStyles(ctx context.Context, q *sqlc.Queries, images []ImageInput, have map[uuid.UUID]*uuid.UUID, t taggable) error {
	var ids, styles []uuid.UUID
	for _, in := range images {
		cur, visible := have[in.MediaID]
		if !visible {
			continue
		}
		unchanged := sameStyle(cur, in.PhotoStyleID)
		want := uuid.Nil // none
		if in.PhotoStyleID != nil {
			info, ok := t[*in.PhotoStyleID]
			if !ok || !info.photo || (!info.active && !unchanged) {
				return ErrInvalidField{Field: "photo_style"}
			}
			want = *in.PhotoStyleID
		}
		if !unchanged {
			ids, styles = append(ids, in.MediaID), append(styles, want)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return q.SetMediaPhotoStyles(ctx, sqlc.SetMediaPhotoStylesParams{MediaIds: ids, StyleIds: styles})
}

func sameStyle(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// photoStylesOf reads the Tipo of each of images the scope can see.
func photoStylesOf(ctx context.Context, q *sqlc.Queries, images []ImageInput) (map[uuid.UUID]*uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(images))
	for _, in := range images {
		ids = append(ids, in.MediaID)
	}
	rows, err := q.ListMediaPhotoStyles(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]*uuid.UUID, len(rows))
	for _, r := range rows {
		out[r.MediaID] = r.PhotoStyleID
	}
	return out, nil
}
