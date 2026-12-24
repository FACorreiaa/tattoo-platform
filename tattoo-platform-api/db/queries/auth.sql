-- Queries for magic-link sign-in and sessions. All tables here are global; call them
-- through rls.Global. Every ORDER BY created_at has a tie-breaker, because rows written
-- in one transaction share now().

-- name: GetUserByEmailForUpdate :one
-- Locks the user row so concurrent link requests for one user are serialised and the
-- rate limit cannot be overshot.
SELECT id, email, locale
FROM users
WHERE email = $1
FOR UPDATE;

-- name: CountRecentMagicLinks :one
-- A user's links in the last hour: all of them, and those asked for from requester
-- (clientip.Bucket). Requests with no known address ('', stored NULL) count as one
-- requester, so a missing address never escapes the per-requester limit.
-- known_requester: a link asked for from requester was used in the last year, so the
-- owner has signed in from there. A year, not 30 days: sessions slide for 30 days, so
-- an owner asks for a new link only once one lapses, often months after the last. Only someone who can read the inbox makes one,
-- so it lets that address past the per-account cap. An unknown address never is.
SELECT count(*) AS total,
       count(*) FILTER (WHERE requested_from IS NOT DISTINCT FROM NULLIF(@requester::text, '')::inet) AS from_requester,
       EXISTS (
           SELECT 1 FROM magic_links k
           WHERE k.user_id = @user_id
             AND k.used_at > now() - interval '1 year'
             AND k.requested_from = NULLIF(@requester::text, '')::inet
       ) AS known_requester
FROM magic_links
WHERE user_id = @user_id AND created_at > now() - interval '1 hour';

-- name: CreateMagicLink :exec
-- requester is clientip.Bucket of the caller; '' stores NULL.
INSERT INTO magic_links (token_hash, user_id, expires_at, requested_from)
VALUES (@token_hash, @user_id, now() + make_interval(mins => @ttl_minutes::int),
        NULLIF(@requester::text, '')::inet);

-- name: EarliestMembershipLocale :one
-- The default locale of the user's earliest studio, or no row.
SELECT t.default_locale
FROM memberships m
JOIN tenants t ON t.id = m.tenant_id
WHERE m.user_id = $1
ORDER BY m.created_at, m.tenant_id
LIMIT 1;

-- name: ConsumeMagicLink :one
-- Atomic single use: of two concurrent verifies, only one gets a row.
UPDATE magic_links
SET used_at = now()
WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
RETURNING user_id;

-- name: FirstMembershipTenant :one
SELECT tenant_id
FROM memberships
WHERE user_id = $1
ORDER BY created_at, tenant_id
LIMIT 1;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, active_tenant_id, expires_at)
VALUES (@token_hash, @user_id, @active_tenant_id, now() + make_interval(days => @ttl_days::int));

-- name: GetSessionPrincipal :one
-- The live session for a token hash, with the role the user holds in the active
-- tenant. role is '' when there is no active tenant or the membership is gone.
-- stale says the session was last seen over an hour ago and is due a TouchSession.
SELECT s.user_id,
       s.active_tenant_id,
       coalesce(m.role, '')::text AS role,
       (s.last_seen_at < now() - interval '1 hour')::bool AS stale
FROM sessions s
LEFT JOIN memberships m ON m.user_id = s.user_id AND m.tenant_id = s.active_tenant_id
WHERE s.token_hash = $1 AND s.expires_at > now();

-- name: TouchSession :execrows
-- Sliding expiry, at most once an hour. The expires_at guard means an expired session
-- can never be revived. One affected row means the session slid.
UPDATE sessions
SET last_seen_at = now(),
    expires_at   = now() + make_interval(days => @ttl_days::int)
WHERE token_hash = @token_hash
  AND expires_at > now()
  AND last_seen_at < now() - interval '1 hour';

-- name: DeleteSession :exec
DELETE FROM sessions
WHERE token_hash = $1;

-- name: SetActiveTenantBySlug :one
-- Switches the session to a studio the user is a member of. No row means the slug is
-- unknown or the user is not a member; callers treat both the same.
UPDATE sessions s
SET active_tenant_id = m.tenant_id
FROM memberships m
JOIN tenants t ON t.id = m.tenant_id
WHERE s.token_hash = @token_hash
  AND m.user_id = s.user_id
  AND t.slug = lower(@slug::text)
RETURNING m.tenant_id;

-- name: GetUserByID :one
SELECT id, email, locale
FROM users
WHERE id = $1;

-- name: GetActiveTenant :one
-- The active studio, only while the user is still a member of it.
SELECT t.slug, t.name, t.default_locale
FROM tenants t
JOIN memberships m ON m.tenant_id = t.id
WHERE t.id = @tenant_id AND m.user_id = @user_id;

-- name: ListMembershipsWithTenant :many
-- The user's studios, with each studio's guest access window: /me reads a guest
-- membership's spots under that studio's scope and applies the window in Go.
SELECT t.id AS tenant_id, t.slug, t.name, t.default_locale, m.role,
       t.guest_access_days_before, t.guest_access_days_after, t.time_zone
FROM memberships m
JOIN tenants t ON t.id = m.tenant_id
WHERE m.user_id = $1
ORDER BY m.created_at, m.tenant_id;

-- name: DeleteMagicLinksOfEmails :execrows
-- For the seed only: clears the sign-in links of the seeded users, so a reseed puts them
-- back under the hourly rate limit. Sessions are left alone.
DELETE FROM magic_links ml
USING users u
WHERE ml.user_id = u.id
  AND u.email = ANY (@emails::text[]);

-- name: DeleteMagicLink :exec
-- Forgets a link whose email could not be sent, so the failed attempt does not count
-- against the hourly limits and no unsent live token is left behind.
DELETE FROM magic_links
WHERE token_hash = $1;

-- name: PurgeMagicLinks :execrows
-- Retention (PurgeExpiredAuth): an unused link a day past its expiry, and a used link
-- over a year old. Used links are kept for a year because known_requester in
-- CountRecentMagicLinks reads them.
DELETE FROM magic_links
WHERE (used_at IS NULL AND expires_at < now() - interval '1 day')
   OR used_at < now() - interval '1 year';

-- name: PurgeExpiredSessions :execrows
DELETE FROM sessions
WHERE expires_at < now();

-- name: InsertConsoleDay :exec
-- A day on which one of the studio's people used the console (00024_daily_counters.sql). A
-- tenant table: call it inside rls.WithTenant. day is the studio's calendar day, worked out by
-- the caller.
INSERT INTO console_days (tenant_id, day, user_id)
VALUES (@tenant_id, @day, @user_id)
ON CONFLICT DO NOTHING;

-- name: PurgeConsoleDays :execrows
-- The studio's console days before a day. Call it inside rls.WithTenant.
DELETE FROM console_days WHERE day < @before::date;
