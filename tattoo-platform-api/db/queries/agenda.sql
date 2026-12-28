-- Queries for the agenda (00022_agenda.sql). Tenant tables: call these inside
-- rls.WithTenant. Guests see only their own availability_rules, busy_blocks and
-- appointments, and none of the other three.
--
-- A query that changes a session's status, time, artist, service name or client raises its
-- revision in the same UPDATE (planning ruling 1).
--
-- The four queries that return a session as the console shows it (GetAppointmentView,
-- ListAppointmentViews, ListAppointmentsWithoutOutcome, ListOpenRequests) select the same
-- columns, the conflict expression included: sqlc shares no fragments. Change them
-- together. The Go conversion between their rows stops compiling when a column differs, but
-- nothing notices a different conflict expression.

-- name: ListServices :many
-- Every service, the archived ones last.
SELECT * FROM services ORDER BY archived_at IS NOT NULL, position, lower(name), id;

-- name: GetService :one
SELECT * FROM services WHERE id = @id;

-- name: CreateService :one
INSERT INTO services (
    tenant_id, name, description, price_cents, price_from, duration_minutes, deposit_cents,
    bookable_online, position
)
VALUES (
    @tenant_id, @name, @description, @price_cents, @price_from, @duration_minutes, @deposit_cents,
    @bookable_online, @position
)
RETURNING *;

-- name: UpdateService :one
-- Sessions already booked keep the name and price they were booked with. No row: no such
-- service (or not visible), or it is archived.
UPDATE services
SET name = @name, description = @description, price_cents = @price_cents, price_from = @price_from,
    duration_minutes = @duration_minutes, deposit_cents = @deposit_cents,
    bookable_online = @bookable_online, position = @position, updated_at = now()
WHERE id = @id AND archived_at IS NULL
RETURNING *;

-- name: ArchiveService :one
-- Archiving twice keeps the first time.
UPDATE services
SET archived_at = coalesce(archived_at, now()), updated_at = now()
WHERE id = @id
RETURNING *;

-- name: ListAgendaArtists :many
SELECT * FROM agenda_artists ORDER BY lower(display_name), user_id;

-- name: GetAgendaArtist :one
SELECT * FROM agenda_artists WHERE user_id = @user_id;

-- name: UpsertAgendaArtist :one
INSERT INTO agenda_artists (tenant_id, user_id, display_name, bookable_online)
VALUES (@tenant_id, @user_id, @display_name, @bookable_online)
ON CONFLICT (tenant_id, user_id) DO UPDATE
SET display_name = EXCLUDED.display_name,
    bookable_online = EXCLUDED.bookable_online,
    updated_at = now()
RETURNING *;

-- name: ListAvailabilityRules :many
-- Every artist's week, in order.
SELECT * FROM availability_rules ORDER BY artist_user_id, weekday, starts_min, id;

-- name: CreateAvailabilityRule :one
-- The artist needs an agenda_artists row first.
INSERT INTO availability_rules (tenant_id, artist_user_id, weekday, starts_min, ends_min)
VALUES (@tenant_id, @artist_user_id, @weekday, @starts_min, @ends_min)
RETURNING *;

-- name: DeleteAvailabilityRules :exec
-- An artist's whole week, before the new one is written in the same transaction.
DELETE FROM availability_rules WHERE artist_user_id = @artist_user_id;

-- name: ListBusyBlocks :many
-- The blocks that overlap the span from_at to to_at, of one artist or, with NULL, of all.
SELECT * FROM busy_blocks
WHERE starts_at < sqlc.arg(to_at)::timestamptz AND ends_at > sqlc.arg(from_at)::timestamptz
  AND (sqlc.narg(artist_user_id)::uuid IS NULL OR artist_user_id = sqlc.narg(artist_user_id)::uuid)
ORDER BY starts_at, id;

-- name: GetBusyBlock :one
SELECT * FROM busy_blocks WHERE id = @id;

-- name: CreateBusyBlock :one
-- connection_id is set exactly when source is google.
INSERT INTO busy_blocks (tenant_id, artist_user_id, starts_at, ends_at, source, connection_id, note)
VALUES (@tenant_id, @artist_user_id, @starts_at, @ends_at, @source, @connection_id, @note)
RETURNING *;

-- name: DeleteManualBusyBlock :execrows
-- Zero rows: no such block (or not visible), or it came from a calendar.
DELETE FROM busy_blocks WHERE id = @id AND source = 'manual';

-- name: GetAgendaSettings :one
-- No row (pgx.ErrNoRows): the studio never saved settings, so it has the defaults of the
-- columns: no online booking, 24 hours' notice, 60 days ahead, no health form, health
-- answers kept 24 months.
SELECT * FROM agenda_settings WHERE tenant_id = @tenant_id;

-- name: UpsertAgendaSettings :one
-- Saves the booking settings; the first save inserts the row. The health form's two are
-- left as they are.
INSERT INTO agenda_settings (tenant_id, booking_enabled, min_notice_hours, horizon_days)
VALUES (@tenant_id, @booking_enabled, @min_notice_hours, @horizon_days)
ON CONFLICT (tenant_id) DO UPDATE
SET booking_enabled = EXCLUDED.booking_enabled,
    min_notice_hours = EXCLUDED.min_notice_hours,
    horizon_days = EXCLUDED.horizon_days,
    updated_at = now()
RETURNING *;

-- name: LockArtistAgenda :exec
-- Serialises the writes that set a slot of one artist until the transaction ends: two
-- concurrent ones under appointments_no_overlap can deadlock instead of failing cleanly.
-- Take two artists in id order.
SELECT pg_advisory_xact_lock(hashtextextended('agenda.artist:' || CAST(@tenant_id::uuid AS text) || ':' || CAST(@artist_user_id::uuid AS text), 0));

-- name: CreateAppointment :one
-- A request has an expires_at and any other status none; a confirmed session has a client.
-- requested_at is set exactly for what a visitor asks for.
INSERT INTO appointments (
    tenant_id, artist_user_id, client_id, service_id, service_name, price_cents, price_from,
    deposit_cents, starts_at, ends_at, status, expires_at, confirmed_at, time_set_at, intake_id,
    name, phone_e164, instagram_handle, email, locale, client_note, internal_note, requested_at
)
VALUES (
    @tenant_id, @artist_user_id, @client_id, @service_id, @service_name, @price_cents, @price_from,
    @deposit_cents, @starts_at, @ends_at, @status, @expires_at, @confirmed_at, @time_set_at, @intake_id,
    @name, @phone_e164, @instagram_handle, @email, @locale, @client_note, @internal_note, @requested_at
)
RETURNING *;

-- name: GetAppointment :one
SELECT * FROM appointments WHERE id = @id;

-- name: GetAppointmentView :one
-- One session as the console shows it: with its client's name, phone, email and language, all
-- NULL when it has none, and whether it is still open over a busy block of its artist.
SELECT sqlc.embed(a), c.name AS client_name, c.phone_e164 AS client_phone_e164, c.email AS client_email, c.locale AS client_locale,
       (a.status IN ('requested', 'confirmed') AND EXISTS (
           SELECT 1 FROM busy_blocks b
           WHERE b.tenant_id = a.tenant_id AND b.artist_user_id = a.artist_user_id
             AND b.starts_at < a.ends_at AND b.ends_at > a.starts_at))::bool AS conflict
FROM appointments a
LEFT JOIN clients c ON c.tenant_id = a.tenant_id AND c.id = a.client_id
WHERE a.id = @id;

-- name: ListAppointmentViews :many
-- As GetAppointmentView, the sessions that overlap the span from_at to to_at and were not
-- called off, of one artist or, with NULL, of all.
SELECT sqlc.embed(a), c.name AS client_name, c.phone_e164 AS client_phone_e164, c.email AS client_email, c.locale AS client_locale,
       (a.status IN ('requested', 'confirmed') AND EXISTS (
           SELECT 1 FROM busy_blocks b
           WHERE b.tenant_id = a.tenant_id AND b.artist_user_id = a.artist_user_id
             AND b.starts_at < a.ends_at AND b.ends_at > a.starts_at))::bool AS conflict
FROM appointments a
LEFT JOIN clients c ON c.tenant_id = a.tenant_id AND c.id = a.client_id
WHERE a.starts_at < sqlc.arg(to_at)::timestamptz AND a.ends_at > sqlc.arg(from_at)::timestamptz
  AND a.status IN ('requested', 'confirmed', 'completed', 'no_show')
  AND (sqlc.narg(artist_user_id)::uuid IS NULL OR a.artist_user_id = sqlc.narg(artist_user_id)::uuid)
ORDER BY a.starts_at, a.id;

-- name: ListOccupiedTimes :many
-- When the artists other than artist_user_id have a session between from_at and to_at: confirmed,
-- completed, or a request still open at now. For a guest artist, whose own scope sees none of these
-- rows, so it runs as system: it selects the artist's public name and the times, and nothing else.
SELECT g.display_name AS artist_name, a.starts_at, a.ends_at
FROM appointments a
LEFT JOIN agenda_artists g ON g.tenant_id = a.tenant_id AND g.user_id = a.artist_user_id
WHERE a.artist_user_id <> @artist_user_id
  AND a.starts_at < sqlc.arg(to_at)::timestamptz AND a.ends_at > sqlc.arg(from_at)::timestamptz
  AND (a.status IN ('confirmed', 'completed') OR (a.status = 'requested' AND a.expires_at > sqlc.arg(now)::timestamptz))
ORDER BY a.starts_at, a.id;

-- name: ListGuestSessionFacts :many
-- What a guest artist is told of their own sessions beyond what their scope sees, so it runs as
-- system: the client's name and whether they have an email (NULL and false when there is no client), and
-- whether the lead is for this guest.
SELECT a.id, c.name AS client_name, (c.email IS NOT NULL)::bool AS client_has_email,
       coalesce(i.artist_user_id = a.artist_user_id, false)::bool AS own_lead
FROM appointments a
LEFT JOIN clients c ON c.tenant_id = a.tenant_id AND c.id = a.client_id
LEFT JOIN intakes i ON i.tenant_id = a.tenant_id AND i.id = a.intake_id
WHERE a.id = ANY(@ids::uuid[]) AND a.artist_user_id = @artist_user_id;

-- name: ListAppointmentsWithoutOutcome :many
-- As GetAppointmentView, the confirmed sessions that are over at now, the 50 oldest, of one
-- artist or, with NULL, of all.
SELECT sqlc.embed(a), c.name AS client_name, c.phone_e164 AS client_phone_e164, c.email AS client_email, c.locale AS client_locale,
       (a.status IN ('requested', 'confirmed') AND EXISTS (
           SELECT 1 FROM busy_blocks b
           WHERE b.tenant_id = a.tenant_id AND b.artist_user_id = a.artist_user_id
             AND b.starts_at < a.ends_at AND b.ends_at > a.starts_at))::bool AS conflict
FROM appointments a
LEFT JOIN clients c ON c.tenant_id = a.tenant_id AND c.id = a.client_id
WHERE a.status = 'confirmed' AND a.ends_at <= sqlc.arg(now)::timestamptz
  AND (sqlc.narg(artist_user_id)::uuid IS NULL OR a.artist_user_id = sqlc.narg(artist_user_id)::uuid)
ORDER BY a.starts_at, a.id
LIMIT 50;

-- name: ListOpenRequests :many
-- As GetAppointmentView, the requests still open at now, the first to expire first, of one
-- artist or, with NULL, of all.
SELECT sqlc.embed(a), c.name AS client_name, c.phone_e164 AS client_phone_e164, c.email AS client_email, c.locale AS client_locale,
       (a.status IN ('requested', 'confirmed') AND EXISTS (
           SELECT 1 FROM busy_blocks b
           WHERE b.tenant_id = a.tenant_id AND b.artist_user_id = a.artist_user_id
             AND b.starts_at < a.ends_at AND b.ends_at > a.starts_at))::bool AS conflict
FROM appointments a
LEFT JOIN clients c ON c.tenant_id = a.tenant_id AND c.id = a.client_id
WHERE a.status = 'requested' AND a.expires_at > sqlc.arg(now)::timestamptz
  AND (sqlc.narg(artist_user_id)::uuid IS NULL OR a.artist_user_id = sqlc.narg(artist_user_id)::uuid)
ORDER BY a.expires_at, a.id;

-- name: LockAppointment :one
-- One session, locked until the transaction ends, so that a transition reads the status it
-- starts from.
SELECT * FROM appointments WHERE id = @id FOR UPDATE;

-- name: UpdateAppointmentDetails :one
-- The studio's note and the money. None of it is something a mail or a calendar shows, so
-- revision stays.
UPDATE appointments
SET internal_note = @internal_note, price_cents = @price_cents, price_from = @price_from,
    deposit_cents = @deposit_cents, deposit_paid_at = @deposit_paid_at, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: MoveAppointment :one
-- A new time, and maybe another artist, on the same row. No row: it is over (or not
-- visible). Take LockArtistAgenda first, for both artists. expires_at is the new one of a
-- request and NULL for a confirmed session.
UPDATE appointments
SET artist_user_id = @artist_user_id, starts_at = @starts_at, ends_at = @ends_at,
    expires_at = @expires_at, time_set_at = @time_set_at, revision = revision + 1, updated_at = now()
WHERE id = @id AND status IN ('requested', 'confirmed')
RETURNING *;

-- name: CancelAppointment :one
-- cancelled_by is studio or client. No row: it is not open (or not visible).
UPDATE appointments
SET status = 'cancelled', cancelled_by = @cancelled_by::text, expires_at = NULL,
    revision = revision + 1, updated_at = now()
WHERE id = @id AND status IN ('requested', 'confirmed')
RETURNING *;

-- name: ConfirmAppointment :one
-- A request becomes a session of client_id. No row: it is no request still open at now (or not
-- visible).
UPDATE appointments
SET status = 'confirmed', client_id = @client_id::uuid, confirmed_at = sqlc.arg(now)::timestamptz,
    expires_at = NULL, revision = revision + 1, updated_at = now()
WHERE id = @id AND status = 'requested' AND expires_at > sqlc.arg(now)::timestamptz
RETURNING *;

-- name: DeclineAppointment :one
-- decline_message is the studio's own words to the client, or NULL. No row: as
-- ConfirmAppointment.
UPDATE appointments
SET status = 'declined', decline_message = @decline_message, expires_at = NULL,
    revision = revision + 1, updated_at = now()
WHERE id = @id AND status = 'requested' AND expires_at > sqlc.arg(now)::timestamptz
RETURNING *;

-- name: SetAppointmentOutcome :one
-- Closes a confirmed session as completed or no_show, or corrects one into the other, with
-- the ledger events the new status recorded; nil is none. No row: the session is not in
-- one of those three statuses, or has this one already (or is not visible).
UPDATE appointments
SET status = @to_status::text, ledger_event_ids = coalesce(@ledger_event_ids::uuid[], '{}'::uuid[]),
    revision = revision + 1, updated_at = now()
WHERE id = @id AND status IN ('confirmed', 'completed', 'no_show')
  AND @to_status::text IN ('completed', 'no_show') AND status <> @to_status::text
RETURNING *;

-- name: FutureAppointmentsExist :one
-- Whether the studio has a confirmed session that is not over at now, one running right now
-- included, or a request still open then: its time zone cannot change while it does. A request
-- past its expiry is over, whether or not it is marked expired yet.
SELECT EXISTS (
    SELECT 1 FROM appointments
    WHERE status IN ('requested', 'confirmed') AND ends_at > sqlc.arg(now)::timestamptz
      AND (status = 'confirmed' OR expires_at > sqlc.arg(now)::timestamptz)
);
