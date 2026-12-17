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

-- name: ListSignalDays :many
-- The days a client was active, by kind, for the 15 months up to the today argument: the studio's
-- calendar day, worked out by the caller (current_date is the database session's zone).
SELECT DISTINCT kind, day
FROM client_signals
WHERE client_id = @client_id AND day >= (sqlc.arg(today)::date - interval '15 months')::date
ORDER BY day, kind;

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
DELETE FROM client_signals;
