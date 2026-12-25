-- Queries for a studio's connected Instagram and what it sent there. Both are tenant tables
-- whose guest stance is denied: call these inside rls.WithTenant, as staff or rls.System.

-- name: StartSocialConnection :one
-- Starts connecting, or connecting again: only the sign-in under way changes, so giving up
-- leaves a working connection as it was (ruling 18).
INSERT INTO social_connections (tenant_id, platform, state_hash, state_user_id, state_expires_at)
VALUES (@tenant_id, @platform, @state_hash, @state_user_id::uuid, @state_expires_at::timestamptz)
ON CONFLICT (tenant_id, platform) DO UPDATE
SET state_hash = EXCLUDED.state_hash,
    state_user_id = EXCLUDED.state_user_id,
    state_expires_at = EXCLUDED.state_expires_at,
    updated_at = now()
RETURNING id;

-- name: CreateCrosspost :one
-- No row (pgx.ErrNoRows): the post was sent to this account already, or is on its way.
INSERT INTO crossposts (tenant_id, post_id, external_id, caption)
VALUES (@tenant_id, @post_id, @external_id, @caption)
ON CONFLICT (tenant_id, post_id, external_id) DO NOTHING
RETURNING id;
