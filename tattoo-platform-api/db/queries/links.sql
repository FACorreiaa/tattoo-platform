-- Queries for a client's personal link (00015_styles_and_signals.sql). client_links is
-- global and holds ids only: GetClientLink runs in rls.Global, before the tenant is known;
-- InsertClientLink and RevokeClientLinks run in rls.Global too, after the caller has
-- checked in its own scope that the client is visible to it.

-- name: InsertClientLink :exec
-- Mint with token.New and store only the hash. The foreign key keeps the client in
-- studio_id's studio.
INSERT INTO client_links (token_hash, studio_id, client_id)
VALUES (@token_hash, @studio_id, @client_id);

-- name: GetClientLink :one
-- Resolves a token hash to its studio and client before the tenant is known (rls.Global).
SELECT studio_id, client_id, created_at, revoked_at
FROM client_links
WHERE token_hash = @token_hash;

-- name: RevokeClientLinks :exec
-- Revokes every live link of a client. studio_id is part of the key, so another studio's
-- client is never touched.
UPDATE client_links SET revoked_at = now()
WHERE studio_id = @studio_id AND client_id = @client_id AND revoked_at IS NULL;
