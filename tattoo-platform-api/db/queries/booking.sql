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

-- name: SetClientMailRevision :exec
-- The last mail to the session's client is the one queued now. Take LockArtistAgenda first, as
-- for any change of a session.
UPDATE appointments SET client_mail_revision = revision WHERE id = @id;

-- name: DeleteAppointmentLink :exec
-- The link of a mail that was refused.
DELETE FROM appointment_links WHERE token_hash = @token_hash;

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

-- name: ListArtistsWithExpiredRequests :many
-- The artists who have a request past its expiry at now that is not marked expired yet. One
-- held until exactly now is past it, as in ListTakenTimes.
SELECT DISTINCT artist_user_id FROM appointments
WHERE status = 'requested' AND expires_at <= sqlc.arg(now)::timestamptz;

-- name: ExpireRequests :many
-- Marks those requests of the given artists expired, and returns the ones it changed. Take
-- LockArtistAgenda first, for all of them.
UPDATE appointments
SET status = 'expired', expires_at = NULL, revision = revision + 1, updated_at = now()
WHERE status = 'requested' AND expires_at <= sqlc.arg(now)::timestamptz
  AND artist_user_id = ANY(@artist_user_ids::uuid[])
RETURNING *;

-- name: PurgeRequests :execrows
-- Deletes the requests that never became a client's and whose session would have ended by
-- ended_by, with their links: the contact on them may not stay for ever. Only the system
-- role finds any.
DELETE FROM appointments
WHERE client_id IS NULL AND status IN ('declined', 'expired', 'cancelled')
  AND ends_at <= sqlc.arg(ended_by)::timestamptz;

-- name: LockBookingRequests :exec
-- Serialises the counting of a studio's requests until the transaction ends: two
-- requests at once, for two artists, would each count without the other. Confirming one takes
-- it too, before it looks for the client. Take it after
-- LockArtistAgenda; nothing that holds it waits for an agenda.
SELECT pg_advisory_xact_lock(hashtextextended('agenda.requests:' || CAST(@tenant_id::uuid AS text), 0));

-- name: CountOpenRequests :one
-- The studio's requests still open at now, and those made after since, whatever became of them;
-- and how many of each have one of the contacts given or are of the client given. A NULL
-- contact matches none. It reads what the requests say and never clients, nor the
-- sessions staff booked, so the answer cannot tell whether a contact is a client's.
SELECT count(*) FILTER (WHERE r.open) AS studio,
       count(*) FILTER (WHERE r.requested_at > sqlc.arg(since)::timestamptz) AS studio_recent,
       count(*) FILTER (WHERE r.open AND r.theirs) AS contact,
       count(*) FILTER (WHERE r.requested_at > sqlc.arg(since)::timestamptz AND r.theirs) AS contact_recent
FROM (
    SELECT requested_at, status = 'requested' AND expires_at > sqlc.arg(now)::timestamptz AS open,
           (phone_e164 = sqlc.narg(phone_e164)::text OR email = sqlc.narg(email)::text
            OR instagram_handle = sqlc.narg(instagram_handle)::text OR client_id = sqlc.narg(client_id)::uuid) AS theirs
    FROM appointments
    WHERE status = 'requested' OR requested_at > sqlc.arg(since)::timestamptz
) r;
