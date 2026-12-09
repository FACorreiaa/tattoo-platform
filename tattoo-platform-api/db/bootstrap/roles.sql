-- Cluster-wide roles. Idempotent: safe to run repeatedly and from concurrent sessions.
-- app_owner owns every object and runs migrations. app_runtime owns nothing, cannot bypass RLS.
-- Dev/test passwords equal the role names. Production roles are provisioned separately.
DO $$
BEGIN
  BEGIN
    CREATE ROLE app_owner LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD 'app_owner';
  EXCEPTION WHEN duplicate_object OR unique_violation THEN
    NULL;
  END;
  BEGIN
    CREATE ROLE app_runtime LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD 'app_runtime';
  EXCEPTION WHEN duplicate_object OR unique_violation THEN
    NULL;
  END;
END
$$;

ALTER ROLE app_owner LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE;
ALTER ROLE app_runtime LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB;
