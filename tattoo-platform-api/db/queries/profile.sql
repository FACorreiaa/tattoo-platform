-- Queries for the studio profile and the public studio page. studio_profiles and
-- guest_spots are tenant tables: call these inside rls.WithTenant. tenants is global, so
-- ListAnnouncedGuestSpots joins it by the spot's tenant.

-- name: GetStudioProfile :one
-- No row (pgx.ErrNoRows): the studio has never saved a profile, so it has the empty one
-- (ruling 2).
SELECT * FROM studio_profiles WHERE tenant_id = @tenant_id;

-- name: UpsertStudioProfile :one
-- Saves the whole profile; the first save inserts the row.
INSERT INTO studio_profiles (tenant_id, bio, links, logo_media_id, cover_media_id)
VALUES (@tenant_id, @bio, @links, @logo_media_id, @cover_media_id)
ON CONFLICT (tenant_id) DO UPDATE
SET bio = EXCLUDED.bio,
    links = EXCLUDED.links,
    logo_media_id = EXCLUDED.logo_media_id,
    cover_media_id = EXCLUDED.cover_media_id,
    updated_at = now()
RETURNING *;

-- name: NewestPublishedPhoto :one
-- The first ready photo of the newest visible post, for a studio page without a cover, with
-- the alt text the artist wrote, else the post's title, else ''. No row (pgx.ErrNoRows):
-- nothing is published. Newest and visible are ListVisiblePosts'; keep them in step.
SELECT pm.media_id, coalesce(nullif(pm.alt, ''), p.title, '')::text AS alt
FROM posts p
JOIN post_media pm ON pm.tenant_id = p.tenant_id AND pm.post_id = p.id
JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
WHERE p.tenant_id = @tenant_id AND p.state = 'published'
  AND m.state = 'ready' AND cardinality(m.widths) > 0
ORDER BY p.published_at DESC, p.id DESC, pm.position
LIMIT 1;

-- name: ListAnnouncedGuestSpots :many
-- The guest spots the public studio page lists: confirmed, announced, and not yet over on
-- the studio's own calendar at now (ends_on is inclusive), soonest first, at most six.
-- Today is computed here in tenants.time_zone, as GuestAccessActive does.
SELECT s.user_id, s.guest_name, s.starts_on, s.ends_on
FROM guest_spots s
JOIN tenants t ON t.id = s.tenant_id
WHERE s.status = 'confirmed'
  AND s.announce
  AND s.ends_on >= (sqlc.arg(now)::timestamptz AT TIME ZONE t.time_zone)::date
ORDER BY s.starts_on, s.id
LIMIT 6;
