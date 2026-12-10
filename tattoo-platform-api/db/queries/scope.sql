-- name: CurrentScope :one
-- The settings rls.WithTenant sets, as the transaction sees them. Unset reads as the
-- empty string, so a test can check both what WithTenant sets and that none of it
-- outlives the transaction.
SELECT coalesce(current_setting('app.tenant_id', true), '')::text AS tenant_id,
       coalesce(current_setting('app.user_id', true), '')::text   AS user_id,
       coalesce(current_setting('app.role', true), '')::text      AS role;
