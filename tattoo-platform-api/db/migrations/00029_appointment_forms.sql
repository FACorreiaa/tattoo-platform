-- The form a client fills before a session (Phase 2c, slice 5). One tenant table in the shape of
-- 00023_booking.sql (tenant in the primary key, a composite foreign key, ENABLE and FORCE
-- row-level security, the tenant policy and a RESTRICTIVE guest policy).
--
--   * appointment_forms: what the client last said of the tattoo, one row a session, replaced when
--     they send it again. adult can only be true: someone who says they are not 18 leaves no row.
--     policy_version is the version of studio_policies they accepted, 0 when the studio had none,
--     so it has no foreign key. It has no place for health information. A row goes with its
--     session, and is never deleted otherwise. Guest stance: scoped, through the session's artist.
--
-- Additive for the image that is still running: one new table.

-- +goose Up
CREATE TABLE appointment_forms (
    tenant_id      uuid NOT NULL REFERENCES tenants (id),
    appointment_id uuid NOT NULL,
    adult          bool NOT NULL CHECK (adult),
    policy_version int NOT NULL CHECK (policy_version >= 0),
    idea           text CHECK (char_length(idea) BETWEEN 1 AND 1000),
    budget_cents   int CHECK (budget_cents BETWEEN 0 AND 10000000),
    view           text,
    zone           text,
    side           text,
    width_cm       numeric(4,1) CHECK (width_cm BETWEEN 1 AND 200),
    design_notes   text CHECK (char_length(design_notes) BETWEEN 1 AND 1000),
    submitted_at   timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, appointment_id),
    CONSTRAINT appointment_forms_placement CHECK (num_nulls(view, zone, side) IN (0, 3)),
    FOREIGN KEY (tenant_id, appointment_id) REFERENCES appointments (tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE appointment_forms ENABLE ROW LEVEL SECURITY;
ALTER TABLE appointment_forms FORCE ROW LEVEL SECURITY;

CREATE POLICY appointment_forms_tenant ON appointment_forms
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY appointment_forms_guest ON appointment_forms
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM appointments a
        WHERE a.tenant_id = appointment_forms.tenant_id AND a.id = appointment_forms.appointment_id
          AND a.artist_user_id = app_current_user_id())))
    WITH CHECK (app_is_staff() OR (app_current_role() = 'guest' AND EXISTS (
        SELECT 1 FROM appointments a
        WHERE a.tenant_id = appointment_forms.tenant_id AND a.id = appointment_forms.appointment_id
          AND a.artist_user_id = app_current_user_id())));

GRANT SELECT, INSERT, UPDATE ON appointment_forms TO app_runtime;
REVOKE DELETE ON appointment_forms FROM app_runtime;

-- +goose Down
DROP TABLE appointment_forms;
