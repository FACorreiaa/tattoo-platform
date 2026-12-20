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

-- name: GetPostForUpdate :one
-- GetPost for a change: the row stays locked until the transaction ends, so a publish and
-- a change to the images cannot interleave.
SELECT * FROM posts WHERE id = @id FOR UPDATE;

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

-- name: ListPostLinks :many
-- A post's image links in position order, whether or not the scope can see their media:
-- visible is false for a media the scope's media policy hides (a staff image the owner
-- put in a guest's post, read as that guest).
SELECT pm.media_id, pm.position, pm.alt, (m.id IS NOT NULL)::bool AS visible
FROM post_media pm
LEFT JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
WHERE pm.post_id = @post_id
ORDER BY pm.position;

-- name: DeletePostLinks :exec
-- Removes media_ids from the post. Their media rows stay.
DELETE FROM post_media WHERE post_id = @post_id AND media_id = ANY (@media_ids::uuid[]);

-- name: MovePostLinks :exec
-- Gives each of media_ids, already in the post, the position and alt text at the same
-- index ('' for none), in one statement: the position key is checked at its end, so the
-- images can trade places.
UPDATE post_media pm
SET position = (@positions::smallint[])[v.ord], alt = nullif((@alts::text[])[v.ord], '')
FROM unnest(@media_ids::uuid[]) WITH ORDINALITY AS v (media_id, ord)
WHERE pm.post_id = @post_id AND pm.media_id = v.media_id;

-- name: InsertPostLinks :exec
-- Adds media_ids to the post at the position and with the alt text at the same index
-- ('' for none).
INSERT INTO post_media (tenant_id, post_id, media_id, position, alt)
SELECT @tenant_id::uuid, @post_id::uuid, v.media_id, (@positions::smallint[])[v.ord],
       nullif((@alts::text[])[v.ord], '')
FROM unnest(@media_ids::uuid[]) WITH ORDINALITY AS v (media_id, ord);

-- name: ListPostMedia :many
-- The media of post_ids, each post's in position order, with what is needed to build
-- their sources. A media the scope cannot see is left out.
SELECT pm.post_id, pm.media_id, pm.position, pm.alt,
       m.kind, m.state, m.width, m.height, m.widths, m.variant_widths, m.variant_heights,
       m.variant_format, m.photo_style_id
FROM post_media pm
JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
WHERE pm.post_id = ANY (@post_ids::uuid[])
ORDER BY pm.post_id, pm.position;

-- name: ListPublishedPosts :many
-- The public gallery: published posts, newest published_at first, ties by id descending.
-- Keyset: pass the last row's published_at and id to get the page after it, or NULL for
-- the first page.
-- With style_id, only the posts tagged with that style, and none when it is archived.
SELECT *
FROM posts
WHERE state = 'published'
  AND (sqlc.narg(after_published_at)::timestamptz IS NULL
       OR (published_at, id) < (sqlc.narg(after_published_at)::timestamptz, sqlc.narg(after_id)::uuid))
  AND (sqlc.narg(style_id)::uuid IS NULL OR EXISTS (
       SELECT 1
       FROM post_styles ps
       JOIN styles s ON s.tenant_id = ps.tenant_id AND s.id = ps.style_id
       WHERE ps.tenant_id = posts.tenant_id AND ps.post_id = posts.id
         AND ps.style_id = sqlc.narg(style_id)::uuid AND s.archived_at IS NULL))
ORDER BY published_at DESC, id DESC
LIMIT @row_limit;

-- name: GetPublishedPost :one
-- No row: no such post, or it is not published.
SELECT * FROM posts WHERE id = @id AND state = 'published';

-- name: ListPostStyleIDs :many
-- The style tags of post_ids, by id alone: styles is hidden from a guest, post_styles is
-- not. Archived styles are included.
SELECT post_id, style_id
FROM post_styles
WHERE post_id = ANY (@post_ids::uuid[])
ORDER BY post_id, style_id;

-- name: ListPostStyles :many
-- The active post-group values post_ids are tagged with, each post's in the studio's
-- order: an archived value, a value of an archived group and a photo-group value are left
-- out. For the public page and the view signals.
SELECT ps.post_id, s.id AS style_id, s.name
FROM post_styles ps
JOIN styles s ON s.tenant_id = ps.tenant_id AND s.id = ps.style_id
LEFT JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id
WHERE ps.post_id = ANY (@post_ids::uuid[]) AND s.archived_at IS NULL
  AND (s.group_id IS NULL OR (g.target = 'post' AND g.archived_at IS NULL))
ORDER BY ps.post_id, s.position, lower(s.name);

-- name: DeletePostStylesExcept :exec
-- Removes the post's tags that are not in keep.
DELETE FROM post_styles WHERE post_id = @post_id AND style_id <> ALL (@keep::uuid[]);

-- name: InsertPostStyles :exec
-- Tags the post with style_ids; one it already has is left as it is.
INSERT INTO post_styles (tenant_id, post_id, style_id)
SELECT @tenant_id::uuid, @post_id::uuid, unnest(@style_ids::uuid[])
ON CONFLICT DO NOTHING;

-- name: ListTaggableStyles :many
-- Every style of the studio, for the service to check the ids of a write against: its
-- target ('post' for an ungrouped value) and whether the value and its group are both not
-- archived.
SELECT s.id, coalesce(g.target, 'post')::text AS target,
       (s.archived_at IS NULL AND g.archived_at IS NULL)::bool AS active
FROM styles s
LEFT JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id;
