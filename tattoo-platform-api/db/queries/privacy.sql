-- Queries of the GDPR export and erase of one client. What is theirs is said once more in each:
-- the rows of the client, and those of no client that carry one of their contacts. Call them
-- inside rls.WithTenant. A client's NULL contact matches nothing.

-- name: ListPersonAppointments :many
-- The person's sessions and requests, with whose agenda each is in.
SELECT a.id, a.artist_user_id
FROM clients c
JOIN appointments a ON a.tenant_id = c.tenant_id
WHERE c.id = @client_id
  AND (a.client_id = c.id
       OR (a.client_id IS NULL
           AND (a.email = c.email OR a.phone_e164 = c.phone_e164 OR a.instagram_handle = c.instagram_handle)))
ORDER BY a.id;

-- name: ListPersonIntakes :many
-- The person's leads.
SELECT i.id
FROM clients c
JOIN intakes i ON i.tenant_id = c.tenant_id
WHERE c.id = @client_id
  AND (i.client_id = c.id
       OR (i.client_id IS NULL
           AND (i.email = c.email OR i.phone_e164 = c.phone_e164 OR i.instagram_handle = c.instagram_handle)))
ORDER BY i.id;

-- name: LockAppointments :exec
-- Take LockArtistAgenda first, for all their artists.
SELECT 1 FROM appointments WHERE id = ANY(@ids::uuid[]) ORDER BY id FOR UPDATE;

-- name: LockIntakes :exec
SELECT 1 FROM intakes WHERE id = ANY(@ids::uuid[]) ORDER BY id FOR UPDATE;

-- name: LockClient :one
-- One client, locked until the transaction ends: nothing can be stored as theirs meanwhile, for a
-- foreign key waits for this lock. Take it after the agendas, the sessions and the leads.
SELECT id FROM clients WHERE id = @id FOR UPDATE;

-- name: DeleteAppointments :execrows
-- With their forms, links, reminders and calendar rows. Only the system role finds any.
DELETE FROM appointments WHERE id = ANY(@ids::uuid[]);

-- name: DeleteIntakes :execrows
-- Whether they have a client or not, unlike DeleteIntake. The media rows of their images stay for
-- the caller to delete.
DELETE FROM intakes WHERE id = ANY(@ids::uuid[]);

-- name: DeletePersonHandleVotes :execrows
-- The votes given with the client's Instagram handle and not linked to a client. Those linked to
-- this one go with them.
DELETE FROM poll_votes v
USING clients c
WHERE c.id = @client_id AND v.tenant_id = c.tenant_id
  AND v.client_id IS NULL AND v.voter_handle = c.instagram_handle;

-- name: ForgetReferrer :exec
-- The clients this one referred stay, referred by nobody.
UPDATE clients SET referred_by_client_id = NULL, updated_at = now() WHERE referred_by_client_id = @client_id;

-- name: DeleteClient :execrows
-- With all that is only theirs, by the foreign keys: activity, score, consents, messages, signals,
-- votes, links and assigned artists.
DELETE FROM clients WHERE id = @id;

-- name: ListPersonImages :many
-- The images of the person's leads that can be shown.
SELECT m.id, m.widths, m.variant_format::text AS format
FROM intake_assets a
JOIN media m ON m.tenant_id = a.tenant_id AND m.id = a.media_id
WHERE a.intake_id = ANY(@intake_ids::uuid[]) AND m.state = 'ready'
ORDER BY a.intake_id, a.kind, a.position, m.id;

-- name: ExportPerson :one
-- All that the studio holds about one client, for them to read: no other client and nobody of the
-- studio is named, and links are left out, for only their hashes are stored. A new table that holds
-- something of a client belongs here, or in the list of what is left out in the test that reads the
-- foreign keys. An image is named as the file it is in the export.
SELECT jsonb_build_object(
    'client', jsonb_build_object(
        'name', c.name, 'email', c.email, 'phone', c.phone_e164, 'instagram', c.instagram_handle,
        'language', c.locale, 'source', c.source, 'wasReferred', c.referred_by_client_id IS NOT NULL,
        'createdAt', c.created_at, 'updatedAt', c.updated_at),
    'vip', (SELECT jsonb_build_object('score', s.score, 'tier', t.name, 'components', s.components, 'computedAt', s.computed_at)
            FROM client_scores s LEFT JOIN vip_tiers t ON t.tenant_id = s.tenant_id AND t.id = s.tier_id
            WHERE s.client_id = c.id),
    'activity', (SELECT coalesce(jsonb_agg(jsonb_build_object(
            'kind', e.kind, 'valueCents', e.value_cents, 'occurredAt', e.occurred_at, 'note', e.note,
            'wasVoided', EXISTS (SELECT 1 FROM client_events v WHERE v.tenant_id = e.tenant_id AND v.voids_event_id = e.id))
            ORDER BY e.occurred_at, e.id), '[]')
        FROM client_events e WHERE e.client_id = c.id AND e.kind <> 'void'),
    'sessions', (SELECT coalesce(jsonb_agg(jsonb_build_object(
            'service', a.service_name, 'status', a.status, 'startsAt', a.starts_at, 'endsAt', a.ends_at,
            'priceCents', a.price_cents, 'priceIsFrom', a.price_from, 'depositCents', a.deposit_cents, 'depositPaidAt', a.deposit_paid_at,
            'name', a.name, 'email', a.email, 'phone', a.phone_e164, 'instagram', a.instagram_handle, 'language', a.locale,
            'clientNote', a.client_note, 'studioNote', a.internal_note, 'declineMessage', a.decline_message, 'cancelledBy', a.cancelled_by,
            'requestedAt', a.requested_at, 'confirmedAt', a.confirmed_at, 'createdAt', a.created_at,
            'reminders', (SELECT coalesce(jsonb_agg(jsonb_build_object('kind', r.kind, 'state', r.state, 'createdAt', r.created_at)
                    ORDER BY r.created_at, r.id), '[]')
                FROM appointment_reminders r WHERE r.tenant_id = a.tenant_id AND r.appointment_id = a.id),
            'form', (SELECT jsonb_build_object(
                    'adult', f.adult, 'policyVersion', f.policy_version, 'idea', f.idea, 'budgetCents', f.budget_cents,
                    'view', f.view, 'zone', f.zone, 'side', f.side, 'widthCm', f.width_cm, 'designNotes', f.design_notes,
                    'submittedAt', f.submitted_at)
                FROM appointment_forms f WHERE f.tenant_id = a.tenant_id AND f.appointment_id = a.id))
            ORDER BY a.starts_at, a.id), '[]')
        FROM appointments a WHERE a.id = ANY(@appointment_ids::uuid[])),
    'requests', (SELECT coalesce(jsonb_agg(jsonb_build_object(
            'status', i.status, 'name', i.name, 'email', i.email, 'phone', i.phone_e164, 'instagram', i.instagram_handle,
            'language', i.locale, 'source', i.source, 'referrerName', i.referrer_name, 'firstTattoo', i.first_tattoo,
            'coverUp', i.cover_up, 'style', st.name, 'idea', i.idea, 'view', i.view, 'zone', i.zone, 'side', i.side,
            'sketch', i.croqui, 'widthCm', i.width_cm, 'heightCm', i.height_cm, 'budgetMaxCents', i.budget_max_cents,
            'budgetAcknowledged', i.budget_acknowledged, 'preferredDays', i.preferred_days, 'availabilityNote', i.availability_note,
            'createdAt', i.created_at, 'repliedAt', i.replied_at,
            'images', (SELECT coalesce(jsonb_agg(jsonb_build_object('kind', ia.kind, 'file', 'images/' || m.id || '.' || m.variant_format)
                    ORDER BY ia.kind, ia.position, m.id), '[]')
                FROM intake_assets ia JOIN media m ON m.tenant_id = ia.tenant_id AND m.id = ia.media_id
                WHERE ia.tenant_id = i.tenant_id AND ia.intake_id = i.id AND m.state = 'ready'))
            ORDER BY i.created_at, i.id), '[]')
        FROM intakes i LEFT JOIN styles st ON st.tenant_id = i.tenant_id AND st.id = i.style_id
        WHERE i.id = ANY(@intake_ids::uuid[])),
    'messages', (SELECT coalesce(jsonb_agg(jsonb_build_object(
            'campaign', k.name, 'channel', g.channel, 'status', g.status, 'subject', g.subject, 'body', g.body, 'sentAt', g.sent_at)
            ORDER BY g.sent_at, g.id), '[]')
        FROM campaign_messages g JOIN campaigns k ON k.tenant_id = g.tenant_id AND k.id = g.campaign_id
        WHERE g.client_id = c.id),
    'consents', (SELECT coalesce(jsonb_agg(jsonb_build_object(
            'channel', o.channel, 'status', o.status, 'proof', o.proof, 'wordingVersion', o.wording_version, 'createdAt', o.created_at)
            ORDER BY o.created_at, o.id), '[]')
        FROM consents o WHERE o.client_id = c.id),
    'interest', (SELECT jsonb_build_object('score', n.score, 'status', n.status, 'firstAt', n.first_at, 'lastAt', n.last_at, 'computedAt', n.computed_at)
        FROM client_engagement n WHERE n.client_id = c.id),
    'visits', (SELECT coalesce(jsonb_agg(jsonb_build_object('kind', g.kind, 'style', st.name, 'day', g.day, 'at', g.occurred_at)
            ORDER BY g.occurred_at, g.id), '[]')
        FROM client_signals g LEFT JOIN styles st ON st.tenant_id = g.tenant_id AND st.id = g.style_id
        WHERE g.client_id = c.id),
    'votes', (SELECT coalesce(jsonb_agg(jsonb_build_object(
            'question', p.question, 'answer', x.label, 'handle', v.voter_handle, 'name', v.voter_name, 'createdAt', v.created_at)
            ORDER BY v.created_at, v.id), '[]')
        FROM poll_votes v
        JOIN polls p ON p.tenant_id = v.tenant_id AND p.id = v.poll_id
        JOIN poll_options x ON x.tenant_id = v.tenant_id AND x.id = v.option_id
        WHERE v.client_id = c.id OR (v.client_id IS NULL AND v.voter_handle = c.instagram_handle))
)::jsonb AS data
FROM clients c
WHERE c.id = @client_id;
