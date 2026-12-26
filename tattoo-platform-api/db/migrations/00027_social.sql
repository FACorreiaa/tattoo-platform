-- A studio's own Instagram, and the posts it sent there (Phase 2c, slice 7). Two tenant tables
-- in the shape of 00025_calendar.sql (tenant in the primary key and every uniqueness rule,
-- composite foreign keys, ENABLE and FORCE row-level security, the tenant policy and a
-- RESTRICTIVE guest policy), and three columns on media.
--
--   * media.ig_width and ig_height are the size of the photo's Instagram copy, a JPEG made on
--     demand from its largest variant; both NULL while there is none. ig_failure says why it
--     could not be made; asking again clears it.
--   * social_connections: a studio's account at a platform, one per platform. state_hash,
--     state_user_id and state_expires_at are the sign-in that is under way (ruling 18): the
--     SHA-256 of the state the platform hands back, who started it, and until when it works,
--     once. They sit beside status, so that starting to connect again and giving up leaves a
--     working connection as it was. token_sealed is encrypted with a key that is not in the
--     database, and bound to this studio and row (internal/platform/secretbox). Disconnecting
--     clears the token and keeps the row. Guest stance: denied.
--   * crossposts: a post sent to an account, at most once to each (external_id is the account),
--     so connecting the same one again cannot send a post twice. media_ids are the photos the
--     owner saw and confirmed, in order: a later change to the post changes nothing here.
--     container_id is what the platform made of it before it was published, stored as soon as
--     it is known so that no second one is made; publish_asked_at is when publishing it was
--     asked for, set before asking, because an answer can be lost. requested_at is when the
--     owner last asked for it. Guest stance: denied.
--
-- Additive for the image that is still running: new tables, and columns it never reads.

-- +goose Up
ALTER TABLE media
    ADD COLUMN ig_width   int CHECK (ig_width > 0),
    ADD COLUMN ig_height  int CHECK (ig_height > 0),
    ADD COLUMN ig_failure text,
    ADD CONSTRAINT media_ig_size CHECK ((ig_width IS NULL) = (ig_height IS NULL)),
    ADD CONSTRAINT media_ig_outcome CHECK (ig_width IS NULL OR ig_failure IS NULL);

CREATE TABLE social_connections (
    tenant_id        uuid NOT NULL REFERENCES tenants (id),
    id               uuid NOT NULL DEFAULT gen_random_uuid(),
    platform         text NOT NULL CHECK (platform = 'instagram'),
    status           text NOT NULL DEFAULT 'pending'
                     CHECK (status IN ('pending', 'active', 'needs_reauth', 'disconnected')),
    external_id      text,
    username         text,
    token_sealed     bytea,
    issued_at        timestamptz,
    expires_at       timestamptz,
    state_hash       bytea,
    state_user_id    uuid REFERENCES users (id),
    state_expires_at timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, platform),
    CONSTRAINT social_connections_active CHECK (status <> 'active'
        OR (token_sealed IS NOT NULL AND external_id IS NOT NULL AND issued_at IS NOT NULL AND expires_at IS NOT NULL)),
    CONSTRAINT social_connections_disconnected CHECK (status <> 'disconnected' OR token_sealed IS NULL),
    CONSTRAINT social_connections_state CHECK (state_hash IS NULL
        OR (state_user_id IS NOT NULL AND state_expires_at IS NOT NULL))
);

ALTER TABLE social_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE social_connections FORCE ROW LEVEL SECURITY;

CREATE POLICY social_connections_tenant ON social_connections
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY social_connections_guest ON social_connections
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON social_connections TO app_runtime;

CREATE TABLE crossposts (
    tenant_id        uuid NOT NULL REFERENCES tenants (id),
    id               uuid NOT NULL DEFAULT gen_random_uuid(),
    post_id          uuid NOT NULL,
    external_id      text NOT NULL,
    caption          text NOT NULL,
    media_ids        uuid[] NOT NULL CHECK (cardinality(media_ids) > 0),
    state            text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'container', 'published', 'failed')),
    container_id     text,
    poll_count       int NOT NULL DEFAULT 0,
    publish_asked_at timestamptz,
    ig_media_id      text,
    permalink        text,
    error_code       text,
    requested_at     timestamptz NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, post_id, external_id),
    FOREIGN KEY (tenant_id, post_id) REFERENCES posts (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT crossposts_container CHECK (state <> 'container' OR container_id IS NOT NULL),
    CONSTRAINT crossposts_asked CHECK (publish_asked_at IS NULL OR container_id IS NOT NULL),
    CONSTRAINT crossposts_failed CHECK ((state = 'failed') = (error_code IS NOT NULL))
);

ALTER TABLE crossposts ENABLE ROW LEVEL SECURITY;
ALTER TABLE crossposts FORCE ROW LEVEL SECURITY;

CREATE POLICY crossposts_tenant ON crossposts
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY crossposts_guest ON crossposts
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON crossposts TO app_runtime;

-- +goose Down
DROP TABLE crossposts;
DROP TABLE social_connections;
ALTER TABLE media
    DROP COLUMN ig_width,
    DROP COLUMN ig_height,
    DROP COLUMN ig_failure;
