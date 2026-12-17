-- Polls with named voters (Phase 2d, Task 7). Three tenant tables in the shape of
-- 00002_clients.sql (tenant in the primary key and every uniqueness rule, ENABLE and FORCE
-- row-level security, the tenant policy, a RESTRICTIVE guest policy). All three are guest
-- DENIED: a poll's results name the studio's clients and followers.
--
--   * polls: a question, a state (draft -> open -> closed) and an optional closes_at.
--   * poll_options: 2 to 6 per poll (the service enforces the count), each with a position
--     and optionally a style the option stands for.
--   * poll_votes: one per client, or per Instagram handle, per poll. A vote has a client_id,
--     a voter_handle, or both (a handle that matched a client). The two unique indexes treat
--     NULLs as distinct, so a vote with no client or no handle never collides on that side.
--     The foreign key into clients cascades: erasing a client erases their votes.
--     cast_via says how the vote was cast: 'link' (a live personal link, so the voter is
--     proven) or 'handle' (a typed Instagram handle, which anyone can type). A handle vote
--     never overwrites a link vote.
--
-- Slice 2 owns post_styles and post_view_daily (they reference Phase 2a's posts): 00017.

-- +goose Up
CREATE TABLE polls (
    tenant_id  uuid NOT NULL REFERENCES tenants (id),
    id         uuid NOT NULL DEFAULT gen_random_uuid(),
    question   text NOT NULL CHECK (char_length(question) BETWEEN 1 AND 200),
    state      text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'open', 'closed')),
    closes_at  timestamptz,
    created_by uuid NOT NULL REFERENCES users (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id)
);

CREATE TABLE poll_options (
    tenant_id uuid NOT NULL REFERENCES tenants (id),
    poll_id   uuid NOT NULL,
    id        uuid NOT NULL DEFAULT gen_random_uuid(),
    label     text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 80),
    position  smallint NOT NULL,
    style_id  uuid,
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, poll_id, id),
    FOREIGN KEY (tenant_id, poll_id) REFERENCES polls (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, style_id) REFERENCES styles (tenant_id, id)
);

CREATE INDEX poll_options_poll ON poll_options (tenant_id, poll_id, position);
CREATE INDEX poll_options_style ON poll_options (tenant_id, style_id) WHERE style_id IS NOT NULL;

CREATE TABLE poll_votes (
    tenant_id    uuid NOT NULL REFERENCES tenants (id),
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    poll_id      uuid NOT NULL,
    option_id    uuid NOT NULL,
    client_id    uuid,
    voter_handle text CHECK (voter_handle ~ '^[a-z0-9._]{1,30}$'),
    voter_name   text CHECK (char_length(voter_name) BETWEEN 1 AND 80),
    cast_via     text NOT NULL CHECK (cast_via IN ('link', 'handle')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    CHECK (client_id IS NOT NULL OR voter_handle IS NOT NULL),
    UNIQUE (tenant_id, poll_id, client_id),
    UNIQUE (tenant_id, poll_id, voter_handle),
    FOREIGN KEY (tenant_id, poll_id) REFERENCES polls (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, poll_id, option_id) REFERENCES poll_options (tenant_id, poll_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE
);

CREATE INDEX poll_votes_option ON poll_votes (tenant_id, option_id);
CREATE INDEX poll_votes_client ON poll_votes (tenant_id, client_id) WHERE client_id IS NOT NULL;
CREATE INDEX poll_votes_handle ON poll_votes (tenant_id, voter_handle) WHERE voter_handle IS NOT NULL;

ALTER TABLE polls ENABLE ROW LEVEL SECURITY;
ALTER TABLE polls FORCE ROW LEVEL SECURITY;
CREATE POLICY polls_tenant ON polls
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);
CREATE POLICY polls_guest ON polls
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());
GRANT SELECT, INSERT, UPDATE, DELETE ON polls TO app_runtime;

ALTER TABLE poll_options ENABLE ROW LEVEL SECURITY;
ALTER TABLE poll_options FORCE ROW LEVEL SECURITY;
CREATE POLICY poll_options_tenant ON poll_options
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);
CREATE POLICY poll_options_guest ON poll_options
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());
GRANT SELECT, INSERT, UPDATE, DELETE ON poll_options TO app_runtime;

ALTER TABLE poll_votes ENABLE ROW LEVEL SECURITY;
ALTER TABLE poll_votes FORCE ROW LEVEL SECURITY;
CREATE POLICY poll_votes_tenant ON poll_votes
    FOR ALL
    USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);
CREATE POLICY poll_votes_guest ON poll_votes
    AS RESTRICTIVE
    FOR ALL
    USING (app_is_staff())
    WITH CHECK (app_is_staff());
GRANT SELECT, INSERT, UPDATE, DELETE ON poll_votes TO app_runtime;

-- +goose Down
DROP TABLE poll_votes;
DROP TABLE poll_options;
DROP TABLE polls;
