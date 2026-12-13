-- Guest artists, and a guest policy on every tenant table (AGENTS.md §5).
--
-- rls.WithTenant now sets app.user_id and app.role next to app.tenant_id, all
-- transaction-local. Three helper functions read them, so every policy compares the same
-- way:
--   * nullif(..., '') because a custom setting reads '' on a connection that has seen it
--     and NULL on one that never has; both mean unset.
--   * app_is_staff() is never NULL: coalesce turns an unset or unknown role into false.
--   * SECURITY INVOKER (the default, spelled out): they read the caller's settings and
--     nothing else. Phase 1 has no SECURITY DEFINER functions. A definer owned by
--     app_owner reads zero rows of a FORCE-RLS table, and a set_config inside one leaks
--     into the caller's transaction.
--
-- Each tenant table gets a second policy, <table>_guest. It is RESTRICTIVE, so Postgres
-- ANDs it with the permissive tenant policy: it only ever narrows what the tenant policy
-- allows. Its expression is either denied, app_is_staff(), or scoped, app_is_staff() OR
-- (app_current_role() = 'guest' AND <the row is assigned to app_current_user_id()>).
-- clients starts denied; Task 3 makes it scoped once client_artists exists.
--
-- Not backward compatible with the image already running, which sets no role: from
-- this migration on, a transaction with no app.role reads no tenant rows. Accepted
-- because nothing is deployed yet (Phase 1 planning, ruling 4). If a Phase 0 image is
-- ever live, this needs a two-step rollout.

-- +goose Up
CREATE FUNCTION app_current_role() RETURNS text
    LANGUAGE sql STABLE SECURITY INVOKER
    AS $$ SELECT nullif(current_setting('app.role', true), '') $$;

CREATE FUNCTION app_current_user_id() RETURNS uuid
    LANGUAGE sql STABLE SECURITY INVOKER
    AS $$ SELECT nullif(current_setting('app.user_id', true), '')::uuid $$;

CREATE FUNCTION app_is_staff() RETURNS boolean
    LANGUAGE sql STABLE SECURITY INVOKER
    AS $$ SELECT coalesce(app_current_role() IN ('owner', 'artist', 'assistant', 'system'), false) $$;

ALTER FUNCTION app_current_role() OWNER TO app_owner;
ALTER FUNCTION app_current_user_id() OWNER TO app_owner;
ALTER FUNCTION app_is_staff() OWNER TO app_owner;

ALTER TABLE memberships DROP CONSTRAINT memberships_role_check;
ALTER TABLE memberships ADD CONSTRAINT memberships_role_check
    CHECK (role IN ('owner', 'artist', 'assistant', 'guest'));

CREATE POLICY clients_guest ON clients
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

-- +goose Down
DROP POLICY clients_guest ON clients;

-- Fails while guest memberships exist; remove them by hand first if that is intended.
ALTER TABLE memberships DROP CONSTRAINT memberships_role_check;
ALTER TABLE memberships ADD CONSTRAINT memberships_role_check
    CHECK (role IN ('owner', 'artist', 'assistant'));

DROP FUNCTION app_is_staff();
DROP FUNCTION app_current_user_id();
DROP FUNCTION app_current_role();
