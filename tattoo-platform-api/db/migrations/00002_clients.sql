-- clients is the first tenant table and the template for every later one (AGENTS.md §5).
--
-- Tenant isolation lives here, in Postgres, not in application code:
--   * tenant_id is part of the primary key and of every uniqueness rule, so two studios
--     never collide and later composite foreign keys cannot cross tenants.
--   * ENABLE turns the policy on. FORCE makes it apply to the table owner (app_owner) as
--     well; without FORCE the owner bypasses RLS, so the seed and any owner-pool query
--     would see and write every studio's rows.
--   * The policy compares against the transaction-local setting that rls.WithTenant sets.
--     An unset setting is NULL (or '' on a connection that has seen it, hence nullif), the
--     comparison is never true, and the query sees and may write nothing: it fails closed.
--   * The same expression is USING (rows you can see, update or delete) and WITH CHECK
--     (rows you may write), so a write carrying another tenant's id is rejected.

-- +goose Up
CREATE TABLE clients (
    tenant_id        uuid NOT NULL REFERENCES tenants (id),
    id               uuid NOT NULL DEFAULT gen_random_uuid(),
    name             text NOT NULL,
    email            text,
    phone_e164       text,
    instagram_handle text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, email)
);

ALTER TABLE clients ENABLE ROW LEVEL SECURITY;
ALTER TABLE clients FORCE ROW LEVEL SECURITY;

CREATE POLICY clients_tenant ON clients
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- Default privileges from 00001 already cover this; the explicit grant keeps the
-- migration correct on its own.
GRANT SELECT, INSERT, UPDATE, DELETE ON clients TO app_runtime;

-- +goose Down
DROP TABLE clients;
