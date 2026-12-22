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

-- name: ListVisiblePosts :many
-- The public gallery: visible posts, newest published_at first, ties by id descending.
-- A visible post is published with at least one ready image; the same fragment is in
-- ListPublicTagFacets and AnyPublicTag, so a count and a page agree. Keyset: pass the last row's
-- published_at and id to get the page after it, or NULL for the first page.
-- tag_ids are active values the service has already checked; empty means no filter. The
-- tags are grouped by their group (ungrouped values are one group) and the post needs a
-- match in every group: a post_styles row for a post group, a ready photo for the photo
-- group. A value that is not in styles matches nothing, which the service rules out.
SELECT p.*
FROM posts p
WHERE p.state = 'published' AND EXISTS (
        SELECT 1 FROM post_media pm JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
        WHERE pm.tenant_id = p.tenant_id AND pm.post_id = p.id
          AND m.state = 'ready' AND cardinality(m.widths) > 0)
  AND (sqlc.narg(after_published_at)::timestamptz IS NULL
       OR (p.published_at, p.id) < (sqlc.narg(after_published_at)::timestamptz, sqlc.narg(after_id)::uuid))
  AND NOT EXISTS (
        SELECT 1
        FROM (
            SELECT coalesce(s.group_id, '00000000-0000-0000-0000-000000000000'::uuid) AS gid,
                   coalesce(g.target, 'post')::text AS target,
                   array_agg(s.id) AS ids
            FROM styles s
            LEFT JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id
            WHERE s.id = ANY (@tag_ids::uuid[])
            GROUP BY 1, 2
        ) tg
        WHERE NOT CASE WHEN tg.target = 'photo'
            THEN EXISTS (
                SELECT 1 FROM post_media pm JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
                WHERE pm.tenant_id = p.tenant_id AND pm.post_id = p.id
                  AND m.state = 'ready' AND cardinality(m.widths) > 0
                  AND m.photo_style_id = ANY (tg.ids))
            ELSE EXISTS (
                SELECT 1 FROM post_styles ps
                WHERE ps.tenant_id = p.tenant_id AND ps.post_id = p.id AND ps.style_id = ANY (tg.ids))
            END)
ORDER BY p.published_at DESC, p.id DESC
LIMIT @row_limit;

-- name: ResolvePublicTags :many
-- Which of ids are active values of this studio, with their name and group's target
-- ('post' for an ungrouped value). Unknown, archived and other studios' ids (the policy
-- hides them) are left out: this is how the public filter drops them.
SELECT s.id, s.name, coalesce(g.target, 'post')::text AS target
FROM styles s
LEFT JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id
WHERE s.id = ANY (@ids::uuid[]) AND s.archived_at IS NULL
  AND (s.group_id IS NULL OR g.archived_at IS NULL);

-- name: ListPostCovers :many
-- For each of post_ids, the lowest-position ready photo that carries one of
-- photo_style_ids: its cover when the gallery is filtered by a Tipo.
SELECT DISTINCT ON (pm.post_id) pm.post_id, pm.media_id
FROM post_media pm
JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
WHERE pm.post_id = ANY (@post_ids::uuid[])
  AND m.state = 'ready' AND cardinality(m.widths) > 0
  AND m.photo_style_id = ANY (@photo_style_ids::uuid[])
ORDER BY pm.post_id, pm.position;

-- name: ListPublicTagFacets :many
-- Each active value of an active group, or ungrouped, that at least one visible post
-- carries, with how many do. A photo-group value counts through a ready photo, a
-- post-group value through post_styles. group_id, group_name and group_position are NULL
-- for the ungrouped values. Visible is the fragment of ListVisiblePosts.
WITH visible AS (
    SELECT p.tenant_id, p.id
    FROM posts p
    WHERE p.state = 'published' AND EXISTS (
        SELECT 1 FROM post_media pm JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
        WHERE pm.tenant_id = p.tenant_id AND pm.post_id = p.id
          AND m.state = 'ready' AND cardinality(m.widths) > 0)
), carried AS (
    SELECT ps.style_id, ps.post_id, 'post'::text AS via
    FROM post_styles ps
    JOIN visible v ON v.tenant_id = ps.tenant_id AND v.id = ps.post_id
    UNION
    SELECT m.photo_style_id, pm.post_id, 'photo'::text
    FROM post_media pm
    JOIN visible v ON v.tenant_id = pm.tenant_id AND v.id = pm.post_id
    JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
    WHERE m.photo_style_id IS NOT NULL AND m.state = 'ready' AND cardinality(m.widths) > 0
)
SELECT g.id AS group_id, g.name AS group_name, g.position AS group_position,
       coalesce(g.target, 'post')::text AS target,
       s.id AS style_id, s.name, count(*)::int AS count
FROM carried c
JOIN styles s ON s.id = c.style_id
LEFT JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id
WHERE s.archived_at IS NULL AND (s.group_id IS NULL OR g.archived_at IS NULL)
  AND c.via = coalesce(g.target, 'post')
GROUP BY g.id, g.name, g.position, g.target, s.id, s.name, s.position
ORDER BY g.position NULLS LAST, g.id NULLS LAST, s.position, lower(s.name), s.id;

-- name: AnyPublicTag :one
-- Whether ListPublicTagFacets would list anything: a visible post carries an active value of
-- an active group, or an ungrouped one, by the same two ways. The three WHERE fragments
-- (visible, active, and which group's target counts by which way) are that query's; keep
-- them in step.
SELECT EXISTS (
    SELECT 1 FROM posts p
    WHERE p.state = 'published' AND EXISTS (
        SELECT 1 FROM post_media pm JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
        WHERE pm.tenant_id = p.tenant_id AND pm.post_id = p.id
          AND m.state = 'ready' AND cardinality(m.widths) > 0)
      AND (EXISTS (
            SELECT 1
            FROM post_styles ps
            JOIN styles s ON s.tenant_id = ps.tenant_id AND s.id = ps.style_id
            LEFT JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id
            WHERE ps.tenant_id = p.tenant_id AND ps.post_id = p.id
              AND s.archived_at IS NULL AND (s.group_id IS NULL OR g.archived_at IS NULL)
              AND coalesce(g.target, 'post') = 'post')
        OR EXISTS (
            SELECT 1
            FROM post_media pm
            JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
            JOIN styles s ON s.tenant_id = m.tenant_id AND s.id = m.photo_style_id
            JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id
            WHERE pm.tenant_id = p.tenant_id AND pm.post_id = p.id
              AND m.state = 'ready' AND cardinality(m.widths) > 0
              AND s.archived_at IS NULL AND g.archived_at IS NULL AND g.target = 'photo'))
)::bool AS any_tag;

-- name: GetPublishedPost :one
-- No row: no such post, or it is not published.
SELECT * FROM posts WHERE id = @id AND state = 'published';

-- name: ListPostStyleIDs :many
-- The style tags of post_ids, by id alone, for the console: archived styles, and those of an
-- archived group, are included. A guest reads those of their own posts.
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
