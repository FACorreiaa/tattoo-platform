-- magic_links and sessions are global tables (AGENTS.md §3): no tenant_id, no RLS, read
-- through rls.Global. sessions.active_tenant_id is deliberately not called tenant_id:
-- the RLS meta-test treats every tenant_id column as a tenant table, and a session is
-- not tenant data. The active tenant is re-checked against memberships on every request.
--
-- Only SHA-256 hashes of tokens are stored. The raw token exists in the email link or
-- the cookie and nowhere else, so a database leak yields no usable credential.

-- +goose Up
CREATE TABLE magic_links (
    token_hash bytea PRIMARY KEY CHECK (length(token_hash) = 32),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- The rate limit counts a user's links in the last hour.
CREATE INDEX magic_links_user_created ON magic_links (user_id, created_at);

CREATE TABLE sessions (
    token_hash       bytea PRIMARY KEY CHECK (length(token_hash) = 32),
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    active_tenant_id uuid REFERENCES tenants (id) ON DELETE SET NULL,
    expires_at       timestamptz NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    last_seen_at     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX sessions_user ON sessions (user_id);

-- Default privileges from 00001 already cover this; the explicit grant keeps the
-- migration correct on its own.
GRANT SELECT, INSERT, UPDATE, DELETE ON magic_links, sessions TO app_runtime;

-- +goose Down
DROP TABLE sessions;
DROP TABLE magic_links;
