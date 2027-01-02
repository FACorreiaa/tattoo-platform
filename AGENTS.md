# AGENTS.md — Tattoo Platform

**Read this before editing anything.** These are the rules every task follows.
"Tattoo Platform" is a placeholder name; `tattoo-platform` is the codename and does not change.

## 1. Read first

| When | Read |
|---|---|
| Always | This file |
| Touching the database, tenancy, auth, jobs or integrations | [ARCHITECTURE.md](ARCHITECTURE.md) |
| Touching anything a person sees | [DESIGN.md](DESIGN.md) (§3 for the theme contract and light/dark) |
| Adding or changing a theme | DESIGN.md §3 "Adding a theme", `tattoo-platform-web/packages/ui-tokens/` |
| Running web tooling | `tattoo-platform-web/AGENTS.md` (Vite+ and the `vp` CLI) |
| Unsure what the product should do | `docs/superpowers/specs/2026-12-09-tattoo-platform-design.md` |
| Planning work, or asking what is left for the MVP | [MVP.md](MVP.md) (tick items as they merge) |
| Working on a phase | Its plan in `docs/superpowers/plans/` |
| Fixing or adding UI | The open UI/UX items in `docs/BACKLOG.md` |
| Writing LLM provider code | `platform/infra/docs/llm-haiku-trial.md` (outside this repo) |
| Anything about deploys, secrets or the cluster | `~/Work/production/CLAUDE.md` and `platform/infra` |

The spec governs, except for these deviations decided after it was written: top-level
folders are `tattoo-platform-api/` and `tattoo-platform-web/` (not `api/`, `web/`); the
database entry point is `rls.New(pool)` and its `*rls.Runner` methods (not
`rls.WithTenant(ctx, pool, …)`); TanStack Router (not React Router); passkeys move to
Phase 4; the tenant's locale column is `default_locale`; the global-table list is
the one in section 3; there are no `SECURITY DEFINER` functions (section 6); and guest
spots are calendar days, `starts_on`/`ends_on` inclusive, in the studio's `tenants.time_zone`
(not `starts_at`/`ends_at`). For connected calendars: one connection per artist and studio, with the
state of a sign-in at Google on that row (no `oauth_states` table), and which sessions are in which
calendar in `calendar_events` (no `gcal_event_id` on `appointments`). The studio's Instagram keeps its
sign-in's state on its row too. From the pilot feedback of
2026-12-17 (spec, "Pilot feedback"): health questions are allowed, but only in the pre-appointment
form, never in the intake, an LLM prompt, a transcript or job arguments; and a client is identified by
a personal tokenised link with opt-in consent (`client_links`, `consents.channel = 'insights'`), not
by an account.

## 2. What we are building

A multi-tenant SaaS for tattoo studios: VIP client ranking and campaigns, AI intake with a
placement sketch, agenda, portfolio and a design shop. It has to work as a sales demo and
as a real pilot, so it is demo-grade polish on production-grade foundations.

- **Tenant isolation is the product's spine.** A studio seeing another studio's client is
  the worst bug we can ship. Postgres enforces it; application code never gets the chance to forget.
- **The interface is the selling point.** Follow DESIGN.md exactly and use its tokens.
- **Simple and explicit over clever.** Explicit transactions, explicit dependencies,
  explicit errors. No ORM, no magic. Build the feature, not a framework for it.
- **Every integration is a port with a fake.** The demo studio and the tests run with no
  external service.

## 3. Hard rules

### Global constraints (from the Phase 0 plan, verbatim)

- Locales: `pt-PT` (default/base), `en`, `es`. Every message key exists in all three; CI fails otherwise.
- Tenant tables: `tenant_id uuid not null`, `ENABLE` + `FORCE ROW LEVEL SECURITY`, policy `tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid`.
- `set_config('app.tenant_id', $1, true)` — transaction-local only. Never session-level `SET`.
- DB roles: `app_owner` (migrations, owns all objects), `app_runtime` (LOGIN, NOSUPERUSER, NOBYPASSRLS, owns nothing). API and worker connect as `app_runtime`.
- Feature code never touches `*pgxpool.Pool`; it holds an `*rls.Runner`. Only `internal/platform/{db,rls,testdb}`, `internal/rlstest`, `internal/platform/httpx` wiring and `cmd/**` may import pgxpool (lint-enforced, Task 13).
  *Phase 1b: `internal/platform/jobs` too, because River's driver takes the pool.*
- Global (non-RLS) tables: `users`, `tenants`, `memberships`, `magic_links`, `sessions` — read directly via `rls.Global`. Later lookups *into* RLS tables before a tenant is known (unsubscribe tokens, webhooks) use `SECURITY DEFINER` functions returning only ids; none in Phase 0.
  *Superseded in Phase 1a (planning ruling 1): no `SECURITY DEFINER` functions at all; such
  lookups go through a global table of ids (section 6).*
  *Phase 1b: the global tables are `users`, `tenants`, `memberships`, `magic_links`, `sessions`
  and `unsubscribe_tokens` (the first such id table), plus River's own `river_*` tables.*
  *Phase 2d: `client_links` joins them, a client's personal link, the second id table.*
- Deviations from spec, decided here: TanStack Router instead of React Router (matches `shield-app-web`); passkeys deferred to Phase 4 (magic link only in Phase 0).
- Reserved slugs: `app, api, admin, auth, static, assets, dev, healthz, login, www, help, legal`.
- Slugs: `^[a-z0-9](?:[a-z0-9-]{1,38}[a-z0-9])$`, stored lowercase.
- Magic link: 32 random bytes, base64url; only SHA-256 hash stored; TTL 15 min; single use. Session token: 32 random bytes, hash stored, cookie `tp_session` HttpOnly, SameSite=Lax, Secure unless `ENV=dev`, 30-day sliding expiry. Also accepted as `Authorization: Bearer`.
- Integrations are ports with fakes; tests never use real keys or real network (stub servers only).
- No Anthropic/LLM code in Phase 0.
- Performance budget: public studio page (`/$slug`) first-load JS ≤ 100 KiB gz, `/app` initial ≤ 200 KiB gz, enforced in CI by `tools/check-bundle.ts`. The spec's target is 90; React and TanStack Router alone measure 91.5 KiB, so the gate is the measured 99.3 rounded up. Lower it when the stack allows; never raise it without a decision.
  *Phase 1b (ruling C25): raised to 102 KiB by that decision, in its own commit: every route adds its stub to the shared entry, and the five Phase 1b routes pushed `/$slug` past 100 KiB. `/u/$token` is gated too, at 130 KiB (measured 125.0, rounded up to the next 5).*
  *Theme work, PR B (the owner's "measure, then raise in its own commit"): `/$slug` raised to 115 KiB, because shadcn's `cn` brings tailwind-merge (about 10 KiB) into the shared entry with the public footer's pickers (measured 111.4). `/u/$token` lowered to 120 KiB (measured 115.7 without React Aria).*
  *Owner decision 2026-12-20: `/$slug` raised to 120 KiB (measured 114.7 after Phase 2d), so that Phase 2b's routes have room.*
  *Phase 2b slice 1: `/$slug/intake` is gated at 160 KiB (measured 159.9). Its optional parts (a style's posts, the privacy dialog, the image upload) load with `import()`; keep it that way.*
  *Phase 2c slice 2: `/$slug/book` is gated at 150 KiB (measured 149.9) and `/$slug/booking/$token` at 130 KiB (129.8). Every route's list of preloads sits in the entry of every page, so these two routes, the sign-in pages, the privacy dialog, what sends the intake (`sendIntake`), a guest's link on `/$slug` (`GuestAsk`) and the parts a public page can stand without, like the console's, load what they import once their own chunk is here (`LEAN_CHUNK` in `vite.config.ts`). Without that `/$slug/intake` (159.9 now) passes its 160. `/$slug` measures 119.9 of its 120. On a first visit to `/$slug/book` the server names its files in the HTML instead (`page-files.json`, ARCHITECTURE.md), which costs the entry nothing.*
  *Phase 2c slice 5: a module that the intake shares with another page can become a chunk of its own in the intake's first load, and even the words of `m.intake_*` do. So the form before a session has its own fields and `form_*` messages; do not merge the two without measuring.*
- Commits end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

### Database access

The only way to the database is an `*rls.Runner` from `rls.New(pool)`:

```go
runner.WithTenant(ctx, scope, func(q *sqlc.Queries) error { … }) // tenant tables
runner.Global(ctx, func(q *sqlc.Queries) error { … })            // the global tables only
runner.WithTenantJobs(ctx, scope, func(q *sqlc.Queries, enq rls.Enqueuer) error { … }) // and enqueue
runner.GlobalJobs(ctx, func(q *sqlc.Queries, enq rls.Enqueuer) error { … })            // and enqueue
```

- `scope` is an `rls.Scope{TenantID, UserID, Role}`: `principal.Scope()` for a signed-in
  user, `rls.System(tenantID)` for the seed, jobs and tests. `WithTenant` sets
  `app.tenant_id`, `app.user_id` and `app.role`, all transaction-local.
- A nil tenant (`rls.ErrNoTenant`), an unknown role (`rls.ErrBadRole`) or a guest without a
  user (`rls.ErrNoUser`) returns before the database is reached.
- The tenant id is never taken from the client. Authenticated routes read it from
  `tenancy.PrincipalFrom(ctx)`; public `/{slug}` routes resolve the slug on the server;
  jobs read it from their arguments.
- **Guest stance.** Every tenant table has a second policy, `<table>_guest`, RESTRICTIVE,
  so it can only narrow the tenant policy. It is *denied* (`app_is_staff()`: guests
  see nothing), *scoped* (`app_is_staff() OR (app_current_role() = 'guest' AND …)`:
  a guest sees only rows assigned to them) or *read* (`USING (app_is_staff() OR
  app_current_role() = 'guest')`, `WITH CHECK (app_is_staff())`: a guest reads every row
  and writes none; `USING` alone governs `DELETE`, so a read table also has `DELETE` revoked
  from `app_runtime` and its fixture sets `noDelete`; `styles` and `style_groups`). Staff
  are `owner`, `artist`, `assistant` and `system`. A guest outside their access window runs
  as `guest_inactive`, and a transaction with no role reads nothing. `appointments` alone has a
  third, `appointments_delete`: only `system` deletes a session (the purge of old requests), and
  anyone else's `DELETE` finds no row and gives no error.
- **Guest access window.** A confirmed spot opens access at 00:00 on `starts_on` −
  `guest_access_days_before` (default 14) and closes it at 00:00 on `ends_on` + 1 +
  `guest_access_days_after` (default 7), both in `tenants.time_zone`. So access runs
  through the day `ends_on` + `guest_access_days_after`, inclusive. A cancelled spot grants
  nothing from the next request. The rule is written twice, in Go in
  `internal/platform/guestwindow` and in SQL in the `GuestAccessActive` query; keep the
  two in step.
- **Where RLS cannot draw the line, a trigger does** (`00007_guest_write_guards.sql`). A
  guest can only link a client it created in the same transaction (`client_artists`), and
  can only change its own spot from `invited` to `confirmed`. Anything else is SQLSTATE
  42501. `00022` and `00030` do the same for sessions, leads, their images and media (ARCHITECTURE.md, Guest access).
  These are `SECURITY INVOKER` triggers, never definer functions.
- `Global` is for the global tables only: `users`, `tenants`, `memberships`, `magic_links`,
  `sessions`, `unsubscribe_tokens` and `client_links` (River reaches its own `river_*` tables itself). Never
  use it on a table with an RLS policy.
- Every new tenant table gets a `fixture` entry, with its stance, in
  `internal/rlstest/isolation_test.go` in the same change. A meta-test fails if one is missing. Its `globalTables` allowlist
  (`memberships` only) is not a way out: never add a tenant table to it.
- A table that holds something of a client, by a foreign key or by their contacts, belongs in the GDPR
  export (`ExportPerson`) and in the fixture of `TestEraseLeavesNothing`, in the same change. Reach it
  from the erase too when no `ON DELETE CASCADE` does. A meta-test finds those with a foreign key only.
- Use composite keys `(tenant_id, id)` and tenant-scoped uniqueness on tenant tables.
- Migrations must be backward compatible with the image that is already running: in
  production they run before the new pods start. Add first, remove in a later release.

### Jobs

- River runs inside `cmd/server` when `RUN_JOBS` is true (the default). See ARCHITECTURE.md, Jobs.
- Enqueue only through the `Enqueuer` of `WithTenantJobs` or `GlobalJobs`, in the transaction
  of the write that causes the job. Never enqueue after the commit, and never from a
  goroutine.
- A per-tenant job's arguments carry `TenantID`; its worker opens
  `WithTenant(ctx, rls.System(args.TenantID), …)` itself. The tenant never comes from anywhere else.
- Jobs are idempotent: River retries a failed one. A job that writes before an external call
  (a mail send) undoes the write when the call fails, as `send_login_link` does. There are two
  exceptions. `send_appointment_email` deletes the private link it stored only when the mail was
  certainly refused (`mailer.Refused`, a rate limit included), and keeps it when nobody knows (a
  timeout, a 5xx): the client may have that mail. `send_campaign_email` keeps its
  unsubscribe-token row, and its personal-link row (`client_links`, only when the text uses `{page}`), after a failed or
  rate-limited send, by design, because `app_runtime` cannot delete either: one orphan row
  of each kind, held by no one, per failed or rate-limited attempt (ARCHITECTURE.md, Jobs).
- `db.Migrate` grants nothing. River's tables get their privileges from the defaults in
  00001 and 00009; do not add a blanket `GRANT`, it would undo a later `REVOKE`.
- The messages `job gave up`, `job queues checked` and `resend mail failed`, and their fields, are what
  the infra repo's alerts select on. Renaming one silences an alert with no error anywhere.
- Every queue a job uses is in `jobs.Queues()`, or no worker will ever take it: `default`
  (score recomputes and every job that names no queue, such as
  `purge_expired_auth`), `email` (campaign mail, new-lead mail, appointment mail and the
  reconnect mails of the calendar and Instagram),
  `auth_email` (sign-in links alone), `media` (image variants, one at a time) and
  `integrations` (calls to a connected vendor, one at a time).
- Never put a raw token in a job's arguments: they sit in `river_job` in plain text. The job
  mints the token and stores only its hash, as `send_login_link`, `send_campaign_email` and
  `send_appointment_email` do.
- Not all mail is a job yet: the guest invitation is still sent after the commit, in the
  request, and its answer says whether it went (`emailSent`).
- Tests work jobs with `jobstest.WorkAvailable(t, d.Runtime, workers)` and build the runner
  with `jobstest.Runner(t, d.Runtime)`. Handler tests sign in with `identitytest.SignIn`.
  Assert how many jobs were worked, so "nothing was sent" cannot pass because nothing ran.

### Contract and generated code

- `tattoo-platform-api/api/openapi.yaml` is the source of truth. Change it first, then
  run `task gen`. Never hand-edit `internal/api/api.gen.go`, `internal/db/sqlc/` or
  `packages/api-client/src/schema.gen.ts`.
- Generated code is committed. CI regenerates and fails on any diff.
- Errors are always `{"code": "snake_case", "message": "…"}`. Clients switch on `code`.

### Integrations

- Define the port (a small interface) in the package that uses it, write the fake, then
  the real adapter. Fake and real adapter pass the same contract test.
- Name LLM and speech adapters for the wire format, not the vendor, so swapping a
  provider is configuration (`OpenAICompatibleTranscriptionProvider` in Norviq is the model).
- The demo studio always runs on fakes.
- No paid speech API, ever. The cluster has its own transcription service; see
  `~/Work/production/CLAUDE.md`.

### LLM (from Phase 2; none in Phase 0)

Source: `platform/infra/docs/llm-haiku-trial.md`. Read it before writing provider code.

- Call Anthropic's Messages API directly with `claude-haiku-5-5`. Env names are shared
  across all apps: `ANTHROPIC_API_KEY`, `ANTHROPIC_FIRST`, `ANTHROPIC_MODEL`,
  `ANTHROPIC_EFFORT`, `ANTHROPIC_THINKING`, `ANTHROPIC_SCOPE`.
- **Never send `temperature`, `top_p` or `top_k`, and never prefill the assistant turn.**
  Haiku 5.5 answers any of them with a 400. Don't add them back.
- Thinking is adaptive. Turn it off when `max_tokens` < 1024.
- A `refusal`, an empty `max_tokens` reply and any non-2xx all count as failure. A 400
  mentioning "usage limit" or "credit balance" means the shared $20 cap was hit. Here,
  failure means the intake chat becomes the plain form.
- Tests use fake keys and local stub servers only. No test calls the real API.
- Record tokens and cost per call in `llm_usage`; the per-tenant and global daily budgets
  read from it.

### Infra

- **Infra changes only in `platform/infra`** (`~/Work/production/platform/infra`). Merging
  to its `main` deploys. Never create a `*-infra/` folder or deploy manifests in this repo:
  they deploy nothing and the work is lost.
- Sealed secrets are bound to namespace and secret name. A value sealed for the wrong
  namespace decrypts to nothing, with no error.
- No wildcard certificates on the cluster, so there are no studio subdomains. Everything
  is one origin with path routing.

### Web

- Use `vp` for everything. Never call pnpm, npm or yarn directly, and import from
  `vite-plus`, not `vite` or `vitest`.
- All visible text comes from Paraglide messages. No string literals in components.
- **UI comes only from shadcn/ui (Radix).** Add components with the shadcn CLI (through `vp dlx`)
  into `apps/web/src/components/ui/`; the primitives in `apps/web/src/ui/` wrap them and keep their
  names and props. Feature code imports from `@/ui/*` (or `@/components/ui/*`) only: never
  `radix-ui`, `@radix-ui/*` or `cmdk` (only `src/components/ui/` may), never React Aria (removed),
  and never a control built from scratch; lint enforces the imports. If shadcn lacks something, add
  the nearest shadcn component or compose shadcn components in `src/ui/` (`Combobox` is popover +
  command). Every control is at least 44 px tall, with the focus ring from DESIGN.md, and shadcn's
  built-in English goes through Paraglide (the overlays take a `closeLabel`).
- **Adding a shadcn component.** `vp dlx shadcn@<pinned> add <name> --view <path>` and copy the file;
  never a real `add`: the `utils` alias makes it install a bogus `cn` package and rewrite `app.css`.
  Restyle it to DESIGN.md (44 px, the shared focus ring, contract colours, no `dark:`, motion
  tokens) and mark each change with an `// Ours:` comment.
- **Colours come from the theme contract only** (DESIGN.md §3): `bg-background`, `text-foreground`,
  `bg-primary`, `border-input`, `text-primary-text`… Raw colour values live only in
  `packages/ui-tokens/themes/*.css`. shadcn's `accent` is a hover surface; the ink is `primary`.
  No hex values, no `dark:` colour variants, and no arbitrary Tailwind values in components. Type,
  spacing, radii and motion come from `packages/ui-tokens/base.css`.
- **Every screen works in light and dark.** `node tools/check-contrast.ts` gates the themes, and
  the axe e2e specs run in both modes.
- Routes under `/app` are lazy-loaded. Public routes must not import console code.

<!-- ui-rules:shared -->

## UI/UX rules

These rules override default template patterns and win over this repo's `DESIGN.md`, except where a rule allows the repo's own choice. Prefer calm, restrained, utility-first interfaces over decorative chrome.

- **Tokens only:** Use semantic design tokens for color, spacing and type. NEVER hardcode hex values, arbitrary paddings or unapproved font weights in components.
- **No starter-kit look:** Do NOT default to purple-pink/blue gradients, Inter/Roboto/Manrope/DM Sans unless configured by this repo, or one corner radius on every element. Define distinct surface, border and interactive radii.
- **Stop boxing everything:** NEVER nest bordered boxes inside bordered cards. Use whitespace, typography and hairline dividers first. Keep thick single-sided colored borders for real alerts and callouts.
- **Cut badge and icon noise:** No decorative tinted pills, static "LIVE" dots, or "NEW"/"BETA"/"AI" chips on headings. No icons in translucent tinted squares on every row or card. No emojis in headings, nav labels or buttons.
- **Typography discipline:** Use sentence case for headings, buttons and tabs. NEVER add tiny all-caps eyebrow labels above headings, monospace fonts on non-developer labels, or bold sans headlines with one italic serif accent word.
- **Tight, specific copy:** Use concrete verbs on buttons ("Save invoice", "Delete account"), never "Submit" or "Continue". No subtitles under obvious nav items, no paragraphs explaining self-evident charts or tables, no strings of `·` separators.
- **No gratuitous gamification:** No confetti, streak shaming, points or celebratory banners unless explicitly requested.
- **Contrast:** At least 4.5:1 for normal text and 3:1 for large text, icons and control borders, in every theme the app has.

Before finishing UI work:

- Confirm no new hardcoded colors, arbitrary spacing or mixed-era APIs.
- Confirm empty, loading, error, offline (mobile) and long-text states exist.
- Confirm icon-only controls have accessibility labels and targets meet the platform minimum.
- Report which states and breakpoints you could not verify visually.

<!-- /ui-rules:shared -->

## 4. Layout

```
tattoo-platform-api/                 Go module tt-platform-api, Go 1.27.5
  api/openapi.yaml                   contract
  cmd/server/  cmd/seed/  cmd/migrate/  cmd/create-studio/  cmd/add-member/  cmd/pilot-report/
                                     binaries; River's worker runs inside cmd/server (RUN_JOBS)
  db/bootstrap/roles.sql             creates app_owner and app_runtime
  db/migrations/  db/queries/        goose SQL, sqlc queries
  internal/api/                      generated server (committed)
  internal/db/sqlc/                  generated queries (committed)
  internal/config/                   env config
  internal/platform/                 db, rls, testdb, i18n, mailer, storage (BlobStore port: disk, R2, disabled), httpx, clientip, requestid,
                                     ratelimit, contact (email, phone, Instagram normalisers; `wa.me` links), keyset (list cursors),
                                     guestwindow (the guest access-window rule),
                                     imaging (pure-Go variants and EXIF orientation),
                                     media (upload limits, blob keys, media URL paths),
                                     jobs (River: inserter, worker, queues, DailyAt; jobstest),
                                     token (raw token and its SHA-256),
                                     secretbox (AES-256-GCM for vendor tokens at rest),
                                     vendorapi (the errors every vendor adapter returns),
                                     webapp (the web build and /api/ on one origin; WEB_DIR; link
                                     previews and first files written into the public pages)
  internal/features/                 tenancy, identity, clients, guests, vip, consent, campaigns,
                                     styles, insights, polls, portfolio, intake, agenda, calendars, social,
                                     privacy
                                     (one package per feature), and sharing (what a shared link
                                     shows, and the studio card); portfolio owns posts, media,
                                     uploads, the variants job, the sweeps and the public gallery
                                     (the studio profile lives in tenancy); vip owns the ledger, tiers and
                                     scores and the recompute jobs, campaigns the
                                     send_campaign_email job, insights the signals and the
                                     engagement job, polls the polls and their votes (it reaches
                                     insights only through its small `Visitors` port, wired in
                                     `httpx`/`cmd/server`), agenda the services, the artists' hours
                                     and time off, the sessions, public booking and its private
                                     links, the policies, the form before a
                                     session (no health questions), the reminders (mail, and
                                     a queue to send by hand), and the tick, purge and
                                     send_appointment_email jobs (it reaches the ledger, the leads
                                     and who a visitor is through its `Ledger`, `Leads` and
                                     `Visitors` ports, wired in `cmd/server`); identity/identitytest signs users
                                     in for handler tests; calendars an artist's own connected calendar:
                                     the `Calendar` port, its fake and calendartest, its contract
                                     suite, the sign-in with Google and the sealed tokens, and the jobs
                                     that write the sessions, read the busy times and mail about a broken
                                     connection (agenda queues them through its `CalendarSync` port);
                                     social the studio's Instagram: the `SocialPublisher` port, its fake
                                     and socialtest, its contract suite, and the jobs that publish a post
                                     and renew the token (it reaches portfolio through its `Renditions` port);
                                     privacy the GDPR export and erase of a client, over every table
                                     that holds something of them
  internal/adapters/                 vendor code behind a feature's port: googlecalendar, instagram
  internal/rlstest/                  isolation suite
tattoo-platform-web/                 Vite+ monorepo, pnpm 12.28.0 driven through vp
  apps/web/src/routes/               TanStack Router, file-based
  apps/web/src/features/             feature code (session, clients, guests, vip, consent,
                                     campaigns, unsubscribe, i18n, theme, portfolio, profile, home,
                                     studio, public, visitor (the consent notice, view beacons and visits
                                     of the public pages), polls/public (the public poll page),
                                     intake (the public `/$slug/intake` form), intakes (the console's
                                     inbox, lead card and intake rules),
                                     booking (public: the services and policies on `/$slug`, the
                                     `/$slug/book` form and the private link's page, with
                                     the form before a session),
                                     agenda (`/app/agenda`, with the queue of reminders to send
                                     by hand, `/app/services`, today's sessions on the home and the
                                     session on the lead card),
                                     integrations (an artist's own Google Calendar: the card on
                                     `/app/agenda/settings` and the line on `/app/agenda`; the studio's
                                     Instagram: the card on `/app/studio` and the panel under a post),
                                     styles (`/app/styles`), insights (a client's interest and
                                     personal link on the client page; `screen/` is `/app/insights`,
                                     the only code that may import Recharts))
  apps/web/src/components/ui/        vendored shadcn/ui (Radix) components, restyled to DESIGN.md
  apps/web/src/ui/                   primitives wrapping them: Button, TextField, Select, DateField,
                                     ModalDialog, Combobox, Badge, Shell…
  apps/web/messages/                 pt-PT.json, en.json, es.json
  apps/web/e2e/                      Playwright
  packages/api-client/               @tp/api-client, generated
  packages/ui-tokens/                @tp/ui-tokens: base.css (contract → Tailwind, scales, motion),
                                     themes/*.css (studio-ink is the default)
  tools/                             check-i18n.ts, check-bundle.ts, check-contrast.ts
```

`internal/platform/` knows nothing about features, except `httpx`, which wires them
into the server through `httpx.Deps`. Features may import platform packages
and `tenancy` (for the principal); they do not import each other's internals, only what
another package exports for them: `intake` and `agenda` import `clients` (`MatchOrCreateIn`),
`agenda` imports `vip` and `intake` for the errors its ports return, and `calendars` imports `agenda`
for `CalendarSync` and `BookingDays`, nothing else; `privacy` imports `agenda` for `LockArtists` and
`portfolio` for its `ErrNotFound`. Vendor
code goes in `internal/adapters/`. Later phases add more platform packages (storage,
llm, imaging); do not create them before a task needs them.

## 5. How to add a feature

1. **Migration.** `db/migrations/0000N_<name>.sql`. A tenant table needs `tenant_id uuid
   not null`, primary key `(tenant_id, id)`, `ENABLE` and `FORCE ROW LEVEL SECURITY`, a
   policy `<table>_tenant` `FOR ALL` with the constraint expression in both `USING` and
   `WITH CHECK`, a RESTRICTIVE `<table>_guest`, denied, scoped or read (section 3), and
   grants to `app_runtime` (a read table's without `DELETE`); the fixture's stance (step 8)
   must match. Copy `00002_clients.sql` and the `clients_guest` policy in
   `00005_guest_roles.sql`.
2. **Queries.** `db/queries/<feature>.sql`. Inserts pass `tenant_id` explicitly; the
   policy checks it.
3. **sqlc.** `task gen`.
4. **OpenAPI.** Add paths and schemas to `api/openapi.yaml` with an `operationId`, then
   `task gen` again.
5. **Handler.** `internal/features/<feature>/{service.go,handler.go}`. The service holds
   an `*rls.Runner`; the handler takes the tenant from `tenancy.PrincipalFrom(ctx)` and
   implements the generated strict-server interface. Register it in `httpx.Deps`, and give
   its `operationId` an access level (open, member, member-item, staff, owner) in `operationAccess`,
   `internal/platform/httpx/access.go`; a test fails when one is missing. `accessMemberItem` is
   `member` for an operation on one post, media, lead or session: an inactive guest, or a guest asking about
   another guest's item, gets that item's 404 (`post_not_found`, `intake_not_found`…), because a 403
   would say it exists. List and create operations (`ListPosts`, `CreatePost`,
   `CreateMediaUpload`) stay `member` and answer an inactive guest 403 `guest_spot_inactive`. Unsafe
   operations above open then require `X-Tp-Tenant`, which the web client sends, and reads
   above open are refused when they carry one that names another studio; an open
   operation that still reads or writes studio data must be listed in `staleTabOps` to get
   it, unless the studio comes from a token, not the session (the public unsubscribe
   link). A 422 names the bad field in its code (`invalid_phone`), never only in the message.
   Write the failing test first; tests use `testdb.New(t)` and the runtime pool.
6. **Web route.** A file in `apps/web/src/routes/`, feature code in
   `apps/web/src/features/<feature>/`, data through `@tp/api-client` and TanStack Query.
7. **Messages in three locales.** Add every key to `pt-PT.json`, `en.json` and `es.json`.
   Emails also need `internal/platform/i18n/messages/` and templates.
8. **RLS suite picks it up.** Add the table's `fixture`, with its stance, to
   `internal/rlstest`. Run `task test` and `task lint`.

## 6. Pitfalls

- **Leaving a tenant setting on a pooled connection.** Session-level `SET` survives into
  the next request, which may belong to another studio. Only `set_config(…, true)` inside
  the transaction `WithTenant` opens.
- **Building a scope by hand.** The scope comes from `Principal.Scope()` or `rls.System`,
  never from request input. A role or user id read from a request is a guest promoting
  themselves to owner.
- **`ENABLE` without `FORCE`.** The table owner then bypasses the policy. The seed writes
  through `WithTenant` on the owner pool for this reason.
- **Testing as the wrong role.** A test on the owner pool proves nothing about isolation.
  Isolation tests run on `testdb.DB.Runtime`.
- **Reaching for `SECURITY DEFINER`.** A definer function owned by `app_owner` reads zero
  rows of a FORCE RLS table, because FORCE binds the owner too. Don't `set_config` inside
  one to get round that: the setting leaks into the caller's transaction, which then runs
  with the function's tenant and role. Use a global table of ids, or a trigger that runs
  as the caller.
- **Running out of sign-in links in e2e.** A user gets 5 links an hour per requester (all
  e2e requests come from localhost) and 20 in all. `task seed` deletes the seeded users'
  links, so the suite reseeds in `globalSetup` and after `guests.spec.ts` and
  `login.spec.ts`, which spend the most, and before each test of `campaigns.spec.ts`; a spec user the seed does not know (a fresh
  `e2e-guest-…` address) is never reset. Sign each user in
  once per test and keep that page or context, rather than signing in per step.
- **Running out of intake submits in e2e.** One address may store 5 leads an hour and send 30
  submits, counted in the memory of the API process, and all e2e requests come from localhost.
  The suite stores 4 leads and sends no other submit, so one is left. Do not turn on
  Playwright `retries`, or add two more tests that store a lead, without raising the 5, and
  give each run a fresh API process.
- **Running out of booking requests in e2e.** Counted the same way: 5 stored requests an hour and
  30 tries, 60 reads of free times a minute; and in the database, 2 open requests and 4 in 24 hours
  per contact. `agenda-guest.spec.ts` stores 1; `booking.spec.ts` stores 2, from two contacts new to each run, and is refused once;
  it opens `/$slug/book` with a bookable service 4 times, which reads the times twice each (React runs
  effects twice in development), and a refusal reads them again. Stub `bookings` with `page.route` for
  anything that is not the journey itself. The studio's mails about a request go to the demo
  owner's outbox, which keeps the latest only: sign the owner in before a request is sent, and wait
  for the last mail before the test ends.
- **A raw token in job arguments.** River keeps arguments in `river_job`, readable by
  anyone with the database, for up to a day after the job. Pass ids and let the job mint the
  token, storing only its hash.
- **Counting on the demo studio's numbers outside the seed's own test.** `task seed` resets
  the demo studio's VIP and campaign state (events not keyed `seed:<n>`, campaigns it did not
  create, withdrawn seeded consents), deletes its leads and visitors' drafts and resets its
  intake rules, but never deletes clients, and `clients.spec.ts` leaves one when it fails. Assert the
  tier spread in `TestSeedTierSpread`, not in e2e.
- **Leaving the demo guest with hours.** The seed gives them none, so that the demo studio has one artist to book
  and the booking journeys meet no choice of artist. A spec that gives them hours reseeds after.
- **Spending the seed's one reminder.** `task seed` books Vasco Antunes, a client with a phone and no
  email, for tomorrow at 17:00, and writes that session's `h24` reminder as `to_send` itself.
  `reminders.spec.ts` marks it sent, so it reseeds before and after; another spec that marks it must too.
- **Linking to the client list at `/app`.** `/app` is the console home; the client list is
  `/app/clients`: `/app` became the console home, so the list moved.
- **Leaking whether an email exists.** `POST /auth/magic-link` answers 202 for known and
  unknown addresses, and the web shows the same text for both. Its other answers say nothing
  about the email: 400 for a body that is not valid JSON, and 429, which depends only on the
  caller's address. Per-account limits stay silent. Public booking has the same rule: no answer to a
  visitor, a refusal included, may depend on whether what they typed is a client's.
- **Decoding before checking the pixel count.** A 20 000 × 20 000 PNG is a few KB on the wire
  and gigabytes decoded. `imaging.MakeVariants` reads the header with `image.DecodeConfig`
  first and refuses over `media.MaxPixels` (and any image whose estimated decode would pass
  `media.MaxDecodeBytes`) as `too_large`, without decoding it; the `media` queue runs one job
  at a time. Never call `image.Decode` on an upload, or add a path to it that skips that check.
- **Serving an original.** The original is exactly what the client sent, never
  re-encoded, so it still carries its EXIF, GPS included. It is never served: the console and public
  media routes take only a variant's box label and format (`{box}.jpg` or `.png`, the
  `fileName` pattern in `portfolio/handler.go`), and the public route answers only when
  `PublicMediaVisible` says that variant of a ready image is in a published post or is the
  studio's logo or cover. Everything else is the same 404. Anything new that reads a
  media's blobs goes through those checks, never straight to the store.
- **Reading or typing a session's time in the browser's zone.** An `Intl` format with no
  `timeZone`, or `new Date("2027-03-28T10:00")`, uses the device's zone and looks right until
  someone opens the console from another one. The API sends instants and the studio's `timeZone`:
  show one with `formatInStudio`, take its day with `dayInStudio`, and turn a typed day and hour
  into an instant with `toInstant` (`apps/web/src/lib/studioTime.ts`). `toInstant` and Go's
  `agenda.WallTime` follow the same clock-change rules; change them together.
- **Writing a session without its artist's agenda lock.** Every write `agenda.Service` makes to a
  session takes it before any row lock: `agenda.Service.change` for a session that exists,
  `lockArtists` for a new one, with all the artists in one call, so they are sorted. Without it
  nothing fails until two writes meet: Postgres can then end one as a deadlock (40P01), a 500
  instead of `slot_taken`. A new write that sets a slot also calls `expireDue` first, before its own
  transaction begins (`change` does it for you): inside it, it deadlocks (`TestExpireRace`).
- **Taking `status = 'requested'` for an open request.** One past `expires_at` is over, and its row
  can say `requested` for 15 minutes more. A query compares `expires_at` with the service's clock, as
  `ListTakenTimes` and `CountOpenRequests` do, and an answer to staff goes through `seenAt`.
- **Changing a confirmed session outside `agenda.Service.change`.** The artist's calendar is told there
  and in `CreateAppointment`, nowhere else, and only when `revision` moved. A write that goes round it,
  or leaves the revision alone, leaves the event as it was (`TestEveryWriteSyncs`).
- **Calling Google inside a transaction.** It holds a pool connection and row locks for as long as
  Google takes. Call it from the function given to `calendars.Service.withToken`, which holds none, and
  store what came of it in a transaction of its own that first checks the connection is still the one
  that was asked (`current`).
- **Making it easier to send a post to Instagram again.** It must never be there twice, and Instagram has no
  way to ask for the same post twice. `publish_asked_at` is set before publishing is asked for, and only a clear
  refusal of the first request, or a container that is no good, takes it back (`TestAmbiguousPublish`,
  `TestRefusalAfterLostAnswer`). A new way for `publish_crosspost` to fail goes through `fail`, not `failForSure`.
- **A River snooze of 5 s or less.** The job runs again at once in the same round, so
  `jobstest.WorkAvailable` never ends. Snooze longer.
- **Queueing a client's mail that is not about the session's last change through `tellIn`.** It makes
  the mail the session's last (`client_mail_revision`), so a confirmation that still waits is never
  sent. A reminder has a way of its own: `queueReminders` stores and enqueues it,
  `sendReminder` sends it, and `Kind.worthSending` says whether it still should, written in SQL too in
  `ListReminderQueue`; change the two together (`TestWorthSendingMatchesSQL`).
- **Merging a migration numbered below one already on `main`.** goose refuses to run it ("missing
  (out-of-order) migration"), and only on a database that has the later one: production, never CI. The branch
  that merges second renumbers its own above everything on `main`.
- **`React.lazy` for a part a public page can stand without.** A chunk that does not load (a dropped
  connection, a deploy that took the file away) then replaces the whole page with the error page, and
  `lazy` keeps the failure, so no retry helps. Load it with `useChunk` (`apps/web/src/lib/useChunk.ts`)
  and leave the part out, or say that it is missing with a link that opens the page again (`LatePart`).
- **Changing the cover's `sizes` in one place.** The server writes a preload of the studio page's cover into the HTML
  (`heroPicture` in `internal/features/sharing`); the page's `<img>` and its own preload use `heroSizes`
  (`publicImage.ts`). When they differ, every visitor downloads the cover twice and nothing fails but
  `vp run web#speed`. Change them together.
- **Adding a screen without its sweep.** `e2e/every-screen.spec.ts` lists every route and fails for one it does not
  know. A journey's own screens call `checkScreen` (`e2e/reflow.ts`), not axe alone.
- **Assuming one studio per user.** A user can have zero or several memberships. Zero must
  render a "no studio yet" state, not an error.
- **Adding a key to one locale.** CI fails. pt-PT is the base, not English.
- **Translating by rule of thumb.** pt-PT is not pt-BR: "o teu link", "ecrã", "telemóvel".
- **Slugs that shadow routes.** Run every new slug through `tenancy.NormalizeSlug`.
- **Importing an image or video library that needs cgo, libvips or ffmpeg.** None exist
  in the cluster. Image work is pure Go.
- **Following the spec's paths.** The top-level folders are `tattoo-platform-api/` and
  `tattoo-platform-web/`.
- **Editing the Vite+ block in `tattoo-platform-web/AGENTS.md`.** It is managed by Vite+.

## 7. Commands

```bash
# repo root
task db:up      # Postgres 18 + roles
task migrate    # goose, as app_owner
task seed       # demo studio, idempotent
task studio -- -slug … -name … -owner …   # a real studio, its owner, default tiers, styles and tag groups; run again to add what a release added
task member -- -slug … -email … -role artist   # a sign-in for another owner, an artist or an assistant
task pilot -- -weeks 8 -except-studio demo   # counts per studio and week, no names
task gen        # sqlc + oapi-codegen + api-client
task dev        # api on :8080, web on :5173
task dev:api    # api only
task dev:web    # web only
task test
task load       # the API under load, on this machine's Postgres only
task lint

# API, one package
cd tattoo-platform-api && go test ./internal/rlstest/

# web
cd tattoo-platform-web && vp install
vp check && vp test
vp run web#dev
vp run web#e2e      # needs API and seed running
vp run web#speed    # the public pages on 4G; after vp run web#build
vp run ready        # fmt + lint + test + build
```

Database tests need `TEST_DATABASE_URL` (a superuser connection). Without it they skip
locally and fail in CI.

Before you say a task is done: `task lint && task test`, and for web changes `vp run ready`
in `tattoo-platform-web/`. Commit with Conventional Commits (`feat(api): …`, `feat(web): …`,
`test(api): …`, `docs: …`, `ci: …`).
