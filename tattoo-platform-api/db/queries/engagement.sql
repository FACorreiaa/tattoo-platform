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
-- The studio's clients with their engagement, by score ascending or descending. status
-- restricts to one status ('fading' for the fading list); empty means all.
SELECT c.id AS client_id, c.name, e.score, e.status, e.first_at, e.last_at, e.computed_at
FROM client_engagement e
JOIN clients c ON c.tenant_id = e.tenant_id AND c.id = e.client_id
WHERE (@status::text = '' OR e.status = @status::text)
ORDER BY
    CASE WHEN @ascending::boolean THEN e.score END ASC,
    CASE WHEN NOT @ascending::boolean THEN e.score END DESC,
    c.name, c.id
LIMIT @row_limit;

-- name: GetEngagement :one
SELECT * FROM client_engagement WHERE client_id = @client_id;

-- name: ListClientStyleViews :many
-- The styles a client looked at, most viewed first.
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
ORDER BY occurred_at DESC, id DESC
LIMIT @row_limit;

-- name: TopStyles :many
-- Views per style over the last 90 days: attributed (a client's own link) and anonymous
-- (style_view_daily), most viewed first. Styles with no view are left out.
SELECT s.id AS style_id, s.name, s.archived_at,
       coalesce(a.n, 0)::bigint AS attributed,
       coalesce(d.n, 0)::bigint AS anonymous
FROM styles s
LEFT JOIN (
    SELECT tenant_id, style_id, count(*) AS n
    FROM client_signals
    WHERE kind = 'style_view' AND day >= current_date - 90
    GROUP BY tenant_id, style_id
) a ON a.tenant_id = s.tenant_id AND a.style_id = s.id
LEFT JOIN (
    SELECT tenant_id, style_id, sum(views) AS n
    FROM style_view_daily
    WHERE day >= current_date - 90
    GROUP BY tenant_id, style_id
) d ON d.tenant_id = s.tenant_id AND d.style_id = s.id
WHERE coalesce(a.n, 0) + coalesce(d.n, 0) > 0
ORDER BY coalesce(a.n, 0) + coalesce(d.n, 0) DESC, s.name;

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
