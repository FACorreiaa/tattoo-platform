-- Guards on what a guest may write, where RLS cannot draw the line (Task 3 review).
--
-- The guest policies of 00006 let a guest write rows that are theirs. That is too much in
-- two places, and a policy cannot narrow it:
--   * client_artists: a guest may assign themselves to a client they are creating
--     (planning ruling 6), but RLS cannot tell a new client from an existing one. The
--     foreign key to clients is an RI check, which RLS does not cover, so a guest could
--     assign themselves to any existing client and clients_guest would then show it.
--   * guest_spots: a guest may accept an invitation, which is an UPDATE of their own row.
--     RLS cannot limit which columns change or to what, so a guest could re-confirm a
--     cancelled spot, stretch ends_on, or insert a confirmed spot, and GuestAccessActive
--     would grant access.
-- Only staff write these freely. Everything else a guest tries is refused with SQLSTATE
-- 42501, the code a row-level security refusal has.
--
-- These are triggers, not SECURITY DEFINER functions (planning ruling 1): every function
-- is SECURITY INVOKER plpgsql owned by app_owner. It reads app.role through
-- public.app_is_staff() and reads clients under the caller's own policies. Names are
-- schema-qualified so the caller's search_path cannot redirect them.
--
-- "Created in the same transaction" is tested as clients.created_at = now(). now() is the
-- transaction's start time, and created_at defaults to it. A guard stops anyone but staff
-- choosing created_at on insert or changing it on update, so for a client a guest wrote
-- this test is exact. The other candidate, comparing xmin with pg_current_xact_id()::xid,
-- was checked on Postgres 18 and rejected:
--   * a client inserted under a savepoint has the subtransaction's xid, so a legitimate
--     create would be refused;
--   * any UPDATE writes a new row version whose xmin is the current transaction. A guest
--     who has just assigned themselves can see and update the client, which would make
--     an old client look new.
--
-- The client_artists check is a DEFERRABLE INITIALLY DEFERRED constraint trigger, because
-- the assignment is inserted before its client. It runs at COMMIT. app.role is
-- transaction-local, so it is still set at that point.
--
-- Being deferred, it leaves a window inside the transaction: between a guest's
-- client_artists insert and COMMIT, that row is already visible to the guest, so a read of
-- an existing client in the same transaction would see it before the check refuses the
-- insert at COMMIT. Nothing leaks, since the transaction then rolls back, but only because
-- no API path reads an existing client after a guest-scope insert in the same transaction
-- (Create inserts the assignment and then the new client; nothing else). None may be added.
-- (Comment added after the migration was written; nothing is deployed, and goose keeps no
-- checksum, so the file still applies as before. Final review M3.)
--
-- The guest_spots trigger runs AFTER the row is written, not BEFORE. A guest's write to
-- another guest's spot is then still refused first by row-level security (TestGuestStance
-- (a)), which runs before the AFTER trigger.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION client_artists_guest_insert_guard() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF public.app_is_staff() THEN
        RETURN NULL;
    END IF;
    -- Read under the caller's policies: the guest sees the client through this very row.
    IF NOT EXISTS (
        SELECT 1 FROM public.clients c
        WHERE c.tenant_id = NEW.tenant_id AND c.id = NEW.client_id AND c.created_at = now()
    ) THEN
        RAISE EXCEPTION 'a guest may only be assigned to a client created in the same transaction'
            USING ERRCODE = '42501';
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION client_artists_guest_change_guard() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF NOT public.app_is_staff() THEN
        RAISE EXCEPTION 'only staff may change or remove client assignments'
            USING ERRCODE = '42501';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION clients_created_at_guard() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF public.app_is_staff() THEN
        RETURN NEW;
    END IF;
    IF (TG_OP = 'INSERT' AND NEW.created_at IS DISTINCT FROM now())
        OR (TG_OP = 'UPDATE' AND NEW.created_at IS DISTINCT FROM OLD.created_at) THEN
        RAISE EXCEPTION 'only staff may set clients.created_at'
            USING ERRCODE = '42501';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION guest_spots_guest_guard() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF public.app_is_staff() THEN
        RETURN NULL;
    END IF;
    -- The one write a guest makes: accepting, invited to confirmed, nothing else changed.
    -- Comparing the rows minus status also covers columns added later.
    IF TG_OP = 'UPDATE'
        AND OLD.status = 'invited' AND NEW.status = 'confirmed'
        AND to_jsonb(NEW) - 'status' = to_jsonb(OLD) - 'status' THEN
        RETURN NULL;
    END IF;
    RAISE EXCEPTION 'a guest may only accept an invited spot'
        USING ERRCODE = '42501';
END
$$;
-- +goose StatementEnd

ALTER FUNCTION client_artists_guest_insert_guard() OWNER TO app_owner;
ALTER FUNCTION client_artists_guest_change_guard() OWNER TO app_owner;
ALTER FUNCTION clients_created_at_guard() OWNER TO app_owner;
ALTER FUNCTION guest_spots_guest_guard() OWNER TO app_owner;

CREATE CONSTRAINT TRIGGER client_artists_guest_insert
    AFTER INSERT ON client_artists
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION client_artists_guest_insert_guard();

-- A guest has no API path that deletes a client. If one appears, its ON DELETE CASCADE
-- into client_artists is refused here too, which is the safe side.
CREATE TRIGGER client_artists_guest_change
    BEFORE UPDATE OR DELETE ON client_artists
    FOR EACH ROW EXECUTE FUNCTION client_artists_guest_change_guard();

CREATE TRIGGER clients_created_at
    BEFORE INSERT OR UPDATE ON clients
    FOR EACH ROW EXECUTE FUNCTION clients_created_at_guard();

CREATE TRIGGER guest_spots_guest
    AFTER INSERT OR UPDATE OR DELETE ON guest_spots
    FOR EACH ROW EXECUTE FUNCTION guest_spots_guest_guard();

-- +goose Down
DROP TRIGGER guest_spots_guest ON guest_spots;
DROP TRIGGER clients_created_at ON clients;
DROP TRIGGER client_artists_guest_change ON client_artists;
DROP TRIGGER client_artists_guest_insert ON client_artists;
DROP FUNCTION guest_spots_guest_guard();
DROP FUNCTION clients_created_at_guard();
DROP FUNCTION client_artists_guest_change_guard();
DROP FUNCTION client_artists_guest_insert_guard();
