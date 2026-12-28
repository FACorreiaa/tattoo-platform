-- Leads and their images for guest artists (Phase 2c, slice 4). No new table.
--
--   * intakes.artist_user_id: the guest artist a visitor asked for, NULL when they asked the studio.
--     Guest stance: scoped, through it.
--   * intake_assets: scoped, through its lead.
--   * media: a guest also sees the images of the leads that are theirs. They uploaded none of them.
--
-- The three guards draw what the policies cannot, as those of 00007 do (SECURITY INVOKER plpgsql owned
-- by app_owner, names schema-qualified, anything else SQLSTATE 42501):
--   * intakes_guest_guard: a guest moves their lead between statuses, and writes nothing else of it.
--     Leads come from visitors, whose requests run as system, and are matched and erased by staff.
--   * intake_assets_guest_guard: a guest adds no image to a lead. The foreign key to media is an RI
--     check, which row-level security does not cover, so a guest who could add one would open any
--     image of the studio to themselves through media_guest.
--   * media_guest_guard: a guest changes and deletes only what they uploaded. created_by is NULL on a
--     visitor's upload, hence IS DISTINCT FROM.
--
-- Additive for the image that is still running: a nullable column, and policies that let guests see
-- rows that image gives no artist, so none.

-- +goose Up
ALTER TABLE intakes ADD COLUMN artist_user_id uuid REFERENCES users (id);

-- A guest's inbox, newest first.
CREATE INDEX intakes_artist ON intakes (tenant_id, artist_user_id, created_at DESC, id DESC) WHERE artist_user_id IS NOT NULL;

ALTER POLICY intakes_guest ON intakes
    USING (app_is_staff() OR (app_current_role() = 'guest' AND artist_user_id = app_current_user_id()))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND artist_user_id = app_current_user_id()));

ALTER POLICY intake_assets_guest ON intake_assets
    USING (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM intakes i
        WHERE i.tenant_id = intake_assets.tenant_id AND i.id = intake_assets.intake_id
          AND i.artist_user_id = app_current_user_id())))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM intakes i
        WHERE i.tenant_id = intake_assets.tenant_id AND i.id = intake_assets.intake_id
          AND i.artist_user_id = app_current_user_id())));

ALTER POLICY media_guest ON media
    USING (app_is_staff() OR (app_current_role() = 'guest' AND (created_by = app_current_user_id() OR EXISTS (
        SELECT 1 FROM intake_assets a JOIN intakes i ON i.tenant_id = a.tenant_id AND i.id = a.intake_id
        WHERE a.tenant_id = media.tenant_id AND a.media_id = media.id
          AND i.artist_user_id = app_current_user_id()))))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND (created_by = app_current_user_id() OR EXISTS (
        SELECT 1 FROM intake_assets a JOIN intakes i ON i.tenant_id = a.tenant_id AND i.id = a.intake_id
        WHERE a.tenant_id = media.tenant_id AND a.media_id = media.id
          AND i.artist_user_id = app_current_user_id()))));

-- +goose StatementBegin
CREATE FUNCTION intakes_guest_guard() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
DECLARE
    moved CONSTANT text[] := ARRAY['status', 'status_changed_at', 'replied_at', 'updated_at'];
BEGIN
    IF public.app_is_staff() THEN
        IF TG_OP = 'DELETE' THEN
            RETURN OLD;
        END IF;
        RETURN NEW;
    END IF;
    -- Comparing the rows minus those four also covers columns added later.
    IF TG_OP = 'UPDATE' AND to_jsonb(NEW) - moved = to_jsonb(OLD) - moved THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'a guest may only change the status of a lead'
        USING ERRCODE = '42501';
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION intake_assets_guest_guard() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF NOT public.app_is_staff() THEN
        RAISE EXCEPTION 'a guest may not add an image to a lead'
            USING ERRCODE = '42501';
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION media_guest_guard() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF NOT public.app_is_staff() AND OLD.created_by IS DISTINCT FROM public.app_current_user_id() THEN
        RAISE EXCEPTION 'a guest may only change or delete what they uploaded'
            USING ERRCODE = '42501';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

ALTER FUNCTION intakes_guest_guard() OWNER TO app_owner;
ALTER FUNCTION intake_assets_guest_guard() OWNER TO app_owner;
ALTER FUNCTION media_guest_guard() OWNER TO app_owner;

-- An insert is guarded AFTER the row is written, so that row-level security refuses another artist's
-- row first (TestGuestStance), and a change BEFORE, so that the guard answers before a foreign key.
CREATE TRIGGER intakes_guest_insert
    AFTER INSERT ON intakes
    FOR EACH ROW EXECUTE FUNCTION intakes_guest_guard();

CREATE TRIGGER intakes_guest_change
    BEFORE UPDATE OR DELETE ON intakes
    FOR EACH ROW EXECUTE FUNCTION intakes_guest_guard();

CREATE TRIGGER intake_assets_guest_insert
    AFTER INSERT ON intake_assets
    FOR EACH ROW EXECUTE FUNCTION intake_assets_guest_guard();

CREATE TRIGGER media_guest_change
    BEFORE UPDATE OR DELETE ON media
    FOR EACH ROW EXECUTE FUNCTION media_guest_guard();

-- +goose Down
DROP TRIGGER media_guest_change ON media;
DROP TRIGGER intake_assets_guest_insert ON intake_assets;
DROP TRIGGER intakes_guest_change ON intakes;
DROP TRIGGER intakes_guest_insert ON intakes;
DROP FUNCTION media_guest_guard();
DROP FUNCTION intake_assets_guest_guard();
DROP FUNCTION intakes_guest_guard();
ALTER POLICY media_guest ON media
    USING (app_is_staff() OR (app_current_role() = 'guest' AND created_by = app_current_user_id()))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND created_by = app_current_user_id()));
ALTER POLICY intake_assets_guest ON intake_assets USING (app_is_staff()) WITH CHECK (app_is_staff());
ALTER POLICY intakes_guest ON intakes USING (app_is_staff()) WITH CHECK (app_is_staff());
DROP INDEX intakes_artist;
ALTER TABLE intakes DROP COLUMN artist_user_id;
