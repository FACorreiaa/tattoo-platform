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
    app_calendar_id = @app_calendar_id, busy_calendar_ids = @busy_calendar_ids,
    unreadable_calendar_ids = @unreadable_calendar_ids, last_read_at = @last_read_at, updated_at = now()
WHERE id = @id;

-- name: SaveCalendarToken :execrows
-- A refreshed token, unless the one it was made from is no longer the one stored.
UPDATE calendar_connections SET token_sealed = @fresh::bytea, scopes = @scopes, updated_at = now()
WHERE id = @id AND status = 'active' AND token_sealed = @used::bytea;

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

-- name: SetCalendarEvent :exec
-- The revision a session was last written to a connection's calendar with.
INSERT INTO calendar_events (tenant_id, appointment_id, connection_id, synced_revision)
VALUES (@tenant_id, @appointment_id, @connection_id, @synced_revision)
ON CONFLICT (tenant_id, appointment_id, connection_id) DO UPDATE SET synced_revision = EXCLUDED.synced_revision;
