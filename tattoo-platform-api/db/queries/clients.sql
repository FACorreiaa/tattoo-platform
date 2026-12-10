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

-- name: CreateClientWithID :one
-- The id is generated in Go so the client's client_artists row can be inserted first
-- (planning ruling 6); the deferred foreign key is checked at commit.
INSERT INTO clients (tenant_id, id, name, email, phone_e164, instagram_handle)
VALUES (@tenant_id, @id, @name, @email, @phone_e164, @instagram_handle)
RETURNING *;

-- name: AddClientArtist :exec
INSERT INTO client_artists (tenant_id, client_id, user_id)
VALUES (@tenant_id, @client_id, @user_id);
