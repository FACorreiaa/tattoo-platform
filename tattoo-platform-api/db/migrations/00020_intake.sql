-- The public intake (intake plan, Task 1): a visitor with no account describes the tattoo
-- they want and the studio gets a lead. Four tenant tables in the shape of
-- 00017_portfolio.sql (tenant in the primary key and every uniqueness rule, composite
-- foreign keys, ENABLE and FORCE row-level security, the tenant policy and a RESTRICTIVE
-- guest policy), and two new kinds of media.
--
-- Guest stance: denied on all four (planning ruling 4; guest routing comes later).
--
--   * intake_rules: what a studio will not take, the budgets its form offers and its own
--     privacy text, one row per studio. A studio without a row has the column defaults.
--     Never deleted.
--   * intake_sessions: a visitor's draft, found by the SHA-256 of its token. The two
--     counters are upload slots, nine of each, taken before the presign and never given
--     back: a lead has at most three references and one croqui, the rest are swaps and
--     retries. Deleted on submit, and by the sweep once expired.
--   * intakes: a submitted intake, which is the lead. It is archived, never deleted by the
--     app; erasing a client takes their leads with it (ON DELETE CASCADE). The contact
--     CHECKs are those of clients (00008), so a lead can become a client, and a lead names
--     a client or else carries a name and a phone or Instagram handle.
--   * intake_assets: a lead's images. A row is written once. A media is in at most one
--     lead, and a media in a lead cannot be deleted (no cascade on that foreign key).
--   * media: gains the kinds reference and croqui, a visitor's uploads. They have no user
--     (created_by is NULL exactly for them, so media_guest hides them from guests), they
--     carry the intake session that made them (no foreign key: sessions are deleted), and
--     they are at most 10 MiB.
--
-- Additive for the image that is still running: four new tables, one new nullable column,
-- a wider kind CHECK and a created_by that may be NULL, which that image reads only on
-- media it lists, and no intake media exist before this release.
--
-- Down fails while intake media exist, rather than deleting them; remove them by hand
-- first if that is intended.

-- +goose Up
CREATE TABLE intake_rules (
    tenant_id            uuid PRIMARY KEY REFERENCES tenants (id),
    excluded_style_ids   uuid[] NOT NULL DEFAULT '{}',
    excluded_zones       text[] NOT NULL DEFAULT '{}',
    accepts_cover_ups    bool NOT NULL DEFAULT true,
    min_session_cents    int NOT NULL DEFAULT 0 CHECK (min_session_cents BETWEEN 0 AND 1000000),
    reply_days           smallint CHECK (reply_days BETWEEN 1 AND 30),
    -- Empty: the form offers its own amounts.
    budget_options_cents int[] NOT NULL DEFAULT '{}',
    -- NULL: none. Plain text with "\n" line breaks.
    privacy_text         text CHECK (char_length(privacy_text) BETWEEN 1 AND 5000),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    -- None, or 2 to 4 amounts, each larger than the one before, none under the minimum. An
    -- amount that is not there reads as NULL.
    CONSTRAINT intake_rules_budget_options CHECK (
        cardinality(budget_options_cents) = 0
        OR (cardinality(budget_options_cents) BETWEEN 2 AND 4
            AND array_position(budget_options_cents, NULL) IS NULL
            AND budget_options_cents[1] >= greatest(min_session_cents, 1)
            AND budget_options_cents[1] < budget_options_cents[2]
            AND coalesce(budget_options_cents[2] < budget_options_cents[3], true)
            AND coalesce(budget_options_cents[3] < budget_options_cents[4], true)
            AND 10000000 >= ALL (budget_options_cents)))
);

ALTER TABLE intake_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE intake_rules FORCE ROW LEVEL SECURITY;

CREATE POLICY intake_rules_tenant ON intake_rules
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY intake_rules_guest ON intake_rules
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

-- The default privileges of 00001 grant all four; take back what a table does not need.
GRANT SELECT, INSERT, UPDATE ON intake_rules TO app_runtime;
REVOKE DELETE ON intake_rules FROM app_runtime;

CREATE TABLE intake_sessions (
    tenant_id         uuid NOT NULL REFERENCES tenants (id),
    id                uuid NOT NULL DEFAULT gen_random_uuid(),
    token_hash        bytea NOT NULL,
    reference_uploads smallint NOT NULL DEFAULT 0 CHECK (reference_uploads <= 9),
    croqui_uploads    smallint NOT NULL DEFAULT 0 CHECK (croqui_uploads <= 9),
    created_at        timestamptz NOT NULL DEFAULT now(),
    expires_at        timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, token_hash)
);

ALTER TABLE intake_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE intake_sessions FORCE ROW LEVEL SECURITY;

CREATE POLICY intake_sessions_tenant ON intake_sessions
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY intake_sessions_guest ON intake_sessions
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON intake_sessions TO app_runtime;

CREATE TABLE intakes (
    tenant_id           uuid NOT NULL REFERENCES tenants (id),
    id                  uuid NOT NULL DEFAULT gen_random_uuid(),
    status              text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'replied', 'booked', 'archived')),
    client_id           uuid,
    name                text CHECK (char_length(name) BETWEEN 1 AND 80),
    phone_e164          text CONSTRAINT intakes_phone_e164 CHECK (phone_e164 ~ '^\+[1-9][0-9]{6,14}$'),
    instagram_handle    text CONSTRAINT intakes_instagram_handle CHECK (instagram_handle ~ '^[a-z0-9._]{1,30}$'),
    email               text CONSTRAINT intakes_email_normalized CHECK (email = lower(btrim(email))),
    locale              text NOT NULL CHECK (locale IN ('pt-PT', 'en', 'es')),
    source              text CHECK (source IN ('instagram', 'referral', 'walk_in', 'website', 'event', 'other')),
    referrer_name       text CHECK (char_length(referrer_name) <= 80),
    first_tattoo        bool,
    cover_up            bool NOT NULL DEFAULT false,
    style_id            uuid,
    idea                text NOT NULL CHECK (char_length(idea) BETWEEN 1 AND 1000),
    view                text NOT NULL,
    zone                text NOT NULL,
    side                text NOT NULL,
    croqui              jsonb,
    width_cm            numeric(4,1) NOT NULL CHECK (width_cm BETWEEN 1 AND 200),
    height_cm           numeric(4,1) CHECK (height_cm BETWEEN 1 AND 200),
    budget_max_cents    int,
    budget_acknowledged bool NOT NULL,
    preferred_days      text[] NOT NULL DEFAULT '{}',
    availability_note   text CHECK (char_length(availability_note) <= 200),
    mode                text NOT NULL CHECK (mode IN ('form', 'chat')),
    created_at          timestamptz NOT NULL DEFAULT now(),
    status_changed_at   timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    CONSTRAINT intakes_contactable CHECK (
        client_id IS NOT NULL
        OR (name IS NOT NULL AND (phone_e164 IS NOT NULL OR instagram_handle IS NOT NULL))),
    FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, style_id) REFERENCES styles (tenant_id, id)
);

-- The inbox, newest first within a status.
CREATE INDEX intakes_inbox ON intakes (tenant_id, status, created_at DESC, id DESC);
-- A client's leads, which erasing the client deletes.
CREATE INDEX intakes_client ON intakes (tenant_id, client_id) WHERE client_id IS NOT NULL;

ALTER TABLE intakes ENABLE ROW LEVEL SECURITY;
ALTER TABLE intakes FORCE ROW LEVEL SECURITY;

CREATE POLICY intakes_tenant ON intakes
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY intakes_guest ON intakes
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE ON intakes TO app_runtime;
REVOKE DELETE ON intakes FROM app_runtime;

CREATE TABLE intake_assets (
    tenant_id uuid NOT NULL REFERENCES tenants (id),
    intake_id uuid NOT NULL,
    media_id  uuid NOT NULL,
    kind      text NOT NULL CHECK (kind IN ('reference', 'croqui')),
    position  smallint NOT NULL CHECK (position BETWEEN 0 AND 2),
    PRIMARY KEY (tenant_id, intake_id, media_id),
    UNIQUE (tenant_id, media_id),
    FOREIGN KEY (tenant_id, intake_id) REFERENCES intakes (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, media_id) REFERENCES media (tenant_id, id)
);

ALTER TABLE intake_assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE intake_assets FORCE ROW LEVEL SECURITY;

CREATE POLICY intake_assets_tenant ON intake_assets
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY intake_assets_guest ON intake_assets
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT ON intake_assets TO app_runtime;
REVOKE UPDATE, DELETE ON intake_assets FROM app_runtime;

ALTER TABLE media DROP CONSTRAINT media_kind_check;
ALTER TABLE media ADD CONSTRAINT media_kind_check
    CHECK (kind IN ('post', 'logo', 'cover', 'reference', 'croqui'));
ALTER TABLE media ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE media ADD COLUMN intake_session_id uuid;
ALTER TABLE media
    ADD CONSTRAINT media_intake_created_by
        CHECK ((kind IN ('reference', 'croqui')) = (created_by IS NULL)),
    ADD CONSTRAINT media_intake_session
        CHECK ((kind IN ('reference', 'croqui')) = (intake_session_id IS NOT NULL)),
    ADD CONSTRAINT media_intake_bytes
        CHECK (kind NOT IN ('reference', 'croqui') OR bytes <= 10485760);
-- A session's uploads, which a submit reads.
CREATE INDEX media_intake_session_id ON media (tenant_id, intake_session_id)
    WHERE intake_session_id IS NOT NULL;

-- +goose Down
DROP INDEX media_intake_session_id;
DROP INDEX intakes_client;

ALTER TABLE media
    DROP CONSTRAINT media_intake_bytes,
    DROP CONSTRAINT media_intake_session,
    DROP CONSTRAINT media_intake_created_by;
ALTER TABLE media DROP COLUMN intake_session_id;
ALTER TABLE media ALTER COLUMN created_by SET NOT NULL;
ALTER TABLE media DROP CONSTRAINT media_kind_check;
ALTER TABLE media ADD CONSTRAINT media_kind_check CHECK (kind IN ('post', 'logo', 'cover'));

DROP TABLE intake_assets;
DROP TABLE intakes;
DROP TABLE intake_sessions;
DROP TABLE intake_rules;
