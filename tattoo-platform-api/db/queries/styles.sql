-- Queries for the studio's styles (00015_styles_and_signals.sql). A tenant table: call
-- these inside rls.WithTenant. A style is archived, never deleted.

-- name: ListStyles :many
SELECT * FROM styles ORDER BY archived_at IS NOT NULL, position, lower(name);

-- name: ListActiveStyles :many
SELECT * FROM styles WHERE archived_at IS NULL ORDER BY position, lower(name);

-- name: CountActiveStylesInGroup :one
-- The cap counts per group; a NULL group_id counts the ungrouped values as one group.
SELECT count(*) FROM styles
WHERE archived_at IS NULL AND group_id IS NOT DISTINCT FROM sqlc.narg('group_id')::uuid;

-- name: ListPostGroupStyles :many
-- The values the console lists: those of the active post groups and the ungrouped ones, the
-- archived values last. A group's position orders them, ungrouped last.
SELECT s.* FROM styles s
LEFT JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id
WHERE s.group_id IS NULL OR (g.target = 'post' AND g.archived_at IS NULL)
ORDER BY s.archived_at IS NOT NULL, g.position NULLS LAST, lower(g.name), s.position, lower(s.name);

-- name: ListActivePostStyles :many
-- Active values of active post groups, and active ungrouped values: what every picker and
-- the public list offer.
SELECT s.* FROM styles s
LEFT JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id
WHERE s.archived_at IS NULL AND (s.group_id IS NULL OR (g.target = 'post' AND g.archived_at IS NULL))
ORDER BY g.position NULLS LAST, lower(g.name), s.position, lower(s.name);

-- name: GetActivePostStyle :one
-- No row: unknown, archived, in an archived group, or a photo-group value.
SELECT s.* FROM styles s
LEFT JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id
WHERE s.id = @id AND s.archived_at IS NULL
  AND (s.group_id IS NULL OR (g.target = 'post' AND g.archived_at IS NULL));

-- name: MoveStyle :one
UPDATE styles SET group_id = sqlc.narg('group_id')::uuid, position = @position, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: CreateStyle :one
-- tenant_id is passed explicitly; the policy's WITH CHECK rejects any other tenant's id.
INSERT INTO styles (tenant_id, name, position, group_id)
VALUES (@tenant_id, @name, @position, sqlc.narg('group_id')::uuid)
RETURNING *;

-- name: CreateStyleGroup :one
-- A group of tag values (00019_gallery_tags.sql). tenant_id is passed explicitly; the
-- policy's WITH CHECK rejects any other tenant's id, and any role but staff.
INSERT INTO style_groups (tenant_id, name, target, position)
VALUES (@tenant_id, @name, @target, @position)
RETURNING *;

-- name: UpdateStyle :one
UPDATE styles SET name = @name, position = @position, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: ArchiveStyle :one
-- Archives a style, or brings it back when archived is false. Archiving twice keeps the
-- first time.
UPDATE styles
SET archived_at = CASE WHEN @archived::boolean THEN coalesce(archived_at, now()) END,
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: GetStyle :one
SELECT * FROM styles WHERE id = @id;

-- name: ListStyleGroups :many
SELECT * FROM style_groups ORDER BY archived_at IS NOT NULL, position, lower(name);

-- name: GetStyleGroup :one
SELECT * FROM style_groups WHERE id = @id;

-- name: CountActivePostGroups :one
SELECT count(*) FROM style_groups WHERE target = 'post' AND archived_at IS NULL;

-- name: UpdateStyleGroup :one
UPDATE style_groups SET name = @name, position = @position, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: ArchiveStyleGroup :one
-- Archives a group, or brings it back when archived is false. Archiving twice keeps the
-- first time.
UPDATE style_groups
SET archived_at = CASE WHEN @archived::boolean THEN coalesce(archived_at, now()) END,
    updated_at = now()
WHERE id = @id
RETURNING *;
