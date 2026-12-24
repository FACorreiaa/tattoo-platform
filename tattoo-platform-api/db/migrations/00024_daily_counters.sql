-- Daily counters for the pilot (plan of 2026-12-24, step 2): what cannot be worked out later
-- if nobody writes it down on the day. Two tenant tables in the shape of 00015's
-- style_view_daily (tenant in the primary key, ENABLE and FORCE row-level security, the tenant
-- policy and a RESTRICTIVE guest policy), and one column.
--
--   * studio_visit_daily: how often the studio's public pages were opened, one counter per
--     page and day: the studio's page, the request form and the booking form. A count and
--     nothing else: no visitor, no address, no cookie. Guest stance: denied.
--   * console_days: the days a studio's own people used the console, one row per person and
--     day. sessions.last_seen_at keeps only the latest time, and moves on public pages too.
--     It says when a named person worked, so it goes after 180 days (purge_expired_auth) and
--     with the person's account. Guest stance: denied; a guest artist's days are not written.
--   * intakes.replied_at: when the studio first answered a request. status_changed_at is
--     overwritten by every later change. NULL: not answered yet, or answered before this
--     migration and moved on since, when the time is lost.
--
-- Days are the studio's calendar days, worked out by the caller.
--
-- Additive for the image that is still running: it never reads any of this. A request it
-- answers during the rollout stays without a replied_at.

-- +goose Up
CREATE TABLE studio_visit_daily (
    tenant_id uuid NOT NULL REFERENCES tenants (id),
    day       date NOT NULL,
    kind      text NOT NULL CHECK (kind IN ('studio_page', 'intake_open', 'booking_open')),
    visits    bigint NOT NULL CHECK (visits > 0),
    PRIMARY KEY (tenant_id, day, kind)
);

ALTER TABLE studio_visit_daily ENABLE ROW LEVEL SECURITY;
ALTER TABLE studio_visit_daily FORCE ROW LEVEL SECURITY;

CREATE POLICY studio_visit_daily_tenant ON studio_visit_daily
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY studio_visit_daily_guest ON studio_visit_daily
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE, DELETE ON studio_visit_daily TO app_runtime;

CREATE TABLE console_days (
    tenant_id uuid NOT NULL REFERENCES tenants (id),
    day       date NOT NULL,
    user_id   uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    PRIMARY KEY (tenant_id, day, user_id)
);

-- The cascade from users finds a person's days through this.
CREATE INDEX console_days_user ON console_days (user_id);

ALTER TABLE console_days ENABLE ROW LEVEL SECURITY;
ALTER TABLE console_days FORCE ROW LEVEL SECURITY;

CREATE POLICY console_days_tenant ON console_days
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY console_days_guest ON console_days
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

-- UPDATE stays: nothing uses it, and the isolation suite proves the policy with it.
GRANT SELECT, INSERT, UPDATE, DELETE ON console_days TO app_runtime;

ALTER TABLE intakes ADD COLUMN replied_at timestamptz;

-- A request that is in 'replied' today got there with its last change. One that was booked or
-- archived since has lost the time of its answer. intakes is FORCE row-level security, which
-- binds app_owner too, so the UPDATE runs once per studio as the system scope (as 00008).
-- +goose StatementBegin
DO $$
DECLARE
    t uuid;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM set_config('app.tenant_id', t::text, true),
                set_config('app.user_id', '', true),
                set_config('app.role', 'system', true);
        UPDATE intakes SET replied_at = status_changed_at WHERE status = 'replied';
    END LOOP;
    PERFORM set_config('app.tenant_id', '', true),
            set_config('app.user_id', '', true),
            set_config('app.role', '', true);
END
$$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE intakes DROP COLUMN replied_at;
DROP TABLE console_days;
DROP TABLE studio_visit_daily;
