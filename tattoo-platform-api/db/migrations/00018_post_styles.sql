-- Style tags on posts and post views (Phase 2d, Task 9). Two tenant tables in the shape of
-- 00002_clients.sql (tenant in the primary key, ENABLE and FORCE row-level security, the
-- tenant policy, a RESTRICTIVE guest policy).
--
--   * post_styles: a post's style tags, at most three (the API's rule). Guest SCOPED, as
--     post_media (00017): a guest sees and writes the tags of their own posts. styles itself
--     stays guest DENIED, so a guest reads a tag's id here and never its name; the API checks
--     that a tag is an active style before it writes one. A style is never deleted, so only
--     the post's foreign key cascades.
--   * post_view_daily: anonymous post views, one counter per post and day, for visitors who
--     have no link or gave no consent. As style_view_daily (00015), guest DENIED. A client's
--     own view is a client_signals row of kind post_view, whose subject_id is the post.
--
-- A post is deleted for real (DeletePost), so both foreign keys into posts cascade.
-- Both tables are new, so the image that is still running never reads or writes them.

-- +goose Up
CREATE TABLE post_styles (
    tenant_id uuid NOT NULL REFERENCES tenants (id),
    post_id   uuid NOT NULL,
    style_id  uuid NOT NULL,
    PRIMARY KEY (tenant_id, post_id, style_id),
    FOREIGN KEY (tenant_id, post_id) REFERENCES posts (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, style_id) REFERENCES styles (tenant_id, id)
);

-- The gallery's style filter, and the style foreign key (style_id is not first in the key).
CREATE INDEX post_styles_style ON post_styles (tenant_id, style_id, post_id);

ALTER TABLE post_styles ENABLE ROW LEVEL SECURITY;
ALTER TABLE post_styles FORCE ROW LEVEL SECURITY;

CREATE POLICY post_styles_tenant ON post_styles
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- As post_media_guest: the EXISTS reads posts through its own policies, so a guest's
-- lookup can only ever find their own posts.
CREATE POLICY post_styles_guest ON post_styles
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM posts p
        WHERE p.tenant_id = post_styles.tenant_id AND p.id = post_styles.post_id
          AND p.artist_user_id = app_current_user_id())))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM posts p
        WHERE p.tenant_id = post_styles.tenant_id AND p.id = post_styles.post_id
          AND p.artist_user_id = app_current_user_id())));

GRANT SELECT, INSERT, UPDATE, DELETE ON post_styles TO app_runtime;

CREATE TABLE post_view_daily (
    tenant_id uuid NOT NULL REFERENCES tenants (id),
    post_id   uuid NOT NULL,
    day       date NOT NULL,
    views     bigint NOT NULL CHECK (views > 0),
    PRIMARY KEY (tenant_id, post_id, day),
    FOREIGN KEY (tenant_id, post_id) REFERENCES posts (tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE post_view_daily ENABLE ROW LEVEL SECURITY;
ALTER TABLE post_view_daily FORCE ROW LEVEL SECURITY;

CREATE POLICY post_view_daily_tenant ON post_view_daily
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY post_view_daily_guest ON post_view_daily
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

-- As style_view_daily: the default privileges of 00001 (all four) stand.
GRANT SELECT, INSERT, UPDATE, DELETE ON post_view_daily TO app_runtime;

-- +goose Down
DROP TABLE post_view_daily;
DROP TABLE post_styles;
