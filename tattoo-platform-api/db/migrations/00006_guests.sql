-- Guest spots, client assignment and each studio's guest access window (AGENTS.md §5).
--
-- tenants gains the access window: a confirmed spot opens access guest_access_days_before
-- days before starts_on and closes it guest_access_days_after days after ends_on, both
-- counted at 00:00 in time_zone. time_zone has no CHECK: guests.Service.UpdateSettings
-- refuses a name Go or Postgres does not know.
--
-- Two new tenant tables, both scoped (a guest sees only their own rows):
--   * guest_spots: one guest artist's stay. Its guest policy also admits
--     guest_inactive, so a guest outside every window still sees their own spots and can
--     accept an invitation; that is the only table that does (planning ruling 3).
--   * client_artists: which users a client is assigned to. A client is created after
--     its assignment row (planning ruling 6), which the DEFERRABLE INITIALLY DEFERRED
--     foreign key allows: it is checked at COMMIT, when the client exists.
--
-- clients_guest goes from denied to scoped: a guest sees the clients assigned to them.
--
-- app_is_staff() is replaced so that its body calls public.app_current_role(). A SQL
-- function body is resolved with the caller's search_path when the planner inlines it
-- into a policy, so the qualified name cannot be shadowed by an object earlier on the
-- path. There is no SET search_path clause: that would stop the planner inlining the
-- function. Policies need no qualification, as they store the functions they call by
-- OID; pg_policies shows the names without a schema either way.

-- +goose Up
CREATE OR REPLACE FUNCTION app_is_staff() RETURNS boolean
    LANGUAGE sql STABLE SECURITY INVOKER
    AS $$ SELECT coalesce(public.app_current_role() IN ('owner', 'artist', 'assistant', 'system'), false) $$;

ALTER TABLE tenants
    ADD COLUMN guest_access_days_before int NOT NULL DEFAULT 14
        CHECK (guest_access_days_before BETWEEN 0 AND 60),
    ADD COLUMN guest_access_days_after int NOT NULL DEFAULT 7
        CHECK (guest_access_days_after BETWEEN 0 AND 60),
    ADD COLUMN time_zone text NOT NULL DEFAULT 'Europe/Lisbon';

CREATE TABLE guest_spots (
    tenant_id    uuid NOT NULL REFERENCES tenants (id),
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id),
    guest_name   text NOT NULL CHECK (length(guest_name) BETWEEN 1 AND 80),
    starts_on    date NOT NULL,
    ends_on      date NOT NULL,
    status       text NOT NULL DEFAULT 'invited' CHECK (status IN ('invited', 'confirmed', 'cancelled')),
    announce     boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    cancelled_at timestamptz,
    PRIMARY KEY (tenant_id, id),
    CHECK (ends_on >= starts_on)
);

-- A guest's own spots, read on every request a guest makes (GuestAccessActive).
CREATE INDEX guest_spots_user ON guest_spots (tenant_id, user_id);

ALTER TABLE guest_spots ENABLE ROW LEVEL SECURITY;
ALTER TABLE guest_spots FORCE ROW LEVEL SECURITY;

CREATE POLICY guest_spots_tenant ON guest_spots
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY guest_spots_guest ON guest_spots
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() IN ('guest', 'guest_inactive') AND user_id = app_current_user_id()))
    WITH CHECK (app_is_staff() OR (app_current_role() IN ('guest', 'guest_inactive') AND user_id = app_current_user_id()));

GRANT SELECT, INSERT, UPDATE, DELETE ON guest_spots TO app_runtime;

CREATE TABLE client_artists (
    tenant_id  uuid NOT NULL REFERENCES tenants (id),
    client_id  uuid NOT NULL,
    user_id    uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, client_id, user_id),
    FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id)
        ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED
);

-- The clients_guest policy looks rows up by (tenant_id, client_id, user_id), which the
-- primary key covers; this one serves "the clients assigned to a user".
CREATE INDEX client_artists_user ON client_artists (tenant_id, user_id);

ALTER TABLE client_artists ENABLE ROW LEVEL SECURITY;
ALTER TABLE client_artists FORCE ROW LEVEL SECURITY;

CREATE POLICY client_artists_tenant ON client_artists
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY client_artists_guest ON client_artists
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() = 'guest' AND user_id = app_current_user_id()))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND user_id = app_current_user_id()));

GRANT SELECT, INSERT, UPDATE, DELETE ON client_artists TO app_runtime;

-- The EXISTS reads client_artists through its own policies, so a guest's lookup can only
-- ever find their own assignments.
ALTER POLICY clients_guest ON clients
    USING (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM client_artists ca
        WHERE ca.tenant_id = clients.tenant_id AND ca.client_id = clients.id AND ca.user_id = app_current_user_id())))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM client_artists ca
        WHERE ca.tenant_id = clients.tenant_id AND ca.client_id = clients.id AND ca.user_id = app_current_user_id())));

-- +goose Down
ALTER POLICY clients_guest ON clients
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

DROP TABLE client_artists;
DROP TABLE guest_spots;

ALTER TABLE tenants
    DROP COLUMN time_zone,
    DROP COLUMN guest_access_days_after,
    DROP COLUMN guest_access_days_before;

CREATE OR REPLACE FUNCTION app_is_staff() RETURNS boolean
    LANGUAGE sql STABLE SECURITY INVOKER
    AS $$ SELECT coalesce(app_current_role() IN ('owner', 'artist', 'assistant', 'system'), false) $$;
