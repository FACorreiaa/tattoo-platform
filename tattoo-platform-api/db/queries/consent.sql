-- Queries for consent records and unsubscribe tokens.
--
-- consents is a tenant table: call those queries inside rls.WithTenant, whose scope decides
-- which rows exist. unsubscribe_tokens is global (00012_consent.sql) and holds ids only:
-- GetUnsubscribeToken runs in rls.Global, before the tenant is known;
-- InsertUnsubscribeToken and UseUnsubscribeToken run inside the studio's WithTenant
-- transaction (the campaign send job's, the unsubscribe's).
--
-- A client's current consent for a channel is its latest row by created_at, then id.
-- CurrentClientConsents and CurrentClientConsent are the reads to reuse; an audience query
-- applies the same rule (DISTINCT ON, ordered by created_at DESC, id DESC).

-- name: InsertConsent :one
-- tenant_id is passed explicitly; the policy's WITH CHECK rejects any other tenant's id.
-- recorded_by is null for a withdrawal through an unsubscribe link.
INSERT INTO consents (tenant_id, client_id, channel, status, proof, wording_version, recorded_by)
VALUES (@tenant_id, @client_id, @channel, @status, @proof, @wording_version, @recorded_by)
RETURNING *;

-- name: CurrentClientConsents :many
-- Email and whatsapp only: the insights consent (00015) is the visitor's own, read through
-- LatestInsightsConsent, and is not part of the consent feature's contract.
-- The client's current consent per channel: its latest row for each channel it has one
-- for. A channel with no row has no consent.
SELECT DISTINCT ON (channel) *
FROM consents
WHERE client_id = @client_id AND channel IN ('email', 'whatsapp')
ORDER BY channel, created_at DESC, id DESC;

-- name: CurrentClientConsent :one
-- The client's current consent for one channel. No row means none was ever recorded.
SELECT *
FROM consents
WHERE client_id = @client_id AND channel = @channel
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: ListClientConsents :many
-- The client's consent history, newest first.
SELECT *
FROM consents
WHERE client_id = @client_id AND channel IN ('email', 'whatsapp')
ORDER BY created_at DESC, id DESC;

-- name: InsertUnsubscribeToken :exec
-- Mint with token.New and store only the hash. The foreign key keeps the client in
-- studio_id's studio.
INSERT INTO unsubscribe_tokens (token_hash, studio_id, client_id, channel)
VALUES (@token_hash, @studio_id, @client_id, @channel);

-- name: GetUnsubscribeToken :one
-- Resolves a token hash to its studio, client and channel, with the studio's name, before
-- the tenant is known (rls.Global). Both tables are global.
SELECT u.studio_id, u.client_id, u.channel, t.name AS studio_name
FROM unsubscribe_tokens u
JOIN tenants t ON t.id = u.studio_id
WHERE u.token_hash = @token_hash;

-- name: UseUnsubscribeToken :one
-- Stamps the first use and locks the token row until the transaction ends, so concurrent
-- unsubscribes through one link run one after the other. Run it first in the transaction,
-- before reading the current consent: under READ COMMITTED the later read then sees what
-- the previous holder of the lock committed.
UPDATE unsubscribe_tokens
SET used_at = coalesce(used_at, now())
WHERE token_hash = @token_hash AND studio_id = @studio_id
RETURNING client_id, channel;
