-- Campaigns and their messages (Phase 1b, Task 6). Two tenant tables, each in the shape of
-- 00002_clients.sql: tenant in the primary key and every uniqueness rule, composite foreign
-- keys, ENABLE and FORCE row-level security, the tenant policy, and a RESTRICTIVE guest
-- policy. Guest stance: denied for both. A campaign reaches the studio's client list, which
-- a guest never sees (spec, guest artists).
--
--   * campaigns: a message a member composes for an audience of VIP tiers. audience is
--     {"tierIds": [...], "includeUntiered": bool}; tier ids are not foreign keys, because a
--     tier edit may delete a tier a draft names, and the draft then targets the tiers that
--     remain (C22). A draft becomes sent exactly once (campaigns.Service.Send).
--   * campaign_messages: one per client a sent campaign reached, rendered at send time. An
--     email message is sent by a job (send_campaign_email); a WhatsApp message waits,
--     queued, until a member opens its wa_link and marks it sent or skipped. Its status
--     changes, so it is not append-only.
--
-- A deleted client takes its messages with it (as client_events and consents do). The body
-- of a message is rendered, so it has no length CHECK of its own: placeholders grow it.

-- +goose Up
CREATE TABLE campaigns (
    tenant_id     uuid NOT NULL REFERENCES tenants (id),
    id            uuid NOT NULL DEFAULT gen_random_uuid(),
    kind          text NOT NULL CHECK (kind IN ('promo', 'promo_reminder', 'new_post', 'guest_spot')),
    channel       text NOT NULL CHECK (channel IN ('email', 'whatsapp')),
    name          text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    audience      jsonb NOT NULL,
    subject       text CHECK (length(subject) BETWEEN 1 AND 200),
    body          text NOT NULL CHECK (length(body) BETWEEN 1 AND 2000),
    guest_spot_id uuid,
    link_url      text CHECK (link_url ~ '^https://'),
    status        text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'sent')),
    created_by    uuid REFERENCES users (id),
    created_at    timestamptz NOT NULL DEFAULT now(),
    sent_at       timestamptz,
    PRIMARY KEY (tenant_id, id),
    FOREIGN KEY (tenant_id, guest_spot_id) REFERENCES guest_spots (tenant_id, id),
    CHECK (channel <> 'email' OR subject IS NOT NULL),
    CHECK ((kind = 'guest_spot') = (guest_spot_id IS NOT NULL)),
    CHECK ((status = 'sent') = (sent_at IS NOT NULL))
);

-- The campaign list, newest first.
CREATE INDEX campaigns_created ON campaigns (tenant_id, created_at DESC, id DESC);

ALTER TABLE campaigns ENABLE ROW LEVEL SECURITY;
ALTER TABLE campaigns FORCE ROW LEVEL SECURITY;

CREATE POLICY campaigns_tenant ON campaigns
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY campaigns_guest ON campaigns
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON campaigns TO app_runtime;

CREATE TABLE campaign_messages (
    tenant_id   uuid NOT NULL REFERENCES tenants (id),
    id          uuid NOT NULL DEFAULT gen_random_uuid(),
    campaign_id uuid NOT NULL,
    client_id   uuid NOT NULL,
    channel     text NOT NULL CHECK (channel IN ('email', 'whatsapp')),
    status      text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'sent', 'skipped', 'failed')),
    reason      text,
    subject     text,
    body        text NOT NULL,
    wa_link     text,
    sent_at     timestamptz,
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, campaign_id, client_id),
    FOREIGN KEY (tenant_id, campaign_id) REFERENCES campaigns (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE,
    CHECK ((channel = 'whatsapp') = (wa_link IS NOT NULL))
);

-- The cascade from clients finds a client's messages through this.
CREATE INDEX campaign_messages_client ON campaign_messages (tenant_id, client_id);

ALTER TABLE campaign_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE campaign_messages FORCE ROW LEVEL SECURITY;

CREATE POLICY campaign_messages_tenant ON campaign_messages
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY campaign_messages_guest ON campaign_messages
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON campaign_messages TO app_runtime;

-- +goose Down
DROP TABLE campaign_messages;
DROP TABLE campaigns;
