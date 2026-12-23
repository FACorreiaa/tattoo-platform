-- Queries for polls (00016_polls.sql). Tenant tables: call these inside rls.WithTenant.

-- name: InsertPoll :one
INSERT INTO polls (tenant_id, question, closes_at, created_by)
VALUES (@tenant_id, @question, @closes_at, @created_by)
RETURNING *;

-- name: InsertPollOption :exec
INSERT INTO poll_options (tenant_id, poll_id, label, position, style_id)
VALUES (@tenant_id, @poll_id, @label, @position, @style_id);

-- name: GetPoll :one
SELECT * FROM polls WHERE id = @id;

-- name: GetPollForUpdate :one
-- Locks the poll, so two state changes or an edit and a state change take turns.
SELECT * FROM polls WHERE id = @id FOR UPDATE;

-- name: ListPolls :many
SELECT * FROM polls ORDER BY created_at DESC, id;

-- name: ListAllPollOptions :many
SELECT * FROM poll_options ORDER BY poll_id, position, id;

-- name: ListPollOptions :many
SELECT * FROM poll_options WHERE poll_id = @poll_id ORDER BY position, id;

-- name: UpdateDraftPoll :one
-- No row: the poll is not a draft (or not visible).
UPDATE polls
SET question = @question, closes_at = @closes_at, updated_at = now()
WHERE id = @id AND state = 'draft'
RETURNING *;

-- name: DeletePollOptions :exec
DELETE FROM poll_options WHERE poll_id = @poll_id;

-- name: SetPollState :one
-- No row: the poll is not in state @from_state (or not visible).
UPDATE polls
SET state = @to_state, updated_at = now()
WHERE id = @id AND state = @from_state
RETURNING *;

-- name: PollOptionVotes :many
SELECT o.id, o.label, count(v.id) AS votes
FROM poll_options o
LEFT JOIN poll_votes v ON v.tenant_id = o.tenant_id AND v.option_id = o.id
WHERE o.poll_id = @poll_id
GROUP BY o.id, o.label, o.position
ORDER BY o.position, o.id;

-- name: ListPollVoters :many
SELECT v.option_id, v.client_id, v.voter_handle, v.voter_name, c.name AS client_name
FROM poll_votes v
LEFT JOIN clients c ON c.tenant_id = v.tenant_id AND c.id = v.client_id
WHERE v.poll_id = @poll_id
ORDER BY v.created_at, v.id;

-- name: LockVoter :exec
-- Serialises votes of one voter (a key such as poll id plus client id or handle) until the
-- transaction ends, so a repeat vote cannot race itself into a unique violation.
SELECT pg_advisory_xact_lock(hashtextextended(@key::text, 0));

-- name: FindPollVotes :many
-- A voter's existing votes in a poll: by client, by handle, or both.
SELECT id, cast_via FROM poll_votes
WHERE poll_id = @poll_id
  AND (client_id = sqlc.narg('client_id')::uuid OR voter_handle = sqlc.narg('voter_handle')::text)
ORDER BY created_at, id;

-- name: DeletePollVote :exec
DELETE FROM poll_votes WHERE id = @id;

-- name: InsertPollVote :exec
INSERT INTO poll_votes (tenant_id, poll_id, option_id, client_id, voter_handle, voter_name, cast_via)
VALUES (@tenant_id, @poll_id, @option_id, @client_id, @voter_handle, @voter_name, @cast_via);

-- name: ReplacePollVote :exec
-- A repeat vote: the new option, and whatever identity the repeat adds. A missing name,
-- handle or client keeps what the first vote said.
UPDATE poll_votes
SET option_id    = @option_id,
    client_id    = coalesce(sqlc.narg('client_id')::uuid, client_id),
    voter_handle = coalesce(sqlc.narg('voter_handle')::text, voter_handle),
    voter_name   = coalesce(sqlc.narg('voter_name')::text, voter_name),
    cast_via     = @cast_via,
    updated_at   = now()
WHERE id = @id;

-- name: GetClientByInstagram :one
-- The studio's oldest client with this (normalised) handle.
SELECT * FROM clients WHERE instagram_handle = @handle ORDER BY created_at, id LIMIT 1;

-- name: PollVoterName :one
-- The name a handle voted under in a poll, empty when none; no row: the handle did not vote.
SELECT coalesce(voter_name, '')::text AS name
FROM poll_votes
WHERE poll_id = @poll_id AND voter_handle = @handle;

-- name: PollVoterClient :one
-- The client a handle's vote in a poll is linked to; no row: the vote has none.
SELECT c.*
FROM poll_votes v
JOIN clients c ON c.tenant_id = v.tenant_id AND c.id = v.client_id
WHERE v.poll_id = @poll_id AND v.voter_handle = @handle;

-- name: LinkVotesToClient :execrows
-- Links every unlinked vote with this handle to the client, except in a poll the client
-- already voted in (that vote would break one vote per client).
UPDATE poll_votes v
SET client_id = @client_id, updated_at = now()
WHERE v.voter_handle = @handle
  AND v.client_id IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM poll_votes o WHERE o.poll_id = v.poll_id AND o.client_id = @client_id
  );
