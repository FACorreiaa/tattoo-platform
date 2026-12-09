-- name: CreateClient :one
-- tenant_id is passed explicitly; the policy's WITH CHECK rejects any other tenant's id.
INSERT INTO clients (tenant_id, name, email, phone_e164, instagram_handle)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpsertClientByEmail :one
-- Idempotent insert for the demo seed, keyed on the (tenant_id, email) uniqueness rule.
INSERT INTO clients (tenant_id, name, email, phone_e164, instagram_handle)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (tenant_id, email) DO UPDATE
SET name = EXCLUDED.name,
    phone_e164 = EXCLUDED.phone_e164,
    instagram_handle = EXCLUDED.instagram_handle
RETURNING *;

-- name: ListClients :many
SELECT * FROM clients
ORDER BY name, id;

-- name: CountClients :one
SELECT count(*) FROM clients;
