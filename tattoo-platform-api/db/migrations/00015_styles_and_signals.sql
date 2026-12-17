-- Styles, personal client links, signals and engagement (Phase 2d, Task 1; pilot feedback of
-- 2026-12-17). Four tenant tables in the shape of 00002_clients.sql (tenant in the primary
-- key and every uniqueness rule, ENABLE and FORCE row-level security, the tenant policy, a
-- RESTRICTIVE guest policy) and one global id table. Every tenant table is guest DENIED.
--
--   * styles: the studio's own list of tattoo styles (at most 40 characters each, unique per
--     studio ignoring case). A style is archived, never deleted: signals point at it.
--   * client_signals: what a client did through their personal link, one row per client,
--     kind, subject and day (the unique index, NULLS NOT DISTINCT, so two identical inserts
--     are one row). Append-only: app_runtime may SELECT and INSERT, UPDATE and DELETE are
--     revoked (explicitly: the default privileges of 00001 grant all four).
--     style_view carries a style_id and nothing else; post_view and poll_vote carry a
--     subject_id (the post or poll, tables of later tasks, so no foreign key yet).
--   * client_engagement: the score and status the engagement recompute last produced for a
--     client. As client_scores (00010).
--   * style_view_daily: anonymous style views, one counter per style and day, for visitors
--     who have no link.
--   * client_links: a client's personal link, an id-only GLOBAL table read before the
--     tenant is known, exactly as unsubscribe_tokens (00012): only the SHA-256 of the token
--     is stored, the column is studio_id (not tenant_id) so the RLS meta-test does not take
--     it for tenant data, there is no RLS, and app_runtime may SELECT, INSERT and UPDATE
--     revoked_at alone, never delete. The foreign key into clients cascades.
--   * consents.channel gains 'insights' (the opt-in to be tracked through the link). This
--     only widens the CHECK, so the image that is still running, which writes 'email' and
--     'whatsapp', keeps working.
--
-- The foreign keys into clients cascade, so deleting a client deletes its signals,
-- engagement and links.

-- +goose Up
CREATE TABLE styles (
    tenant_id   uuid NOT NULL REFERENCES tenants (id),
    id          uuid NOT NULL DEFAULT gen_random_uuid(),
    name        text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 40),
    position    smallint NOT NULL,
    archived_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id)
);

CREATE UNIQUE INDEX styles_name ON styles (tenant_id, lower(name));

ALTER TABLE styles ENABLE ROW LEVEL SECURITY;
ALTER TABLE styles FORCE ROW LEVEL SECURITY;

CREATE POLICY styles_tenant ON styles
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY styles_guest ON styles
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON styles TO app_runtime;

CREATE TABLE client_signals (
    tenant_id   uuid NOT NULL REFERENCES tenants (id),
    id          uuid NOT NULL DEFAULT gen_random_uuid(),
    client_id   uuid NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('link_open', 'style_view', 'post_view', 'poll_vote', 'intake')),
    style_id    uuid,
    subject_id  uuid,
    day         date NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, style_id) REFERENCES styles (tenant_id, id),
    CHECK ((kind = 'style_view') = (style_id IS NOT NULL)),
    CHECK ((kind IN ('post_view', 'poll_vote')) = (subject_id IS NOT NULL)),
    UNIQUE NULLS NOT DISTINCT (tenant_id, client_id, kind, style_id, subject_id, day)
);

-- The style foreign key is not covered by the unique index above (style_id is not first).
CREATE INDEX client_signals_style ON client_signals (tenant_id, style_id, day) WHERE style_id IS NOT NULL;

ALTER TABLE client_signals ENABLE ROW LEVEL SECURITY;
ALTER TABLE client_signals FORCE ROW LEVEL SECURITY;

CREATE POLICY client_signals_tenant ON client_signals
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY client_signals_guest ON client_signals
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT ON client_signals TO app_runtime;
REVOKE UPDATE, DELETE ON client_signals FROM app_runtime;

CREATE TABLE client_engagement (
    tenant_id   uuid NOT NULL REFERENCES tenants (id),
    client_id   uuid NOT NULL,
    score       int NOT NULL,
    status      text NOT NULL CHECK (status IN ('never', 'new', 'active', 'fading', 'lost')),
    first_at    timestamptz,
    last_at     timestamptz,
    computed_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, client_id),
    FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE client_engagement ENABLE ROW LEVEL SECURITY;
ALTER TABLE client_engagement FORCE ROW LEVEL SECURITY;

CREATE POLICY client_engagement_tenant ON client_engagement
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY client_engagement_guest ON client_engagement
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON client_engagement TO app_runtime;

CREATE TABLE style_view_daily (
    tenant_id uuid NOT NULL REFERENCES tenants (id),
    style_id  uuid NOT NULL,
    day       date NOT NULL,
    views     bigint NOT NULL CHECK (views > 0),
    PRIMARY KEY (tenant_id, style_id, day),
    FOREIGN KEY (tenant_id, style_id) REFERENCES styles (tenant_id, id)
);

ALTER TABLE style_view_daily ENABLE ROW LEVEL SECURITY;
ALTER TABLE style_view_daily FORCE ROW LEVEL SECURITY;

CREATE POLICY style_view_daily_tenant ON style_view_daily
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY style_view_daily_guest ON style_view_daily
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

-- The default privileges of 00001 (all four) stand: a counter table is purged by age, and the
-- isolation suite's DELETE check needs the privilege to prove the policy hides other studios.
GRANT SELECT, INSERT, UPDATE, DELETE ON style_view_daily TO app_runtime;

CREATE TABLE client_links (
    token_hash bytea PRIMARY KEY CHECK (length(token_hash) = 32),
    studio_id  uuid NOT NULL REFERENCES tenants (id),
    client_id  uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz,
    FOREIGN KEY (studio_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE
);

-- The cascade from clients finds a client's links through this.
CREATE INDEX client_links_client ON client_links (studio_id, client_id);

-- As unsubscribe_tokens: take back UPDATE and DELETE, then give back UPDATE of revoked_at
-- alone. A column grant on its own would restrict nothing.
GRANT SELECT, INSERT ON client_links TO app_runtime;
REVOKE UPDATE, DELETE ON client_links FROM app_runtime;
GRANT UPDATE (revoked_at) ON client_links TO app_runtime;

ALTER TABLE consents DROP CONSTRAINT consents_channel_check;
ALTER TABLE consents ADD CONSTRAINT consents_channel_check
    CHECK (channel IN ('email', 'whatsapp', 'insights'));

-- +goose Down
-- Dev only: a rollback deletes the 'insights' consents it can no longer hold. consents is
-- FORCE row-level security, which binds app_owner too, so the DELETE runs once per tenant
-- as the system scope (as 00008). set_config(..., true) is local to the transaction.
-- +goose StatementBegin
DO $$
DECLARE
    t uuid;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('app.tenant_id', t::text, true),
                set_config('app.user_id', '', true),
                set_config('app.role', 'system', true);
        DELETE FROM consents WHERE channel = 'insights';
    END LOOP;
    PERFORM set_config('app.tenant_id', '', true),
            set_config('app.user_id', '', true),
            set_config('app.role', '', true);
END
$$;
-- +goose StatementEnd
ALTER TABLE consents DROP CONSTRAINT consents_channel_check;
ALTER TABLE consents ADD CONSTRAINT consents_channel_check
    CHECK (channel IN ('email', 'whatsapp'));
DROP TABLE client_links;
DROP TABLE style_view_daily;
DROP TABLE client_engagement;
DROP TABLE client_signals;
DROP TABLE styles;
