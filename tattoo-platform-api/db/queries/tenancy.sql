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
