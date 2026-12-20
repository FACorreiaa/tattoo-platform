-- Queries for campaigns and their messages. campaigns and campaign_messages are tenant
-- tables: call these inside rls.WithTenant. tenants is global, so GetCampaignStudio names
-- the tenant explicitly.

-- name: GetCampaignStudio :one
-- The studio's name ({studio}) and its default locale, the language of its campaigns.
SELECT name, default_locale
FROM tenants
WHERE id = @tenant_id;

-- name: InsertCampaign :one
-- tenant_id is passed explicitly; the policy's WITH CHECK rejects any other tenant's id.
INSERT INTO campaigns (tenant_id, kind, channel, name, audience, subject, body, guest_spot_id, link_url, created_by)
VALUES (@tenant_id, @kind, @channel, @name, @audience, @subject, @body, @guest_spot_id, @link_url, @created_by)
RETURNING *;

-- name: DeleteCampaign :exec
-- For the demo seed only: deletes a campaign and, by cascade, its messages.
DELETE FROM campaigns WHERE id = @id;

-- name: UpdateCampaignDraft :one
-- Replaces a draft's fields. No row: no such campaign, or it is sent already.
UPDATE campaigns
SET kind = @kind,
    channel = @channel,
    name = @name,
    audience = @audience,
    subject = @subject,
    body = @body,
    guest_spot_id = @guest_spot_id,
    link_url = @link_url
WHERE id = @id AND status = 'draft'
RETURNING *;

-- name: GetCampaign :one
SELECT * FROM campaigns WHERE id = @id;

-- name: GetCampaignWithCounts :one
-- A campaign with how many of its messages are in each status.
SELECT sqlc.embed(c),
       count(m.id) FILTER (WHERE m.status = 'queued')::int  AS queued,
       count(m.id) FILTER (WHERE m.status = 'sent')::int    AS sent,
       count(m.id) FILTER (WHERE m.status = 'skipped')::int AS skipped,
       count(m.id) FILTER (WHERE m.status = 'failed')::int  AS failed
FROM campaigns c
LEFT JOIN campaign_messages m ON m.tenant_id = c.tenant_id AND m.campaign_id = c.id
WHERE c.id = @id
GROUP BY c.tenant_id, c.id;

-- name: ListCampaignsWithCounts :many
-- Every campaign, newest first, with its message counts as GetCampaignWithCounts.
SELECT sqlc.embed(c),
       count(m.id) FILTER (WHERE m.status = 'queued')::int  AS queued,
       count(m.id) FILTER (WHERE m.status = 'sent')::int    AS sent,
       count(m.id) FILTER (WHERE m.status = 'skipped')::int AS skipped,
       count(m.id) FILTER (WHERE m.status = 'failed')::int  AS failed
FROM campaigns c
LEFT JOIN campaign_messages m ON m.tenant_id = c.tenant_id AND m.campaign_id = c.id
GROUP BY c.tenant_id, c.id
ORDER BY c.created_at DESC, c.id DESC;

-- name: MarkCampaignSent :one
-- The one transition from draft to sent. Run it first in the send transaction: the row
-- lock makes a concurrent send wait, and that send then finds no draft (no row).
UPDATE campaigns
SET status = 'sent', sent_at = now()
WHERE id = @id AND status = 'draft'
RETURNING *;

-- name: CampaignAudience :many
-- Every client in an audience, by name, with what decides whether a message reaches them:
-- the current consent for @channel (the latest row by created_at, then id, as
-- CurrentClientConsent; no row is no consent), the contact for it, and the tier to render.
-- In the audience means a tier among @tier_ids, or no tier (no score yet, or below the
-- lowest tier) and @include_untiered. A tier id that no longer exists matches nobody.
SELECT c.id, c.name, c.email, c.phone_e164, t.name AS tier_name, t.discount_pct,
       coalesce(k.status = 'granted', false)::bool AS consented
FROM clients c
LEFT JOIN client_scores s ON s.tenant_id = c.tenant_id AND s.client_id = c.id
LEFT JOIN vip_tiers t ON t.tenant_id = s.tenant_id AND t.id = s.tier_id
LEFT JOIN LATERAL (
    SELECT status
    FROM consents
    WHERE consents.tenant_id = c.tenant_id AND consents.client_id = c.id AND consents.channel = @channel
    ORDER BY consents.created_at DESC, consents.id DESC
    LIMIT 1
) k ON true
WHERE t.id = ANY(@tier_ids::uuid[])
   OR (s.tier_id IS NULL AND @include_untiered::bool)
ORDER BY c.name, c.id;

-- name: InsertCampaignMessage :one
INSERT INTO campaign_messages (tenant_id, campaign_id, client_id, channel, subject, body, wa_link)
VALUES (@tenant_id, @campaign_id, @client_id, @channel, @subject, @body, @wa_link)
RETURNING id;

-- name: ListQueuedWhatsAppMessages :many
-- A campaign's WhatsApp messages still to send, by client name, then id. The caller drops
-- those whose client no longer has current granted consent (CurrentClientConsent).
-- phone_e164 is the client's phone now, not the one the message was written with.
SELECT m.id, m.client_id, c.name AS client_name, c.phone_e164, m.status, m.body, m.wa_link
FROM campaign_messages m
JOIN clients c ON c.tenant_id = m.tenant_id AND c.id = m.client_id
WHERE m.campaign_id = @campaign_id AND m.channel = 'whatsapp' AND m.status = 'queued'
ORDER BY c.name, m.id;

-- name: LockCampaignMessage :one
-- A message's client, channel and status, locked until the transaction ends, so a member
-- marking it decides on a status nobody else changes meanwhile.
SELECT client_id, channel, status
FROM campaign_messages
WHERE id = @id
FOR UPDATE;

-- name: GetCampaignMessageToOpen :one
-- A message of the campaign, with what a staff member needs to open it in WhatsApp: its
-- channel, status and stored body (which may still hold {page}), and the client's phone. No
-- row: no such message in this studio, or it belongs to another campaign.
SELECT m.client_id, m.channel, m.status, m.body, c.phone_e164
FROM campaign_messages m
JOIN clients c ON c.tenant_id = m.tenant_id AND c.id = m.client_id
WHERE m.id = @id AND m.campaign_id = @campaign_id;

-- name: MarkWhatsAppMessage :one
-- A member marks a queued WhatsApp message sent or skipped. No row: no such message, or it
-- is not a queued WhatsApp message.
UPDATE campaign_messages
SET status = @status::text,
    sent_at = CASE WHEN @status::text = 'sent' THEN now() END
WHERE id = @id AND channel = 'whatsapp' AND status = 'queued'
RETURNING id;

-- name: GetCampaignEmail :one
-- An email message as its send job needs it: its status, the rendered subject and body,
-- and the client's address and locale. The row is locked until the transaction ends, so
-- the status read here and a skip written in the same transaction agree. The message stays
-- queued until after the send, so delivery is at least once, not exactly once.
SELECT m.client_id, m.status, m.subject, m.body, c.email, c.locale
FROM campaign_messages m
JOIN clients c ON c.tenant_id = m.tenant_id AND c.id = m.client_id
WHERE m.id = @id AND m.channel = 'email'
FOR UPDATE OF m;

-- name: FinishCampaignEmail :execrows
-- Settles a queued email message: sent (stamping sent_at), skipped or failed, with an
-- optional reason. A message that is no longer queued is left alone (0 rows).
UPDATE campaign_messages
SET status = @status::text,
    reason = sqlc.narg('reason')::text,
    sent_at = CASE WHEN @status::text = 'sent' THEN now() END
WHERE id = @id AND channel = 'email' AND status = 'queued';
