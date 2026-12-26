-- Queries for a studio's connected Instagram and what it sent there. Both are tenant tables
-- whose guest stance is denied: call these inside rls.WithTenant, as staff or rls.System.

-- name: StartSocialConnection :one
-- The state of a sign-in that starts now. It replaces the one before it, and leaves a working
-- connection as it was (ruling 18). One that was disconnected waits again, so that the sign-in
-- can end; one disconnected after this cannot (ActivateSocialConnection).
INSERT INTO social_connections (tenant_id, platform, state_hash, state_user_id, state_expires_at)
VALUES (@tenant_id, @platform, @state_hash::bytea, @state_user_id::uuid, @state_expires_at::timestamptz)
ON CONFLICT (tenant_id, platform) DO UPDATE
SET state_hash = EXCLUDED.state_hash,
    state_user_id = EXCLUDED.state_user_id,
    state_expires_at = EXCLUDED.state_expires_at,
    status = CASE social_connections.status WHEN 'disconnected' THEN 'pending' ELSE social_connections.status END,
    updated_at = now()
RETURNING id;

-- name: ClaimSocialState :one
-- Uses up a state, which only the user who started may do: of two callers with the same one, only
-- the first gets a row. The caller checks when it expired.
UPDATE social_connections SET state_hash = NULL, updated_at = now()
WHERE platform = @platform AND state_hash = @state_hash::bytea AND state_user_id = @user_id::uuid
RETURNING id, state_expires_at;

-- name: ActivateSocialConnection :execrows
-- A sign-in that succeeded. The state columns stay: another sign-in may have started since. Zero
-- rows: it was disconnected meanwhile.
UPDATE social_connections
SET status = 'active', external_id = @external_id::text, username = @username::text, token_sealed = @token_sealed::bytea,
    issued_at = @issued_at::timestamptz, expires_at = @expires_at::timestamptz, updated_at = now()
WHERE id = @id AND status <> 'disconnected';

-- name: GetSocialConnection :one
SELECT * FROM social_connections WHERE platform = @platform;

-- name: SaveSocialToken :execrows
-- A refreshed token. Zero rows: the one it was made from is no longer the one stored.
UPDATE social_connections
SET token_sealed = @fresh::bytea, issued_at = @issued_at::timestamptz, expires_at = @expires_at::timestamptz, updated_at = now()
WHERE id = @id AND status = 'active' AND token_sealed = @used::bytea;

-- name: BreakSocialConnection :execrows
-- The studio has to connect again, unless the token that failed is no longer the one stored.
UPDATE social_connections SET status = 'needs_reauth', updated_at = now()
WHERE id = @id AND status = 'active' AND token_sealed = @used::bytea;

-- name: DisconnectSocial :exec
-- Forgets the token and any sign-in under way. The row stays, with whose account it was.
UPDATE social_connections
SET status = 'disconnected', token_sealed = NULL, state_hash = NULL, updated_at = now()
WHERE platform = @platform;

-- name: CreateCrosspost :one
-- Asks for a post to be sent, or for a failed one to be tried again. No row (pgx.ErrNoRows): it
-- was sent to this account already, or is on its way. One that failed with a container is one
-- nobody knows the end of: it goes on with that container, its photos and its caption.
INSERT INTO crossposts AS c (tenant_id, post_id, external_id, caption, media_ids, requested_at)
VALUES (@tenant_id, @post_id, @external_id, @caption, @media_ids::uuid[], @requested_at)
ON CONFLICT (tenant_id, post_id, external_id) DO UPDATE
SET state = CASE WHEN c.container_id IS NULL THEN 'queued' ELSE 'container' END,
    caption = CASE WHEN c.container_id IS NULL THEN EXCLUDED.caption ELSE c.caption END,
    media_ids = CASE WHEN c.container_id IS NULL THEN EXCLUDED.media_ids ELSE c.media_ids END,
    requested_at = EXCLUDED.requested_at, poll_count = 0, error_code = NULL, updated_at = now()
WHERE c.state = 'failed'
RETURNING id;

-- name: GetCrosspost :one
SELECT * FROM crossposts WHERE id = @id;

-- name: GetPostCrosspost :one
-- What became of a post at one account.
SELECT * FROM crossposts WHERE post_id = @post_id AND external_id = @external_id;

-- name: ListCrosspostMedia :many
-- The photos of a cross-post that are still in its post, with the size of their Instagram copy.
SELECT m.id, m.ig_width, m.ig_failure, pm.alt
FROM post_media pm
JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
WHERE pm.post_id = @post_id AND m.id = ANY (@media_ids::uuid[]);

-- name: SetCrosspostContainer :execrows
-- Zero rows: it is no longer waiting for one.
UPDATE crossposts SET state = 'container', container_id = @container_id::text, poll_count = 0, updated_at = now()
WHERE id = @id AND state = 'queued';

-- name: CountCrosspostPoll :one
-- One more time that the platform was not done. It returns how many so far.
UPDATE crossposts SET poll_count = poll_count + 1, updated_at = now()
WHERE id = @id
RETURNING poll_count;

-- name: AskCrosspostPublish :execrows
-- Commits that publishing is about to be asked for, before it is. Zero rows: another job got
-- there first.
UPDATE crossposts SET publish_asked_at = @asked_at::timestamptz, updated_at = now()
WHERE id = @id AND state = 'container' AND publish_asked_at IS NOT DISTINCT FROM sqlc.narg(before)::timestamptz;

-- name: UnaskCrosspostPublish :exec
-- The platform said clearly that it did not publish.
UPDATE crossposts SET publish_asked_at = NULL, updated_at = now()
WHERE id = @id AND state = 'container';

-- name: MarkCrosspostPublished :exec
-- ig_media_id is NULL when the answer that held it was lost.
UPDATE crossposts SET state = 'published', ig_media_id = sqlc.narg(ig_media_id), error_code = NULL, updated_at = now()
WHERE id = @id AND state = 'container';

-- name: SetCrosspostPermalink :exec
UPDATE crossposts SET permalink = @permalink::text, updated_at = now()
WHERE id = @id AND state = 'published';

-- name: FailCrosspost :exec
-- With keep_container nobody knows whether it was published: a next try asks about the same
-- container. Without it nothing was, and a next try starts afresh.
UPDATE crossposts
SET state = 'failed', error_code = @error_code::text,
    container_id = CASE WHEN @keep_container::bool THEN container_id END,
    publish_asked_at = CASE WHEN @keep_container::bool THEN publish_asked_at END,
    updated_at = now()
WHERE id = @id AND state IN ('queued', 'container');
