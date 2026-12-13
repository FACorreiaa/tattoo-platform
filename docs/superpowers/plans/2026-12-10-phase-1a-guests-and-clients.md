# Phase 1a — Guest-Aware Tenancy, Guest Artists and Client CRM Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An owner invites a guest artist for a spot, the guest signs in and sees only the clients assigned to them while the spot's access window is open and nothing after it, and every studio member can create, edit, search and assign clients.

**Architecture:** `rls.WithTenant` takes an `rls.Scope` (tenant, user, role) and sets `app.tenant_id`, `app.user_id` and `app.role` transaction-locally. Each tenant table keeps its permissive tenant policy and gains one RESTRICTIVE guest policy that is either *denied* (staff only) or *scoped* (staff, or an active guest through a scope predicate). Authentication decides per request whether a guest's spot window is open and maps the guest to role `guest` or `guest_inactive`. Postgres then enforces both. An operation access table in `httpx` turns role mismatches into clear 403s. A tenant header turns a studio switched in another tab into a 409.

**Tech Stack:** As Phase 0 (Go 1.27.5, Echo v5, pgx/v5, sqlc, goose, Postgres 18; React 19, TanStack Router + Query, Paraglide, React Aria). No new dependencies.

**Spec:** `docs/superpowers/specs/2026-12-09-tattoo-platform-design.md`. Sections: Decisions (guest artists), Tenancy + RLS (within-tenant scoping), Data model (Guests, CRM), Features → Guest artists, Phases → 1, Verification.

**Follow-on plan:** `docs/superpowers/plans/2026-12-10-phase-1b-vip-and-campaigns.md` covers jobs, the event ledger, VIP, consent, unsubscribe and campaigns. Both plans make up spec Phase 1. Run 1a first, because every 1b table is born with a guest stance.

## Starting state

- Branch from `main` **after PR #2 (`pre-pilot-auth-hardening`) is merged**. If it is not merged, branch from `pre-pilot-auth-hardening` itself. The rest of this plan assumes PR #2:
  - it adds migration `00004_magic_link_requester.sql`, so this plan's migrations start at `00005`;
  - it adds `internal/platform/clientip`;
  - it changes `identity/service.go` and `httpx/server.go` (per-address limiter, `TRUSTED_PROXIES`).
- `rls.Runner.WithTenant(ctx, tenantID uuid.UUID, fn)` has one production caller, `clients/service.go`, plus `cmd/seed/main.go` and 18 test call sites.
- `rlstest.TestEveryTenantTableHasForcedRLS` fails today on any non-permissive policy. Task 1 rewrites it.
- `memberships.role` CHECK allows `owner|artist|assistant`.
- The console has one route, `/app` (the client list). A user with more than one membership gets only the Phase 0 chooser; there is no switcher in the Shell yet.

## Rulings made while planning

Each ruling: what, why, cost if wrong.

1. **No `SECURITY DEFINER` functions in Phase 1.** This deviates from the spec, which names `guest_access_active` and definer lookups for unsubscribe tokens.
   - Why: a spike on Postgres 18 as `app_runtime` (2026-12-10) showed two things.
     - A definer function owned by `app_owner` reads **zero rows** from a FORCE-RLS table, because FORCE binds the owner.
     - A `set_config(…, true)` made inside the function to get round that **leaks into the caller's transaction**: after the call, the caller ran as `system` with the function's tenant.
   - Instead:
     - the guest window check is an ordinary query that the guest's own scope can read (Task 4);
     - unsubscribe tokens live in a global id-only table (plan 1b).
   - Cost if wrong: none for isolation. The spec's text needs a sync, which Task 9 does.
2. **Spot dates are calendar days plus a studio time zone.** The spec's `starts_at/ends_at` become `starts_on/ends_on date`, inclusive, plus `tenants.time_zone` (default `Europe/Lisbon`).
   - Why: spots are announced as day ranges ("12–20 Jan"), and the access window counts in days.
   - Cost if wrong: a later migration adds times.
3. **The access window lives in the DB role.** An inactive guest runs with `app.role = 'guest_inactive'`. That role matches only the guest's own `guest_spots` rows, so a missed check in Go still reads nothing.
   - Cost if wrong: none; the Go check stays too.
4. **An unset or unknown `app.role` now reads nothing.** Migration 00005 makes the image already running (which sets no role) see zero rows. That breaks the "backward compatible with the running image" rule.
   - Accepted because nothing is deployed.
   - Cost if wrong: a deployed Phase 0 image would go blank during rollout. Check `platform/infra` for a tattoo app before merging. There is none as of 2026-12-10.
5. **A guest who creates a client whose email the studio already has gets the same 409 `client_email_taken` as staff.** That reveals to a guest that the studio knows that email.
   - Accepted: guests are invited by the owner, and the alternative (auto-assigning the existing client) hands over studio data.
   - Cost if wrong: an email-probing guest. Revisit with rate limits if it matters.
6. **A client's creator is assigned to them** (`client_artists`) unless the creator is an `assistant`. A guest is always assigned. The row is inserted before the client, through a deferred foreign key. The spike showed this is the only order in which `INSERT … RETURNING` passes the guest policy.
7. **Studio switched in another tab:**
   - every unsafe request (POST/PUT/PATCH/DELETE) to a studio-scoped operation must carry `X-Tp-Tenant: <active tenant id>`;
   - a mismatch → 409 `studio_changed`, a missing header → 400 `studio_header_required`;
   - the web client sends the header from the session it rendered.
   - This closes the final-review recommendation from Phase 0.
   - Cost: bearer clients (future mobile) send the header too.
8. **Invite emails are sent synchronously after commit.** A send failure still returns 201 with `email_sent: false`, and the UI says to share the login link by hand. Plan 1b moves all mail to River.
9. **Shared contact normalisers.** `NormalizeEmail` moves from `identity` to a new platform package, `internal/platform/contact`, with `NormalizePhone` and `NormalizeInstagram`. `identity` and `clients` both use it, because features don't import each other.

## Global Constraints

Carried from Phase 0 (verbatim):

- Locales: `pt-PT` (default/base), `en`, `es`. Every message key exists in all three; CI fails otherwise.
- Tenant tables: `tenant_id uuid not null`, `ENABLE` + `FORCE ROW LEVEL SECURITY`, policy `tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid`.
- `set_config('app.tenant_id', $1, true)` — transaction-local only. Never session-level `SET`.
- DB roles: `app_owner` (migrations, owns all objects), `app_runtime` (LOGIN, NOSUPERUSER, NOBYPASSRLS, owns nothing). API and worker connect as `app_runtime`.
- Feature code never touches `*pgxpool.Pool`; it holds an `*rls.Runner`.
- Integrations are ports with fakes; tests never use real keys or real network (stub servers only).
- Performance budget: `/$slug` first-load JS ≤ 100 KiB gz, `/app` initial ≤ 200 KiB gz (`tools/check-bundle.ts`). Never raise without a decision.
- All visible text from Paraglide; colours, type, spacing from `@tp/ui-tokens`; controls are React Aria, ≥ 44 px, DESIGN.md focus ring.
- Commits end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

New in Phase 1:

- `app.role` values, exactly: `owner`, `artist`, `assistant`, `system`, `guest`, `guest_inactive`. Staff = `owner|artist|assistant|system`. `WithTenant` sets `app.tenant_id`, `app.user_id` (`''` for `uuid.Nil`) and `app.role` with `set_config(…, true)`.
- Every tenant table has exactly two policies:
  - `<table>_tenant`: PERMISSIVE, FOR ALL, the tenant expression above;
  - `<table>_guest`: RESTRICTIVE, FOR ALL, roles `{public}`, with the same expression in USING and WITH CHECK. The expression is either
    - **denied**: `app_is_staff()`, or
    - **scoped**: `app_is_staff() OR (app_current_role() = 'guest' AND <scope predicate>)`. The one exception is `guest_spots`, whose predicate also admits `guest_inactive`.
- A guest never sees the studio client list (only clients assigned through `client_artists`), VIP, campaigns, shop, revenue or settings.
- Guest access window: a confirmed spot opens access at 00:00 on `starts_on − guest_access_days_before` (default **14**) and closes it at 00:00 on `ends_on + 1 + guest_access_days_after` (default **7**), both in `tenants.time_zone`, so access runs through `ends_on + days_after` inclusive. Both are editable per studio, 0–60. A cancelled spot grants nothing, from the next request.
- A guest who is not in a window gets 403 `guest_spot_inactive` on every studio-data operation, and still sees their spots and can accept invitations.

## Review Focus

1. **A guest's spot ends or is cancelled mid-session.** The next request runs as `guest_inactive`: `GET /clients` is 403 `guest_spot_inactive`, and `/me` shows the spot `ended`, or `cancelled` after a cancel. Pinned in Task 4 (`TestGuestAccessEndsOnNextRequest`).
2. **Window boundaries in the studio's time zone, across the October DST change.** Spot 2026-10-12..2026-10-20 at Europe/Lisbon, defaults 14/7:
   - opens at 2026-09-28T00:00+01:00 (2026-09-27T23:00Z);
   - closes at 2026-10-28T00:00+00:00 (2026-10-28T00:00Z), after the 25 Oct change.
   - Each boundary is checked at −1 s and +0 s. Pinned in Task 3 (`TestGuestAccessWindow`).
3. **Studio switched in a second tab.** A POST from the stale tab gets 409 `studio_changed` and writes nothing. Pinned in Task 2 (`TestStaleTabWriteRejected`) and Task 7 (web: the 409 rechecks the session and shows `studio_changed`).
4. **One user who owns a studio and guests at another.** Switching active studio changes the scope: owner in their own studio, guest (or inactive guest) at the host. Neither leaks into the other. Pinned in Task 4 (`TestGuestWhoOwnsAStudio`).
5. **Contact input variants.**
   - Email `" Ana@Example.COM "` → `ana@example.com`.
   - Phone `"+351 912 345 678"` → `+351912345678`, and `"(+44) 7700-900123"` → `+447700900123`. `"912345678"` (no country code) is 422 `invalid_phone` (final review I2 restored per-field codes; it supersedes the Task 5 `invalid_field` ruling).
   - Instagram `"@Ana.Tattoo"` → `ana.tattoo`.
   - A duplicate email differing only by case is 409.
   - Pinned in Task 5 (`TestNormalize*`, `TestCreateClientDuplicateEmailCaseInsensitive`).

---

## File map

```
tattoo-platform-api/
  db/migrations/00005_guest_roles.sql        # role CHECK + helper functions + clients_guest (denied)
  db/migrations/00006_guests.sql             # tenants window/tz, guest_spots, client_artists, clients_guest → scoped
  db/migrations/00008_client_crm.sql         # clients columns + checks
  db/queries/{guests.sql,clients.sql,auth.sql,tenancy.sql}
  internal/platform/rls/{rls.go,scope.go}
  internal/platform/contact/{contact.go,contact_test.go}
  internal/platform/httpx/{access.go,access_test.go,server.go}
  internal/features/tenancy/context.go       # Principal.GuestActive, Principal.Scope()
  internal/features/identity/{service.go,handler.go}   # guest access + /me spot summary
  internal/features/guests/{service.go,handler.go,service_test.go,handler_test.go}
  internal/features/clients/{service.go,handler.go,service_test.go,handler_test.go}
  internal/platform/i18n/{messages/*.json,templates/guest_invite.{txt,html}.tmpl}
  internal/rlstest/{isolation_test.go,guest_test.go}
  cmd/seed/main.go
tattoo-platform-web/apps/web/
  src/lib/api.ts                             # X-Tp-Tenant + studio_changed handling
  src/features/clients/{ClientList,ClientForm,ClientDetail,AssignArtists}.tsx
  src/features/guests/{GuestSpots,InviteGuestForm,GuestWindowSettings,SpotStatus}.tsx
  src/features/session/{StudioSwitcher.tsx,ConsoleNav.tsx}
  src/routes/{app.index.tsx,app.clients.new.tsx,app.clients.$clientId.tsx,app.guests.tsx}
  src/ui/{Select.tsx,Checkbox.tsx,DateField.tsx}   # only those a task needs
  messages/{pt-PT,en,es}.json
  e2e/guests.spec.ts  e2e/clients.spec.ts
```

---

### Task 1: Scoped runner and guest-stance RLS

**Files:**
- Create: `tattoo-platform-api/internal/platform/rls/scope.go`, `tattoo-platform-api/db/migrations/00005_guest_roles.sql`, `tattoo-platform-api/internal/rlstest/guest_test.go`
- Modify: `internal/platform/rls/{rls.go,rls_test.go}`, `internal/features/tenancy/context.go`, `internal/features/clients/service.go`, `cmd/seed/main.go`, `internal/rlstest/isolation_test.go`, every test calling `WithTenant`, `AGENTS.md` (§3 Database access, §5 step 1, §6), `ARCHITECTURE.md` (Tenancy and RLS)

**Interfaces:**
- Produces:
  - `rls.Role` (string type) and constants `RoleOwner, RoleArtist, RoleAssistant, RoleSystem, RoleGuest, RoleGuestInactive` with the values in Global Constraints.
  - `rls.Scope{TenantID, UserID uuid.UUID; Role Role}`.
  - `rls.System(tenantID uuid.UUID) Scope`, with UserID `uuid.Nil`.
  - `(*Runner).WithTenant(ctx context.Context, s Scope, fn func(q *sqlc.Queries) error) error`. It errors with:
    - `ErrNoTenant` for a Nil tenant;
    - `ErrBadRole` for a role not in the list;
    - `ErrNoUser` for `guest`/`guest_inactive` with a Nil user.
    - None of these reach the database.
  - `tenancy.Principal` gains `GuestActive bool`, and `func (p Principal) Scope() rls.Scope`. A role of `"guest"` maps to `RoleGuest` when `GuestActive` is true and to `RoleGuestInactive` otherwise; other roles map 1:1.
  - SQL (migration 00005), STABLE, SECURITY INVOKER, owned by `app_owner`:
    - `app_current_role() returns text` = `nullif(current_setting('app.role', true), '')`;
    - `app_current_user_id() returns uuid`;
    - `app_is_staff() returns boolean` = `coalesce(app_current_role() IN ('owner','artist','assistant','system'), false)`.
  - The migration also:
    - widens `memberships.role` CHECK to add `'guest'` (drop and re-add the constraint);
    - adds `clients_guest` RESTRICTIVE FOR ALL USING/WITH CHECK `(app_is_staff())`. Task 3 turns it scoped.
  - `rlstest` fixture shape: `fixture{table string; stance stance; insert func(ctx, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error)}`, where `stance` is `denied|scoped` and `assignee` is `uuid.Nil` for an unassigned row (denied tables ignore it).

- [ ] **Step 1: Write the failing tests.**
  - `rls_test.go`:
    - `TestWithTenantSetsScope`: inside `WithTenant(ctx, Scope{T, U, RoleArtist}, …)`, `current_setting` returns T, U and `artist`.
    - `TestWithTenantRejectsBadScope`: table over `{Nil tenant → ErrNoTenant, Role "" → ErrBadRole, Role "admin" → ErrBadRole, RoleGuest + Nil user → ErrNoUser}`. Each with a pool of MaxConns=1 that is never acquired (assert `pool.Stat().AcquireCount()==0`).
    - `TestWithTenantDoesNotLeakToNextUse` extended: all three settings are empty on the next `Global` call.
  - `isolation_test.go` meta-test rewritten. Per tenant table:
    - exactly one PERMISSIVE policy, ALL, `{public}`, `tenantPolicyExpr` in both clauses;
    - exactly one RESTRICTIVE policy named `<table>_guest`, ALL, `{public}`, USING == WITH CHECK;
    - for a `denied` fixture, that text equals `guestDeniedExpr = "app_is_staff()"`, read back from `pg_policies` on `clients` after migration 00005, not typed;
    - a fixture with no stance fails.
  - `guest_test.go`, `TestGuestStance`, per fixture, for tenant A with guest user G (membership role `guest`):
    - (a) scope `{A, G, guest}` sees 0 rows of an unassigned row, and inserting an unassigned row is rejected with an RLS violation;
    - (b) for `scoped`, a row inserted with assignee G is visible to G and only that row;
    - (c) for `denied`, a row inserted with assignee G is still invisible to G;
    - (d) `guest_inactive` sees 0 rows;
    - (e) a raw transaction on the runtime pool that sets only `app.tenant_id` sees 0 rows;
    - (f) scopes `owner`, `artist`, `assistant` and `system` see every row.
  - `TestPrincipalScope` in `tenancy`: guest+active → `RoleGuest`, guest+inactive → `RoleGuestInactive`, owner → `RoleOwner`.
- [ ] **Step 2: Run** `cd tattoo-platform-api && go test ./internal/platform/rls/ ./internal/rlstest/ ./internal/features/tenancy/`. Expected: compile failure (no `rls.Scope`).
- [ ] **Step 3: Implement.**
  - Write `scope.go` and migration 00005, and change `WithTenant`. Make one `set_config` round-trip: `select set_config('app.tenant_id',$1,true), set_config('app.user_id',$2,true), set_config('app.role',$3,true)`.
  - Update callers:
    - `clients.Service.List` takes `tenancy.Principal` and calls `WithTenant(ctx, p.Scope(), …)`;
    - the seed uses `rls.System`;
    - tests use `rls.System(t)` unless they test a role.
  - Docs:
    - AGENTS.md §3 gets the new signature and a "Guest stance" bullet;
    - §5 step 1 gets "add `<table>_guest`, denied or scoped, and the fixture's stance";
    - §6 gets the pitfall "the scope must come from `Principal.Scope()` or `rls.System`, never be built from request input".
    - ARCHITECTURE.md Tenancy gets the same, plus Ruling 1's finding about definer functions.
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS, with `TestGuestStance/clients` passing as `denied`.
- [ ] **Step 5: Commit** `feat(api): scoped WithTenant and a guest policy on every tenant table`.

### Task 2: Operation access table and stale-tab guard

**Files:**
- Create: `tattoo-platform-api/internal/platform/httpx/{access.go,access_test.go}`, `tattoo-platform-web/apps/web/src/lib/api.ts`
- Modify: `internal/platform/httpx/server.go`, `api/openapi.yaml` (409/400/403 responses documented on unsafe operations), `apps/web/src/features/**` (use `api.ts`), `apps/web/messages/*.json`

**Interfaces:**
- Consumes: `tenancy.Principal` (Task 1).
- Produces:
  - `httpx.access` levels, applied by a strict middleware keyed on operationID:

    | Level | Meaning |
    |---|---|
    | `accessOpen` | No role rule. The handler does its own 401. |
    | `accessMember` | Staff or active guest. An inactive guest gets 403 `guest_spot_inactive`. |
    | `accessStaff` | Any guest gets 403 `forbidden_for_guest`. |
    | `accessOwner` | Anyone but the owner gets 403 `owner_only`. |

  - `operationAccess map[string]access`. Phase 0 entries:
    - `getHealth`, `getPublicStudio`, `requestMagicLink`, `verifyMagicLink`, `logout`, `getMe`, `setActiveTenant`: `accessOpen`;
    - `listClients`: `accessMember`.
  - An operationID missing from the map is treated as `accessStaff` and logged at error level.
  - Stale-tab rule: header `X-Tp-Tenant` must equal `principal.TenantID` for every POST/PUT/PATCH/DELETE operation that is either `accessMember|accessStaff|accessOwner` or listed in `staleTabOps map[string]bool`. `staleTabOps` holds `accessOpen` operations that still write studio data; it is empty in Phase 0, and Task 3 adds `acceptGuestSpot`. Missing → 400 `studio_header_required`; different → 409 `studio_changed`. The handler is not called in either case.
  - Web `src/lib/api.ts`:
    - `apiClient`, which adds `X-Tp-Tenant` from the active session to every request;
    - `isStudioChanged(error): boolean`.
    - On `studio_changed` the console rechecks `/me` and shows the message `studio_changed` ("Mudaste de estúdio noutro separador. Atualizámos esta página.").

- [ ] **Step 1: Write the failing tests.**
  - `TestEveryOperationHasAccess`: every operationID in `api.GetSwagger()` is a key of `operationAccess`, and every key exists in the spec.
  - `TestAccessLevels`: table over (level × role ∈ owner, artist, assistant, guest active, guest inactive) → status. It uses a stub strict handler that records whether it ran.
  - `TestStaleTabWriteRejected`: POST to an `accessMember` op with a different `X-Tp-Tenant` → 409 `studio_changed`, handler not run. With no header → 400 `studio_header_required`. GET with no header → handler runs.
  - Web `api.test.ts`: the header is sent with the active tenant id, and a 409 body `{code:"studio_changed"}` makes `isStudioChanged` true.
- [ ] **Step 2: Run** `go test ./internal/platform/httpx/` and `vp test`. Expected: FAIL.
- [ ] **Step 3: Implement** `access.go`, register it as strict middleware in `NewServer`, write `api.ts`, and move existing feature calls onto it. Add `studio_changed`, `forbidden_for_guest`, `owner_only` and `guest_spot_inactive` messages in three locales.
- [ ] **Step 4: Run** `task test && task lint && (cd tattoo-platform-web && vp run ready)`. Expected: PASS.
- [ ] **Step 5: Commit** `feat: per-operation role access and a stale-tab guard on writes`.

### Task 3: Guest spots, client assignment and invitations (API)

**Files:**
- Create: `db/migrations/00006_guests.sql`, `db/queries/guests.sql`, `internal/features/guests/{service.go,handler.go,service_test.go,handler_test.go}`, `internal/platform/i18n/templates/guest_invite.{txt,html}.tmpl`
- Modify: `api/openapi.yaml`, `internal/platform/httpx/{server.go,access.go}`, `internal/rlstest/isolation_test.go` (fixtures), `internal/platform/i18n/messages/*.json`, `cmd/server/main.go`

**Interfaces:**
- Consumes: `rls.Scope`, `Principal.Scope()` (Task 1); access levels (Task 2); `mailer.Mailer`.
- Produces:
  - Migration 00006:
    - `tenants` gains:
      - `guest_access_days_before int NOT NULL DEFAULT 14 CHECK (between 0 and 60)`;
      - `guest_access_days_after int NOT NULL DEFAULT 7 CHECK (between 0 and 60)`;
      - `time_zone text NOT NULL DEFAULT 'Europe/Lisbon'`, with no CHECK. `UpdateSettings` validates the zone with `time.LoadLocation` and rejects unknown names.
    - `guest_spots(tenant_id, id, user_id uuid NOT NULL REFERENCES users, guest_name text NOT NULL CHECK (length between 1 and 80), starts_on date NOT NULL, ends_on date NOT NULL CHECK (ends_on >= starts_on), status text NOT NULL DEFAULT 'invited' CHECK (status IN ('invited','confirmed','cancelled')), announce boolean NOT NULL DEFAULT false, created_at, cancelled_at timestamptz)`, PK `(tenant_id, id)`.
      - Guest predicate: `app_is_staff() OR (app_current_role() IN ('guest','guest_inactive') AND user_id = app_current_user_id())`.
      - Stance: scoped.
    - `client_artists(tenant_id, client_id, user_id REFERENCES users, created_at, PRIMARY KEY (tenant_id, client_id, user_id), FOREIGN KEY (tenant_id, client_id) REFERENCES clients (tenant_id, id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED)`.
      - Guest predicate: `user_id = app_current_user_id()`. Stance: scoped.
    - `clients_guest` replaced by: scoped, with predicate `EXISTS (SELECT 1 FROM client_artists ca WHERE ca.tenant_id = clients.tenant_id AND ca.client_id = clients.id AND ca.user_id = app_current_user_id())`.
  - `GuestAccessActive :one (now timestamptz) → bool`: a confirmed own spot with `now >= ((starts_on - days_before)::timestamp AT TIME ZONE time_zone)` and `now < ((ends_on + 1 + days_after)::timestamp AT TIME ZONE time_zone)`, joined to `tenants`. It is readable under `guest_inactive`.
  - `guests.Service`:
    - `NewService(db *rls.Runner, mail mailer.Mailer, cfg Config{PublicBaseURL string}, now func() time.Time)`;
    - `Invite(ctx, p tenancy.Principal, in InviteInput{Email, GuestName string; StartsOn, EndsOn time.Time; Announce bool}) (Spot, emailSent bool, err error)`;
    - `ListSpots(ctx, p) ([]Spot, error)`;
    - `Accept(ctx, p, spotID uuid.UUID) (Spot, error)`;
    - `Cancel(ctx, p, spotID uuid.UUID) (Spot, error)`;
    - `Settings(ctx, p) (Settings, error)`;
    - `UpdateSettings(ctx, p, Settings{DaysBefore, DaysAfter int; TimeZone string}) (Settings, error)`.
    - Errors: `ErrAlreadyMember`, `ErrBadDates`, `ErrSpotNotFound`, `ErrNotInvited`, `ErrBadSettings`.
    - `Spot` = id, user id, guest name, email, dates, status, announce, and `access ∈ upcoming|active|ended|cancelled`, computed with the same window rule.
  - Invite does all of this in one `WithTenant` (owner scope):
    - upserts the user by normalised email;
    - inserts membership `guest` (`ON CONFLICT DO NOTHING`); an existing non-guest membership → `ErrAlreadyMember`, and nothing is written;
    - inserts the spot.
    - After commit it renders `guest_invite` in the studio's `default_locale`: studio name, guest name, dates formatted for the locale, and the link `PUBLIC_BASE_URL + "/login"`. Then it sends.
  - OpenAPI:

    | Method and path | operationId | Access |
    |---|---|---|
    | GET `/guest-spots` | `listGuestSpots` | open, but needs an active studio |
    | POST `/guest-spots` | `inviteGuest` | owner |
    | POST `/guest-spots/{spotId}/accept` | `acceptGuestSpot` | open, only for a principal whose role is guest |
    | POST `/guest-spots/{spotId}/cancel` | `cancelGuestSpot` | owner |
    | GET `/studio/settings` | `getStudioSettings` | owner |
    | PATCH `/studio/settings` | `updateStudioSettings` | owner |

    - Response shapes: `GuestSpot`, `InviteGuestRequest`, `InviteGuestResponse{spot, email_sent}`, `StudioSettings{guest_access_days_before, guest_access_days_after, time_zone}`.
    - The stale-tab rule also applies to `acceptGuestSpot`: list it in `staleTabOps` even though it is `accessOpen`.
  - Errors:
    - 409 `already_member`;
    - 422 `invalid_dates` (`ends_on < starts_on`, or `starts_on` more than 365 days ahead);
    - 404 `guest_spot_not_found`;
    - 409 `spot_not_invited`;
    - 422 `invalid_settings`.

- [ ] **Step 1: Write the failing tests.**
  - Fixtures: `guest_spots` and `client_artists` (scoped), and `clients` switched to scoped. Each fixture's insert with assignee G creates the assignment.
  - `TestGuestAccessWindow`: the Review Focus 2 vectors, plus a cancelled spot → false, an invited spot → false, and a studio with 0/0 days → open only from `starts_on` 00:00 to `ends_on`+1 00:00.
  - `TestInviteGuest`:
    - a new email creates user, membership `guest` and spot `invited`, and the Outbox has one message to that email whose text contains the studio name and `/login`;
    - inviting the owner's own email → `ErrAlreadyMember` with no spot row;
    - a second invite for the same guest → a second spot and still one membership.
  - `TestAcceptGuestSpot`: the guest accepts their own invited spot → `confirmed`. Accepting another guest's spot → `ErrSpotNotFound`. Accepting a confirmed spot → `ErrNotInvited`.
  - `TestCancelGuestSpot`: sets `cancelled` and `cancelled_at`, and `GuestAccessActive` becomes false.
  - `TestUpdateStudioSettings`: 61 → `ErrBadSettings`, `"Mars/Base"` → `ErrBadSettings`, 30/10/`Europe/Madrid` saved.
  - Handler tests: an artist calling `inviteGuest` → 403 `owner_only`; the response codes above.
- [ ] **Step 2: Run** `go test ./internal/features/guests/ ./internal/rlstest/`. Expected: FAIL.
- [ ] **Step 3: Implement** the migration, queries, `task gen`, service, handler, httpx wiring, the template in three locales and the message keys.
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): guest spots, invitations and per-studio access window`.

### Task 4: Guest access in authentication and `/me`

**Files:**
- Modify: `internal/features/identity/{service.go,handler.go,service_test.go,handler_test.go}`, `db/queries/{auth.sql,guests.sql}`, `api/openapi.yaml` (`Membership.guest_spot`)

**Interfaces:**
- Consumes: `GuestAccessActive`, `Spot.access` rule (Task 3); `Principal.Scope()` (Task 1).
- Produces:
  - `identity.Service.authenticate`: when the active membership's role is `guest`, it runs `WithTenant(ctx, Scope{tenant, user, RoleGuestInactive}, q.GuestAccessActive(now))` and sets `Principal.GuestActive`. Non-guests make no extra query.
  - `identity.NewService` takes `now func() time.Time`. Production passes `time.Now`.
  - `/me`: each guest membership gains `guest_spot: GuestSpotSummary{id, starts_on, ends_on, status, access}`. That is the active spot; else the nearest upcoming confirmed or invited spot; else the latest past spot. It is read per guest membership under that tenant's `guest_inactive` scope. Staff memberships omit it.

- [ ] **Step 1: Write the failing tests.**
  - `TestGuestAccessEndsOnNextRequest`: a guest with an active spot gets 200 from `GET /clients`. The owner cancels the spot. The guest's next `GET /clients` (same session) → 403 `guest_spot_inactive`, and `/me` shows the spot `access: "cancelled"`.
  - `TestGuestWhoOwnsAStudio`: user U owns studio S1 and guests at S2, and has one client in S1 and one assigned in S2.
    - Active S1: `GET /clients` lists S1's clients only, and the principal role is owner.
    - After `PUT /me/active-tenant` S2, it lists only the assigned S2 client.
    - Outside the window it gets 403.
  - `TestMeGuestSpotSummary`: the active, upcoming and ended selection order above. A staff membership has no `guest_spot`.
- [ ] **Step 2: Run** `go test ./internal/features/identity/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): guests reach studio data only inside their spot window`.

### Task 5: Client CRM API

**Files:**
- Create: `internal/platform/contact/{contact.go,contact_test.go}`, `db/migrations/00008_client_crm.sql`, `internal/features/clients/service_test.go`
- Modify: `db/queries/clients.sql`, `internal/features/clients/{service.go,handler.go,handler_test.go}`, `internal/features/identity/service.go` (use `contact.NormalizeEmail`), `api/openapi.yaml`, `internal/platform/httpx/{server.go,access.go}`

**Interfaces:**
- Consumes: scoped `clients` and `client_artists` (Task 3), `Principal.Scope()`.
- Produces:
  - `contact.NormalizeEmail(s string) (string, bool)`, moved from identity with the same behaviour.
  - `contact.NormalizePhone(s string) (string, bool)`:
    - strip spaces, `-`, `.`, `(`, `)`;
    - a leading `00` → `+`;
    - result must match `^\+[1-9][0-9]{6,14}$`;
    - no `+` → false.
  - `contact.NormalizeInstagram(s string) (string, bool)`: trim, drop one leading `@`, lowercase, must match `^[a-z0-9._]{1,30}$`.
  - Migration 00008:
    - `clients` gains:
      - `locale text CHECK (locale IN ('pt-PT','en','es'))`;
      - `source text CHECK (source IN ('instagram','referral','walk_in','website','event','other'))`;
      - `referred_by_client_id uuid`, with `FOREIGN KEY (tenant_id, referred_by_client_id) REFERENCES clients (tenant_id, id)`;
      - `updated_at timestamptz NOT NULL DEFAULT now()`.
    - CHECKs: `email = lower(btrim(email))`, `phone_e164 ~ '^\+[1-9][0-9]{6,14}$'`, `instagram_handle ~ '^[a-z0-9._]{1,30}$'`.
    - Nothing is deployed, so the CHECKs are added VALID; the seed is already lowercase.
  - `clients.Service`:
    - `List(ctx, p, q string) ([]Client, int, error)`: case-insensitive match on name, email, phone or instagram; ordered by name, id;
    - `Create(ctx, p, ClientInput) (Client, error)`;
    - `Get(ctx, p, id) (ClientDetail, error)`;
    - `Update(ctx, p, id, ClientInput) (Client, error)`: full replace of editable fields;
    - `Assign(ctx, p, id, userID uuid.UUID) error`;
    - `Unassign(ctx, p, id, userID uuid.UUID) error`;
    - `Members(ctx, p) ([]Member, error)`: user id, email, role, and the guest's current or next spot dates.
    - `ClientInput{Name string; Email, Phone, Instagram, Locale, Source *string; ReferredBy *uuid.UUID}`.
    - `ClientDetail` = Client plus `ReferredBy *ClientRef{ID, Name}` plus `Artists []Member`.
    - Errors: `ErrNotFound`, `ErrEmailTaken`, `ErrInvalid{Field string}`, `ErrUnknownReferrer`, `ErrNotAMember`.
  - Create, in one `WithTenant`: generate the id in Go; insert `client_artists(id, creator)` first, unless the creator role is `assistant` (Ruling 6); then `INSERT clients … RETURNING *`.
  - OpenAPI:

    | Method and path | operationId | Access |
    |---|---|---|
    | GET `/clients?q=` | `listClients` | member |
    | POST `/clients` | `createClient` | member |
    | GET `/clients/{clientId}` | `getClient` | member |
    | PUT `/clients/{clientId}` | `updateClient` | member |
    | PUT `/clients/{clientId}/artists/{userId}` | `assignClientArtist` | staff |
    | DELETE `/clients/{clientId}/artists/{userId}` | `unassignClientArtist` | staff |
    | GET `/studio/members` | `listStudioMembers` | staff |

    - Client schema adds `phone`, `locale`, `source`, `created_at`.
    - Errors: 404 `client_not_found`, which is also what a guest gets for an unassigned client (never 403); 409 `client_email_taken`; 422 with a per-field code (`invalid_name`, `invalid_email`, `invalid_phone`, `invalid_instagram`, `invalid_locale`, `invalid_source`, `invalid_referrer`; final review I2); 422 `unknown_referrer`; 422 `not_a_member`.

- [ ] **Step 1: Write the failing tests.**
  - `TestNormalizeEmail`, `TestNormalizePhone`, `TestNormalizeInstagram`: the Review Focus 5 vectors, plus `"00351912345678"` → `+351912345678`, `"+0123"` → false, and a 31-char handle → false.
  - `TestCreateClientDuplicateEmailCaseInsensitive`.
  - `TestGuestCreatesOwnClient`: the guest creates one → the client is visible to the guest and to the owner, and `client_artists` holds the guest.
  - `TestGuestCannotSeeUnassigned`: `Get` → `ErrNotFound`, and `List` excludes the client.
  - `TestAssistantCreateNotAssigned`.
  - `TestAssignRequiresMember`.
  - `TestCrossTenantUpdate`: an update with tenant A's scope on tenant B's client id → `ErrNotFound`, and B's row is unchanged. This closes the Phase 0 deferred minor.
  - `TestUnknownReferrer`.
  - Handler tests for every code above.
- [ ] **Step 2: Run** `go test ./internal/platform/contact/ ./internal/features/clients/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): client create, edit, search and artist assignment`.

### Task 6: Seed — fictional contacts, a guest and spots

**Files:**
- Modify: `cmd/seed/main.go`, `cmd/seed/main_test.go` (create if absent), `README.md` (demo logins)

**Interfaces:**
- Consumes: Tasks 3 and 5 queries.
- Produces a demo studio with:
  - every client phone in the UK drama range `+447700900000–+447700900999`, and Instagram handles prefixed `tp.demo.`. This closes the Phase 0 "MUST FIX" minor;
  - guest `guest@estudio.test`, guest name `@tp.demo.guest`, with a confirmed spot from today−3 to today+4 (computed at seed time) and 3 assigned clients;
  - a second invited spot from today+40 to today+44 for the same guest;
  - the guest also owns a studio, `guest-studio`, with 2 clients. This exercises Review Focus 4 in the demo.
  - The seed stays idempotent.

- [ ] **Step 1: Write the failing test** `TestSeedIsFictionalAndIdempotent`:
  - running the seed twice gives the same counts;
  - every `phone_e164` matches `^\+447700900\d{3}$`;
  - every handle starts with `tp.demo.`;
  - `GuestAccessActive` for the guest at the demo studio is true.
- [ ] **Step 2: Run** `go test ./cmd/seed/`. Expected: FAIL.
- [ ] **Step 3: Implement.** README "Demo" lists `demo@estudio.test` (owner) and `guest@estudio.test` (guest).
- [ ] **Step 4: Run** `task test && task db:up && task migrate && task seed && task seed`. Expected: PASS, and the second seed changes nothing.
- [ ] **Step 5: Commit** `feat(api): seed a guest artist and fictional contact details`.

### Task 7: Web — clients

**Files:**
- Create: `src/features/clients/{ClientForm.tsx,ClientDetail.tsx,AssignArtists.tsx,clientQueries.ts}` with tests, `src/routes/{app.clients.new.tsx,app.clients.$clientId.tsx}`, `src/ui/Select.tsx` (native `<select>` styled with tokens, as the locale switcher), `e2e/clients.spec.ts`
- Modify: `src/features/clients/ClientList.tsx` (search, links, "Novo cliente"), `messages/*.json`

**Interfaces:**
- Consumes: `apiClient` and `isStudioChanged` (Task 2); the client endpoints (Task 5).
- Produces:
  - `/app` client list:
    - a search field, debounced 250 ms, that sets `?q=` in the URL;
    - each row links to `/app/clients/$clientId`.
  - `/app/clients/new` and the detail page's edit mode share `ClientForm`:
    - fields: name (required), email, phone (prefilled `+351 `), instagram, locale (pt-PT/en/es), source, and "referred by" (searchable among visible clients);
    - field errors map from the per-field codes and `client_email_taken`, by code alone.
  - The detail page shows contact, source, referrer and assigned artists. `AssignArtists` lets staff add or remove members from `GET /studio/members`; guests show their spot dates.
  - Guests see no `AssignArtists`. The member list is staff-only, so the component checks the role from `/me`.

- [ ] **Step 1: Write the failing tests.**
  - `ClientForm.test.tsx`: required name; a server `invalid_phone` shows the phone error; submit sends normalised input untouched (the server normalises).
  - `ClientList.test.tsx`: typing "ana" calls `?q=ana` after 250 ms; the 401/403 path rechecks the session (the Phase 0 deferred minor).
  - `ClientDetail.test.tsx`: a guest role hides the assign control.
- [ ] **Step 2: Run** `vp test`. Expected: FAIL.
- [ ] **Step 3: Implement.** Use React Aria for controls. Text comes from messages in 3 locales.
- [ ] **Step 4: Write** `e2e/clients.spec.ts`: the owner creates "Ana Teste" with phone `+44 7700 900111`, finds her by search, edits the instagram, and assigns the guest. An axe check runs on each page.
- [ ] **Step 5: Run** `vp run ready && vp run web#e2e`. Expected: PASS, `/app` ≤ 200 KiB.
- [ ] **Step 6: Commit** `feat(web): create, search, edit and assign clients`.

### Task 8: Web — guest spots, guest console and studio switcher

**Files:**
- Create: `src/features/guests/{GuestSpots.tsx,InviteGuestForm.tsx,GuestWindowSettings.tsx,SpotStatus.tsx,guestQueries.ts}` with tests, `src/features/session/StudioSwitcher.tsx` with test, `src/routes/app.guests.tsx`, `src/ui/{DateField.tsx,Checkbox.tsx}` (React Aria `DateField`/`Checkbox` styled with tokens)
- Modify: `src/features/session/{ConsoleNav.tsx,ConsoleLayout.tsx}`, `messages/*.json`

**Interfaces:**
- Consumes: Task 3 endpoints, `/me` `guest_spot` (Task 4).
- Produces:
  - Nav by role:
    - owner: Clientes, Guests;
    - artist and assistant: Clientes;
    - active guest: Os meus clientes.
  - Guest with `access ≠ active` at the active studio: the console renders `SpotStatus` instead of routes.
    - It shows the studio name, the spot dates and the status line.
    - `invited` shows "Aceitar" (POST accept, then refetch `/me`).
    - `upcoming` shows "Abre a {date}", the date the window opens, computed by the API.
    - `ended`/`cancelled` shows "Este guest spot terminou."
  - `/app/guests` (owner):
    - spots grouped as A decorrer / Próximos / Anteriores;
    - `InviteGuestForm` (email, guest name, start, end, announce);
    - per-spot "Cancelar";
    - `GuestWindowSettings` (days before/after, time zone select of `Europe/Lisbon`, `Europe/Madrid`, `Europe/London`, `Atlantic/Azores`, `Atlantic/Madeira`).
    - `email_sent: false` shows the message `invite_email_failed` with the login link to copy.
  - `StudioSwitcher` in the Shell when the user has more than one membership. It lists studios with the role and, for guests, the spot dates, and switches with `PUT /me/active-tenant`. This replaces the "chooser only" Phase 0 ruling.

- [ ] **Step 1: Write the failing tests.**
  - `SpotStatus.test.tsx`: the invited, upcoming and ended variants and their texts, and accept calls the API.
  - `GuestSpots.test.tsx`: grouping by `access`; cancel calls the API with `X-Tp-Tenant`.
  - `StudioSwitcher.test.tsx`: lists 2 memberships with roles and switches.
  - `ConsoleNav.test.tsx`: the role → items table above.
- [ ] **Step 2: Run** `vp test`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `vp run ready`. Expected: PASS within budgets.
- [ ] **Step 5: Commit** `feat(web): guest spots, guest console and studio switcher`.

### Task 9: Guest journey end to end, and docs

**Files:**
- Create: `apps/web/e2e/guests.spec.ts`
- Modify: `AGENTS.md`, `ARCHITECTURE.md`, `README.md`, `docs/superpowers/specs/2026-12-09-tattoo-platform-design.md` (sync Rulings 1–2: no definer functions, `starts_on/ends_on` + `time_zone`)

**Interfaces:**
- Consumes: everything above. The e2e signs in through the dev outbox, as `support.ts` does.

- [ ] **Step 1: Write** `e2e/guests.spec.ts` (phone viewport and desktop):
  - (1) The owner invites `e2e-guest-<rand>@estudio.test` for today..today+2.
  - (2) The guest signs in, switches to the studio, sees "Aceitar" and accepts.
  - (3) The guest creates client "Rui Guest", sees exactly that one client, and the nav has no Guests item.
  - (4) The guest opens `/app/clients/<id of a seeded owner client>` → not found.
  - (5) The owner cancels the spot.
  - (6) The guest reloads → `SpotStatus` "terminou", and client data is gone.
  - (7) The owner still sees "Rui Guest".
  - An axe check runs on every page.
- [ ] **Step 2: Run** `vp run web#e2e`. Expected: PASS, every spec, 3 consecutive runs (`--repeat-each 3` on `guests.spec.ts`).
- [ ] **Step 3: Sync docs.**
  - AGENTS.md: §3 roles and stance (from Task 1); §4 the `guests` feature and the `contact` package; §6 the pitfall "a SECURITY DEFINER function owned by app_owner sees nothing under FORCE RLS; don't set_config inside one".
  - ARCHITECTURE.md: Tenancy (scope, stances, window), Data model, Decision log (Rulings 1–3, 7).
  - README: demo logins.
  - Spec: the two deviations.
- [ ] **Step 4: Run** `task lint && task test && (cd tattoo-platform-web && vp run ready)`. Expected: PASS.
- [ ] **Step 5: Commit** `test(web): guest spot journey end to end; docs: guest-aware tenancy`.
