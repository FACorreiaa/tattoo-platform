# Phase 0 — Foundation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Repo with agent docs, a Go API and a React web app where a seeded demo studio's owner logs in by magic link in pt-PT, EN or ES and sees their studio, with Postgres RLS isolating every tenant table and CI proving it.

**Architecture:** Go module `tt-platform-api` in `tattoo-platform-api/` (Echo v5 + oapi-codegen strict server, pgx/v5 + sqlc, goose, River later). Every tenant-scoped query runs through `rls.WithTenant`, which sets `app.tenant_id` transaction-locally; the runtime DB role owns nothing and tables use FORCE RLS. Web is a Vite+ / pnpm monorepo in `tattoo-platform-web/` (React 19, TanStack Router + Query, Tailwind v4, Paraglide, React Aria Components) consuming a client generated from `tattoo-platform-api/api/openapi.yaml`.

**Tech Stack:** Go 1.27.5, labstack/echo/v5 v5.4.7, jackc/pgx/v5 v5.13.0, pressly/goose/v3 v3.30.2, sqlc v1.31.1, oapi-codegen/v2 v2.8.2, caarlos0/env/v11, stretchr/testify v1.12.1, Postgres 18; vite-plus (pin the version installed in the scaffold, ≥1.9.0), pnpm 12.28.0, React ^19.3.1, @tanstack/react-router ^1.170, @tanstack/react-query ^5.107, tailwindcss ^4.3.5, @inlang/paraglide-js ^2.18, react-aria-components, openapi-fetch ^0.17, openapi-typescript ^7.13, Playwright ^1.65.

**Spec:** `docs/superpowers/specs/2026-12-09-tattoo-platform-design.md`

## Starting state (user scaffold, commit 336fafe)

- `tattoo-platform-api/`: `go.mod` module `tt-platform-api`, go 1.27.5, echo/v5 v5.4.7; root `main.go` is a broken hello-world (newlines collapsed). Task 2 deletes it in favour of `cmd/server/main.go`.
- `tattoo-platform-web/`: `vp create` monorepo, pnpm 12.28.0, `pnpm-workspace.yaml` catalog (currently `latest` — pin it), `apps/website` (vanilla TS template), `packages/utils` (template), Vite+ `AGENTS.md`/`CLAUDE.md`/`GEMINI.md` (keep: Vite+ usage guide). Task 10 renames `apps/website` → `apps/web` (package name `web`, root `dev` script `vp run web#dev`), converts it to React, removes `packages/utils`. The nested `.git` was empty and has been removed; Vite+ git hooks (`.vite-hooks`) are not wired into the outer repo — CI is the gate.

## Global Constraints

- Locales: `pt-PT` (default/base), `en`, `es`. Every message key exists in all three; CI fails otherwise.
- Tenant tables: `tenant_id uuid not null`, `ENABLE` + `FORCE ROW LEVEL SECURITY`, policy `tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid`.
- `set_config('app.tenant_id', $1, true)` — transaction-local only. Never session-level `SET`.
- DB roles: `app_owner` (migrations, owns all objects), `app_runtime` (LOGIN, NOSUPERUSER, NOBYPASSRLS, owns nothing). API and worker connect as `app_runtime`.
- Feature code never touches `*pgxpool.Pool`; it holds an `*rls.Runner`. Only `internal/platform/{db,rls,testdb}`, `internal/rlstest`, `internal/platform/httpx` wiring and `cmd/**` may import pgxpool (lint-enforced, Task 13).
- Global (non-RLS) tables: `users`, `tenants`, `memberships`, `magic_links`, `sessions` — read directly via `rls.Global`. Later lookups *into* RLS tables before a tenant is known (unsubscribe tokens, webhooks) use `SECURITY DEFINER` functions returning only ids; none in Phase 0.
- Deviations from spec, decided here: TanStack Router instead of React Router (matches `shield-app-web`); passkeys deferred to Phase 4 (magic link only in Phase 0).
- Reserved slugs: `app, api, admin, auth, static, assets, dev, healthz, login, www, help, legal`.
- Slugs: `^[a-z0-9](?:[a-z0-9-]{1,38}[a-z0-9])$`, stored lowercase.
- Magic link: 32 random bytes, base64url; only SHA-256 hash stored; TTL 15 min; single use. Session token: 32 random bytes, hash stored, cookie `tp_session` HttpOnly, SameSite=Lax, Secure unless `ENV=dev`, 30-day sliding expiry. Also accepted as `Authorization: Bearer`.
- Integrations are ports with fakes; tests never use real keys or real network (stub servers only).
- No Anthropic/LLM code in Phase 0.
- Performance budget: public studio page (`/$slug`) first-load JS ≤ 100 KiB gz, `/app` initial ≤ 200 KiB gz, enforced in CI by `tools/check-bundle.ts`. The spec's target is 90; React and TanStack Router alone measure 91.5 KiB, so the gate is the measured 99.3 rounded up. Lower it when the stack allows; never raise it without a decision.
- Commits end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **Pooled connection reuse after `WithTenant`.** A connection returned to the pool must carry no `app.tenant_id`. Pinned in Task 4 (`TestWithTenantDoesNotLeakToNextUse`).
2. **Email input variations on magic-link request** (`" Ana@Example.COM "`). Normalised to trimmed lowercase, one user, same 202 response for known and unknown emails. Pinned in Task 8 (`TestRequestMagicLinkNormalisesEmail`, `TestRequestMagicLinkUnknownEmailSameResponse`).
3. **Magic link replay or expiry.** A second verify of the same token, or a verify after 15 min, gets 401 and no session. Pinned in Task 8.
4. **Accept-Language `pt`, `pt-BR`, `es-MX`, garbage.** Resolve to `pt-PT`, `pt-PT`, `es`, `pt-PT`. Pinned in Task 7 (`TestNegotiateLocale`).
5. **Logged-in user with zero or two memberships.** Zero: `/me` returns empty `memberships`, console shows a "no studio yet" state, no 500. Two: session's `active_tenant_id` decides; switching via `PUT /me/active-tenant` rejects tenants without membership with 403. Pinned in Task 8 and Task 12.

---

## File map

```
AGENTS.md  CLAUDE.md  README.md  ARCHITECTURE.md  DESIGN.md  Taskfile.yml  docker-compose.yml  .gitignore
.github/workflows/{ci-api.yml,ci-web.yml}
tattoo-platform-api/
  go.mod  sqlc.yaml  oapi-codegen.yaml  .golangci.yml
  api/openapi.yaml
  cmd/server/main.go           # wire config → pool → echo → listen
  cmd/seed/main.go             # idempotent demo studio
  db/bootstrap/roles.sql       # superuser-run, idempotent role creation (dev/test/infra)
  db/migrations/00001_tenancy.sql 00002_clients.sql 00003_auth.sql
  db/migrations/embed.go       # //go:embed *.sql
  db/queries/{tenancy,auth,clients}.sql
  internal/db/sqlc/            # generated, committed
  internal/config/config.go
  internal/platform/db/{pool.go,migrate.go}
  internal/platform/rls/rls.go
  internal/platform/testdb/testdb.go
  internal/platform/i18n/{locale.go,templates/*.tmpl,messages/{pt-PT,en,es}.json}
  internal/platform/mailer/{mailer.go,outbox.go,resend.go}
  internal/platform/httpx/{server.go,errors.go}
  internal/features/tenancy/{slug.go,service.go,handler.go,context.go}
  internal/features/identity/{tokens.go,service.go,handler.go,middleware.go}
  internal/features/clients/{service.go,handler.go}
  internal/api/api.gen.go      # generated, committed
  internal/rlstest/isolation_test.go
tattoo-platform-web/
  package.json  vite.config.ts  tsconfig.base.json  pnpm-workspace.yaml  pnpm-lock.yaml
  apps/web/{package.json,vite.config.ts,index.html,playwright.config.ts,project.inlang/settings.json,messages/{pt-PT,en,es}.json}
  apps/web/src/{main.tsx,router.tsx,routes/**,features/**,ui/**,styles/app.css}
  apps/web/e2e/login.spec.ts
  packages/api-client/{package.json,src/index.ts,src/schema.gen.ts}
  packages/ui-tokens/{package.json,theme.css}
  tools/check-i18n.ts  tools/check-bundle.ts
```

---

### Task 1: Agent and project docs (written by Fable)

**Files:**
- Create: `README.md`, `ARCHITECTURE.md`, `AGENTS.md`, `CLAUDE.md`, `DESIGN.md`

**Interfaces:**
- Consumes: spec; this plan (commands from Task 2's Taskfile, file map above).
- Produces: hard rules every later task follows; `DESIGN.md` tokens consumed by Task 10.

- [ ] **Step 1: One Fable implementer writes all five files** (`model: "fable"`; one author keeps them consistent). Inputs: the spec path, this plan path, and per-file templates:
  - README.md ← `apps/skyvisor/README.md` style; sections: what it is (pt-PT artist pain, one line per feature), quickstart (`task db:up && task migrate && task seed && task dev`), env var table (from Task 2 `Config`), demo login (`demo@estudio.test` via dev outbox), command table, repo layout.
  - ARCHITECTURE.md ← `apps/shield-app/docs/ARCHITECTURE.md`, `apps/north/north-client/ARCHITECTURE.md`; sections: context, system diagram (mermaid), tenancy + RLS (roles, policy, `WithTenant`, SECURITY DEFINER lookups, routing), data model, API conventions (OpenAPI-first, error shape `{code,message}`), ports/adapters table, jobs (River, tenant per job), infra (pointer to `platform/infra`, horus, no wildcard certs), decision log (Echo over Goravel, React/Vite+ over SvelteKit, RLS over DB-per-tenant, assisted WhatsApp, TanStack Router).
  - AGENTS.md ← `apps/skyvisor/AGENTS.md` (shape), `apps/north/north-client/AGENTS.md` (philosophy); sections: read-first list, hard rules (Global Constraints above verbatim + LLM rule from `platform/infra/docs/llm-haiku-trial.md` + "infra changes only in platform/infra"), layout, how to add a feature (migration → queries → sqlc → openapi → handler → web route → messages in 3 locales → RLS suite picks it up), pitfalls, commands. `CLAUDE.md` contains only `@AGENTS.md`.
  - DESIGN.md ← `apps/shield-app/DESIGN.md`; uses the `impeccable` skill; dark-first editorial: warm near-black surfaces, single ink accent, high-contrast serif display + grotesque UI, imagery-led; WCAG 2.2 AA, visible focus, reduced motion, 44 px targets. Must end with an exact token table (name → value) for colors, type scale, spacing, radii, motion durations — Task 10 copies it.
- [ ] **Step 2: Review all four for consistency** with spec and each other (same commands, same role names, same file paths). Fix contradictions inline.
- [ ] **Step 3: Commit**

```bash
git add README.md ARCHITECTURE.md AGENTS.md CLAUDE.md DESIGN.md
git commit -m "docs: add README, architecture, agent guide and design system"
```

### Task 2: API skeleton with health endpoint

**Files:**
- Modify: `tattoo-platform-api/go.mod`; Delete: `tattoo-platform-api/main.go`
- Create: `tattoo-platform-api/oapi-codegen.yaml`, `tattoo-platform-api/api/openapi.yaml`, `tattoo-platform-api/internal/config/config.go`, `tattoo-platform-api/internal/platform/httpx/{server.go,errors.go}`, `tattoo-platform-api/cmd/server/main.go`, `tattoo-platform-api/internal/api/api.gen.go`, `Taskfile.yml`, `docker-compose.yml`
- Test: `tattoo-platform-api/internal/platform/httpx/server_test.go`

**Interfaces:**
- Produces:
  - `config.Config{Env string "ENV" default dev; HTTPAddr string "HTTP_ADDR" default ":8080"; DatabaseURL string "DATABASE_URL" required (app_runtime); MigrateDatabaseURL string "MIGRATE_DATABASE_URL" (app_owner); PublicBaseURL string "PUBLIC_BASE_URL" default "http://localhost:5173"}` (Task 8 adds `Mailer mailer.Settings`) and `config.Load() (Config, error)`.
  - `httpx.NewServer(deps httpx.Deps) *echo.Echo` — registers strict handlers, request-id + slog request logging, recover, error handler emitting `{"code","message"}`.
  - `httpx.Deps` struct grows per task (`Tenancy`, `Identity`, `Clients`, `Mailer`, `Config`).
  - `oapi-codegen.yaml`: `package: api`, `generate: {models, echo5-server, strict-server, embedded-spec}`, `output: internal/api/api.gen.go`, `compatibility.always-prefix-enum-values: true` (copy shape from `apps/aaru/aaru-server-v2/oapi-codegen.yaml`, without its type-mappings).
  - Taskfile targets: `db:up` (compose up postgres:18 + run `tattoo-platform-api/db/bootstrap/roles.sql`), `migrate`, `seed`, `gen` (sqlc + oapi-codegen + api-client), `dev` (api + web), `dev:api`, `dev:web`, `test`, `lint`. Add `tattoo-platform-api/.env.example` with dev values: `DATABASE_URL=postgres://app_runtime:app_runtime@localhost:5432/tattoo?sslmode=disable`, `MIGRATE_DATABASE_URL=postgres://app_owner:app_owner@localhost:5432/tattoo?sslmode=disable`, `TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable`, `ENV=dev`. Compose superuser is `postgres`/`postgres`; dev database `tattoo` owned by `app_owner` is created by Task 3's `db:up` step.

- [ ] **Step 1: Write failing test** `TestHealthz`: `httptest` request `GET /healthz` → 200, body `{"status":"ok"}`, response header `X-Request-Id` non-empty.
- [ ] **Step 2: Run** `cd tattoo-platform-api && go test ./internal/platform/httpx/ -run TestHealthz` → FAIL (package missing).
- [ ] **Step 3: Implement** spec path `/healthz` (operationId `getHealth`), generate, implement handler, `cmd/server/main.go` wiring with graceful shutdown on SIGTERM (10 s).
- [ ] **Step 4: Run** test → PASS; `go build ./...` OK; `task db:up` brings Postgres up on 5432.
- [ ] **Step 5: Commit** `feat(api): skeleton server with health endpoint`.

### Task 3: Database roles, migrations runner, test DB helper

**Files:**
- Create: `tattoo-platform-api/db/bootstrap/roles.sql`, `tattoo-platform-api/db/migrations/{embed.go,00001_tenancy.sql}`, `tattoo-platform-api/internal/platform/db/{pool.go,migrate.go}`, `tattoo-platform-api/internal/platform/testdb/testdb.go`, `tattoo-platform-api/sqlc.yaml`, `tattoo-platform-api/db/queries/tenancy.sql`
- Test: `tattoo-platform-api/internal/platform/db/migrate_test.go`

**Interfaces:**
- Produces:
  - `roles.sql`: idempotent `DO $$ ... $$` creating `app_owner` (LOGIN, NOSUPERUSER) and `app_runtime` (LOGIN, NOSUPERUSER, NOBYPASSRLS); dev/test passwords equal role names.
  - `00001_tenancy.sql`: `tenants(id uuid pk default gen_random_uuid(), slug text unique not null check (slug ~ '<slug regex>'), name text not null, default_locale text not null default 'pt-PT' check (default_locale in ('pt-PT','en','es')), created_at timestamptz not null default now())`; `users(id, email text unique not null check (email = lower(btrim(email))), locale text null, created_at)`; `memberships(user_id fk, tenant_id fk, role text check (role in ('owner','artist','assistant')), created_at, pk(user_id, tenant_id))`. Ends with `GRANT USAGE ON SCHEMA public TO app_runtime` and `ALTER DEFAULT PRIVILEGES FOR ROLE app_owner GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO app_runtime` plus explicit grants for these tables.
  - `db.Open(ctx context.Context, url string) (*pgxpool.Pool, error)`.
  - `db.Migrate(ctx context.Context, ownerURL string) error` — goose with embedded FS, dialect postgres.
  - `testdb.New(t *testing.T) testdb.DB` where `type DB struct{ Owner, Runtime *pgxpool.Pool; Name string }`: reads `TEST_DATABASE_URL` (superuser), runs `roles.sql`, `CREATE DATABASE tp_test_<rand> OWNER app_owner`, migrates as app_owner, returns pools for both roles, drops DB in `t.Cleanup`. Skips with `t.Skip` when `TEST_DATABASE_URL` unset, except when `CI=true` → `t.Fatal`.
  - `sqlc.yaml`: shape of `apps/aaru/aaru-server-v2/sqlc.yaml` (pgx/v5, uuid → `github.com/google/uuid.UUID`, timestamptz → `time.Time`, jsonb → `json.RawMessage`, `emit_pointers_for_null_types: true`), schema `db/migrations`, queries `db/queries`, out `internal/db/sqlc`, package `sqlc`.

- [ ] **Step 1: Failing test** `TestMigrateCreatesTablesOwnedByAppOwner`: after `testdb.New`, query `pg_tables` for `tenants, users, memberships` → all present with `tableowner = 'app_owner'`; `TestRuntimeRoleIsNotPrivileged`: on Runtime pool `select rolsuper, rolbypassrls from pg_roles where rolname = current_user` → `false, false`.
- [ ] **Step 2: Run** `TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable go test ./internal/platform/db/` → FAIL.
- [ ] **Step 3: Implement** the files above; `task gen` produces sqlc code.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(api): db roles, goose migrations and test database helper`.

### Task 4: `rls.WithTenant` and the first tenant table

**Files:**
- Create: `tattoo-platform-api/internal/platform/rls/rls.go`, `tattoo-platform-api/db/migrations/00002_clients.sql`, `tattoo-platform-api/db/queries/clients.sql`
- Test: `tattoo-platform-api/internal/platform/rls/rls_test.go`

**Interfaces:**
- Consumes: `testdb.New`, sqlc `*sqlc.Queries`.
- Produces:
  - `rls.New(pool *pgxpool.Pool) *rls.Runner`.
  - `(*rls.Runner).WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(q *sqlc.Queries) error) error` — `BeginTx`, `select set_config('app.tenant_id', $1, true)`, `fn(sqlc.New(tx))`, commit; rollback on error or panic (re-panic). `uuid.Nil` → returns `rls.ErrNoTenant` without touching DB.
  - `(*rls.Runner).Global(ctx context.Context, fn func(q *sqlc.Queries) error) error` — same tx wrapper, no setting; for global tables only.
  - `00002_clients.sql`: `clients(tenant_id uuid not null references tenants, id uuid not null default gen_random_uuid(), name text not null, email text null, phone_e164 text null, instagram_handle text null, created_at timestamptz not null default now(), primary key (tenant_id, id), unique (tenant_id, email))`; ENABLE + FORCE RLS; policy `clients_tenant` FOR ALL USING and WITH CHECK the Global Constraints expression; grants to app_runtime.
  - Queries: `CreateClient(tenant_id, name, email) RETURNING *` (tenant_id passed explicitly, policy checks it), `ListClients() ORDER BY name`, `CountClients()`.

- [ ] **Step 1: Failing tests:**
  - `TestWithTenantScopesReads`: seed tenants A, B via Owner pool; insert one client each via `WithTenant`; `WithTenant(A)` → `ListClients` returns only A's.
  - `TestWithTenantDoesNotLeakToNextUse`: Runtime pool with `MaxConns=1`; run `WithTenant(A, …)`; then `pool.QueryRow("select current_setting('app.tenant_id', true)")` → `""` or NULL.
  - `TestWithTenantRollsBackOnError`: fn inserts then returns error → count 0 afterwards.
  - `TestWithTenantNilTenant`: `uuid.Nil` → `errors.Is(err, rls.ErrNoTenant)`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(api): transaction-local tenant scoping with RLS on clients`.

### Task 5: RLS isolation suite and meta-test

**Files:**
- Create: `tattoo-platform-api/internal/rlstest/isolation_test.go`

**Interfaces:**
- Consumes: `testdb.New`, `rls.WithTenant`.
- Produces: a table-driven suite that later phases extend by adding one `fixture` entry per new tenant table.

```go
type fixture struct {
    table  string
    insert func(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) error
}
```

- [ ] **Step 1: Write tests** (run as `Runtime` pool):
  - `TestEveryTenantTableHasForcedRLS`: query `information_schema.columns` for every table in `public` with a `tenant_id` column, excluding the explicit global allowlist `globalTables = []string{"memberships"}` (global by design, see Global Constraints); for each assert `pg_class.relrowsecurity AND relforcerowsecurity` and ≥1 row in `pg_policies`. Also assert every such table has a `fixture` entry (fails when a new table forgets to join the suite).
  - `TestTenantCannotReadOtherTenant`: per fixture, insert under A; `WithTenant(B)` → `select count(*) from <table>` = 0.
  - `TestUnsetTenantReadsNothing`: per fixture, insert under A; Runtime pool plain query count = 0.
  - `TestTenantCannotWriteOtherTenant`: per fixture, `WithTenant(B, insert with tenant_id A)` → error containing `row-level security`.
- [ ] **Step 2: Run** `go test ./internal/rlstest/` → PASS with `clients` fixture (tests are the deliverable; temporarily remove the clients policy locally to see `TestTenantCannotReadOtherTenant` fail, then restore).
- [ ] **Step 3: Commit** `test(api): RLS isolation suite and forced-RLS meta-test`.

### Task 6: Studio slugs and public studio lookup

**Files:**
- Create: `tattoo-platform-api/internal/features/tenancy/{slug.go,service.go,handler.go,context.go}`
- Modify: `tattoo-platform-api/db/queries/tenancy.sql` (add `GetTenantBySlug`)
- Modify: `tattoo-platform-api/api/openapi.yaml`, `tattoo-platform-api/internal/platform/httpx/server.go`
- Test: `tattoo-platform-api/internal/features/tenancy/{slug_test.go,service_test.go,handler_test.go}`

**Interfaces:**
- Produces:
  - `tenancy.NormalizeSlug(s string) (string, error)` — trim, lowercase, regex, reserved list; errors `ErrInvalidSlug`, `ErrReservedSlug`.
  - Query `GetTenantBySlug(slug) → id, slug, name, default_locale WHERE slug = lower(@slug)`, run via `rls.Global`.
  - `tenancy.Service.PublicStudio(ctx, slug string) (Studio, error)`; `Studio{ID uuid.UUID; Slug, Name, DefaultLocale string}`; `ErrStudioNotFound`.
  - `tenancy.Principal{UserID, TenantID uuid.UUID; Role string}`, `tenancy.WithPrincipal(ctx, Principal) context.Context`, `tenancy.PrincipalFrom(ctx) (Principal, bool)`.
  - OpenAPI `GET /public/studios/{slug}` (operationId `getPublicStudio`) → 200 `PublicStudio{slug,name,defaultLocale}` | 404 `{code:"studio_not_found"}`.

- [ ] **Step 1: Failing tests:** `TestNormalizeSlug` table: `"Demo"→"demo"`, `" ink-house "→"ink-house"`, `"app"→ErrReservedSlug`, `"a"→ErrInvalidSlug`, `"-x-"→ErrInvalidSlug`, `"tattoo_studio"→ErrInvalidSlug`. `TestPublicStudioCaseInsensitive`: tenant `demo`; `PublicStudio("DEMO")` returns it via Runtime pool. `TestGetPublicStudio404`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement**; DB check constraint on `tenants.slug` enforces the regex; reserved list enforced in `NormalizeSlug`, used by seed and future studio creation.
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(api): studio slugs and public studio lookup`.

### Task 7: Server-side i18n and localized login email

**Files:**
- Create: `tattoo-platform-api/internal/platform/i18n/{locale.go,render.go,messages/{pt-PT,en,es}.json,templates/login_link.txt.tmpl,templates/login_link.html.tmpl}`
- Test: `tattoo-platform-api/internal/platform/i18n/{locale_test.go,render_test.go}`

**Interfaces:**
- Produces:
  - `i18n.Locales = []string{"pt-PT","en","es"}`, `i18n.Default = "pt-PT"`.
  - `i18n.Negotiate(explicit, userLocale, acceptLanguage, tenantDefault string) string` — first valid of explicit → user → Accept-Language (via `golang.org/x/text/language` matcher; any `pt*` → `pt-PT`, any `es*` → `es`, any `en*` → `en`) → tenant default → `pt-PT`.
  - `i18n.Render(locale, name string, data any) (subject, text, html string, err error)` — messages JSON holds `subject` and strings; templates embedded.
  - Login email copy (exact): pt-PT subject `O teu link de acesso`; en `Your sign-in link`; es `Tu enlace de acceso`. Body states the link expires in 15 minutes.

- [ ] **Step 1: Failing tests:** `TestNegotiateLocale` table: `("", "", "pt", "")→pt-PT`, `("", "", "pt-BR,pt;q=0.9", "")→pt-PT`, `("", "", "es-MX", "")→es`, `("", "", "xx", "")→pt-PT`, `("", "en", "es", "")→en`, `("es","en","pt","")→es`, `("", "", "", "en")→en`. `TestMessageKeyParity`: every key in `pt-PT.json` exists in `en.json` and `es.json` and vice versa. `TestRenderLoginLink`: each locale → subject exact copy above, text contains URL and `15`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(api): locale negotiation and localized sign-in email`.

### Task 8: Magic-link auth, sessions, `/me`

**Files:**
- Create: `tattoo-platform-api/db/migrations/00003_auth.sql`, `tattoo-platform-api/db/queries/auth.sql`, `tattoo-platform-api/internal/platform/mailer/{mailer.go,outbox.go,resend.go}`, `tattoo-platform-api/internal/features/identity/{tokens.go,service.go,handler.go,middleware.go}`
- Modify: `tattoo-platform-api/api/openapi.yaml`, `httpx/server.go`, `config.go`
- Test: `tattoo-platform-api/internal/platform/mailer/resend_test.go`, `tattoo-platform-api/internal/features/identity/{service_test.go,handler_test.go}`

**Interfaces:**
- Consumes: `tenancy.WithPrincipal`, `rls.Global`, `i18n.Negotiate`, `i18n.Render(locale, "login_link", data)` (Task 7).
- Produces:
  - `00003_auth.sql`: `magic_links(token_hash bytea pk, user_id fk, expires_at, used_at null, created_at)`, `sessions(token_hash bytea pk, user_id fk, active_tenant_id uuid null references tenants, expires_at, created_at, last_seen_at)`; grants. Global tables (no tenant_id).
  - `mailer.Message{To, Subject, Text, HTML, Purpose string}`; `mailer.Mailer interface{ Send(ctx, Message) error }`; `mailer.Outbox` (in-memory, mutex, `Latest(to string) (Message, bool)`); `mailer.Resend{APIKey, From, BaseURL string; Client *http.Client}` ported from `apps/norviq/norviq-backend-v2/internal/platform/mailer/mailer.go`; `mailer.Settings{APIKey "RESEND_API_KEY"; FromEmail "MAIL_FROM"; FromName "MAIL_FROM_NAME" default "Tattoo Platform"}`; `mailer.New(s Settings, env string) Mailer` → Outbox when `env=dev` or unconfigured, else Resend.
  - `config.Config` gains `Mailer mailer.Settings` (`envPrefix` none).
  - `identity.NewToken() (raw string, hash []byte)`; `identity.HashToken(raw string) []byte`.
  - `identity.Service.RequestLink(ctx, email, locale, acceptLanguage string) error` — normalise email; unknown user → return nil without sending (no account auto-creation in Phase 0); known → insert magic link, render `login_link` in `i18n.Negotiate(locale, user.locale, acceptLanguage, tenantDefault)` (tenantDefault = `default_locale` of the user's earliest membership, `""` if none) and send mail with `{PublicBaseURL}/auth/verify?token=…`. Rate limit 5 requests per email per hour (count in `magic_links`) → silently drop.
  - `identity.Service.VerifyLink(ctx, raw string) (sessionRaw string, err error)` — `UPDATE magic_links SET used_at=now() WHERE token_hash=$1 AND used_at IS NULL AND expires_at > now() RETURNING user_id`; no row → `ErrInvalidLink`; create session, `active_tenant_id` = first membership by `created_at`.
  - `identity.Middleware(svc) echo.MiddlewareFunc` — reads cookie `tp_session` or Bearer; valid → `tenancy.WithPrincipal` (TenantID = active tenant, Role from membership); sliding expiry update at most once per hour.
  - OpenAPI: `POST /auth/magic-link {email, locale?}` → 202 always; `POST /auth/magic-link/verify {token}` → 204 + Set-Cookie | 401 `{code:"invalid_link"}`; `POST /auth/logout` → 204 clears cookie; `GET /me` → `Me{email, locale, activeTenant: PublicStudio|null, memberships:[{tenant:PublicStudio, role}]}`; `PUT /me/active-tenant {slug}` → 204 | 403 `{code:"not_a_member"}`; `GET /dev/outbox/latest?email=` (only registered when `ENV=dev`) → `{subject, text}`.

- [ ] **Step 1: Failing tests:**
  - `TestResendSendsPayload` (stub server, as in norviq): path `/emails`, `Authorization: Bearer k`, JSON `to/from/subject`.
  - `TestRequestMagicLinkNormalisesEmail`: user `ana@example.com`; `RequestLink(" Ana@Example.COM ", "pt-PT")` → Outbox has one message to `ana@example.com` containing `/auth/verify?token=`.
  - `TestRequestMagicLinkUnknownEmailSameResponse`: handler returns 202 for unknown and known; Outbox empty for unknown.
  - `TestVerifyLinkSingleUse`: second verify → `ErrInvalidLink`. `TestVerifyLinkExpired`: set `expires_at = now() - 1s` via Owner pool → `ErrInvalidLink`.
  - `TestRequestLinkRateLimited`: 6th request in an hour sends nothing.
  - `TestMeWithoutMembership`: `/me` → 200, `memberships: []`, `activeTenant: null`.
  - `TestSwitchActiveTenantRequiresMembership`: two memberships → switch OK; non-member slug → 403 `not_a_member`.
  - `TestDevOutboxNotRegisteredInProd`: `ENV=prod` → `GET /dev/outbox/latest` 404.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/features/identity/ ./internal/platform/mailer/ ./internal/rlstest/` → PASS.
- [ ] **Step 5: Commit** `feat(api): magic-link sign-in, sessions and /me`.

### Task 9: Clients list endpoint and demo seed

**Files:**
- Create: `tattoo-platform-api/internal/features/clients/{service.go,handler.go}`, `tattoo-platform-api/cmd/seed/main.go`
- Modify: `tattoo-platform-api/api/openapi.yaml`, `httpx/server.go`
- Test: `tattoo-platform-api/internal/features/clients/handler_test.go`, `tattoo-platform-api/cmd/seed/main_test.go`

**Interfaces:**
- Consumes: `rls.WithTenant`, `tenancy.PrincipalFrom`, `identity.Middleware`.
- Produces:
  - `clients.Service.List(ctx, tenantID uuid.UUID) ([]Client, error)`.
  - OpenAPI `GET /clients` (auth required) → `{items: Client[], total: int}`; `Client{id, name, email?, instagramHandle?}`; 401 `{code:"unauthenticated"}`; 403 `{code:"no_active_studio"}` when principal has no tenant.
  - `seed.Run(ctx context.Context, ownerPool *pgxpool.Pool) error` — idempotent (upserts on slug/email): tenant `demo` "Estúdio Tinta Demo" pt-PT; user `demo@estudio.test` owner; second tenant `outro` "Outro Estúdio" with one client (proves isolation in demo); 24 clients for `demo` with pt/es/en names and Instagram handles.

- [ ] **Step 1: Failing tests:** `TestListClientsScopedToActiveTenant`: session for `demo` owner → 24 items, none from `outro`. `TestListClientsUnauthenticated` → 401. `TestSeedIsIdempotent`: run twice → `demo` has 24 clients, 1 owner membership.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.** Seed runs as owner but writes clients through `rls.WithTenant` on the owner pool (FORCE RLS applies to owner too).
- [ ] **Step 4: Run** → PASS. Manual: `task db:up && task migrate && task seed && task dev:api`; `curl -XPOST localhost:8080/auth/magic-link -d '{"email":"demo@estudio.test"}' -H 'content-type: application/json'` → 202; `curl localhost:8080/dev/outbox/latest?email=demo@estudio.test` shows pt-PT link.
- [ ] **Step 5: Commit** `feat(api): clients list and idempotent demo seed`.

### Task 10: Web monorepo, design tokens, UI primitives

**Files:**
- Create: `tattoo-platform-web/{package.json,vite.config.ts,tsconfig.base.json,tsconfig.json}`, `tattoo-platform-web/packages/ui-tokens/{package.json,theme.css}`, `tattoo-platform-web/packages/api-client/{package.json,src/index.ts,src/schema.gen.ts}`, `tattoo-platform-web/apps/web/{package.json,vite.config.ts,index.html,tsconfig.json}`, `tattoo-platform-web/apps/web/src/{main.tsx,router.tsx,styles/app.css,ui/{Button.tsx,TextField.tsx,Badge.tsx,Shell.tsx}}`
- Test: `tattoo-platform-web/apps/web/src/ui/Button.test.tsx`, `tattoo-platform-web/packages/api-client/src/client.test.ts`

**Interfaces:**
- Consumes: DESIGN.md token table (Task 1); `tattoo-platform-api/api/openapi.yaml`.
- Produces:
  - Root `package.json` mirrors `apps/shield-app/shield-app-web/package.json` (workspaces `packages/*`, `apps/*`, `tools/*`; scripts `ready/dev/typecheck/lint/fmt:check/build/test/e2e`; pnpm workspace + catalog in `pnpm-workspace.yaml`, catalog entries pinned to exact versions instead of `latest`). Root `vite.config.ts` copies shield's `fmt` + `lint` blocks (all stable oxlint categories at error).
  - `@tp/ui-tokens/theme.css`: Tailwind v4 `@theme { --color-*, --font-display, --font-ui, --text-*, --radius-*, --ease-*, --duration-* }` exactly from DESIGN.md; `@media (prefers-reduced-motion: reduce)` zeroes durations.
  - `@tp/api-client`: `createApiClient(baseUrl = "/api"): Client<paths>` using openapi-fetch with `credentials: "include"`; `generate` script `openapi-typescript ../../../tattoo-platform-api/api/openapi.yaml -o src/schema.gen.ts`.
  - `apps/web` dev server proxies `/api` → `http://localhost:8080` (rewrite strip `/api`). TanStack Router file-based (`@tanstack/router-plugin`), QueryClient in `main.tsx`.
  - UI primitives on react-aria-components: `Button({variant: "primary"|"ghost", ...AriaButtonProps})`, `TextField({label, error?, ...})`, `Badge({tier?: "bronze"|"silver"|"gold"|"black"})`, `Shell({nav, children})`. Min hit area 44 px.

- [ ] **Step 1: Failing tests:** `Button.test.tsx`: renders accessible name, `onPress` fires on click and Enter, has class giving `min-height: 44px` token. `client.test.ts`: `createApiClient("http://x").GET("/healthz")` hits `http://x/healthz` (mock fetch) with `credentials: "include"`.
- [ ] **Step 2: Run** `cd tattoo-platform-web && vp install && vp test` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `vp test` PASS, `vp check` PASS, `vp run web#dev` serves.
- [ ] **Step 5: Commit** `feat(web): Vite+ monorepo, design tokens, api client and UI primitives`.

### Task 11: Web i18n (Paraglide, pt-PT/EN/ES)

**Files:**
- Create: `tattoo-platform-web/apps/web/project.inlang/settings.json`, `tattoo-platform-web/apps/web/messages/{pt-PT,en,es}.json`, `tattoo-platform-web/apps/web/src/features/i18n/{LocaleSwitcher.tsx,locale.ts}`, `tattoo-platform-web/tools/check-i18n.ts`
- Modify: `tattoo-platform-web/apps/web/vite.config.ts` (add `paraglideVitePlugin({ project: "./project.inlang", outdir: "./src/paraglide" })`)
- Test: `tattoo-platform-web/apps/web/src/features/i18n/locale.test.ts`

**Interfaces:**
- Produces:
  - `settings.json`: shape of `apps/lumina/LuminaVaultWebApp/project.inlang/settings.json` with `"baseLocale": "pt-PT"`, `"locales": ["pt-PT","en","es"]`.
  - `locale.ts`: `resolveInitialLocale(stored: string | null, navigatorLanguages: readonly string[]): "pt-PT"|"en"|"es"` — same rules as server `Negotiate`; persists choice in `localStorage["tp.locale"]` and sends it as `locale` on `/auth/magic-link`.
  - `LocaleSwitcher` — React Aria `Select` with endonyms `Português`, `English`, `Español`.
  - `tools/check-i18n.ts` — exits 1 listing missing keys across the three JSON files.

- [ ] **Step 1: Failing tests:** `resolveInitialLocale(null, ["pt-BR"]) === "pt-PT"`, `(null, ["es-AR","en"]) === "es"`, `(null, ["de"]) === "pt-PT"`, `("en", ["es"]) === "en"`, `("xx", ["es"]) === "es"`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `vp test` PASS; `node tools/check-i18n.ts` exit 0; deleting a key from `es.json` makes it exit 1 (revert).
- [ ] **Step 5: Commit** `feat(web): Paraglide i18n with pt-PT, English and Spanish`.

### Task 12: Login, console shell and public studio page

**Files:**
- Create: `tattoo-platform-web/apps/web/src/routes/{__root.tsx,login.tsx,auth.verify.tsx,app.tsx,app.index.tsx,$slug.index.tsx}`, `tattoo-platform-web/apps/web/src/features/session/{useMe.ts,RequireSession.tsx}`, `tattoo-platform-web/apps/web/src/features/clients/ClientList.tsx`, `tattoo-platform-web/apps/web/e2e/login.spec.ts`, `tattoo-platform-web/apps/web/playwright.config.ts`
- Test: `tattoo-platform-web/apps/web/e2e/login.spec.ts`, `tattoo-platform-web/apps/web/src/features/session/RequireSession.test.tsx`

**Interfaces:**
- Consumes: `createApiClient`, UI primitives, Paraglide `m.*`, `/auth/*`, `/me`, `/clients`, `/public/studios/{slug}`, `/dev/outbox/latest`.
- Produces:
  - `/login`: email field → POST magic-link → "check your email" state (same copy whether or not the email exists).
  - `/auth/verify?token=`: POST verify → navigate `/app`; 401 → localized "link expired or already used" with "send a new link".
  - `/app`: `RequireSession` (401 → `/login`); `Shell` with studio name, `LocaleSwitcher`, logout; index lists clients (`ClientList`, skeleton while loading, empty state). Zero memberships → "no studio yet" state.
  - `/$slug`: public studio page (name, placeholder hero), 404 page for unknown slug; reserved slugs never reach it (static routes win).
  - Lazy-load `/app` route chunk.

- [ ] **Step 1: Failing tests:** `RequireSession.test.tsx`: `/me` 401 → redirect to `/login`; `/me` with `memberships: []` → renders `no-studio` test id. Playwright `login.spec.ts`, mobile viewport (390×844), for each locale `pt-PT, en, es`: set locale → `/login` → submit `demo@estudio.test` → read `/api/dev/outbox/latest?email=…` → visit link → `/app` shows `Estúdio Tinta Demo` and 24 client rows, none named from `outro` seed; run axe (`@axe-core/playwright`) on `/login` and `/app` → 0 serious/critical violations. Second test: reuse the same link → "expired or already used" message.
- [ ] **Step 2: Run** `vp run web#e2e` (API + seed running) → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** → PASS.
- [ ] **Step 5: Commit** `feat(web): magic-link login, console shell and public studio page`.

### Task 13: CI, lint guards and budgets

**Files:**
- Create: `.github/workflows/ci-api.yml`, `.github/workflows/ci-web.yml`, `tattoo-platform-api/.golangci.yml`, `tattoo-platform-web/tools/check-bundle.ts`

**Interfaces:**
- Consumes: everything above.
- Produces:
  - `ci-api.yml` modelled on `apps/shield-app/.github/workflows/ci-backend.yml`: paths `tattoo-platform-api/**`; service `postgres:18`; `TEST_DATABASE_URL`; `CI=true`; steps: sqlc v1.31.1 `diff`, oapi-codegen regenerate + `git diff --exit-code internal/api`, `go test ./... -count=1 -race`, `CGO_ENABLED=0 go build ./cmd/...`; lint job golangci-lint v2.15.0 + `fmt --diff`.
  - `.golangci.yml`: `depguard` rule — `github.com/jackc/pgx/v5/pgxpool` allowed only in `internal/platform/{db,rls,testdb}`, `cmd/**`, `internal/rlstest`, `internal/platform/httpx` (Deps wiring); denied in `internal/features/**`.
  - `ci-web.yml` modelled on `apps/shield-app/.github/workflows/ci-web.yml`: lint, typecheck, test, `node tools/check-i18n.ts`, api-client drift (`generate` + `git diff --exit-code`), build + `node tools/check-bundle.ts`, e2e job with postgres service + API + seed.
  - `check-bundle.ts`: reads Vite manifest; public entry (root + `$slug` route) gz JS < 90 KB; `/app` initial gz < 200 KB; exit 1 with table on breach.

- [ ] **Step 1: Verify guards fail when they should:** add `import "github.com/jackc/pgx/v5/pgxpool"` in `internal/features/clients/service.go` → `golangci-lint run` reports depguard (revert). Lower budget constant to 1 KB → `check-bundle.ts` exits 1 (revert).
- [ ] **Step 2: Run locally** `task lint && task test` and `cd tattoo-platform-web && vp run ready` → all green.
- [ ] **Step 3: Commit** `ci: api and web pipelines with RLS, i18n, drift and bundle checks`.
- [ ] **Step 4: Update README.md** quickstart/commands if anything drifted from Task 1; commit `docs: sync README with final commands`.

---

## Phase 0 exit check

- `task db:up && task migrate && task seed && task dev` → log in as `demo@estudio.test` in pt-PT, EN, ES on a phone viewport; console shows demo studio and 24 clients.
- `go test ./...` green including `internal/rlstest`.
- Both CI workflows green on a pushed branch (once a GitHub remote exists — creating it is the user's call).
