-- name: CreateClient :one
-- tenant_id is passed explicitly; the policy's WITH CHECK rejects any other tenant's id.
INSERT INTO clients (tenant_id, name, email)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ListClients :many
SELECT * FROM clients
ORDER BY name;

-- name: CountClients :one
SELECT count(*) FROM clients;
