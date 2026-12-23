-- name: CreateTenant :one
INSERT INTO tenants (slug, name, default_locale)
VALUES ($1, $2, $3)
RETURNING *;

-- name: CreateUser :one
INSERT INTO users (email, locale)
VALUES ($1, $2)
RETURNING *;

-- name: CreateMembership :one
INSERT INTO memberships (user_id, tenant_id, role)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetTenantBySlug :one
SELECT id, slug, name, default_locale
FROM tenants
WHERE slug = lower(@slug::text);

-- name: CreateStudio :one
-- A new studio, or no row when the slug is taken: an existing studio is never changed.
INSERT INTO tenants (slug, name, default_locale, time_zone)
VALUES (@slug, @name, @default_locale, @time_zone)
ON CONFLICT (slug) DO NOTHING
RETURNING id;

-- name: UpsertTenantBySlug :one
INSERT INTO tenants (slug, name, default_locale)
VALUES ($1, $2, $3)
ON CONFLICT (slug) DO UPDATE
SET name = EXCLUDED.name,
    default_locale = EXCLUDED.default_locale
RETURNING *;

-- name: UpsertUserByEmail :one
INSERT INTO users (email, locale)
VALUES ($1, $2)
ON CONFLICT (email) DO UPDATE
SET locale = EXCLUDED.locale
RETURNING *;

-- name: EnsureMembership :exec
INSERT INTO memberships (user_id, tenant_id, role)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: RenameTenant :exec
-- A studio's new name; its slug never changes. tenants is global, so this names the studio
-- itself: only the owner's profile save calls it, with the caller's own tenant.
UPDATE tenants SET name = @name WHERE id = @id;

-- name: GetTenantSlug :one
-- A studio's slug by id, for the personal link's redirect (rls.Global; tenants is global).
SELECT slug FROM tenants WHERE id = @id;

-- name: GetTenantPublicBySlug :one
-- A studio's id and time zone by slug, for the public visitor routes (rls.Global).
SELECT id, time_zone FROM tenants WHERE slug = lower(@slug::text);

-- name: GetTenantTimeZone :one
-- A studio's time zone by id (rls.Global; tenants is global).
SELECT time_zone FROM tenants WHERE id = @id;

-- name: CountUsers :one
-- Everyone with an account, whatever their studios (rls.Global; users is global).
SELECT count(*) FROM users;
