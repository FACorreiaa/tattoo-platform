-- The agenda (Phase 2c, slice 1, Task 1): what a studio sells, when its artists work, and
-- their sessions. Six tenant tables in the shape of 00020_intake.sql (tenant in the primary
-- key and every uniqueness rule, composite foreign keys, ENABLE and FORCE row-level
-- security, the tenant policy and a RESTRICTIVE guest policy).
--
--   * services: what the studio sells. Archived, never deleted: sessions point at them.
--     Money is EUR cents. Guest stance: denied.
--   * agenda_artists: an artist's public name and whether they take bookings online
--     (planning ruling 5; users has only an email, which is never public). An artist without
--     a row can still have sessions and busy blocks, so those point at users. Guest stance:
--     denied.
--   * availability_rules: an artist's weekly hours, in minutes from local midnight in
--     tenants.time_zone, weekday 1 (Monday) to 7. They go with their agenda_artists row.
--     Guest stance: scoped, a guest sees their own (artist_user_id).
--   * busy_blocks: time an artist is not free, entered by hand or read from Google. Only a
--     google block has a connection_id; it gets its foreign key with the connections table.
--     Guest stance: scoped, as availability_rules.
--   * agenda_settings: one row per studio. A studio without a row has the column defaults.
--     Guest stance: denied.
--   * appointments: a session, from the request on (ruling 1): requested, then confirmed,
--     declined, expired or cancelled; confirmed, then completed, no_show or cancelled. The
--     name and price are copies, so a service can change without changing its sessions.
--     Whatever changes status, time, artist, service name or client raises revision in the
--     same UPDATE: stale mails and the calendar sync are found by it. Never deleted by the
--     app; erasing a client takes their sessions with it. The contact CHECKs are those of
--     intakes. Guest stance: scoped, as availability_rules.
--
-- appointments_no_overlap is what stops double bookings (ruling 2): no two requested or
-- confirmed sessions of one artist overlap. A range is closed at its start and open at its
-- end, so sessions may touch. It needs btree_gist, for = on uuid in a GiST index; the
-- extension is trusted, so app_owner, which owns the database, creates it with no superuser.
--
-- Erasing a client also deletes their leads. The foreign key to intakes is therefore SET
-- NULL, or the lead's deletion would be refused by the session that points at it; it names
-- intake_id alone, since tenant_id is in that key too and NOT NULL.
--
-- appointments_guest_guard draws what the guest policy cannot: a foreign key is an RI check,
-- which row-level security does not cover, so the policy alone would let a guest put any
-- client id in their session. A guest may only set a client they see, and may not hand a
-- session to another artist; anything else is SQLSTATE 42501. An unchanged client_id is not
-- checked: staff may have matched the session with a client the guest does not see, and the
-- guest must still be able to move it. As the guards of 00007: a SECURITY INVOKER plpgsql
-- function owned by app_owner, names schema-qualified, reading clients under the caller's
-- own policies. It is a BEFORE trigger, so it answers before the foreign key does, and a
-- hidden client and one that does not exist get the same refusal.
--
-- Additive for the image that is still running: six new tables and an extension.
--
-- Down leaves btree_gist installed. Up may have found it there already, nothing depends on
-- it once these tables are gone, and Up runs again with it in place.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE services (
    tenant_id        uuid NOT NULL REFERENCES tenants (id),
    id               uuid NOT NULL DEFAULT gen_random_uuid(),
    name             text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    description      text NOT NULL DEFAULT '' CHECK (char_length(description) <= 500),
    price_cents      int NOT NULL CHECK (price_cents BETWEEN 0 AND 1000000),
    -- The price is a starting price.
    price_from       bool NOT NULL DEFAULT false,
    duration_minutes smallint NOT NULL CHECK (duration_minutes BETWEEN 15 AND 720 AND duration_minutes % 15 = 0),
    deposit_cents    int NOT NULL DEFAULT 0,
    bookable_online  bool NOT NULL DEFAULT false,
    position         smallint NOT NULL,
    archived_at      timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    CONSTRAINT services_deposit CHECK (deposit_cents BETWEEN 0 AND price_cents)
);

ALTER TABLE services ENABLE ROW LEVEL SECURITY;
ALTER TABLE services FORCE ROW LEVEL SECURITY;

CREATE POLICY services_tenant ON services
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY services_guest ON services
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

-- The default privileges of 00001 grant all four; take DELETE back.
GRANT SELECT, INSERT, UPDATE ON services TO app_runtime;
REVOKE DELETE ON services FROM app_runtime;

CREATE TABLE agenda_artists (
    tenant_id       uuid NOT NULL REFERENCES tenants (id),
    user_id         uuid NOT NULL REFERENCES users (id),
    display_name    text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 60),
    bookable_online bool NOT NULL DEFAULT false,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id)
);

ALTER TABLE agenda_artists ENABLE ROW LEVEL SECURITY;
ALTER TABLE agenda_artists FORCE ROW LEVEL SECURITY;

CREATE POLICY agenda_artists_tenant ON agenda_artists
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY agenda_artists_guest ON agenda_artists
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON agenda_artists TO app_runtime;

CREATE TABLE availability_rules (
    tenant_id      uuid NOT NULL REFERENCES tenants (id),
    id             uuid NOT NULL DEFAULT gen_random_uuid(),
    artist_user_id uuid NOT NULL,
    weekday        smallint NOT NULL CHECK (weekday BETWEEN 1 AND 7),
    starts_min     smallint NOT NULL CHECK (starts_min BETWEEN 0 AND 1439),
    ends_min       smallint NOT NULL CHECK (ends_min BETWEEN 1 AND 1440),
    PRIMARY KEY (tenant_id, id),
    CONSTRAINT availability_rules_ends_after_start CHECK (ends_min > starts_min),
    FOREIGN KEY (tenant_id, artist_user_id) REFERENCES agenda_artists (tenant_id, user_id) ON DELETE CASCADE
);

ALTER TABLE availability_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE availability_rules FORCE ROW LEVEL SECURITY;

CREATE POLICY availability_rules_tenant ON availability_rules
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY availability_rules_guest ON availability_rules
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() = 'guest' AND artist_user_id = app_current_user_id()))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND artist_user_id = app_current_user_id()));

GRANT SELECT, INSERT, UPDATE, DELETE ON availability_rules TO app_runtime;

CREATE TABLE busy_blocks (
    tenant_id      uuid NOT NULL REFERENCES tenants (id),
    id             uuid NOT NULL DEFAULT gen_random_uuid(),
    artist_user_id uuid NOT NULL REFERENCES users (id),
    starts_at      timestamptz NOT NULL,
    ends_at        timestamptz NOT NULL,
    source         text NOT NULL CHECK (source IN ('manual', 'google')),
    connection_id  uuid,
    note           text CHECK (char_length(note) <= 500),
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    CONSTRAINT busy_blocks_ends_after_start CHECK (ends_at > starts_at),
    CONSTRAINT busy_blocks_connection CHECK ((source = 'google') = (connection_id IS NOT NULL))
);

ALTER TABLE busy_blocks ENABLE ROW LEVEL SECURITY;
ALTER TABLE busy_blocks FORCE ROW LEVEL SECURITY;

CREATE POLICY busy_blocks_tenant ON busy_blocks
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY busy_blocks_guest ON busy_blocks
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() = 'guest' AND artist_user_id = app_current_user_id()))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND artist_user_id = app_current_user_id()));

GRANT SELECT, INSERT, UPDATE, DELETE ON busy_blocks TO app_runtime;

CREATE TABLE agenda_settings (
    tenant_id               uuid PRIMARY KEY REFERENCES tenants (id),
    booking_enabled         bool NOT NULL DEFAULT false,
    min_notice_hours        smallint NOT NULL DEFAULT 24 CHECK (min_notice_hours BETWEEN 0 AND 336),
    horizon_days            smallint NOT NULL DEFAULT 60 CHECK (horizon_days BETWEEN 7 AND 90),
    health_form_enabled     bool NOT NULL DEFAULT false,
    health_retention_months smallint NOT NULL DEFAULT 24 CHECK (health_retention_months BETWEEN 1 AND 120),
    updated_at              timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE agenda_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE agenda_settings FORCE ROW LEVEL SECURITY;

CREATE POLICY agenda_settings_tenant ON agenda_settings
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY agenda_settings_guest ON agenda_settings
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON agenda_settings TO app_runtime;

CREATE TABLE appointments (
    tenant_id        uuid NOT NULL REFERENCES tenants (id),
    id               uuid NOT NULL DEFAULT gen_random_uuid(),
    artist_user_id   uuid NOT NULL REFERENCES users (id),
    client_id        uuid,
    service_id       uuid,
    service_name     text NOT NULL CHECK (char_length(service_name) BETWEEN 1 AND 80),
    -- NULL: not agreed yet.
    price_cents      int CHECK (price_cents BETWEEN 0 AND 1000000),
    price_from       bool NOT NULL DEFAULT false,
    deposit_cents    int NOT NULL DEFAULT 0 CHECK (deposit_cents BETWEEN 0 AND 1000000),
    deposit_paid_at  timestamptz,
    starts_at        timestamptz NOT NULL,
    ends_at          timestamptz NOT NULL,
    status           text NOT NULL CHECK (status IN ('requested', 'confirmed', 'declined', 'expired', 'cancelled', 'completed', 'no_show')),
    expires_at       timestamptz,
    confirmed_at     timestamptz,
    -- When the session was given its current time: at creation, then at each move.
    time_set_at      timestamptz NOT NULL DEFAULT now(),
    revision         int NOT NULL DEFAULT 1,
    intake_id        uuid,
    name             text CHECK (char_length(name) BETWEEN 1 AND 80),
    phone_e164       text CONSTRAINT appointments_phone_e164 CHECK (phone_e164 ~ '^\+[1-9][0-9]{6,14}$'),
    instagram_handle text CONSTRAINT appointments_instagram_handle CHECK (instagram_handle ~ '^[a-z0-9._]{1,30}$'),
    email            text CONSTRAINT appointments_email_normalized CHECK (email = lower(btrim(email))),
    locale           text CHECK (locale IN ('pt-PT', 'en', 'es')),
    client_note      text CHECK (char_length(client_note) <= 500),
    internal_note    text CHECK (char_length(internal_note) <= 500),
    cancelled_by     text CHECK (cancelled_by IN ('studio', 'client')),
    -- The client_events a completed session recorded, voided when it becomes a no_show.
    ledger_event_ids uuid[] NOT NULL DEFAULT '{}',
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    CONSTRAINT appointments_no_overlap EXCLUDE USING gist (
        tenant_id WITH =, artist_user_id WITH =, tstzrange(starts_at, ends_at) WITH &&)
        WHERE (status IN ('requested', 'confirmed')),
    -- An empty range would never overlap.
    CONSTRAINT appointments_ends_after_start CHECK (ends_at > starts_at),
    -- No price passes: a deposit can be agreed before the price is.
    CONSTRAINT appointments_deposit CHECK (deposit_cents <= price_cents),
    CONSTRAINT appointments_confirmed_client CHECK (
        status NOT IN ('confirmed', 'completed', 'no_show') OR client_id IS NOT NULL),
    CONSTRAINT appointments_expiry CHECK ((status = 'requested') = (expires_at IS NOT NULL)),
    CONSTRAINT appointments_contactable CHECK (
        client_id IS NOT NULL
        OR (name IS NOT NULL
            AND (phone_e164 IS NOT NULL OR email IS NOT NULL OR instagram_handle IS NOT NULL))),
    FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, service_id) REFERENCES services (tenant_id, id),
    FOREIGN KEY (tenant_id, intake_id) REFERENCES intakes (tenant_id, id) ON DELETE SET NULL (intake_id)
);

-- The agenda of a range of days.
CREATE INDEX appointments_time ON appointments (tenant_id, starts_at);
-- A client's sessions, which erasing the client deletes, and a lead's, which it lets go of.
CREATE INDEX appointments_client ON appointments (tenant_id, client_id) WHERE client_id IS NOT NULL;
CREATE INDEX appointments_intake ON appointments (tenant_id, intake_id) WHERE intake_id IS NOT NULL;

ALTER TABLE appointments ENABLE ROW LEVEL SECURITY;
ALTER TABLE appointments FORCE ROW LEVEL SECURITY;

CREATE POLICY appointments_tenant ON appointments
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY appointments_guest ON appointments
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() = 'guest' AND artist_user_id = app_current_user_id()))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND artist_user_id = app_current_user_id()));

GRANT SELECT, INSERT, UPDATE ON appointments TO app_runtime;
REVOKE DELETE ON appointments FROM app_runtime;

-- +goose StatementBegin
CREATE FUNCTION appointments_guest_guard() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF public.app_is_staff() THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.artist_user_id IS DISTINCT FROM OLD.artist_user_id THEN
        RAISE EXCEPTION 'a guest may not give a session to another artist'
            USING ERRCODE = '42501';
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.client_id IS NOT DISTINCT FROM OLD.client_id THEN
        RETURN NEW;
    END IF;
    -- Read under the caller's policies: the guest sees only the clients assigned to them.
    IF NEW.client_id IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM public.clients c
        WHERE c.tenant_id = NEW.tenant_id AND c.id = NEW.client_id
    ) THEN
        RAISE EXCEPTION 'a guest may only book a client they can see'
            USING ERRCODE = '42501';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

ALTER FUNCTION appointments_guest_guard() OWNER TO app_owner;

CREATE TRIGGER appointments_guest_guard
    BEFORE INSERT OR UPDATE ON appointments
    FOR EACH ROW EXECUTE FUNCTION appointments_guest_guard();

-- +goose Down
DROP TABLE appointments;
DROP FUNCTION appointments_guest_guard();
DROP TABLE agenda_settings;
DROP TABLE busy_blocks;
DROP TABLE availability_rules;
DROP TABLE agenda_artists;
DROP TABLE services;
