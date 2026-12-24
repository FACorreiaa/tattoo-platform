-- The operator's pilot report (cmd/pilot-report): counts per studio, never a client's name or
-- contact.

-- name: ListStudios :many
-- Every studio, by slug (rls.Global; tenants is global).
SELECT id, slug, name, time_zone FROM tenants ORDER BY slug;

-- name: PilotWeeks :many
-- One row for each of the last @weeks weeks, Monday to Sunday in the studio's time zone, oldest
-- first, the week of @today last. Call it inside rls.WithTenant as rls.System. A request belongs
-- to the week it arrived and counts once, where it stands now: booked when it has a session that was
-- not called off, even if it was archived since; otherwise by its status. A session belongs to the
-- week it starts, except that sessions_booked counts, by the week they were confirmed, the ones not
-- called off. A request withdrawn before anyone confirmed it was never a session, so it is not in
-- cancelled. not_closed are the ones that ended before @now and nobody marked done or
-- missed. An erased request or client takes its counts away.
-- asked_online are the sessions visitors asked for on the booking page, by the week they asked,
-- whatever became of them; the nightly purge deletes one that never became a client's 30 days
-- after it ended, so old weeks lose some. page_visits, forms_opened and booking_opened are how
-- often the public pages were opened, and days_used the days on which somebody of the studio,
-- without the accounts in @except_emails, used the console: both since 00024_daily_counters.sql.
WITH weeks AS (
    SELECT sqlc.arg(today)::date - (extract(isodow FROM sqlc.arg(today)::date)::int - 1) - 7 * n AS monday
    FROM generate_series(0, sqlc.arg(weeks)::int - 1) AS n
)
SELECT w.monday::date AS monday,
       (SELECT count(*) FROM posts p
        WHERE p.state = 'published'
          AND date_trunc('week', p.published_at AT TIME ZONE sqlc.arg(zone)::text)::date = w.monday) AS posts_published,
       i.received, i.replied, i.booked, i.archived,
       (SELECT count(*) FROM appointments a
        WHERE a.status IN ('confirmed', 'completed', 'no_show')
          AND date_trunc('week', a.confirmed_at AT TIME ZONE sqlc.arg(zone)::text)::date = w.monday) AS sessions_booked,
       s.done, s.missed, s.cancelled, s.not_closed,
       (SELECT count(*) FROM appointments a
        WHERE date_trunc('week', a.requested_at AT TIME ZONE sqlc.arg(zone)::text)::date = w.monday) AS asked_online,
       v.page_visits, v.forms_opened, v.booking_opened,
       (SELECT count(DISTINCT c.day) FROM console_days c JOIN users u ON u.id = c.user_id
        WHERE c.day BETWEEN w.monday AND w.monday + 6
          AND NOT (u.email = ANY(@except_emails::text[]))) AS days_used
FROM weeks w
CROSS JOIN LATERAL (
    SELECT count(*) AS received,
           count(*) FILTER (WHERE r.has_session OR r.status = 'booked') AS booked,
           count(*) FILTER (WHERE NOT r.has_session AND r.status = 'replied') AS replied,
           count(*) FILTER (WHERE NOT r.has_session AND r.status = 'archived') AS archived
    FROM (
        SELECT k.status, EXISTS (
            SELECT 1 FROM appointments a
            WHERE a.intake_id = k.id AND a.status IN ('confirmed', 'completed', 'no_show')
        ) AS has_session
        FROM intakes k
        WHERE date_trunc('week', k.created_at AT TIME ZONE sqlc.arg(zone)::text)::date = w.monday
    ) r
) i
CROSS JOIN LATERAL (
    SELECT count(*) FILTER (WHERE status = 'completed') AS done,
           count(*) FILTER (WHERE status = 'no_show') AS missed,
           count(*) FILTER (WHERE status = 'cancelled' AND confirmed_at IS NOT NULL) AS cancelled,
           count(*) FILTER (WHERE status = 'confirmed' AND ends_at < sqlc.arg(now)::timestamptz) AS not_closed
    FROM appointments
    WHERE date_trunc('week', starts_at AT TIME ZONE sqlc.arg(zone)::text)::date = w.monday
) s
CROSS JOIN LATERAL (
    SELECT coalesce(sum(visits) FILTER (WHERE kind = 'studio_page'), 0)::bigint AS page_visits,
           coalesce(sum(visits) FILTER (WHERE kind = 'intake_open'), 0)::bigint AS forms_opened,
           coalesce(sum(visits) FILTER (WHERE kind = 'booking_open'), 0)::bigint AS booking_opened
    FROM studio_visit_daily
    WHERE day BETWEEN w.monday AND w.monday + 6
) v
ORDER BY w.monday;

-- name: PilotTotals :one
-- The studio today: its published posts, its clients, and those whose current insights consent is
-- granted. Call it inside rls.WithTenant as rls.System.
SELECT (SELECT count(*) FROM posts WHERE state = 'published') AS posts,
       (SELECT count(*) FROM clients) AS clients,
       (SELECT count(*) FROM (
            SELECT DISTINCT ON (client_id) status
            FROM consents
            WHERE channel = 'insights'
            ORDER BY client_id, created_at DESC, id DESC
        ) c WHERE c.status = 'granted') AS insights_granted;

-- name: CountClientsWithLink :one
-- How many of the studio's clients have a personal link that still works (rls.Global;
-- client_links is global).
SELECT count(DISTINCT client_id) FROM client_links WHERE studio_id = @studio_id AND revoked_at IS NULL;

-- name: StaffLastSeen :many
-- The studio's people by role, without the accounts in @except_emails, and when each last opened any
-- page while signed in: the console of any studio, or a public page. seen is false when they have no
-- live session (never signed in, signed out, or away for 30 days), and last_seen_at then means nothing. rls.Global; never says who they are.
SELECT m.role, (count(s.user_id) > 0)::bool AS seen,
       coalesce(max(s.last_seen_at), 'epoch')::timestamptz AS last_seen_at
FROM memberships m
JOIN users u ON u.id = m.user_id
LEFT JOIN sessions s ON s.user_id = m.user_id AND s.expires_at > now()
WHERE m.tenant_id = @tenant_id AND NOT (u.email = ANY(@except_emails::text[]))
GROUP BY m.user_id, m.role
ORDER BY m.role, m.user_id;

-- name: CountUsersByEmail :one
-- How many of these addresses have an account (rls.Global).
SELECT count(*) FROM users WHERE email = ANY(@emails::text[]);
