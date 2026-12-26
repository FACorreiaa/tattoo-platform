-- Queries for uploaded media. media is a tenant table: call these inside rls.WithTenant. A
-- guest's scope sees only the media they uploaded.

-- name: CreateMedia :one
-- tenant_id is passed explicitly; the policy's WITH CHECK rejects any other tenant's id.
INSERT INTO media (tenant_id, kind, content_type, bytes, created_by)
VALUES (@tenant_id, @kind, @content_type, @bytes, @created_by)
RETURNING *;

-- name: CreateIntakeMedia :one
-- A visitor's upload (kind reference or croqui): no user made it, an intake session did.
INSERT INTO media (tenant_id, kind, content_type, bytes, intake_session_id)
VALUES (@tenant_id, @kind, @content_type, @bytes, @intake_session_id::uuid)
RETURNING *;

-- name: GetMedia :one
SELECT * FROM media WHERE id = @id;

-- name: MarkMediaProcessing :one
-- The upload is complete. No row (pgx.ErrNoRows): no such media, or it was completed
-- already, so the variants job is enqueued once.
UPDATE media
SET state = 'processing', updated_at = now()
WHERE id = @id AND state = 'pending'
RETURNING *;

-- name: MarkMediaReady :execrows
-- The variants exist. widths holds their box labels, variant_widths and variant_heights
-- their real sizes at the same index. Zero rows: no such media, or it is no longer
-- processing (a ready or failed media is final).
UPDATE media
SET state = 'ready',
    width = @width,
    height = @height,
    widths = @widths::int[],
    variant_widths = @variant_widths::int[],
    variant_heights = @variant_heights::int[],
    variant_format = @variant_format,
    updated_at = now()
WHERE id = @id AND state = 'processing';

-- name: MarkMediaFailed :execrows
-- reason is upload_mismatch, unsupported or too_large, or processing_failed when the
-- variants job's last attempt failed. Zero rows as MarkMediaReady.
UPDATE media
SET state = 'failed', failure_reason = @reason, updated_at = now()
WHERE id = @id AND state = 'processing';

-- name: FailStuckMedia :execrows
-- Media the variants job never finished: processing for over an hour. A job whose last
-- attempt fails marks its media failed itself, so these are the ones whose job was lost:
-- a pod killed mid-job (an OOM, a forced restart) leaves the job running, and River
-- rescues it only after an hour, so a media can sit here for a while even before the
-- daily sweep runs. They fail as processing_failed, and the sweep collects them like any
-- failed media. Run as rls.System.
UPDATE media
SET state = 'failed', failure_reason = 'processing_failed', updated_at = now()
WHERE state = 'processing' AND updated_at < sqlc.arg(now)::timestamptz - interval '1 hour';

-- name: ListSweepableMedia :many
-- The media the daily sweep deletes, with their objects, as of now. Ages count from
-- created_at.
--   * A studio's own media (post, logo, cover): pending for over 24 hours (never
--     uploaded), failed for over 7 days, and ready for over 7 days but neither the
--     studio's logo nor its cover.
--   * A visitor's media (reference, croqui): in no lead and over 8 days old, the 7-day
--     draft plus a day, whatever its state. None of the clauses above applies to it.
-- Media in a post, a draft included, or in a lead is never offered, whatever its state: a
-- draft may hold media that is not ready, the foreign key would refuse its delete and roll
-- back the whole sweep. A post's media goes when the post is deleted, and a lead's when
-- the lead is erased by itself. Erasing a client is different: it cascades to their leads'
-- intake_assets rows only, and the media and objects stay until this sweep finds them in no
-- lead and over 8 days old. Run it as
-- rls.System: a narrower scope cannot see every post, lead or the profile, and would offer
-- media that is in use.
SELECT m.id, m.state, m.widths, m.variant_format
FROM media m
WHERE ((m.kind NOT IN ('reference', 'croqui')
        AND ((m.state = 'pending' AND m.created_at < sqlc.arg(now)::timestamptz - interval '24 hours')
             OR (m.state = 'failed' AND m.created_at < sqlc.arg(now)::timestamptz - interval '7 days')
             OR (m.state = 'ready' AND m.created_at < sqlc.arg(now)::timestamptz - interval '7 days'
                 AND NOT EXISTS (
                     SELECT 1 FROM studio_profiles sp
                     WHERE sp.tenant_id = m.tenant_id
                       AND (sp.logo_media_id = m.id OR sp.cover_media_id = m.id)))))
       OR (m.kind IN ('reference', 'croqui')
           AND m.created_at < sqlc.arg(now)::timestamptz - interval '8 days'))
  AND NOT EXISTS (
      SELECT 1 FROM post_media pm
      WHERE pm.tenant_id = m.tenant_id AND pm.media_id = m.id)
  AND NOT EXISTS (
      SELECT 1 FROM intake_assets ia
      WHERE ia.tenant_id = m.tenant_id AND ia.media_id = m.id)
ORDER BY m.created_at, m.id;

-- name: DeleteMedia :many
-- Deletes the media rows and returns what was deleted, so the caller removes exactly
-- their objects. A media still in a post is refused by the foreign key: delete the post
-- (or its post_media rows) first. A deleted logo or cover clears the profile's column.
DELETE FROM media
WHERE id = ANY (@ids::uuid[])
RETURNING id, state, widths, variant_format;

-- name: PublicMediaVisible :one
-- Whether the public may fetch variant width.ext of a media of tenant_id (the studio the
-- slug names): the media is ready, has that box label and that extension, and is in a
-- published post or is the studio's current logo or cover. Anything else, the original
-- included, is not public. Run it as rls.System(tenant_id).
SELECT EXISTS (
    SELECT 1
    FROM media m
    WHERE m.tenant_id = @tenant_id
      AND m.id = @media_id
      AND m.state = 'ready'
      AND @width::int = ANY (m.widths)
      AND m.variant_format = @ext::text
      AND (EXISTS (
               SELECT 1
               FROM post_media pm
               JOIN posts p ON p.tenant_id = pm.tenant_id AND p.id = pm.post_id
               WHERE pm.tenant_id = m.tenant_id AND pm.media_id = m.id AND p.state = 'published')
           OR EXISTS (
               SELECT 1
               FROM studio_profiles sp
               WHERE sp.tenant_id = m.tenant_id
                 AND (sp.logo_media_id = m.id OR sp.cover_media_id = m.id)))
)::bool AS visible;

-- name: ListMediaPhotoStyles :many
-- The Tipo of each of media_ids the scope can see, NULL when none.
SELECT id AS media_id, photo_style_id FROM media WHERE id = ANY (@media_ids::uuid[]);

-- name: SetMediaPhotoStyles :exec
-- Gives each of media_ids the Tipo at the same index, the zero UUID meaning none, in one
-- statement run in the caller's scope: a media it cannot see (a guest's view of the
-- owner's photo) is not updated.
UPDATE media m
SET photo_style_id = nullif((@style_ids::uuid[])[v.ord], '00000000-0000-0000-0000-000000000000'::uuid),
    updated_at = now()
FROM unnest(@media_ids::uuid[]) WITH ORDINALITY AS v (media_id, ord)
WHERE m.id = v.media_id;

-- name: AskForRenditions :many
-- The ready ones of ids that have no Instagram copy yet, an earlier failure cleared: the
-- media to queue make_instagram_rendition for.
UPDATE media
SET ig_failure = NULL, updated_at = now()
WHERE id = ANY (@ids::uuid[]) AND state = 'ready' AND ig_width IS NULL
RETURNING id;

-- name: MarkRenditionReady :execrows
-- The Instagram copy is stored. Zero rows: the media is gone.
UPDATE media
SET ig_width = @width::int, ig_height = @height::int, ig_failure = NULL, updated_at = now()
WHERE id = @id AND state = 'ready';

-- name: MarkRenditionFailed :exec
-- reason is aspect or unsupported, or processing_failed when the job's last attempt failed.
UPDATE media
SET ig_failure = @reason::text, updated_at = now()
WHERE id = @id AND state = 'ready' AND ig_width IS NULL;

-- name: PublicRenditionVisible :one
-- Whether the public may fetch the Instagram copy of a media of tenant_id (the studio the
-- slug names): it has one, and is in a published post. A logo or a cover never has one. Run
-- it as rls.System(tenant_id).
SELECT EXISTS (
    SELECT 1
    FROM media m
    JOIN post_media pm ON pm.tenant_id = m.tenant_id AND pm.media_id = m.id
    JOIN posts p ON p.tenant_id = pm.tenant_id AND p.id = pm.post_id
    WHERE m.tenant_id = @tenant_id
      AND m.id = @media_id
      AND m.state = 'ready'
      AND m.ig_width IS NOT NULL
      AND p.state = 'published'
)::bool AS visible;
