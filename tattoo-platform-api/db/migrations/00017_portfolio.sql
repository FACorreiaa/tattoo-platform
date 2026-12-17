-- The portfolio and the studio profile (Phase 2a, Task 3). Four tenant tables, each in the
-- shape of 00002_clients.sql: tenant in the primary key and every uniqueness rule,
-- composite foreign keys, ENABLE and FORCE row-level security, the tenant policy, and a
-- RESTRICTIVE guest policy.
--
--   * media: one uploaded image. Its original and its variants live in the blob store under
--     t/{tenant_id}/m/{id}/…; the row says what exists there. widths holds the variant box
--     labels (400, 800, 1600, or the one own-width label of a small image), which are the
--     numbers in the variant keys and paths, not pixel widths; every variant of one media
--     has the extension variant_format. width and height are the oriented original's size;
--     variant_widths and variant_heights are each variant's real size in pixels, at the
--     same index as its label in widths (a tall image's variant is narrower than its box).
--     Guest stance: scoped, a guest sees the media they uploaded (created_by).
--   * posts: a portfolio post, credited to artist_user_id, the user who made it (ruling 9).
--     published_at is set on the first publish and kept on a re-publish. Guest stance:
--     scoped, a guest sees their own posts (artist_user_id).
--   * post_media: a post's images in order, positions 0 to 19. A media is in at most one
--     post. The position key is checked at the end of each statement (DEFERRABLE
--     INITIALLY IMMEDIATE), so one UPDATE can reorder a post's images in place. Deleting a post takes these rows with it; a media in a post cannot be deleted
--     (the post goes first). Guest stance: scoped through the post's artist_user_id; a
--     guest's write must also link media the guest uploaded (created_by).
--   * studio_profiles: the studio's bio, links, logo and cover, one row per studio. A studio
--     without a row has the empty profile; the first save inserts it (ruling 2), so nothing
--     is backfilled here. Deleting the logo or cover media clears only that column (the
--     column-list form of SET NULL, so tenant_id is never nulled). Guest stance: denied.
--
-- Additive only: four new tables, no change to an existing one, so the image already
-- running is unaffected.

-- +goose Up
CREATE TABLE media (
    tenant_id      uuid NOT NULL REFERENCES tenants (id),
    id             uuid NOT NULL DEFAULT gen_random_uuid(),
    kind           text NOT NULL CHECK (kind IN ('post', 'logo', 'cover')),
    content_type   text NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png', 'image/webp')),
    bytes          bigint NOT NULL CHECK (bytes BETWEEN 1 AND 20971520),
    state          text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'processing', 'ready', 'failed')),
    failure_reason text CHECK (failure_reason IN ('upload_mismatch', 'unsupported', 'too_large', 'processing_failed')),
    width          int CHECK (width > 0),
    height         int CHECK (height > 0),
    widths         int[] NOT NULL DEFAULT '{}',
    variant_widths  int[] NOT NULL DEFAULT '{}',
    variant_heights int[] NOT NULL DEFAULT '{}',
    variant_format text CHECK (variant_format IN ('jpg', 'png')),
    created_by     uuid NOT NULL REFERENCES users (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    CHECK ((state = 'failed') = (failure_reason IS NOT NULL)),
    CHECK (cardinality(variant_widths) = cardinality(widths)
           AND cardinality(variant_heights) = cardinality(widths)),
    CHECK (state <> 'ready' OR (width IS NOT NULL AND height IS NOT NULL
                                AND variant_format IS NOT NULL AND cardinality(widths) > 0))
);

ALTER TABLE media ENABLE ROW LEVEL SECURITY;
ALTER TABLE media FORCE ROW LEVEL SECURITY;

CREATE POLICY media_tenant ON media
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY media_guest ON media
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() = 'guest' AND created_by = app_current_user_id()))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND created_by = app_current_user_id()));

GRANT SELECT, INSERT, UPDATE, DELETE ON media TO app_runtime;

CREATE TABLE posts (
    tenant_id      uuid NOT NULL REFERENCES tenants (id),
    id             uuid NOT NULL DEFAULT gen_random_uuid(),
    artist_user_id uuid NOT NULL REFERENCES users (id),
    title          text CHECK (char_length(title) <= 120),
    caption        text NOT NULL DEFAULT '' CHECK (char_length(caption) <= 2200),
    credit         text CHECK (char_length(credit) <= 80),
    state          text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'published', 'unpublished')),
    published_at   timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    CHECK (state <> 'published' OR published_at IS NOT NULL)
);

-- The public gallery, newest published first (ListPublishedPosts' keyset).
CREATE INDEX posts_published ON posts (tenant_id, state, published_at DESC, id DESC);

ALTER TABLE posts ENABLE ROW LEVEL SECURITY;
ALTER TABLE posts FORCE ROW LEVEL SECURITY;

CREATE POLICY posts_tenant ON posts
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY posts_guest ON posts
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() = 'guest' AND artist_user_id = app_current_user_id()))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND artist_user_id = app_current_user_id()));

GRANT SELECT, INSERT, UPDATE, DELETE ON posts TO app_runtime;

CREATE TABLE post_media (
    tenant_id uuid NOT NULL REFERENCES tenants (id),
    post_id   uuid NOT NULL,
    media_id  uuid NOT NULL,
    position  smallint NOT NULL CHECK (position BETWEEN 0 AND 19),
    alt       text CHECK (char_length(alt) <= 300),
    PRIMARY KEY (tenant_id, post_id, position) DEFERRABLE INITIALLY IMMEDIATE,
    UNIQUE (tenant_id, media_id),
    FOREIGN KEY (tenant_id, post_id) REFERENCES posts (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, media_id) REFERENCES media (tenant_id, id)
);

ALTER TABLE post_media ENABLE ROW LEVEL SECURITY;
ALTER TABLE post_media FORCE ROW LEVEL SECURITY;

CREATE POLICY post_media_tenant ON post_media
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- The EXISTS reads posts through its own policies, so a guest's lookup can only ever find
-- their own posts. A guest's write must also link their own media: the foreign key alone
-- would let them put a staff member's image in their post, and so on the public page once
-- it is published. USING does not check the media, so a guest still sees, and can remove,
-- a staff image the owner put in their post.
CREATE POLICY post_media_guest ON post_media
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM posts p
        WHERE p.tenant_id = post_media.tenant_id AND p.id = post_media.post_id
          AND p.artist_user_id = app_current_user_id())))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM posts p
        WHERE p.tenant_id = post_media.tenant_id AND p.id = post_media.post_id
          AND p.artist_user_id = app_current_user_id())
        AND EXISTS (
        SELECT 1 FROM media m
        WHERE m.tenant_id = post_media.tenant_id AND m.id = post_media.media_id
          AND m.created_by = app_current_user_id())));

GRANT SELECT, INSERT, UPDATE, DELETE ON post_media TO app_runtime;

CREATE TABLE studio_profiles (
    tenant_id      uuid PRIMARY KEY REFERENCES tenants (id),
    bio            text NOT NULL DEFAULT '' CHECK (char_length(bio) <= 600),
    links          jsonb NOT NULL DEFAULT '[]'
                   CHECK (jsonb_typeof(links) = 'array' AND jsonb_array_length(links) <= 5),
    logo_media_id  uuid,
    cover_media_id uuid,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, logo_media_id) REFERENCES media (tenant_id, id)
        ON DELETE SET NULL (logo_media_id),
    FOREIGN KEY (tenant_id, cover_media_id) REFERENCES media (tenant_id, id)
        ON DELETE SET NULL (cover_media_id)
);

ALTER TABLE studio_profiles ENABLE ROW LEVEL SECURITY;
ALTER TABLE studio_profiles FORCE ROW LEVEL SECURITY;

CREATE POLICY studio_profiles_tenant ON studio_profiles
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY studio_profiles_guest ON studio_profiles
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON studio_profiles TO app_runtime;

-- +goose Down
DROP TABLE studio_profiles;
DROP TABLE post_media;
DROP TABLE posts;
DROP TABLE media;
