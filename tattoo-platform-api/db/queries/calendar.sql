-- An artist's connected calendar. Both tables are denied to guests. Run with rls.WithTenant.

-- name: StartCalendarConnection :exec
-- The state of a sign-in that starts now. It replaces the one before it, and leaves a
-- connection that is already there as it was.
INSERT INTO calendar_connections (tenant_id, user_id, state_hash, state_expires_at)
VALUES (@tenant_id, @user_id, @state_hash, @state_expires_at)
ON CONFLICT (tenant_id, user_id) DO UPDATE
SET state_hash = EXCLUDED.state_hash, state_expires_at = EXCLUDED.state_expires_at, updated_at = now();

-- name: ClaimCalendarState :one
-- Uses up a state: of two callers with the same one, only the first gets a row. The caller
-- checks when it expired.
UPDATE calendar_connections SET state_hash = NULL, updated_at = now()
WHERE user_id = @user_id AND state_hash = @state_hash::bytea
RETURNING id, state_expires_at;

-- name: GetCalendarConnection :one
SELECT * FROM calendar_connections WHERE id = @id;

-- name: GetCalendarConnectionForUpdate :one
SELECT * FROM calendar_connections WHERE id = @id FOR UPDATE;

-- name: GetUserCalendarConnection :one
SELECT * FROM calendar_connections WHERE user_id = @user_id;

-- name: ActivateCalendarConnection :exec
-- A sign-in that succeeded. The state columns stay: another sign-in may have started since.
UPDATE calendar_connections
SET status = 'active', token_sealed = @token_sealed::bytea, scopes = @scopes, account_label = @account_label,
    app_calendar_id = @app_calendar_id, app_calendar_created_at = @app_calendar_created_at, app_calendar_asked_at = @app_calendar_asked_at,
    busy_calendar_ids = @busy_calendar_ids, unreadable_calendar_ids = @unreadable_calendar_ids, last_read_at = @last_read_at, updated_at = now()
WHERE id = @id;

-- name: SaveCalendarToken :one
-- A refreshed token. No row: the one it was made from is no longer the one stored.
UPDATE calendar_connections SET token_sealed = @fresh::bytea, scopes = @scopes, updated_at = now()
WHERE id = @id AND status = 'active' AND token_sealed = @used::bytea
RETURNING *;

-- name: BreakCalendarConnection :execrows
-- The person has to connect again, unless the token that failed is no longer the one stored.
UPDATE calendar_connections SET status = 'needs_reauth', updated_at = now()
WHERE id = @id AND status = 'active' AND token_sealed = @used::bytea;

-- name: SetBusyCalendars :one
UPDATE calendar_connections
SET busy_calendar_ids = @busy_calendar_ids, unreadable_calendar_ids = @unreadable_calendar_ids, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: DeleteUserCalendarConnection :one
-- The blocks read through it and its calendar_events go with it. It returns the row, because the
-- access is ended after, with the token that was stored last.
DELETE FROM calendar_connections WHERE user_id = @user_id
RETURNING *;

-- name: AskAppCalendar :one
-- Before the app asks for its calendar: from now on, nobody knows whether there is one. The
-- time names this one try, as it is stored.
UPDATE calendar_connections SET app_calendar_asked_at = @asked_at::timestamptz, updated_at = now()
WHERE id = @id
RETURNING app_calendar_asked_at::timestamptz;

-- name: ForgetAskedCalendar :exec
-- The try made no calendar.
UPDATE calendar_connections SET app_calendar_asked_at = NULL, updated_at = now()
WHERE id = @id AND app_calendar_asked_at = @asked_at::timestamptz;

-- name: SaveAppCalendar :exec
-- The calendar a try made, unless the try no longer counts: someone has connected since who is not
-- known to be the same account.
UPDATE calendar_connections
SET app_calendar_id = @app_calendar_id::text, app_calendar_created_at = @created_at::timestamptz,
    app_calendar_asked_at = NULL, updated_at = now()
WHERE id = @id AND app_calendar_id IS NULL AND app_calendar_asked_at = @asked_at::timestamptz;

-- name: ClearAppCalendar :execrows
-- The app's calendar is gone, unless it has another by now. When it was made stays.
UPDATE calendar_connections SET app_calendar_id = NULL, updated_at = now()
WHERE id = @id AND app_calendar_id = @used::text;

-- name: SetCalendarAccount :exec
-- The account of a connection whose sign-in could not tell, and what counts in it.
UPDATE calendar_connections
SET account_label = @account_label::text, busy_calendar_ids = @busy_calendar_ids,
    unreadable_calendar_ids = @unreadable_calendar_ids, updated_at = now()
WHERE id = @id;

-- name: SetCalendarRead :exec
-- When the busy times were last read, and which calendars could not be.
UPDATE calendar_connections
SET last_read_at = @last_read_at, unreadable_calendar_ids = @unreadable_calendar_ids, updated_at = now()
WHERE id = @id;

-- name: ListActiveCalendarConnections :many
SELECT * FROM calendar_connections WHERE status = 'active' ORDER BY id;

-- name: ListReadCalendarConnections :many
-- The connections, whatever their status, that still hold something of a reading. Locked before
-- their blocks are touched, as a reading does.
SELECT c.id FROM calendar_connections c
WHERE c.last_read_at IS NOT NULL OR c.unreadable_calendar_ids <> '{}' OR EXISTS (
    SELECT 1 FROM busy_blocks b WHERE b.tenant_id = c.tenant_id AND b.connection_id = c.id)
ORDER BY c.id
FOR UPDATE OF c;

-- name: ListCalendarsOfAppointment :many
-- The active connections a session concerns: its artist's, and any its event may be in. Its
-- artist's comes last.
SELECT c.id FROM calendar_connections c
JOIN appointments a ON a.tenant_id = c.tenant_id AND a.id = @appointment_id
WHERE c.status = 'active' AND (c.user_id = a.artist_user_id OR EXISTS (
    SELECT 1 FROM calendar_events e
    WHERE e.tenant_id = c.tenant_id AND e.connection_id = c.id AND e.appointment_id = a.id))
ORDER BY c.user_id = a.artist_user_id, c.id;

-- name: ListAppointmentsToSync :many
-- What a connection's calendar may have to hold: the confirmed sessions of its artist that are
-- not over at now, and those that have an event in it.
SELECT a.id FROM appointments a
WHERE (a.artist_user_id = @artist_user_id AND a.status = 'confirmed' AND a.ends_at > sqlc.arg(now)::timestamptz)
   OR EXISTS (SELECT 1 FROM calendar_events e
              WHERE e.tenant_id = a.tenant_id AND e.appointment_id = a.id AND e.connection_id = @connection_id)
ORDER BY a.starts_at, a.id;

-- name: GetCalendarEvent :one
SELECT * FROM calendar_events WHERE appointment_id = @appointment_id AND connection_id = @connection_id;

-- name: ClaimCalendarEvent :exec
-- Before an event is written or deleted: from now on, what is in the calendar is not known.
INSERT INTO calendar_events (tenant_id, appointment_id, connection_id, synced_revision)
VALUES (@tenant_id, @appointment_id, @connection_id, 0)
ON CONFLICT (tenant_id, appointment_id, connection_id) DO UPDATE SET synced_revision = 0;

-- name: SettleCalendarEvent :execrows
-- The event was written with this revision. No row: another job wrote or deleted it meanwhile.
UPDATE calendar_events SET synced_revision = @revision
WHERE appointment_id = @appointment_id AND connection_id = @connection_id AND synced_revision = 0;

-- name: DeleteCalendarEvent :execrows
-- The event was deleted. No row: as SettleCalendarEvent.
DELETE FROM calendar_events
WHERE appointment_id = @appointment_id AND connection_id = @connection_id AND synced_revision = 0;

-- name: ForgetCalendarEvents :exec
-- Every event of a connection is to be written again.
UPDATE calendar_events SET synced_revision = 0 WHERE connection_id = @connection_id;

-- name: ListCalendarBlocks :many
-- The blocks read through a connection.
SELECT starts_at, ends_at FROM busy_blocks WHERE connection_id = @connection_id::uuid ORDER BY starts_at, ends_at;

-- name: DeleteCalendarBlocks :exec
DELETE FROM busy_blocks WHERE connection_id = @connection_id::uuid;

-- name: CreateCalendarBlocks :exec
-- One block for each pair of starts_at and ends_at.
INSERT INTO busy_blocks (tenant_id, artist_user_id, source, connection_id, starts_at, ends_at)
SELECT @tenant_id::uuid, @artist_user_id::uuid, 'google', @connection_id::uuid,
       unnest(@starts_at::timestamptz[]), unnest(@ends_at::timestamptz[]);

-- name: ListCalendarEventsOf :many
-- Where the events of some sessions are, or may be, with what it takes to reach each. One whose
-- connection has no calendar any more is in none.
SELECT e.appointment_id, e.connection_id, c.status, c.scopes
FROM calendar_events e
JOIN calendar_connections c ON c.tenant_id = e.tenant_id AND c.id = e.connection_id
WHERE e.appointment_id = ANY(@appointment_ids::uuid[]) AND c.app_calendar_id IS NOT NULL
ORDER BY e.appointment_id, e.connection_id;
