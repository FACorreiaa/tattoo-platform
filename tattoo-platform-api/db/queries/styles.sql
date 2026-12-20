-- Queries for the studio's styles (00015_styles_and_signals.sql). A tenant table: call
-- these inside rls.WithTenant. A style is archived, never deleted.

-- name: ListStyles :many
SELECT * FROM styles ORDER BY archived_at IS NOT NULL, position, lower(name);

-- name: ListActiveStyles :many
SELECT * FROM styles WHERE archived_at IS NULL ORDER BY position, lower(name);

-- name: CountActiveStyles :one
SELECT count(*) FROM styles WHERE archived_at IS NULL;

-- name: CreateStyle :one
-- tenant_id is passed explicitly; the policy's WITH CHECK rejects any other tenant's id.
INSERT INTO styles (tenant_id, name, position)
VALUES (@tenant_id, @name, @position)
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
