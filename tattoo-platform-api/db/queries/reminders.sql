-- The reminders of sessions (00028_reminders.sql). Guests see none. Run with rls.WithTenant.

-- name: ListReminderCandidates :many
-- The confirmed and completed sessions that start after from_at and by to_at, with the email of
-- their client. Which of them a reminder is due for is dueKinds's to say.
SELECT sqlc.embed(a), c.email AS client_email
FROM appointments a
LEFT JOIN clients c ON c.tenant_id = a.tenant_id AND c.id = a.client_id
WHERE a.status IN ('confirmed', 'completed')
  AND a.starts_at > sqlc.arg(from_at)::timestamptz AND a.starts_at <= sqlc.arg(to_at)::timestamptz
ORDER BY a.starts_at, a.id;

-- name: CreateReminder :execrows
-- No row: the session had this reminder already, for this start.
INSERT INTO appointment_reminders (tenant_id, appointment_id, kind, starts_at, state)
VALUES (@tenant_id, @appointment_id, @kind, @starts_at, @state)
ON CONFLICT (tenant_id, appointment_id, kind, starts_at) DO NOTHING;

-- name: CreateExpiredCards :execrows
-- A card for each request that expired and whose client has no email, its own or its client's
-- (clientEmail), while there is still time to say so (Kind.worthSending). One that had its card
-- already gets no other.
INSERT INTO appointment_reminders (tenant_id, appointment_id, kind, starts_at, state)
SELECT a.tenant_id, a.id, 'expired', a.starts_at, 'to_send'
FROM appointments a
LEFT JOIN clients c ON c.tenant_id = a.tenant_id AND c.id = a.client_id
WHERE a.status = 'expired' AND sqlc.arg(now)::timestamptz < a.ends_at + interval '72 hours'
  AND coalesce(a.email, '') = '' AND coalesce(c.email, '') = ''
ON CONFLICT (tenant_id, appointment_id, kind, starts_at) DO NOTHING;

-- name: ListQueuedReminders :many
-- Every reminder whose mail has not gone out, whenever it was made.
SELECT * FROM appointment_reminders WHERE state = 'queued' ORDER BY starts_at, kind, id;

-- name: GetSessionReminder :one
-- The reminder a mail's job is for.
SELECT * FROM appointment_reminders
WHERE appointment_id = @appointment_id AND kind = @kind AND starts_at = @starts_at;

-- name: SettleReminder :exec
-- What became of a reminder's mail. One that is no longer queued is left as it is.
UPDATE appointment_reminders SET state = @state, updated_at = now()
WHERE id = @id AND state = 'queued';

-- name: ListReminderQueue :many
-- The reminders for staff to send by hand, the first session first, at most max_rows of them,
-- and in total how many there are. The CASE is Kind.worthSending, for the time of the session
-- too: change them together (TestWorthSendingMatchesSQL). The policies are the version in force,
-- as in GetStudioPolicies; a studio that never saved any has no text, and NULL here. The queue
-- and its count are both this query, so they cannot differ.
SELECT r.id, r.kind, sqlc.embed(a), c.name AS client_name, c.phone_e164 AS client_phone_e164, c.instagram_handle AS client_instagram_handle, count(*) OVER () AS total
FROM appointment_reminders r
JOIN appointments a ON a.tenant_id = r.tenant_id AND a.id = r.appointment_id
LEFT JOIN clients c ON c.tenant_id = a.tenant_id AND c.id = a.client_id
WHERE r.state = 'to_send' AND a.starts_at = r.starts_at
  AND CASE r.kind
      WHEN 'h48' THEN a.status = 'confirmed' AND sqlc.arg(now)::timestamptz < a.starts_at - interval '24 hours'
      WHEN 'h24' THEN a.status = 'confirmed' AND sqlc.arg(now)::timestamptz < a.starts_at
      WHEN 'expired' THEN a.status = 'expired' AND sqlc.arg(now)::timestamptz < a.ends_at + interval '72 hours'
      ELSE a.status IN ('confirmed', 'completed') AND sqlc.arg(now)::timestamptz < a.ends_at + interval '72 hours'
          AND (SELECT p.aftercare FROM studio_policies p ORDER BY p.version DESC LIMIT 1) <> ''
      END
ORDER BY r.starts_at, r.kind, r.id
LIMIT sqlc.arg(max_rows)::int;

-- name: GetReminder :one
SELECT * FROM appointment_reminders WHERE id = @id;

-- name: LockReminder :one
-- One reminder, locked until the transaction ends, so that of two answers at once the second
-- sees the first.
SELECT * FROM appointment_reminders WHERE id = @id FOR UPDATE;

-- name: MarkReminder :exec
-- What staff did with a reminder. Take LockReminder first.
UPDATE appointment_reminders SET state = @state, updated_at = now() WHERE id = @id AND state = 'to_send';
