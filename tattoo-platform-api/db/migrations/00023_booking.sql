-- Public booking (Phase 2c, slice 2, Task 7): the studio's own texts, the private link a
-- visitor follows to their session, and what the public pages need to read the agenda. Two
-- tenant tables in the shape of 00022_agenda.sql (tenant in the primary key and every
-- uniqueness rule, composite foreign keys, ENABLE and FORCE row-level security, the tenant
-- policy and a RESTRICTIVE guest policy).
--
--   * studio_policies: what a client must know before a session, one row per save (planning
--     ruling 7), so that a form can name the very text a client accepted. The highest
--     version is the one in force. An empty text, and age 0, say nothing. app_runtime has no
--     UPDATE or DELETE. Guest stance: denied.
--   * appointment_links: the private links to a session (ruling 8), by the SHA-256 of their
--     token; the token itself is never stored. The slug names the studio first, so this is
--     no global table, as intake_sessions is none. A link lives as long as its session is
--     readable by it (agenda.linkLife), and goes with the session. Guest stance: denied.
--
-- appointments also gets DELETE, for one use: the purge of old requests that never became a
-- client's (ruling R31), whose contact details may not stay for ever. appointments_delete
-- leaves it to the system role. It is RESTRICTIVE, so it narrows the tenant and the guest
-- policy and grants nothing by itself: for staff and guests a DELETE still finds no row.
-- Erasing a client still takes their sessions, whoever does it: a foreign key's cascade runs
-- as the table's owner, outside row-level security.
--
-- And it gets three columns. requested_at is when a visitor asked for the session, by the API's
-- clock, and NULL for one that staff booked: a contact may ask only so often (ruling R36), and
-- what staff book must not count, or the refusal would say that the studio knows the contact.
-- decline_message is what staff write to a client whose request they decline. The mail that
-- says it is a job, whose arguments are readable by anyone with the database, so it waits here;
-- and it stays, because a client with no email is told by hand, whenever staff open the text.
-- It goes with its request. client_mail_revision is the revision the session had when the last
-- mail to its client was queued (ruling R39), NULL for none: only that mail is still sent, so a
-- later mail replaces one that waits, and a change made without a mail does not.
--
-- Three indexes: an artist's time off, which every reading of their free slots needs; the
-- sessions still waiting for an outcome, which the agenda lists with no range of days; and what
-- visitors asked for by when, or counting a contact's requests of the last day would read all
-- the studio's sessions. The requests still open need none: appointments_no_overlap finds them.
--
-- Additive for the image that is still running: two new tables, three indexes, three
-- nullable columns it never reads, and a privilege it does not use.

-- +goose Up
CREATE TABLE studio_policies (
    tenant_id    uuid NOT NULL REFERENCES tenants (id),
    version      int NOT NULL CHECK (version >= 1),
    -- Plain texts with "\n" line breaks.
    deposit      text NOT NULL DEFAULT '' CHECK (char_length(deposit) <= 2000),
    cancellation text NOT NULL DEFAULT '' CHECK (char_length(cancellation) <= 2000),
    min_age      smallint NOT NULL DEFAULT 0 CHECK (min_age BETWEEN 0 AND 99),
    pre_care     text NOT NULL DEFAULT '' CHECK (char_length(pre_care) <= 2000),
    aftercare    text NOT NULL DEFAULT '' CHECK (char_length(aftercare) <= 2000),
    created_by   uuid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, version)
);

ALTER TABLE studio_policies ENABLE ROW LEVEL SECURITY;
ALTER TABLE studio_policies FORCE ROW LEVEL SECURITY;

CREATE POLICY studio_policies_tenant ON studio_policies
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY studio_policies_guest ON studio_policies
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

-- The default privileges of 00001 grant all four; take back what a table does not need.
GRANT SELECT, INSERT ON studio_policies TO app_runtime;
REVOKE UPDATE, DELETE ON studio_policies FROM app_runtime;

CREATE TABLE appointment_links (
    tenant_id      uuid NOT NULL REFERENCES tenants (id),
    token_hash     bytea NOT NULL,
    appointment_id uuid NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, token_hash),
    FOREIGN KEY (tenant_id, appointment_id) REFERENCES appointments (tenant_id, id) ON DELETE CASCADE
);

-- A session's links, which deleting the session deletes.
CREATE INDEX appointment_links_appointment ON appointment_links (tenant_id, appointment_id);

ALTER TABLE appointment_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE appointment_links FORCE ROW LEVEL SECURITY;

CREATE POLICY appointment_links_tenant ON appointment_links
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

CREATE POLICY appointment_links_guest ON appointment_links
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());

GRANT SELECT, INSERT, DELETE ON appointment_links TO app_runtime;
REVOKE UPDATE ON appointment_links FROM app_runtime;

-- The policy comes before the privilege it narrows.
CREATE POLICY appointments_delete ON appointments
    AS RESTRICTIVE
    FOR DELETE
    USING (app_current_role() = 'system');
GRANT DELETE ON appointments TO app_runtime;

ALTER TABLE appointments
    ADD COLUMN requested_at timestamptz,
    ADD COLUMN decline_message text CHECK (char_length(decline_message) BETWEEN 1 AND 500),
    ADD COLUMN client_mail_revision int;

CREATE INDEX busy_blocks_artist ON busy_blocks (tenant_id, artist_user_id, starts_at);
CREATE INDEX appointments_without_outcome ON appointments (tenant_id, ends_at) WHERE status = 'confirmed';
CREATE INDEX appointments_requested ON appointments (tenant_id, requested_at) WHERE requested_at IS NOT NULL;

-- +goose Down
DROP INDEX appointments_requested;
DROP INDEX appointments_without_outcome;
DROP INDEX busy_blocks_artist;
ALTER TABLE appointments DROP COLUMN client_mail_revision, DROP COLUMN decline_message, DROP COLUMN requested_at;
REVOKE DELETE ON appointments FROM app_runtime;
DROP POLICY appointments_delete ON appointments;
DROP TABLE appointment_links;
DROP TABLE studio_policies;
