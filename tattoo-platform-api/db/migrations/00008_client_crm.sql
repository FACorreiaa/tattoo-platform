-- Client CRM: the fields a studio keeps on a client, and the rules for contact details.
--
-- New columns, all nullable but updated_at:
--   * locale: the language to write to the client in, one of the app's three.
--   * source: how the client found the studio.
--   * referred_by_client_id: the client who referred this one, in the same studio. The
--     composite foreign key cannot cross tenants. It is an RI check, which row-level
--     security does not cover, so it would accept a client the writer cannot see:
--     clients.Service checks the referrer in the writer's own scope before writing it.
--   * updated_at: set by clients.Service on every edit.
--
-- The contact CHECKs hold the rules of internal/platform/contact, so a value written
-- around the service is refused too: email trimmed and lowercase (the (tenant_id, email)
-- uniqueness is then case-insensitive), phone in E.164, Instagram handle lowercase
-- without its @.
--
-- Nothing is deployed, so the CHECKs are added VALID. Development databases seeded
-- before this release hold handles with a leading @ (and, in principle, untrimmed or
-- mixed-case emails). They are rewritten first, studio by studio, in the system scope:
-- clients has FORCE ROW LEVEL SECURITY, so the migration role sees no row without a
-- tenant. set_config(..., true) is local to this migration's transaction.

-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE
    t uuid;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('app.tenant_id', t::text, true),
                set_config('app.user_id', '', true),
                set_config('app.role', 'system', true);
        UPDATE clients
        SET email            = lower(btrim(email)),
            instagram_handle = lower(regexp_replace(btrim(instagram_handle), '^@', ''))
        WHERE email IS DISTINCT FROM lower(btrim(email))
           OR instagram_handle IS DISTINCT FROM lower(regexp_replace(btrim(instagram_handle), '^@', ''));
    END LOOP;
    PERFORM set_config('app.tenant_id', '', true),
            set_config('app.user_id', '', true),
            set_config('app.role', '', true);
END
$$;
-- +goose StatementEnd

ALTER TABLE clients
    ADD COLUMN locale text CHECK (locale IN ('pt-PT', 'en', 'es')),
    ADD COLUMN source text CHECK (source IN ('instagram', 'referral', 'walk_in', 'website', 'event', 'other')),
    ADD COLUMN referred_by_client_id uuid,
    ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now(),
    ADD CONSTRAINT clients_referred_by_fkey
        FOREIGN KEY (tenant_id, referred_by_client_id) REFERENCES clients (tenant_id, id),
    ADD CONSTRAINT clients_email_normalized CHECK (email = lower(btrim(email))),
    ADD CONSTRAINT clients_phone_e164 CHECK (phone_e164 ~ '^\+[1-9][0-9]{6,14}$'),
    ADD CONSTRAINT clients_instagram_handle CHECK (instagram_handle ~ '^[a-z0-9._]{1,30}$');

-- +goose Down
ALTER TABLE clients
    DROP CONSTRAINT clients_instagram_handle,
    DROP CONSTRAINT clients_phone_e164,
    DROP CONSTRAINT clients_email_normalized,
    DROP CONSTRAINT clients_referred_by_fkey,
    DROP COLUMN updated_at,
    DROP COLUMN referred_by_client_id,
    DROP COLUMN source,
    DROP COLUMN locale;
