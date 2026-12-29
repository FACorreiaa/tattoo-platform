-- Queries for client engagement and the studio's insights (00015_styles_and_signals.sql).
-- Tenant tables: call these inside rls.WithTenant.

-- name: UpsertEngagement :exec
INSERT INTO client_engagement (tenant_id, client_id, score, status, first_at, last_at, computed_at)
VALUES (@tenant_id, @client_id, @score, @status, @first_at, @last_at, @computed_at)
ON CONFLICT (tenant_id, client_id) DO UPDATE
SET score = EXCLUDED.score,
    status = EXCLUDED.status,
    first_at = EXCLUDED.first_at,
    last_at = EXCLUDED.last_at,
    computed_at = EXCLUDED.computed_at;

-- name: ListEngagement :many
-- The studio's clients with their engagement and VIP tier name (null when untiered or not
-- scored). status restricts to one status ('fading' for the fading list); empty means all.
-- exclude_never drops clients with no activity. sort is score_desc, score_asc or last_desc
-- (latest activity first, never last).
SELECT c.id AS client_id, c.name, e.score, e.status, e.first_at, e.last_at, e.computed_at,
       t.name AS tier_name
FROM client_engagement e
JOIN clients c ON c.tenant_id = e.tenant_id AND c.id = e.client_id
LEFT JOIN client_scores cs ON cs.tenant_id = c.tenant_id AND cs.client_id = c.id
LEFT JOIN vip_tiers t ON t.tenant_id = cs.tenant_id AND t.id = cs.tier_id
WHERE (@status::text = '' OR e.status = @status::text)
  AND (NOT @exclude_never::boolean OR e.status <> 'never')
ORDER BY
    CASE WHEN @sort::text = 'score_asc' THEN e.score END ASC,
    CASE WHEN @sort::text = 'score_desc' THEN e.score END DESC,
    CASE WHEN @sort::text = 'last_desc' THEN e.last_at END DESC NULLS LAST,
    c.name, c.id
LIMIT @row_limit;

-- name: LatestEngagementComputedAt :one
-- When the engagement job last wrote; no row when it never has.
SELECT computed_at FROM client_engagement ORDER BY computed_at DESC LIMIT 1;

-- name: GetEngagement :one
SELECT * FROM client_engagement WHERE client_id = @client_id;

-- name: ListClientStyleViews :many
-- The styles a client looked at, most viewed first. views counts the days with a view:
-- client_signals keeps one row per client, style and day.
SELECT s.id AS style_id, s.name, count(*)::bigint AS views, max(g.day)::date AS last_day
FROM client_signals g
JOIN styles s ON s.tenant_id = g.tenant_id AND s.id = g.style_id
WHERE g.client_id = @client_id AND g.kind = 'style_view'
GROUP BY s.id, s.name
ORDER BY views DESC, last_day DESC, s.name;

-- name: ListRecentSignals :many
SELECT *
FROM client_signals
WHERE client_id = @client_id
ORDER BY day DESC, occurred_at DESC, id DESC
LIMIT @row_limit;

-- name: TopStyles :many
-- Views per style over the 90 days (today and the 89 before) up to the today argument (the studio's calendar day, worked out by
-- the caller): attributed (a client's own link: days with a view, and how many clients) and
-- anonymous (style_view_daily), most viewed first. Styles with no view are left out, and so
-- is anything that is not an active post-group value: an archived value, a value of an
-- archived group and a photo-group value (ruling 20).
SELECT s.id AS style_id, s.name, s.archived_at,
       coalesce(a.n, 0)::bigint AS attributed,
       coalesce(a.clients, 0)::bigint AS clients,
       coalesce(d.n, 0)::bigint AS anonymous
FROM styles s
LEFT JOIN style_groups g ON g.tenant_id = s.tenant_id AND g.id = s.group_id
LEFT JOIN (
    SELECT tenant_id, style_id, count(*) AS n, count(DISTINCT client_id) AS clients
    FROM client_signals
    WHERE kind = 'style_view' AND day >= sqlc.arg(today)::date - 89
    GROUP BY tenant_id, style_id
) a ON a.tenant_id = s.tenant_id AND a.style_id = s.id
LEFT JOIN (
    SELECT tenant_id, style_id, sum(views) AS n
    FROM style_view_daily
    WHERE day >= sqlc.arg(today)::date - 89
    GROUP BY tenant_id, style_id
) d ON d.tenant_id = s.tenant_id AND d.style_id = s.id
WHERE coalesce(a.n, 0) + coalesce(d.n, 0) > 0
  AND s.archived_at IS NULL
  AND (s.group_id IS NULL OR (g.target = 'post' AND g.archived_at IS NULL))
ORDER BY coalesce(a.n, 0) + coalesce(d.n, 0) DESC, s.name;

-- name: TopPosts :many
-- Views per post over the same 90 days as TopStyles: attributed (client_signals of kind
-- post_view, whose subject_id is the post: days with a view, and how many clients) and
-- anonymous (post_view_daily), most viewed first. Posts with no view are left out, and so
-- is a deleted post: the join drops its signals.
SELECT p.id AS post_id, p.title,
       coalesce(a.n, 0)::bigint AS attributed,
       coalesce(a.clients, 0)::bigint AS clients,
       coalesce(d.n, 0)::bigint AS anonymous
FROM posts p
LEFT JOIN (
    SELECT tenant_id, subject_id, count(*) AS n, count(DISTINCT client_id) AS clients
    FROM client_signals
    WHERE kind = 'post_view' AND day >= sqlc.arg(today)::date - 89
    GROUP BY tenant_id, subject_id
) a ON a.tenant_id = p.tenant_id AND a.subject_id = p.id
LEFT JOIN (
    SELECT tenant_id, post_id, sum(views) AS n
    FROM post_view_daily
    WHERE day >= sqlc.arg(today)::date - 89
    GROUP BY tenant_id, post_id
) d ON d.tenant_id = p.tenant_id AND d.post_id = p.id
WHERE coalesce(a.n, 0) + coalesce(d.n, 0) > 0
ORDER BY coalesce(a.n, 0) + coalesce(d.n, 0) DESC, p.published_at DESC NULLS LAST, p.id
LIMIT @row_limit;

-- name: ListEngagementSignals :many
-- Every signal of the studio, all time: the engagement job needs each client's first and
-- last day and the last 90 days of points. day is already the studio's calendar day.
SELECT client_id, kind, day FROM client_signals;

-- name: ListEngagementLedger :many
-- Every non-voided ledger event of the studio, all time, for the engagement job: not void
-- rows and not events a void row points at, as CountedClientEvents does for one client.
-- Read only; the engagement job never writes client_events.
SELECT e.client_id, e.kind, e.occurred_at
FROM client_events e
WHERE e.kind <> 'void'
  AND NOT EXISTS (SELECT 1 FROM client_events v
                  WHERE v.tenant_id = e.tenant_id AND v.voids_event_id = e.id AND v.client_id = e.client_id);

-- name: ListSignalSpans :many
-- Each client's first and last signal in each part of the time up to today, the parts starting on the days of
-- starts: a row or so per client and month, where ListEngagementSignals gives every signal.
SELECT client_id, min(day)::date AS first_day, max(day)::date AS last_day
FROM client_signals
WHERE day <= sqlc.arg(today)::date
GROUP BY client_id, width_bucket(day, sqlc.arg(starts)::date[]);

-- name: ListLedgerSpans :many
-- The same for the ledger events that ListEngagementLedger gives, up to the instant before. starts are instants, so
-- that no event's own time has to be turned into the studio's day.
SELECT e.client_id, min(e.occurred_at)::timestamptz AS first_at, max(e.occurred_at)::timestamptz AS last_at
FROM client_events e
WHERE e.kind <> 'void' AND e.occurred_at < sqlc.arg(before)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM client_events v
                  WHERE v.tenant_id = e.tenant_id AND v.voids_event_id = e.id AND v.client_id = e.client_id)
GROUP BY e.client_id, width_bucket(e.occurred_at, sqlc.arg(starts)::timestamptz[]);

-- name: ListRequestOutcomes :many
-- The studio's tattoo requests since @since, and where each stands now, with nothing about who sent
-- it. booked is the rule of PilotWeeks: a session that was not called off, or the status booked.
SELECT i.created_at, i.replied_at, i.status, i.source, i.style_id, s.name AS style_name, i.zone,
       (i.status = 'booked' OR EXISTS (
           SELECT 1 FROM appointments a
           WHERE a.tenant_id = i.tenant_id AND a.intake_id = i.id
             AND a.status IN ('confirmed', 'completed', 'no_show')))::bool AS booked
FROM intakes i
LEFT JOIN styles s ON s.tenant_id = i.tenant_id AND s.id = i.style_id
WHERE i.created_at >= sqlc.arg(since)::timestamptz;

-- name: CountWaitingRequests :one
-- The requests that were already new, unanswered, before @before. One taken back out of the archive
-- waits from then, not from the day it arrived.
SELECT count(*) FROM intakes
WHERE status = 'new' AND status_changed_at < sqlc.arg(before)::timestamptz;
