-- Queries for client signals and anonymous style views (00015_styles_and_signals.sql).
-- Tenant tables: call these inside rls.WithTenant.

-- name: InsertSignal :execrows
-- One signal per client, kind, style, subject and day: a repeat is ignored (0 rows). day is
-- the studio's calendar day, worked out by the caller.
INSERT INTO client_signals (tenant_id, client_id, kind, style_id, subject_id, day)
VALUES (@tenant_id, @client_id, @kind, @style_id, @subject_id, @day)
ON CONFLICT DO NOTHING;

-- name: IncrementStyleView :exec
INSERT INTO style_view_daily (tenant_id, style_id, day, views)
VALUES (@tenant_id, @style_id, @day, 1)
ON CONFLICT (tenant_id, style_id, day) DO UPDATE SET views = style_view_daily.views + 1;

-- name: IncrementPostView :exec
-- An anonymous view of a post (00018_post_styles.sql).
INSERT INTO post_view_daily (tenant_id, post_id, day, views)
VALUES (@tenant_id, @post_id, @day, 1)
ON CONFLICT (tenant_id, post_id, day) DO UPDATE SET views = post_view_daily.views + 1;

-- name: IncrementStudioVisit :exec
-- Somebody opened a public page of the studio (00024_daily_counters.sql).
INSERT INTO studio_visit_daily (tenant_id, day, kind, visits)
VALUES (@tenant_id, @day, @kind, 1)
ON CONFLICT (tenant_id, day, kind) DO UPDATE SET visits = studio_visit_daily.visits + 1;

-- name: IncrementStyleViewBy :exec
-- Only the demo seed calls this, to give the anonymous counters more than one view.
INSERT INTO style_view_daily (tenant_id, style_id, day, views)
VALUES (@tenant_id, @style_id, @day, @views)
ON CONFLICT (tenant_id, style_id, day) DO UPDATE SET views = style_view_daily.views + EXCLUDED.views;

-- name: LatestInsightsConsent :one
-- The client's current insights consent: its latest row, as CurrentClientConsent. No row
-- means none was ever recorded.
SELECT *
FROM consents
WHERE client_id = @client_id AND channel = 'insights'
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: GetClientName :one
-- The client's name, for the first name the public page greets a visitor with.
SELECT name FROM clients WHERE id = @id;

-- name: DeleteClientSignals :exec
-- Only the demo seed calls this, on the owner pool (app_runtime cannot delete signals).
DELETE FROM client_signals WHERE tenant_id = sqlc.arg(tenant_id);

-- name: DeleteInsightsConsents :exec
-- Only the demo seed calls this, on the owner pool (app_runtime cannot delete consents).
-- Email and whatsapp consents stay.
DELETE FROM consents WHERE tenant_id = sqlc.arg(tenant_id) AND channel = 'insights';

-- name: DeleteStyleViewDaily :exec
-- Only the demo seed calls this, to write its anonymous views again.
DELETE FROM style_view_daily WHERE tenant_id = sqlc.arg(tenant_id);
