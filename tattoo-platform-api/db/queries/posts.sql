-- Queries for portfolio posts and their media. posts and post_media are tenant tables:
-- call these inside rls.WithTenant. A guest's scope sees only the posts credited to them
-- (artist_user_id) and those posts' media rows.

-- name: CreatePost :one
-- A draft. tenant_id is passed explicitly; the policy's WITH CHECK rejects any other
-- tenant's id, and a guest's any artist_user_id but their own.
INSERT INTO posts (tenant_id, artist_user_id, title, caption, credit)
VALUES (@tenant_id, @artist_user_id, @title, @caption, @credit)
RETURNING *;

-- name: GetPost :one
SELECT * FROM posts WHERE id = @id;

-- name: ListPosts :many
-- Every post the scope may see, most recently changed first; only those in state when
-- it is not NULL.
SELECT *
FROM posts
WHERE sqlc.narg(state)::text IS NULL OR state = sqlc.narg(state)::text
ORDER BY updated_at DESC, id DESC;

-- name: UpdatePost :one
-- Replaces the text fields. No row (pgx.ErrNoRows): no such post in the scope.
UPDATE posts
SET title = @title, caption = @caption, credit = @credit, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: SetPostState :one
-- Moves a post to draft, published or unpublished. The first publish stamps published_at;
-- a re-publish keeps it. No row: no such post in the scope.
UPDATE posts
SET state = @state::text,
    published_at = CASE WHEN @state::text = 'published' THEN coalesce(published_at, now()) ELSE published_at END,
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: DeletePost :execrows
-- Deletes the post and, by cascade, its post_media rows; its media rows stay for the
-- caller to delete (DeleteMedia). Zero rows: no such post in the scope.
DELETE FROM posts WHERE id = @id;

-- name: DeletePostMedia :exec
-- The first half of replacing a post's media: InsertPostMedia follows in the same
-- transaction. Two statements, not one, so the new rows never meet the old ones' keys.
DELETE FROM post_media WHERE post_id = @post_id;

-- name: InsertPostMedia :exec
-- The second half of replacing a post's media: media_ids in order, at positions 0, 1, …,
-- each with the alt text at the same index of alts ('' for none).
INSERT INTO post_media (tenant_id, post_id, media_id, position, alt)
SELECT @tenant_id::uuid, @post_id::uuid, m.media_id, (m.ord - 1)::smallint, nullif((@alts::text[])[m.ord], '')
FROM unnest(@media_ids::uuid[]) WITH ORDINALITY AS m (media_id, ord);

-- name: ListPostMedia :many
-- The media of post_ids, each post's in position order, with what is needed to build
-- their sources. A media the scope cannot see is left out.
SELECT pm.post_id, pm.media_id, pm.position, pm.alt,
       m.kind, m.state, m.width, m.height, m.widths, m.variant_format
FROM post_media pm
JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
WHERE pm.post_id = ANY (@post_ids::uuid[])
ORDER BY pm.post_id, pm.position;

-- name: ListPublishedPosts :many
-- The public gallery: published posts, newest published_at first, ties by id descending.
-- Keyset: pass the last row's published_at and id to get the page after it, or NULL for
-- the first page.
SELECT *
FROM posts
WHERE state = 'published'
  AND (sqlc.narg(after_published_at)::timestamptz IS NULL
       OR (published_at, id) < (sqlc.narg(after_published_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY published_at DESC, id DESC
LIMIT @row_limit;

-- name: GetPublishedPost :one
-- No row: no such post, or it is not published.
SELECT * FROM posts WHERE id = @id AND state = 'published';
