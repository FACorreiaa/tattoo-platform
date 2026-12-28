-- Queries for the public intake (00020_intake.sql). Tenant tables: call these inside
-- rls.WithTenant. A visitor has no account, so their requests run as rls.System of the
-- studio the slug names. A guest sees the leads routed to them (artist_user_id) with their
-- images, and none of the other tables. clients and styles are joined or written under their
-- own policies.

-- name: GetIntakeRules :one
-- No row (pgx.ErrNoRows): the studio never saved rules, so it has the defaults of the
-- columns: nothing excluded, cover-ups accepted, no minimum, no reply time, no budget
-- amounts, no privacy text.
SELECT * FROM intake_rules WHERE tenant_id = @tenant_id;

-- name: UpsertIntakeRules :one
-- Saves all the rules; the first save inserts the row. A nil list is saved as empty.
INSERT INTO intake_rules (
    tenant_id, excluded_style_ids, excluded_zones, accepts_cover_ups, min_session_cents, reply_days,
    budget_options_cents, privacy_text
)
VALUES (
    @tenant_id, coalesce(@excluded_style_ids::uuid[], '{}'::uuid[]),
    coalesce(@excluded_zones::text[], '{}'::text[]), @accepts_cover_ups, @min_session_cents, @reply_days,
    coalesce(@budget_options_cents::int[], '{}'::int[]), @privacy_text
)
ON CONFLICT (tenant_id) DO UPDATE
SET excluded_style_ids = EXCLUDED.excluded_style_ids,
    excluded_zones = EXCLUDED.excluded_zones,
    accepts_cover_ups = EXCLUDED.accepts_cover_ups,
    min_session_cents = EXCLUDED.min_session_cents,
    reply_days = EXCLUDED.reply_days,
    budget_options_cents = EXCLUDED.budget_options_cents,
    privacy_text = EXCLUDED.privacy_text,
    updated_at = now()
RETURNING *;

-- name: CreateIntakeSession :one
-- token_hash is the SHA-256 of the token (token.New); the token itself is never stored.
INSERT INTO intake_sessions (tenant_id, token_hash, expires_at)
VALUES (@tenant_id, @token_hash, @expires_at)
RETURNING *;

-- name: GetIntakeSessionByHash :one
-- No row: unknown, expired as of now, or another studio's.
SELECT * FROM intake_sessions
WHERE token_hash = @token_hash AND expires_at > sqlc.arg(now)::timestamptz;

-- name: TakeReferenceSlot :one
-- Takes one of the session's nine reference uploads, before the presign. No row: none
-- left (or no such session). An upload is never given back, so nine leave room to swap and
-- retry the three images a lead may have.
UPDATE intake_sessions
SET reference_uploads = reference_uploads + 1
WHERE id = @id AND reference_uploads < 9
RETURNING reference_uploads;

-- name: TakeCroquiSlot :one
-- As TakeReferenceSlot, for the nine croqui exports.
UPDATE intake_sessions
SET croqui_uploads = croqui_uploads + 1
WHERE id = @id AND croqui_uploads < 9
RETURNING croqui_uploads;

-- name: DeleteIntakeSession :execrows
-- In the submit transaction. Zero rows: it was submitted already, so roll back.
DELETE FROM intake_sessions WHERE id = @id;

-- name: DeleteExpiredIntakeSessions :execrows
DELETE FROM intake_sessions WHERE expires_at <= sqlc.arg(now)::timestamptz;

-- name: LockLeadMail :exec
-- Serialises a studio's submits until the transaction ends, so that CountRecentIntakes
-- sees every lead stored before.
SELECT pg_advisory_xact_lock(hashtextextended('intake.lead_mail:' || CAST(@tenant_id::uuid AS text), 0));

-- name: CountRecentIntakes :one
-- The studio's leads of the last hour and of the last 24 hours.
SELECT count(*) FILTER (WHERE created_at > now() - interval '1 hour') AS last_hour,
       count(*) AS last_day
FROM intakes
WHERE created_at > now() - interval '24 hours';

-- name: CreateIntake :one
INSERT INTO intakes (
    tenant_id, client_id, name, phone_e164, instagram_handle, email, locale, source,
    referrer_name, first_tattoo, cover_up, style_id, idea, view, zone, side, croqui,
    width_cm, height_cm, budget_max_cents, budget_acknowledged, preferred_days,
    availability_note, mode, artist_user_id
)
VALUES (
    @tenant_id, @client_id, @name, @phone_e164, @instagram_handle, @email, @locale, @source,
    @referrer_name, @first_tattoo, @cover_up, @style_id, @idea, @view, @zone, @side, @croqui,
    @width_cm, @height_cm, @budget_max_cents, @budget_acknowledged, coalesce(@preferred_days::text[], '{}'::text[]),
    @availability_note, @mode, @artist_user_id
)
RETURNING *;

-- name: AddIntakeAsset :exec
INSERT INTO intake_assets (tenant_id, intake_id, media_id, kind, position)
VALUES (@tenant_id, @intake_id, @media_id, @kind, @position);

-- name: ListSessionMedia :many
-- The uploads of one session, oldest first: what a submit may put in the lead.
SELECT * FROM media
WHERE intake_session_id = @session_id::uuid
ORDER BY created_at, id;

-- name: ListIntakes :many
-- The inbox, newest first, ties by id descending. Keyset: pass the last row's created_at
-- and id to get the page after it, or NULL for the first page. A NULL status is every
-- status. A lead of a known client has no name of its own, hence client_name. artist_name is the
-- guest it is for, by their latest spot, or ''.
SELECT sqlc.embed(i), c.name AS client_name, s.name AS style_name, coalesce(g.guest_name, '')::text AS artist_name
FROM intakes i
LEFT JOIN clients c ON c.tenant_id = i.tenant_id AND c.id = i.client_id
LEFT JOIN styles s ON s.tenant_id = i.tenant_id AND s.id = i.style_id
LEFT JOIN LATERAL (
    SELECT gs.guest_name FROM guest_spots gs
    WHERE gs.tenant_id = i.tenant_id AND gs.user_id = i.artist_user_id
    ORDER BY gs.starts_on DESC, gs.id LIMIT 1
) g ON true
WHERE (sqlc.narg(status)::text IS NULL OR i.status = sqlc.narg(status)::text)
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL
       OR (i.created_at, i.id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY i.created_at DESC, i.id DESC
LIMIT @row_limit;

-- name: CountIntakesByStatus :many
-- A status with no lead has no row.
SELECT status, count(*) AS count FROM intakes GROUP BY status;

-- name: GetIntake :one
-- One lead, with its client's name and contacts and its style's name, all NULL when it
-- has none.
SELECT sqlc.embed(i),
       c.name AS client_name, c.email AS client_email, c.phone_e164 AS client_phone_e164,
       c.instagram_handle AS client_instagram_handle,
       s.name AS style_name, coalesce(g.guest_name, '')::text AS artist_name
FROM intakes i
LEFT JOIN clients c ON c.tenant_id = i.tenant_id AND c.id = i.client_id
LEFT JOIN styles s ON s.tenant_id = i.tenant_id AND s.id = i.style_id
LEFT JOIN LATERAL (
    SELECT gs.guest_name FROM guest_spots gs
    WHERE gs.tenant_id = i.tenant_id AND gs.user_id = i.artist_user_id
    ORDER BY gs.starts_on DESC, gs.id LIMIT 1
) g ON true
WHERE i.id = @id;

-- name: ListIntakeThumbnails :many
-- The one image each of the leads is shown with in the inbox: its croqui, else its first
-- reference, of those that are ready ('croqui' sorts before 'reference'). A lead with none
-- has no row.
SELECT DISTINCT ON (a.intake_id)
       a.intake_id, a.media_id, m.width, m.height, m.widths, m.variant_widths, m.variant_heights, m.variant_format
FROM intake_assets a
JOIN media m ON m.tenant_id = a.tenant_id AND m.id = a.media_id
WHERE a.intake_id = ANY(@intake_ids::uuid[]) AND m.state = 'ready'
ORDER BY a.intake_id, a.kind, a.position, a.media_id;

-- name: LockIntake :one
-- One lead, locked until the transaction ends: who reads client_id here is the only one
-- who may set it.
SELECT * FROM intakes WHERE id = @id FOR UPDATE;

-- name: ListIntakeUploads :many
-- Every upload of the visitor who sent the lead: its images, and those its session
-- uploaded and swapped out, which the media sweep would take only days later. A lead with
-- no image does not know its session, so it has no row.
SELECT m.id FROM media m
WHERE m.intake_session_id IN (
    SELECT u.intake_session_id
    FROM intake_assets a
    JOIN media u ON u.tenant_id = a.tenant_id AND u.id = a.media_id
    WHERE a.intake_id = @intake_id)
ORDER BY m.id;

-- name: DeleteIntake :execrows
-- Erases a lead that has no client, with its intake_assets rows. Its media are not deleted
-- with it: list them first (ListIntakeUploads). Zero rows: it has a client, or is not visible.
DELETE FROM intakes WHERE id = @id AND client_id IS NULL;

-- name: ListIntakeAssets :many
-- A lead's images with what is needed to show them, the croqui first, then the references
-- in the visitor's order.
SELECT a.media_id, a.kind, a.position,
       m.state, m.width, m.height, m.widths, m.variant_widths, m.variant_heights, m.variant_format
FROM intake_assets a
JOIN media m ON m.tenant_id = a.tenant_id AND m.id = a.media_id
WHERE a.intake_id = @intake_id
ORDER BY a.kind, a.position, a.media_id;

-- name: GetIntakeAppointment :one
-- A lead's session: the one with the latest start among those not cancelled, declined or
-- expired, for a lead can be booked again for an earlier day; with none, the latest of those.
-- No row: it has none.
SELECT id, starts_at, status FROM appointments
WHERE intake_id = @intake_id::uuid
ORDER BY (status IN ('cancelled', 'declined', 'expired')), starts_at DESC, id DESC
LIMIT 1;

-- name: SetIntakeStatus :one
-- No row: the lead is not in from_status (or not visible). The allowed moves are the
-- service's. replied_at is when the studio first answered, by a reply or by booking straight
-- away: later moves leave it alone, and archiving is no answer.
UPDATE intakes
SET status = @to_status, status_changed_at = now(), updated_at = now(),
    replied_at = CASE WHEN @to_status IN ('replied', 'booked') THEN coalesce(replied_at, now()) ELSE replied_at END
WHERE id = @id AND status = @from_status
RETURNING *;

-- name: SetIntakeClient :execrows
-- Links a lead to a client, once. Zero rows: it has a client already (or is not visible).
UPDATE intakes
SET client_id = @client_id::uuid, updated_at = now()
WHERE id = @id AND client_id IS NULL;

-- name: DeleteIntakesOfTenant :execrows
-- For the seed, which resets the demo studio, on the owner pool, leads with a client
-- included. Their assets go with them, and the media sweep takes their images.
DELETE FROM intakes WHERE tenant_id = @tenant_id;

-- name: DeleteIntakeSessionsOfTenant :execrows
-- For the seed, as DeleteIntakesOfTenant.
DELETE FROM intake_sessions WHERE tenant_id = @tenant_id;
