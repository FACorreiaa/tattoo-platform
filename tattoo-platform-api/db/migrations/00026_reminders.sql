-- The reminders of a session (Phase 2c, slice 4). One tenant table in the shape of
-- 00023_booking.sql (tenant in the primary key and every uniqueness rule, a composite foreign
-- key, ENABLE and FORCE row-level security, the tenant policy and a RESTRICTIVE guest policy).
--
--   * appointment_reminders: what a client was, or is to be, reminded of. kind is 48 hours or
--     24 hours before the session, or the aftercare once it is over. starts_at is the session's
--     start the reminder was made for: a session that moves gets another, and the old one is no
--     longer sent. The uniqueness rule is what makes each go out once. state is queued while its
--     mail waits, sent, to_send when staff have to send it by hand (the client has no email, or
--     the mail did not go through), done when they did, and skipped when it was not needed any
--     more or staff left it out. A row goes with its session, and is never deleted otherwise: it
--     is what says that the client was told. Guest stance: denied.
--
-- Additive for the image that is still running: one new table.

-- +goose Up
CREATE TABLE appointment_reminders (
    tenant_id      uuid NOT NULL REFERENCES tenants (id),
    id             uuid NOT NULL DEFAULT gen_random_uuid(),
    appointment_id uuid NOT NULL,
    kind           text NOT NULL CHECK (kind IN ('h48', 'h24', 'aftercare')),
    starts_at      timestamptz NOT NULL,
    state          text NOT NULL CHECK (state IN ('queued', 'sent', 'skipped', 'to_send', 'done')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, appointment_id, kind, starts_at),
    FOREIGN KEY (tenant_id, appointment_id) REFERENCES appointments (tenant_id, id) ON DELETE CASCADE
);

-- The ones there is still something to do about: the mails that wait, and the cards.
CREATE INDEX appointment_reminders_open ON appointment_reminders (tenant_id, state) WHERE state IN ('queued', 'to_send');

ALTER TABLE appointment_reminders ENABLE ROW LEVEL SECURITY;
ALTER TABLE appointment_reminders FORCE ROW LEVEL SECURITY;

CREATE POLICY appointment_reminders_tenant ON appointment_reminders
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY appointment_reminders_guest ON appointment_reminders
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, UPDATE ON appointment_reminders TO app_runtime;
REVOKE DELETE ON appointment_reminders FROM app_runtime;

-- +goose Down
DROP TABLE appointment_reminders;
