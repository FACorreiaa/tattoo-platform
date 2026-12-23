-- Queries for public booking (00023_booking.sql). Tenant tables: call these inside
-- rls.WithTenant. Guests see none of studio_policies and appointment_links.

-- name: LockStudioPolicies :exec
-- Serialises a studio's saves until the transaction ends: two at once would take the same
-- next version.
SELECT pg_advisory_xact_lock(hashtextextended('agenda.policies:' || CAST(@tenant_id::uuid AS text), 0));

-- name: CreateStudioPolicies :one
-- The next version, 1 for the first. Take LockStudioPolicies first.
INSERT INTO studio_policies (tenant_id, version, deposit, cancellation, min_age, pre_care, aftercare, created_by)
VALUES (
    @tenant_id, (SELECT coalesce(max(p.version), 0) + 1 FROM studio_policies p), @deposit, @cancellation,
    @min_age, @pre_care, @aftercare, @created_by
)
RETURNING *;

-- name: GetStudioPolicies :one
-- The version in force. No row (pgx.ErrNoRows): the studio never saved any.
SELECT * FROM studio_policies ORDER BY version DESC LIMIT 1;

-- name: CreateAppointmentLink :exec
-- token_hash is the SHA-256 of the token (token.New); the token itself is never stored.
INSERT INTO appointment_links (tenant_id, token_hash, appointment_id)
VALUES (@tenant_id, @token_hash, @appointment_id);

-- name: GetAppointmentByLink :one
-- No row: no such link, another studio's, or a session that ended before ended_after.
SELECT a.* FROM appointment_links l
JOIN appointments a ON a.tenant_id = l.tenant_id AND a.id = l.appointment_id
WHERE l.token_hash = @token_hash AND a.ends_at > sqlc.arg(ended_after)::timestamptz;

-- name: ListTakenTimes :many
-- When one artist is not free for a visitor between from_at and to_at: their time off, their
-- confirmed sessions and the requests still waiting at now. A request past its expiry holds
-- nothing, whether or not it is marked expired yet (planning ruling 11). Times only: whose
-- they are never leaves the database.
--
-- A session lasts at most 720 minutes (maxDuration, which the API keeps on every booking and
-- move), so one that began earlier than that before from_at is over: the bound keeps years of
-- past sessions out of the reading. Time off may last a year, and has none.
SELECT b.starts_at, b.ends_at FROM busy_blocks b
WHERE b.artist_user_id = @artist_user_id
  AND b.starts_at < sqlc.arg(to_at)::timestamptz AND b.ends_at > sqlc.arg(from_at)::timestamptz
UNION ALL
SELECT a.starts_at, a.ends_at FROM appointments a
WHERE a.artist_user_id = @artist_user_id
  AND a.status IN ('requested', 'confirmed')
  AND (a.status = 'confirmed' OR a.expires_at > sqlc.arg(now)::timestamptz)
  AND a.starts_at < sqlc.arg(to_at)::timestamptz AND a.ends_at > sqlc.arg(from_at)::timestamptz
  AND a.starts_at > sqlc.arg(from_at)::timestamptz - interval '720 minutes';
