-- VIP: the client activity ledger, the studio's tiers and each client's computed score
-- (Phase 1b, Task 3). Three tenant tables, each in the shape of 00002_clients.sql: tenant
-- in the primary key and every uniqueness rule, ENABLE and FORCE row-level security, the
-- tenant policy, and a RESTRICTIVE guest policy.
--
--   * client_events: what a client did, one row per thing (a session, a kept booking, a
--     shop purchase, a reply to a message). It is append-only: app_runtime may SELECT and
--     INSERT, and UPDATE and DELETE are revoked, so a mistake is cancelled by a 'void'
--     row naming the event it cancels, never by editing history. The REVOKE is explicit
--     because the default privileges of 00001 grant all four at creation. At most one
--     void per event (client_events_one_void). Guest stance: scoped, through the client's
--     client_artists row, exactly as clients_guest (00006): a guest reads and writes the
--     events of the clients assigned to them.
--   * vip_tiers: the studio's tiers. Rank and threshold are unique per studio. Guest
--     stance: denied.
--   * client_scores: the score vip.Compute last produced for a client, its tier and the
--     components behind it. Written only by the recompute jobs, as the system scope. A
--     deleted tier leaves the client with no tier until the next recompute; SET NULL
--     names tier_id alone, since tenant_id is also in that foreign key and NOT NULL.
--     Guest stance: denied.
--
-- The foreign keys into clients cascade, so deleting a client deletes its ledger and its
-- score. Referential actions run as the table owner, outside the revoked privileges.

-- +goose Up
CREATE TABLE client_events (
    tenant_id      uuid NOT NULL REFERENCES tenants (id),
    id             uuid NOT NULL DEFAULT gen_random_uuid(),
    client_id      uuid NOT NULL,
    kind           text NOT NULL CHECK (kind IN ('session', 'booking_kept', 'shop_purchase', 'reply', 'void')),
    value_cents    bigint NOT NULL DEFAULT 0 CHECK (value_cents >= 0),
    occurred_at    timestamptz NOT NULL,
    voids_event_id uuid,
    note           text CHECK (length(note) <= 200),
    created_by     uuid REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    CHECK ((kind = 'void') = (voids_event_id IS NOT NULL)),
    FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, voids_event_id) REFERENCES client_events (tenant_id, id)
);

-- A client's ledger, read by every recompute and by the ledger view.
CREATE INDEX client_events_client ON client_events (tenant_id, client_id, occurred_at);

-- One void per event; vip.Service maps a violation to ErrAlreadyVoided. It also serves
-- the "is this event voided" lookups.
CREATE UNIQUE INDEX client_events_one_void ON client_events (tenant_id, voids_event_id)
    WHERE voids_event_id IS NOT NULL;

ALTER TABLE client_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE client_events FORCE ROW LEVEL SECURITY;

CREATE POLICY client_events_tenant ON client_events
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY client_events_guest ON client_events
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM client_artists ca
        WHERE ca.tenant_id = client_events.tenant_id AND ca.client_id = client_events.client_id
          AND ca.user_id = app_current_user_id())))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM client_artists ca
        WHERE ca.tenant_id = client_events.tenant_id AND ca.client_id = client_events.client_id
          AND ca.user_id = app_current_user_id())));

GRANT SELECT, INSERT ON client_events TO app_runtime;
REVOKE UPDATE, DELETE ON client_events FROM app_runtime;

CREATE TABLE vip_tiers (
    tenant_id    uuid NOT NULL REFERENCES tenants (id),
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    rank         smallint NOT NULL CHECK (rank BETWEEN 1 AND 6),
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 30),
    min_score    int NOT NULL CHECK (min_score > 0),
    discount_pct smallint NOT NULL DEFAULT 0 CHECK (discount_pct BETWEEN 0 AND 50),
    perks        text NOT NULL DEFAULT '' CHECK (length(perks) <= 200),
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, rank),
    UNIQUE (tenant_id, min_score)
);

ALTER TABLE vip_tiers ENABLE ROW LEVEL SECURITY;
ALTER TABLE vip_tiers FORCE ROW LEVEL SECURITY;

CREATE POLICY vip_tiers_tenant ON vip_tiers
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY vip_tiers_guest ON vip_tiers
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON vip_tiers TO app_runtime;

CREATE TABLE client_scores (
    tenant_id   uuid NOT NULL REFERENCES tenants (id),
    client_id   uuid NOT NULL,
    score       int NOT NULL,
    tier_id     uuid,
    components  jsonb NOT NULL,
    computed_at timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, client_id),
    FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, tier_id) REFERENCES vip_tiers (tenant_id, id) ON DELETE SET NULL (tier_id)
);

ALTER TABLE client_scores ENABLE ROW LEVEL SECURITY;
ALTER TABLE client_scores FORCE ROW LEVEL SECURITY;

CREATE POLICY client_scores_tenant ON client_scores
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY client_scores_guest ON client_scores
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON client_scores TO app_runtime;

-- +goose Down
DROP TABLE client_scores;
DROP TABLE vip_tiers;
DROP TABLE client_events;
