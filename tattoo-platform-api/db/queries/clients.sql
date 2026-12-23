-- Queries for clients and their assigned artists. clients and client_artists are tenant
-- tables: call these inside rls.WithTenant, whose scope decides which rows exist (a guest
-- sees only the clients assigned to them). users and memberships are global, so the
-- queries that read them alone name the tenant explicitly.

-- name: CreateClient :one
-- tenant_id is passed explicitly; the policy's WITH CHECK rejects any other tenant's id.
INSERT INTO clients (tenant_id, name, email, phone_e164, instagram_handle)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpsertClientByEmail :one
-- Idempotent insert for the demo seed, keyed on the (tenant_id, email) uniqueness rule.
INSERT INTO clients (tenant_id, name, email, phone_e164, instagram_handle)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (tenant_id, email) DO UPDATE
SET name = EXCLUDED.name,
    phone_e164 = EXCLUDED.phone_e164,
    instagram_handle = EXCLUDED.instagram_handle
RETURNING *;

-- name: ListClients :many
SELECT * FROM clients
ORDER BY name, id;

-- name: CountClients :one
SELECT count(*) FROM clients;

-- name: SearchClients :many
-- The clients the scope sees that match: @q (lowercase) in the name or email, @phone_q in
-- the phone number, @handle_q in the Instagram handle. An empty @q matches every client;
-- an empty @phone_q or @handle_q matches none. strpos, not LIKE, so % and _ in a search
-- are plain characters. The name ignores accents: both sides are decomposed (NFD) and lose
-- their combining marks, U+0300 to U+036F, so jose finds José and José finds Jose. A letter
-- Unicode does not decompose, such as ø, stays itself. A @q of marks alone folds to nothing,
-- which strpos would find in every name, so it matches no name. Each carries its VIP tier,
-- read under the same policies: a guest sees no client_scores or vip_tiers row, so tier_rank
-- and tier_name are null for them.
SELECT sqlc.embed(c), t.rank AS tier_rank, t.name AS tier_name
FROM clients c
LEFT JOIN client_scores s ON s.tenant_id = c.tenant_id AND s.client_id = c.id
LEFT JOIN vip_tiers t ON t.tenant_id = s.tenant_id AND t.id = s.tier_id
CROSS JOIN (SELECT regexp_replace(normalize(@q::text, NFD), '[\u0300-\u036f]', '', 'g') AS name_q) f
WHERE @q::text = ''
   OR (f.name_q <> '' AND strpos(regexp_replace(normalize(lower(c.name), NFD), '[\u0300-\u036f]', '', 'g'), f.name_q) > 0)
   OR strpos(coalesce(c.email, ''), @q::text) > 0
   OR (@phone_q::text <> '' AND strpos(coalesce(c.phone_e164, ''), @phone_q::text) > 0)
   OR (@handle_q::text <> '' AND strpos(coalesce(c.instagram_handle, ''), @handle_q::text) > 0)
ORDER BY c.name, c.id;

-- name: GetClient :one
-- One client, with its referrer's name and its VIP tier. Both are read under the same
-- policies, so referrer_name is null both when there is no referrer and when the scope
-- cannot see it, and tier_rank and tier_name are null with no tier and for a guest.
SELECT c.*, r.name AS referrer_name, t.rank AS tier_rank, t.name AS tier_name
FROM clients c
LEFT JOIN clients r ON r.tenant_id = c.tenant_id AND r.id = c.referred_by_client_id
LEFT JOIN client_scores s ON s.tenant_id = c.tenant_id AND s.client_id = c.id
LEFT JOIN vip_tiers t ON t.tenant_id = s.tenant_id AND t.id = s.tier_id
WHERE c.id = @id;

-- name: GetClientTier :one
-- A client's VIP tier. No row: no score yet, no tier, or a scope (a guest) that sees no
-- scores.
SELECT t.rank, t.name
FROM client_scores s
JOIN vip_tiers t ON t.tenant_id = s.tenant_id AND t.id = s.tier_id
WHERE s.client_id = @client_id;

-- name: ClientVisible :one
-- Whether the scope sees this client. The referred_by foreign key is an RI check, which
-- RLS does not cover, so a referrer is checked with this first.
SELECT EXISTS (SELECT 1 FROM clients WHERE id = @id)::bool AS visible;

-- name: CreateClientWithID :one
-- The id is generated in Go so the client's client_artists row can be inserted first
-- (planning ruling 6); the deferred foreign key is checked at commit. created_at is
-- never set here: the 00007 guard refuses it from anyone but staff.
INSERT INTO clients (tenant_id, id, name, email, phone_e164, instagram_handle, locale, source, referred_by_client_id)
VALUES (@tenant_id, @id, @name, @email, @phone_e164, @instagram_handle, @locale, @source, @referred_by_client_id)
RETURNING *;

-- name: UpdateClient :one
-- Replaces every editable field. No row: the scope cannot see the client (another
-- studio's, or not assigned to a guest). created_at is left alone (00007 guard).
UPDATE clients
SET name                  = @name,
    email                 = @email,
    phone_e164            = @phone_e164,
    instagram_handle      = @instagram_handle,
    locale                = @locale,
    source                = @source,
    referred_by_client_id = @referred_by_client_id,
    updated_at            = now()
WHERE id = @id
RETURNING *;

-- name: FindClientByContact :one
-- The client that contacts, a lead's or a session's, belong to: by email, else by phone, else by Instagram
-- handle, each exact on the normalised value, the oldest client of the best match. A NULL
-- argument matches nobody.
SELECT * FROM clients
WHERE email = sqlc.narg(email)::text
   OR phone_e164 = sqlc.narg(phone_e164)::text
   OR instagram_handle = sqlc.narg(instagram_handle)::text
ORDER BY coalesce(email = sqlc.narg(email)::text, false) DESC,
         coalesce(phone_e164 = sqlc.narg(phone_e164)::text, false) DESC,
         created_at, id
LIMIT 1;

-- name: CreateClientFromIntake :one
-- No row: the studio has a client with this email, stored since FindClientByContact
-- looked; find it again.
INSERT INTO clients (tenant_id, name, email, phone_e164, instagram_handle, locale, source)
VALUES (@tenant_id, @name, @email, @phone_e164, @instagram_handle, @locale, @source)
ON CONFLICT (tenant_id, email) DO NOTHING
RETURNING *;

-- name: AddClientArtist :exec
-- Assigning someone already assigned changes nothing.
INSERT INTO client_artists (tenant_id, client_id, user_id)
VALUES (@tenant_id, @client_id, @user_id)
ON CONFLICT DO NOTHING;

-- name: RemoveClientArtist :exec
DELETE FROM client_artists
WHERE client_id = @client_id AND user_id = @user_id;

-- name: ListClientArtists :many
-- The members of the studio assigned to a client. An assignee who is no longer a member
-- is left out.
SELECT ca.user_id, u.email, m.role
FROM client_artists ca
JOIN users u ON u.id = ca.user_id
JOIN memberships m ON m.user_id = ca.user_id AND m.tenant_id = ca.tenant_id
WHERE ca.client_id = @client_id
ORDER BY u.email, ca.user_id;

-- name: ListStudioMembers :many
-- Every member of the studio, guests included. memberships is global: the tenant is explicit.
SELECT m.user_id, u.email, m.role
FROM memberships m
JOIN users u ON u.id = m.user_id
WHERE m.tenant_id = @tenant_id
ORDER BY u.email, m.user_id;
