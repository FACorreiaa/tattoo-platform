-- Consent records and one-click unsubscribe (Phase 1b, Task 5).
--
--   * consents: a tenant table in the shape of 00002_clients.sql, one row per consent
--     decision of a client for a channel. Staff record them in the console with free-text
--     proof (planning decision 9); an unsubscribe link records a withdrawal with the proof
--     'unsubscribe_link' and no recorder. A client's current consent for a channel is its
--     latest row, by created_at then id (consents_current serves that read). It is
--     append-only: app_runtime may SELECT and INSERT, and UPDATE and DELETE are revoked
--     (explicitly, because the default privileges of 00001 grant all four at creation), so
--     a change of mind is a new row, never an edit. Guest stance: scoped, through the
--     client's client_artists row, exactly as client_events (00010): a guest reads and
--     records the consents of the clients assigned to them.
--
--   * unsubscribe_tokens: an id-only GLOBAL table, read before the tenant is known. An
--     unsubscribe link carries a raw token; only its SHA-256 is stored, as for magic links.
--     The public endpoint resolves the hash here with rls.Global to (studio_id, client_id,
--     channel), and only then enters WithTenant(rls.System(studio_id)) to read and write
--     consents. This replaces a SECURITY DEFINER lookup, which cannot read a FORCE RLS
--     table (ARCHITECTURE.md, "Global tables and pre-tenant lookups").
--
--     The studio column is deliberately studio_id, not tenant_id: the RLS meta-test treats
--     every tenant_id column as a tenant table, and this table is not tenant data (the
--     same precedent as sessions.active_tenant_id in 00003). It has no RLS. app_runtime
--     may SELECT and INSERT, and UPDATE used_at alone; it never deletes a token. The
--     foreign key into clients keeps a token on a client of its own studio (referential
--     checks bypass row security) and deletes it with the client.
--     used_at records the first unsubscribe through the link. It is not what decides
--     "done": the client's current consent is, so a client who granted consent again
--     after unsubscribing can use an old link once more.

-- +goose Up
CREATE TABLE consents (
    tenant_id       uuid NOT NULL REFERENCES tenants (id),
    id              uuid NOT NULL DEFAULT gen_random_uuid(),
    client_id       uuid NOT NULL,
    channel         text NOT NULL CHECK (channel IN ('email', 'whatsapp')),
    status          text NOT NULL CHECK (status IN ('granted', 'withdrawn')),
    proof           text NOT NULL CHECK (length(proof) BETWEEN 3 AND 500),
    wording_version text NOT NULL,
    recorded_by     uuid REFERENCES users (id),
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE
);

-- A client's current consent per channel, and its history, newest first.
CREATE INDEX consents_current ON consents (tenant_id, client_id, channel, created_at DESC, id DESC);

ALTER TABLE consents ENABLE ROW LEVEL SECURITY;
ALTER TABLE consents FORCE ROW LEVEL SECURITY;

CREATE POLICY consents_tenant ON consents
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY consents_guest ON consents
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM client_artists ca
        WHERE ca.tenant_id = consents.tenant_id AND ca.client_id = consents.client_id
          AND ca.user_id = app_current_user_id())))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM client_artists ca
        WHERE ca.tenant_id = consents.tenant_id AND ca.client_id = consents.client_id
          AND ca.user_id = app_current_user_id())));

GRANT SELECT, INSERT ON consents TO app_runtime;
REVOKE UPDATE, DELETE ON consents FROM app_runtime;

CREATE TABLE unsubscribe_tokens (
    token_hash bytea PRIMARY KEY CHECK (length(token_hash) = 32),
    studio_id  uuid NOT NULL REFERENCES tenants (id),
    client_id  uuid NOT NULL,
    channel    text NOT NULL CHECK (channel IN ('email', 'whatsapp')),
    created_at timestamptz NOT NULL DEFAULT now(),
    used_at    timestamptz,
    FOREIGN KEY (studio_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE
);

-- The cascade from clients finds a client's tokens through this.
CREATE INDEX unsubscribe_tokens_client ON unsubscribe_tokens (studio_id, client_id);

-- The default privileges of 00001 grant all four; take back UPDATE and DELETE, then give
-- back UPDATE of used_at alone. A column grant on its own would restrict nothing.
GRANT SELECT, INSERT ON unsubscribe_tokens TO app_runtime;
REVOKE UPDATE, DELETE ON unsubscribe_tokens FROM app_runtime;
GRANT UPDATE (used_at) ON unsubscribe_tokens TO app_runtime;

-- +goose Down
DROP TABLE unsubscribe_tokens;
DROP TABLE consents;
