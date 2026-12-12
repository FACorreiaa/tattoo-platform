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

-- name: GetClientEvent :one
-- One event of one client, and whether a void names it. client_id is matched too: the
-- foreign keys only keep an event and its void in the same studio.
SELECT e.id, e.kind,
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

-- name: ListVipTiers :many
SELECT * FROM vip_tiers ORDER BY rank;

-- name: InsertVipTier :exec
-- ON CONFLICT DO NOTHING: two concurrent EnsureDefaultTiers calls insert the defaults once.
INSERT INTO vip_tiers (tenant_id, rank, name, min_score, discount_pct, perks)
VALUES (@tenant_id, @rank, @name, @min_score, @discount_pct, @perks)
ON CONFLICT DO NOTHING;

-- name: CreateVipTier :one
INSERT INTO vip_tiers (tenant_id, rank, name, min_score, discount_pct, perks)
VALUES (@tenant_id, @rank, @name, @min_score, @discount_pct, @perks)
RETURNING *;

-- name: ListClientIDs :many
SELECT id FROM clients ORDER BY id;

-- name: ListTenantIDs :many
-- tenants is global: call inside rls.Global or GlobalJobs.
SELECT id FROM tenants ORDER BY id;
