-- Queries for the VIP ledger, tiers and scores. Every table here is a tenant table: call
-- these inside rls.WithTenant, whose scope decides which rows exist. tenants is global,
-- and ListTenantIDs alone reads it.

-- name: ClientReferrer :one
-- The referrer of the client, or null. No row means the scope does not see the client.
SELECT referred_by_client_id FROM clients WHERE id = @id;

-- name: InsertClientEvent :one
-- tenant_id is passed explicitly; the policy's WITH CHECK rejects any other tenant's id.
INSERT INTO client_events (tenant_id, client_id, kind, value_cents, occurred_at, voids_event_id, note, created_by)
VALUES (@tenant_id, @client_id, @kind, @value_cents, @occurred_at, @voids_event_id, @note, @created_by)
RETURNING *;

-- name: VoidClientEvents :execrows
-- Voids those of @event_ids that are this client's events and not voided yet, by hand or
-- otherwise: a second void must not fail, or it would abort the caller's transaction.
INSERT INTO client_events (tenant_id, client_id, kind, occurred_at, voids_event_id, created_by)
SELECT e.tenant_id, e.client_id, 'void', @occurred_at, e.id, sqlc.narg(created_by)::uuid
FROM client_events e
WHERE e.client_id = @client_id AND e.id = ANY(@event_ids::uuid[]) AND e.kind <> 'void'
ON CONFLICT (tenant_id, voids_event_id) WHERE voids_event_id IS NOT NULL DO NOTHING;

-- name: DeleteUnseededClientEvents :execrows
-- For the demo seed only: deletes every event the seed did not write, that is every row
-- with an author or without a note of the form seed:<n>. Void rows have no note, so they
-- go too, in the same statement as any event they name (the self-referencing foreign key
-- is checked at the end of the statement). app_runtime may not delete events; the seed
-- runs as app_owner.
DELETE FROM client_events
WHERE created_by IS NOT NULL OR note IS NULL OR note NOT LIKE 'seed:%';

-- name: UpdateSeedClientEvent :execrows
-- For the demo seed only: puts the seed's event @note back on its client, kind, value and
-- date. No row: the seed has not written it yet, and inserts it.
UPDATE client_events
SET client_id = @client_id,
    kind = @kind,
    value_cents = @value_cents,
    occurred_at = @occurred_at
WHERE note = @note AND created_by IS NULL AND kind <> 'void';

-- name: GetClientEvent :one
-- One event of one client, its author, and whether a void names it. client_id is matched
-- too: the foreign keys only keep an event and its void in the same studio.
SELECT e.id, e.kind, e.created_by,
       EXISTS (SELECT 1 FROM client_events v
               WHERE v.tenant_id = e.tenant_id AND v.voids_event_id = e.id AND v.client_id = e.client_id)::bool AS voided
FROM client_events e
WHERE e.client_id = @client_id AND e.id = @id;

-- name: ListClientEvents :many
-- A client's ledger for display, newest first: every event but the void rows, each
-- marked when a void names it.
SELECT e.id, e.kind, e.value_cents, e.occurred_at, e.note,
       EXISTS (SELECT 1 FROM client_events v
               WHERE v.tenant_id = e.tenant_id AND v.voids_event_id = e.id AND v.client_id = e.client_id)::bool AS voided
FROM client_events e
WHERE e.client_id = @client_id AND e.kind <> 'void'
ORDER BY e.occurred_at DESC, e.created_at DESC, e.id;

-- name: CountedClientEvents :many
-- The events that can count towards a client's score: not void rows and not voided.
-- vip.Compute applies the window.
SELECT e.kind, e.value_cents, e.occurred_at
FROM client_events e
WHERE e.client_id = @client_id AND e.kind <> 'void'
  AND NOT EXISTS (SELECT 1 FROM client_events v
                  WHERE v.tenant_id = e.tenant_id AND v.voids_event_id = e.id AND v.client_id = e.client_id)
ORDER BY e.occurred_at;

-- name: ReferralSessionDates :many
-- For each client the given client referred, the time of its latest session that is not
-- voided (planning decision 4: a referral converts with a session). vip.Compute applies
-- the window.
SELECT max(e.occurred_at)::timestamptz AS last_session
FROM clients r
JOIN client_events e ON e.tenant_id = r.tenant_id AND e.client_id = r.id
WHERE r.referred_by_client_id = @referrer_id AND e.kind = 'session'
  AND NOT EXISTS (SELECT 1 FROM client_events v
                  WHERE v.tenant_id = e.tenant_id AND v.voids_event_id = e.id AND v.client_id = e.client_id)
GROUP BY r.id
ORDER BY 1;

-- name: LockClientScore :exec
-- Serialises the recomputes of one client until the transaction ends, so a slow early
-- job cannot overwrite a later one. Take it before reading the ledger.
SELECT pg_advisory_xact_lock(hashtextextended('vip.client_score:' || CAST(@tenant_id::uuid AS text) || ':' || CAST(@client_id::uuid AS text), 0));

-- name: UpsertClientScore :exec
INSERT INTO client_scores (tenant_id, client_id, score, tier_id, components, computed_at)
VALUES (@tenant_id, @client_id, @score, @tier_id, @components, @computed_at)
ON CONFLICT (tenant_id, client_id) DO UPDATE
SET score = EXCLUDED.score,
    tier_id = EXCLUDED.tier_id,
    components = EXCLUDED.components,
    computed_at = EXCLUDED.computed_at;

-- name: GetClientScore :one
SELECT * FROM client_scores WHERE client_id = @client_id;

-- name: GetClientScoreWithTier :one
-- A client's score with its tier's rank and name, null when it has no tier. No row: the
-- client has not been scored yet.
SELECT s.score, s.components, s.computed_at, t.rank AS tier_rank, t.name AS tier_name
FROM client_scores s
LEFT JOIN vip_tiers t ON t.tenant_id = s.tenant_id AND t.id = s.tier_id
WHERE s.client_id = @client_id;

-- name: VipRanking :many
-- The top 20 clients by score, ties by name then id. A client not scored yet counts as 0.
-- With @tattooed, only clients with at least one counted session (components.sessions,
-- in the 24-month window). components is null for a client not scored yet.
SELECT c.id, c.name, coalesce(s.score, 0)::int AS score, s.components,
       t.rank AS tier_rank, t.name AS tier_name
FROM clients c
LEFT JOIN client_scores s ON s.tenant_id = c.tenant_id AND s.client_id = c.id
LEFT JOIN vip_tiers t ON t.tenant_id = s.tenant_id AND t.id = s.tier_id
WHERE NOT @tattooed::bool OR coalesce((s.components ->> 'sessions')::int, 0) >= 1
ORDER BY coalesce(s.score, 0) DESC, c.name, c.id
LIMIT 20;

-- name: VipTierCounts :many
-- Every tier, by rank, with how many clients hold it; a tier nobody holds counts 0.
SELECT t.rank, t.name, count(s.client_id)::int AS clients
FROM vip_tiers t
LEFT JOIN client_scores s ON s.tenant_id = t.tenant_id AND s.tier_id = t.id
GROUP BY t.tenant_id, t.id
ORDER BY t.rank;

-- name: CountUntieredClients :one
-- Clients with no tier: below the lowest tier, or not scored yet.
SELECT count(*)::int AS untiered
FROM clients c
LEFT JOIN client_scores s ON s.tenant_id = c.tenant_id AND s.client_id = c.id
WHERE s.tier_id IS NULL;

-- name: ListVipTiers :many
SELECT * FROM vip_tiers ORDER BY rank;

-- name: InsertVipTier :exec
-- ON CONFLICT DO NOTHING: two concurrent EnsureDefaultTiers calls insert the defaults once.
INSERT INTO vip_tiers (tenant_id, rank, name, min_score, discount_pct, perks)
VALUES (@tenant_id, @rank, @name, @min_score, @discount_pct, @perks)
ON CONFLICT DO NOTHING;

-- name: LockVipTiers :exec
-- Serialises replacing a studio's tiers until the transaction ends, so two replaces do
-- not interleave their upserts.
SELECT pg_advisory_xact_lock(hashtextextended('vip.tiers:' || CAST(@tenant_id::uuid AS text), 0));

-- name: UpsertVipTier :one
-- Replaces the tier at @rank, keeping its id, or adds it. Campaign drafts hold tier ids,
-- so a tier edit must not change them.
INSERT INTO vip_tiers (tenant_id, rank, name, min_score, discount_pct, perks)
VALUES (@tenant_id, @rank, @name, @min_score, @discount_pct, @perks)
ON CONFLICT (tenant_id, rank) DO UPDATE
SET name = EXCLUDED.name,
    min_score = EXCLUDED.min_score,
    discount_pct = EXCLUDED.discount_pct,
    perks = EXCLUDED.perks
RETURNING *;

-- name: DeleteVipTiersAbove :exec
-- Removes the tiers ranked above @rank. Scores holding one lose their tier (SET NULL)
-- until the recompute.
DELETE FROM vip_tiers WHERE rank > @rank;

-- name: CreateVipTier :one
INSERT INTO vip_tiers (tenant_id, rank, name, min_score, discount_pct, perks)
VALUES (@tenant_id, @rank, @name, @min_score, @discount_pct, @perks)
RETURNING *;

-- name: ListClientIDs :many
SELECT id FROM clients ORDER BY id;

-- name: ListTenantIDs :many
-- tenants is global: call inside rls.Global or GlobalJobs.
SELECT id FROM tenants ORDER BY id;
