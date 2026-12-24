-- An artist's own calendar (Phase 2c, slice 3). Two tenant tables in the shape of
-- 00023_booking.sql (tenant in the primary key and every uniqueness rule, composite foreign
-- keys, ENABLE and FORCE row-level security, the tenant policy and a RESTRICTIVE guest policy).
--
--   * calendar_connections: an artist's account at Google, one per artist and studio (ruling
--     19). state_hash and state_expires_at are the sign-in that is under way (ruling 18): the
--     SHA-256 of the state Google hands back, which works once and for ten minutes. They sit
--     beside status, so that starting to connect again and giving up leaves a working
--     connection as it was. token_sealed is encrypted with a key that is not in the database,
--     and bound to this studio and row (internal/platform/secretbox). scopes are what the
--     person granted, who may leave any of them out. account_label is the account's address,
--     NULL while it is not known. app_calendar_id is the calendar the app made for the
--     sessions, and app_calendar_created_at when it last made one: it makes at most one a day
--     (ruling R66), so it stays when the calendar is gone. app_calendar_asked_at is when it asked
--     for one and has not heard whether it was made: it asks again an hour later at the
--     soonest (ruling R81). busy_calendar_ids are the calendars whose busy times count, and
--     unreadable_calendar_ids those of them that could not be read the last time. Guest
--     stance: denied.
--   * calendar_events: which sessions are in which connection's calendar, and the revision
--     each was written with; 0 while a write is under way, or to have it written again. A row
--     goes with its session and with its connection. Guest stance: denied.
--
-- busy_blocks.connection_id gets the foreign key it was waiting for: the blocks read through a
-- connection go with it.
--
-- Additive for the image that is still running: two new tables, and a foreign key and an index
-- on a column it only ever leaves NULL.

-- +goose Up
CREATE TABLE calendar_connections (
    tenant_id               uuid NOT NULL REFERENCES tenants (id),
    id                      uuid NOT NULL DEFAULT gen_random_uuid(),
    user_id                 uuid NOT NULL REFERENCES users (id),
    status                  text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'needs_reauth')),
    state_hash              bytea,
    state_expires_at        timestamptz,
    token_sealed            bytea,
    scopes                  text[] NOT NULL DEFAULT '{}',
    account_label           text,
    app_calendar_id         text,
    app_calendar_created_at timestamptz,
    app_calendar_asked_at   timestamptz,
    busy_calendar_ids       text[] NOT NULL DEFAULT '{}',
    unreadable_calendar_ids text[] NOT NULL DEFAULT '{}',
    last_read_at            timestamptz,
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, user_id),
    CONSTRAINT calendar_connections_active_token CHECK (status <> 'active' OR token_sealed IS NOT NULL),
    CONSTRAINT calendar_connections_state_expires CHECK (state_hash IS NULL OR state_expires_at IS NOT NULL)
);

ALTER TABLE calendar_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE calendar_connections FORCE ROW LEVEL SECURITY;

CREATE POLICY calendar_connections_tenant ON calendar_connections
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY calendar_connections_guest ON calendar_connections
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON calendar_connections TO app_runtime;

CREATE TABLE calendar_events (
    tenant_id       uuid NOT NULL REFERENCES tenants (id),
    appointment_id  uuid NOT NULL,
    connection_id   uuid NOT NULL,
    synced_revision int NOT NULL,
    PRIMARY KEY (tenant_id, appointment_id, connection_id),
    FOREIGN KEY (tenant_id, appointment_id) REFERENCES appointments (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, connection_id) REFERENCES calendar_connections (tenant_id, id) ON DELETE CASCADE
);

-- A connection's events, which deleting the connection deletes.
CREATE INDEX calendar_events_connection ON calendar_events (tenant_id, connection_id);

ALTER TABLE calendar_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE calendar_events FORCE ROW LEVEL SECURITY;

CREATE POLICY calendar_events_tenant ON calendar_events
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY calendar_events_guest ON calendar_events
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON calendar_events TO app_runtime;

ALTER TABLE busy_blocks
    ADD CONSTRAINT busy_blocks_connection_fkey FOREIGN KEY (tenant_id, connection_id)
        REFERENCES calendar_connections (tenant_id, id) ON DELETE CASCADE;

-- A connection's blocks, which deleting the connection deletes.
CREATE INDEX busy_blocks_calendar ON busy_blocks (tenant_id, connection_id);

-- +goose Down
-- The blocks read from Google go with their connections. app_owner sees no row of a FORCE table,
-- so without lifting it the DELETE would find none, and neither would the check of the foreign
-- key when this runs Up again: it would take their dead ids.
ALTER TABLE busy_blocks NO FORCE ROW LEVEL SECURITY;
DELETE FROM busy_blocks WHERE source = 'google';
ALTER TABLE busy_blocks FORCE ROW LEVEL SECURITY;
DROP INDEX busy_blocks_calendar;
ALTER TABLE busy_blocks DROP CONSTRAINT busy_blocks_connection_fkey;
DROP TABLE calendar_events;
DROP TABLE calendar_connections;
