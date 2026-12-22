-- Gallery tags: groups of tag values, a photo's Tipo and pinned posts (gallery tags plan,
-- Task 1; spec 2026-12-20-gallery-tags-design.md, "Data"). For both slices at once.
--
--   * style_groups: the studio's groups of tag values, in the shape of styles (00015): tenant
--     in the primary key and every uniqueness rule, ENABLE and FORCE row-level security, the
--     tenant policy, a RESTRICTIVE guest policy. target says what a group's values tag: a
--     post ('post') or one photo of a post ('photo', the Tipo). A studio has exactly one
--     active photo group (style_groups_one_photo), and a photo group is never archived
--     (style_groups_photo_active), so the index's archived_at condition only spells the rule
--     out. A group is archived, never deleted: values point at it.
--   * styles.group_id: the value's group, or NULL for an ungrouped value, which every consumer
--     treats as a post-group value. Rows the running image writes stay NULL; create-studio
--     places them. A later release makes it NOT NULL.
--   * media.photo_style_id: a post photo's one Tipo value. Only a post photo has one
--     (media_photo_style_kind); the service checks that it is a value of the photo group.
--   * posts.pin_position: 0 to 11, NULL when the post is not pinned, unique per studio at the
--     end of each statement (posts_pin, DEFERRABLE INITIALLY IMMEDIATE, as post_media's
--     position key), so a reorder swaps pins in one statement. A deferrable key cannot arbitrate
--     an ON CONFLICT, so one on posts must name its conflict target: without one it is an error.
--     No CHECK ties the pin to state and gaps are legal (planning ruling 15): the running
--     image's unpublish does not clear a pin.
--
-- Guest stance "read" (planning ruling 2): styles and style_groups get one RESTRICTIVE policy
-- for all commands, whose USING lets staff and an active guest read and whose WITH CHECK lets
-- staff alone write. USING alone governs DELETE, so DELETE is revoked from app_runtime on
-- both: neither is ever deleted, both are archived. styles was guest DENIED (00015); a guest
-- now reads the values, to tag their own posts. guest_inactive and a transaction with no
-- role still read nothing.
--
-- RLS cannot restrict a column, so posts_pin_guest_guard keeps everyone but staff off
-- pin_position (planning ruling 16): a non-staff INSERT that carries one, and a non-staff
-- UPDATE that changes it, are refused with SQLSTATE 42501, the code of a row-level security
-- refusal. The one exception is the service's unpublish in a guest's scope, which clears the
-- pin in the same statement: NEW.pin_position IS NULL AND NEW.state <> 'published'. As the
-- guards of 00007: a SECURITY INVOKER plpgsql function owned by app_owner, names
-- schema-qualified. It is a BEFORE trigger, so it returns NEW.
--
-- Additive for the image that is still running (7d1dd38): one new table, three nullable
-- columns it does not read (sqlc lists columns, never *), a wider guest read, and DELETE
-- revoked on styles, which it never deletes.

-- +goose Up
CREATE TABLE style_groups (
    tenant_id   uuid NOT NULL REFERENCES tenants (id),
    id          uuid NOT NULL DEFAULT gen_random_uuid(),
    name        text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 40),
    target      text NOT NULL CHECK (target IN ('post', 'photo')),
    position    smallint NOT NULL,
    archived_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    CONSTRAINT style_groups_photo_active CHECK (target <> 'photo' OR archived_at IS NULL)
);

CREATE UNIQUE INDEX style_groups_name ON style_groups (tenant_id, lower(name));
CREATE UNIQUE INDEX style_groups_one_photo ON style_groups (tenant_id)
    WHERE target = 'photo' AND archived_at IS NULL;

ALTER TABLE style_groups ENABLE ROW LEVEL SECURITY;
ALTER TABLE style_groups FORCE ROW LEVEL SECURITY;

CREATE POLICY style_groups_tenant ON style_groups
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY style_groups_guest ON style_groups
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR app_current_role() = 'guest')
    WITH CHECK (app_is_staff());

-- The default privileges of 00001 grant all four; take DELETE back.
GRANT SELECT, INSERT, UPDATE ON style_groups TO app_runtime;
REVOKE DELETE ON style_groups FROM app_runtime;

ALTER TABLE styles ADD COLUMN group_id uuid;
ALTER TABLE styles ADD CONSTRAINT styles_group_fkey
    FOREIGN KEY (tenant_id, group_id) REFERENCES style_groups (tenant_id, id);
CREATE INDEX styles_group ON styles (tenant_id, group_id);

DROP POLICY styles_guest ON styles;
CREATE POLICY styles_guest ON styles
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR app_current_role() = 'guest')
    WITH CHECK (app_is_staff());

REVOKE DELETE ON styles FROM app_runtime;

ALTER TABLE media ADD COLUMN photo_style_id uuid;
ALTER TABLE media ADD CONSTRAINT media_photo_style_fkey
    FOREIGN KEY (tenant_id, photo_style_id) REFERENCES styles (tenant_id, id);
ALTER TABLE media ADD CONSTRAINT media_photo_style_kind
    CHECK (photo_style_id IS NULL OR kind = 'post');
-- The Tipo filter, and the foreign key (photo_style_id is not first in the primary key).
CREATE INDEX media_photo_style ON media (tenant_id, photo_style_id) WHERE photo_style_id IS NOT NULL;

ALTER TABLE posts ADD COLUMN pin_position smallint CHECK (pin_position BETWEEN 0 AND 11);
ALTER TABLE posts ADD CONSTRAINT posts_pin
    UNIQUE (tenant_id, pin_position) DEFERRABLE INITIALLY IMMEDIATE;

-- +goose StatementBegin
CREATE FUNCTION posts_pin_guest_guard() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF public.app_is_staff() THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'INSERT' THEN
        IF NEW.pin_position IS NOT NULL THEN
            RAISE EXCEPTION 'only staff may pin a post'
                USING ERRCODE = '42501';
        END IF;
        RETURN NEW;
    END IF;
    -- The one pin change a guest makes: clearing it as their post leaves the gallery.
    IF NEW.pin_position IS DISTINCT FROM OLD.pin_position
        AND NOT (NEW.pin_position IS NULL AND NEW.state <> 'published') THEN
        RAISE EXCEPTION 'only staff may pin a post'
            USING ERRCODE = '42501';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

ALTER FUNCTION posts_pin_guest_guard() OWNER TO app_owner;

CREATE TRIGGER posts_pin_guest
    BEFORE INSERT OR UPDATE ON posts
    FOR EACH ROW EXECUTE FUNCTION posts_pin_guest_guard();

-- +goose Down
DROP TRIGGER posts_pin_guest ON posts;
DROP FUNCTION posts_pin_guest_guard();

ALTER TABLE posts DROP CONSTRAINT posts_pin;
ALTER TABLE posts DROP COLUMN pin_position;

DROP INDEX media_photo_style;
ALTER TABLE media DROP CONSTRAINT media_photo_style_kind;
ALTER TABLE media DROP CONSTRAINT media_photo_style_fkey;
ALTER TABLE media DROP COLUMN photo_style_id;

GRANT DELETE ON styles TO app_runtime;
DROP POLICY styles_guest ON styles;
CREATE POLICY styles_guest ON styles
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

DROP INDEX styles_group;
ALTER TABLE styles DROP CONSTRAINT styles_group_fkey;
ALTER TABLE styles DROP COLUMN group_id;

DROP TABLE style_groups;
