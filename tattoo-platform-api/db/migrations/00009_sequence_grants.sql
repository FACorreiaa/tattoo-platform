-- Sequences app_owner creates from now on are usable by app_runtime, as its tables
-- already are (00001). River's job table takes its ids from a bigserial, and
-- rivermigrate runs as app_owner straight after goose (db.Migrate), so this default
-- must exist before River's tables do. No sequence exists before this migration: every
-- earlier table keys on uuid or a composite.

-- +goose Up
ALTER DEFAULT PRIVILEGES FOR ROLE app_owner IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO app_runtime;

-- +goose Down
ALTER DEFAULT PRIVILEGES FOR ROLE app_owner IN SCHEMA public
    REVOKE USAGE, SELECT ON SEQUENCES FROM app_runtime;
