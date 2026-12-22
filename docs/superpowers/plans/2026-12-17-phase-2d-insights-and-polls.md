# Phase 2d — Insights and Polls Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The artist sees which styles a named client looks at, who engages most and least, and who is fading. An Instagram-story poll's voters arrive by name, with no hand copying.

**Architecture:**
- A per-studio style taxonomy (`styles`) is the one list that post tags, the intake, the shop and the insights use.
- Clients are identified by **personal links**. `client_links` is a global table of ids, hash only, read before the tenant is known, like `unsubscribe_tokens`. Following `/c/{token}` sets an HttpOnly cookie `tp_c`.
- With the client's **insights consent** (`consents.channel = 'insights'`), public page views become `client_signals` rows, at most one per client, kind, subject and day. Without consent, views only increment per-style day counters.
- A nightly River job turns signals and the VIP ledger into `client_engagement` (score and status). Read APIs serve the insights screen.
- Polls are public pages. A voter is known from `tp_c`, or names themselves with an Instagram handle.

**Tech Stack:** The Phase 2a stack. Slice 2 adds shadcn `chart` (Recharts) and `table` through the shadcn CLI. There are no new Go modules: the per-IP limiter is standard library.

**Spec:** `docs/superpowers/specs/2026-12-09-tattoo-platform-design.md`, section "Pilot feedback (2026-12-17)", rulings 1–11. Also Features → VIP + campaigns (consent, unsubscribe) and Cross-cutting (Budgets).

**Depends on:**
- **Slice 1 (Tasks 1–6):** Phase 1b on `main`. *Merged to `main` before Phase 2a, with Tasks 7–8, in PR #8 (2026-12-17, owner decision). Phase 2a renumbered its portfolio migration to `00017` in its rebase, so the order stays `00015` → `00016` → `00017`.*
- **Slice 2 (Tasks 7–11):**
  - the theme work's PR B (shadcn/ui components, session `shadcn-themes-light-dark`, branch `feat/theme-contract`);
  - Phase 2a merged (`posts`, the public gallery).

- **Tasks 7–8 (polls API, personal links in campaigns):** API only. They need neither PR B nor Phase 2a. They shipped in PR #8 with slice 1 (migration `00016`), before Phase 2a, whose portfolio migration is now `00017`. Goose refuses out-of-order migrations, so a later migration always takes the next free number.

  Slice 2's migrations are `00016` (polls, Task 7) and `00018` (post styles and post views, Task 9, after Phase 2a's `00017` merges).

## Rulings made while planning

1. **`client_links.studio_id`, not `tenant_id`.** A global table that names a studio calls the column something else, so the rlstest meta-test does not treat it as a tenant table (`isolation_test.go`, `globalTables` comment; `unsubscribe_tokens.studio_id` is the precedent). A privileges test pins what `app_runtime` may do to it.
2. **Guests are denied on every new table.** `styles` is public data anyway: guests read it through the open `listPublicStyles` (the post editor uses that for everyone). Engagement and signals rank the studio's clients, which guests never see (spec, Guest artists).
3. **`/c/{token}` is a plain Echo route**, not an OpenAPI operation. It answers with a cookie and a redirect, not JSON. It is registered in `httpx` before the web app's fallback. Slugs are at least 3 characters, so `c` cannot collide with one.
   - A valid link → `303` to `/{slug}`, with `Set-Cookie: tp_c=<raw>; HttpOnly; SameSite=Lax; Path=/; Max-Age=15552000` (180 days; `Secure` unless `ENV=dev`) and `Referrer-Policy: same-origin`.
   - An unknown, malformed or revoked token → `303` to `/` with no cookie. The response is the same for all three.
   - Cost if wrong: a typo in a link lands on the landing page with no explanation.
4. **What a signal is.** Kinds: `link_open`, `style_view`, `post_view`, `poll_vote`, `intake`. Each kind has its own subject column:
   - `style_view`: `style_id`;
   - `post_view` and `poll_vote`: `subject_id`;
   - `link_open` and `intake`: neither.

   `day` is the date in `tenants.time_zone`. `UNIQUE NULLS NOT DISTINCT (tenant_id, client_id, kind, style_id, subject_id, day)` and `INSERT … ON CONFLICT DO NOTHING` do the dedupe. `post_view` and `intake` are in the CHECK now, so later slices need no migration to use them.
5. **Points and status** (spec ruling 6), as a pure function:
   - points over the last 90 days: `poll_vote` 5, `intake` 20, `link_open` 2, `style_view` and `post_view` 1 each but at most 10 a day together, ledger `reply` 3, ledger `session` 10. Voided ledger events do not count;
   - status uses all-time dates: `never` (no signal or event), `new` (first under 30 days ago), `active` (last under 30 days ago), `fading` (last 30–90 days ago), `lost` (last over 90 days ago).

   The engagement job reads `client_events` the way `vip` does, with no write to it.
6. **Recompute is nightly only**, at 04:00 Lisbon, an hour after the VIP job. It fans out per tenant like `vip.ScoreAllTenants`. There is no per-signal job: views are high-volume, and a status that is a day old is fine. The insights screen shows "updated at".
7. **Consent proof** is `"personal link of <link created date>, notice insights-v1, <RFC 3339 time>"`. No IP is stored. Granting also records today's `link_open`. Withdrawing writes a `withdrawn` row. Signals already stored stay until the client is erased (GDPR erase, Phase 4), and new ones stop.
8. **Rate limit**: `internal/platform/ratelimit`, a fixed-window counter per key in memory (one API pod), keyed by `clientip.Bucket`, standard library only, swept each window.
   - Signals: 120 a minute per bucket. Over the limit is silently dropped (`204`): a beacon has no one to tell.
   - Votes: 20 an hour per bucket → `429 too_many_votes`.
   - Cost if wrong: a second pod doubles the limit, which is acceptable until one exists.
9. **Personal links in campaigns** (Task 8):
   - The placeholder `{page}` is the client's personal link.
   - The email job mints it in its own transaction, as it does the unsubscribe token.
   - A WhatsApp message keeps `{page}` unrendered in `campaign_messages.body`. The new operation `openCampaignMessage` renders it with a freshly minted link and returns the `wa.me` URL. The raw token never sits in a row or in job arguments.
10. **The consent notice never grows `/$slug`'s first load.** The page calls `getVisitor` after first paint. Only a known visitor with consent `unasked` loads the notice chunk (dynamic `import()`). Signals go out with `navigator.sendBeacon` (no library).

## Global Constraints

- Every Phase 1b and 2a constraint holds (AGENTS.md §3): FORCE RLS, transaction-local settings, `rls.Runner` only, idempotent jobs, OpenAPI first then `task gen`, `{code, message}` errors, three locales, a fixture with its stance for each new tenant table.
- **UI: shadcn/ui only** (AGENTS.md §3 Web after PR B): components from `@/ui/*` or `@/components/ui/*`, colours from the theme contract (`bg-background`, `text-foreground`, `bg-primary`, `text-primary-text`…), and both light and dark (`tools/check-contrast.ts`, axe in both modes).
- Budgets: `/$slug` first load ≤ 102 KiB gz (or the value PR B sets), `/app` initial ≤ 200 KiB gz. Recharts only in the lazy `/app/insights` chunk.
- Raw link tokens: 32 random bytes, base64url (`token.New`); only the SHA-256 is stored; never in job arguments, rows or logs.
- Health data is **not** in this plan (spec ruling 8; it ships with appointments).
- Style name: 1–40 runes, unique per studio, case-insensitive. At most 40 active styles per studio (`422 too_many_styles`).
- Default styles, inserted in this order, names localised from the studio locale's messages: fineline, blackwork, realism, old school, neo-traditional, Japanese, Greek mythology, Roman, freestyle, lettering.
- Poll: question 1–200 runes, 2–6 options of 1–80 runes, states `draft → open → closed`, optional `closes_at`. One vote per client, or per handle, per poll. A second vote replaces the first.

## Review Focus

1. **A link from studio A used under studio B's slug** must attribute nothing and reveal nothing (`getVisitor` says `known: false`). Test it in Task 4.
2. **A revoked link whose cookie is still in a browser** must stop attributing on the next request, not after 180 days. Every request resolves the hash and checks `revoked_at`. Test it in Task 3.
3. **A client deleted, or erased later**, takes their links, signals and engagement row with them (`ON DELETE CASCADE` through the composite FK). Test it in Task 1.
4. **The same Instagram handle typed as `@Ana.Silva ` and `ana.silva`** is one voter and matches the client `ana.silva` (`contact.NormalizeInstagram`). Test it in Task 7.
5. **A studio in another time zone around midnight**: `day` follows `tenants.time_zone`, so two views at 23:59 and 00:01 Lisbon are two days. Test it in Task 4 with a fixed clock.

## File map

```
tattoo-platform-api/
  db/migrations/00015_styles_and_signals.sql          # Task 1
  db/migrations/00016_polls.sql                       # Task 7
  db/migrations/00018_post_styles.sql                 # Task 9 (post_styles, post_view_daily; needs Phase 2a's posts)
  db/queries/{styles,links,signals,engagement,polls}.sql
  internal/platform/ratelimit/{ratelimit.go,ratelimit_test.go}       # Task 4
  internal/features/styles/{service.go,handler.go,defaults.go,*_test.go}   # Task 2
  internal/features/insights/
    links.go  cookie.go  visitor.go  signals.go       # Tasks 3–4
    score.go  jobs.go  read.go  handler.go            # Tasks 5–6
  internal/features/polls/{service.go,handler.go,*_test.go}          # Task 7
  internal/features/campaigns/{render.go,jobs.go,service.go,handler.go}   # Task 8 ({page})
  internal/rlstest/isolation_test.go                  # Tasks 1, 7
  internal/platform/httpx/{server.go,access.go}       # each API task
  cmd/server/main.go  cmd/create-studio/main.go  cmd/seed/main.go
tattoo-platform-web/apps/web/src/
  features/insights/   features/polls/   features/styles/   features/visitor/
  routes/app.insights.tsx  app.polls.*.tsx  app.styles.tsx  $slug.poll.$pollId.tsx
  messages/{pt-PT,en,es}.json
```

---

## Slice 1: the API foundation

### Task 1: Migration, queries and the isolation suite

**Files:**
- Create: `db/migrations/00015_styles_and_signals.sql`, `db/queries/{styles,links,signals,engagement}.sql`
- Modify: `internal/rlstest/isolation_test.go`, generated sqlc code, `ARCHITECTURE.md` (Data model, global tables), `AGENTS.md` §3 (global-table list gains `client_links`)

**Interfaces:**
- Produces, copying `00002_clients.sql`'s shape (ENABLE + FORCE, `_tenant` policy, RESTRICTIVE `_guest` policy `USING (app_is_staff()) WITH CHECK (app_is_staff())`, grants):
  - `styles(tenant_id, id, name text CHECK (char_length(name) BETWEEN 1 AND 40), position smallint NOT NULL, archived_at timestamptz, created_at, updated_at)`, PK `(tenant_id, id)`, `UNIQUE (tenant_id, lower(name))` (an index).
  - `client_signals(tenant_id, id, client_id, kind text CHECK (kind IN ('link_open','style_view','post_view','poll_vote','intake')), style_id uuid, subject_id uuid, day date NOT NULL, occurred_at timestamptz NOT NULL DEFAULT now())`, PK `(tenant_id, id)`.
    - FK `(tenant_id, client_id)` → clients `ON DELETE CASCADE`; FK `(tenant_id, style_id)` → styles.
    - `UNIQUE NULLS NOT DISTINCT (tenant_id, client_id, kind, style_id, subject_id, day)`.
    - `CHECK ((kind = 'style_view') = (style_id IS NOT NULL))`, `CHECK ((kind IN ('post_view','poll_vote')) = (subject_id IS NOT NULL))`.
    - Grants: SELECT, INSERT only (append-only).
  - `client_engagement(tenant_id, client_id, score int NOT NULL, status text CHECK (status IN ('never','new','active','fading','lost')), first_at timestamptz, last_at timestamptz, computed_at timestamptz NOT NULL)`, PK `(tenant_id, client_id)`, FK → clients `ON DELETE CASCADE`.
  - `style_view_daily(tenant_id, style_id, day date, views bigint NOT NULL CHECK (views > 0))`, PK `(tenant_id, style_id, day)`, FK → styles. Grants: SELECT, INSERT, UPDATE.
  - `client_links(token_hash bytea PRIMARY KEY CHECK (length(token_hash) = 32), studio_id uuid NOT NULL REFERENCES tenants, client_id uuid NOT NULL, created_at, revoked_at timestamptz)`, FK `(studio_id, client_id)` → clients `(tenant_id, id) ON DELETE CASCADE`, index `(studio_id, client_id)`. Grants: SELECT and INSERT, then REVOKE UPDATE and DELETE, then `GRANT UPDATE (revoked_at)` (the `unsubscribe_tokens` pattern in `00012`).
  - `consents`: drop and re-add the `channel` CHECK as `IN ('email','whatsapp','insights')`. This is additive: the running image writes only the first two.
- Queries:
  - styles: `ListStyles`, `ListActiveStyles`, `CountActiveStyles`, `CreateStyle`, `UpdateStyle`, `ArchiveStyle`, `GetStyle`;
  - links: `InsertClientLink`, `GetClientLink` (by hash: `studio_id`, `client_id`, `created_at`, `revoked_at`), `RevokeClientLinks`;
  - signals: `InsertSignal` (ON CONFLICT DO NOTHING), `IncrementStyleView` (upsert `views = views + 1`), `ListSignalDays` (client, kind, day, last 15 months), `LatestInsightsConsent`;
  - engagement: `UpsertEngagement`, `ListEngagement` (order by score asc/desc, or status `fading`), `GetEngagement`, `ListClientStyleViews`, `ListRecentSignals`, `TopStyles` (attributed + anonymous, last 90 days).

- [ ] **Step 1: Write the failing tests.**
  - Fixtures, all `denied`: `styles`, `client_signals` (`appendOnly: true`), `client_engagement` (`idColumn: "client_id"`), `style_view_daily` (`idColumn: "style_id"`).
  - Add `client_links.studio_id` to the `globalTables` comment.
  - `TestClientLinksPrivileges` (copy `TestUnsubscribeTokensPrivileges`): `app_runtime` may insert and set `revoked_at`, but cannot update another column or delete.
  - `TestDeletingClientCascades` (Review Focus 3): links, signals and engagement are gone.
  - `TestSignalDedupe`: two identical inserts → one row; `NULLS NOT DISTINCT` holds with both subjects null.
- [ ] **Step 2: Run** `go test ./internal/rlstest/`. Expected: FAIL (the meta-test names the missing tables).
- [ ] **Step 3: Write the migration and queries; run** `task gen`.
- [ ] **Step 4: Run** `task migrate && task test && task lint`. Expected: PASS. Then run `task migrate` on a copy of a database at the previous head with one studio, to prove the migration is additive.
- [ ] **Step 5: Commit** `feat(api): styles, client links, signals and engagement tables under RLS`.

### Task 2: Styles

**Files:**
- Create: `internal/features/styles/{service.go,handler.go,defaults.go,service_test.go,handler_test.go}`, `internal/platform/i18n/messages/*` (style names)
- Modify: `api/openapi.yaml`, `internal/platform/httpx/{server.go,access.go}`, `cmd/create-studio/main.go`, `cmd/seed/main.go`, generated code

**Interfaces:**
- `styles.NewService(r *rls.Runner) *Service`; `(*Service).EnsureDefaultStyles(ctx, tenantID uuid.UUID, locale string) error`. It inserts the default set only when the studio has no styles, like `vip.EnsureDefaultTiers`.
- OpenAPI:
  - `GET /styles` `listStyles` (staff; `?archived=true` includes archived) → `{items: Style[]}`.
  - `POST /styles` `createStyle` (owner) `{name}` → 201.
  - `PATCH /styles/{styleId}` `updateStyle` (owner) `{name?, position?}`.
  - `POST /styles/{styleId}/archive` `archiveStyle` (owner).
  - `Style{id, name, position, archived}`.
  - Errors: 422 `invalid_style_name`, `style_name_taken`, `too_many_styles`; 404 `style_not_found`.
  - `GET /public/studios/{slug}/styles` `listPublicStyles` (open, not in `staleTabOps`) → active styles `{id, name}` in position order.

- [ ] **Step 1: Write the failing tests:**
  - `TestEnsureDefaultStylesOnce` (ten, in order, pt-PT names; a second call adds none);
  - `TestCreateStyleValidates` (empty, 41 runes, a duplicate with other case → `style_name_taken`, a 41st active → `too_many_styles`);
  - `TestArtistCannotCreateStyle` → 403 `owner_only`;
  - `TestGuestListStylesForbidden` → 403 `forbidden_for_guest`;
  - `TestPublicStylesHidesArchived`;
  - `TestCreateStudioAddsStyles` (in `cmd/create-studio`'s test).
- [ ] **Step 2: Run** `go test ./internal/features/styles/ ./cmd/...`. Expected: FAIL.
- [ ] **Step 3: Implement**; register in `httpx.Deps` and `operationAccess`; call `EnsureDefaultStyles` from create-studio and the seed.
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): a style catalogue per studio with a default set`.

### Task 3: Personal links

**Files:**
- Create: `internal/features/insights/{links.go,cookie.go,links_test.go}`
- Modify: `api/openapi.yaml`, `internal/platform/httpx/{server.go,access.go}`, `ARCHITECTURE.md` (Personal links), `tattoo-platform-web/apps/web/vite.config.ts` (the dev server proxies `/c` to the API, as it does `/api`; `PUBLIC_BASE_URL` is the web origin)

**Interfaces:**
- `insights.NewService(r *rls.Runner, now func() time.Time) *Service`.
- `(*Service).MintLink(ctx, scope rls.Scope, clientID uuid.UUID) (raw string, err error)`: checks the client is visible in scope, then `InsertClientLink` with `token.New()`.
- `(*Service).RevokeLinks(ctx, scope, clientID) error`.
- `(*Service).Resolve(ctx, raw string) (Visitor, bool, error)`: `token.WellFormed`, then `rls.Global` `GetClientLink`. It answers false when the link is unknown or revoked. `Visitor{StudioID, ClientID uuid.UUID; LinkCreated time.Time}`.
- `insights.CookieName = "tp_c"`; `func visitorCookie(raw string, secure bool) *http.Cookie`.
- OpenAPI: `POST /clients/{clientId}/link` `mintClientLink` (staff) → 201 `{url}`, where `url` is `<PUBLIC_BASE_URL>/c/<raw>`; `POST /clients/{clientId}/link/revoke` `revokeClientLinks` (staff) → 204.
- Echo route `GET /c/:token` (ruling 3), registered in `httpx` before the web fallback. It is not in `operationAccess` because it is not an OpenAPI operation; its test lives in `httpx`.

- [ ] **Step 1: Write the failing tests:**
  - `TestMintAndFollowLink`: 303 to `/{slug}`; the cookie is HttpOnly, SameSite=Lax, Max-Age 15552000; `Referrer-Policy: same-origin`.
  - `TestFollowUnknownRevokedMalformedSame`: three identical 303s to `/`, none with a `Set-Cookie`.
  - `TestRevokedCookieStopsResolving` (Review Focus 2).
  - `TestMintForOtherStudiosClient` → 404 `client_not_found`.
  - `TestGuestCannotMint` → 403.
  - `TestRawTokenNotStored`: the `client_links` row holds `sha256(raw)` only.
- [ ] **Step 2: Run** `go test ./internal/features/insights/ ./internal/platform/httpx/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): personal client links and the tp_c cookie`.

### Task 4: Visitor, consent and signals

**Files:**
- Create: `internal/platform/ratelimit/{ratelimit.go,ratelimit_test.go}`, `internal/features/insights/{visitor.go,signals.go,visitor_test.go,signals_test.go}`
- Modify: `api/openapi.yaml`, `internal/platform/httpx/{server.go,access.go}`

**Interfaces:**
- `ratelimit.New(limit int, window time.Duration, now func() time.Time) *Limiter`; `(*Limiter).Allow(key string) bool`. Fixed window, a map behind a mutex, swept when the window rolls.
- All three operations below are open, not in `staleTabOps`, read `tp_c` from the request, and resolve the slug server-side:
  - `GET /public/studios/{slug}/visitor` `getVisitor` → `{known: bool, firstName?: string, consent: "unasked"|"granted"|"withdrawn"}`. `known` is true only when the cookie resolves and its `studio_id` is the slug's tenant.
  - `POST /public/studios/{slug}/visitor/consent` `setInsightsConsent` `{granted: bool}` → 204. 404 `visitor_unknown` when not known. Writes `consents` (channel `insights`, proof per ruling 7). A grant also records today's `link_open`.
  - `POST /public/studios/{slug}/signals` `recordSignal` `{kind: "style_view", styleId}` → always 204.
    - Known + granted: `InsertSignal`.
    - Otherwise: `IncrementStyleView`.
    - Unknown or archived `styleId`: dropped.
    - Over 120 a minute per bucket: dropped.
    - Slice 1 accepts only `style_view`. `post_view` arrives in Task 9.
- The `/c/:token` route also records `link_open` when the visitor's consent is already `granted`.

- [ ] **Step 1: Write the failing tests:**
  - `TestLimiterWindow`;
  - `TestVisitorOtherStudio` (Review Focus 1: A's cookie on B's slug → `known: false`, and a signal under B increments only B's anonymous counter);
  - `TestSignalWithoutConsentIsAnonymous`;
  - `TestSignalWithConsentDedupesPerDay`;
  - `TestSignalDayInStudioTimeZone` (Review Focus 5: fixed clock at 23:59 and 00:01 Lisbon → two rows);
  - `TestWithdrawStopsAttribution`;
  - `TestConsentProofWording`;
  - `TestSignalRateLimitDrops` (121st in a minute is not stored).
- [ ] **Step 2: Run** `go test ./internal/platform/ratelimit/ ./internal/features/insights/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): insights consent and view signals from personal links`.

### Task 5: Engagement score and the nightly job

**Files:**
- Create: `internal/features/insights/{score.go,score_test.go,jobs.go,jobs_test.go}`
- Modify: `cmd/server/main.go`, `ARCHITECTURE.md` (Jobs), `AGENTS.md` §3 Jobs only if a queue is added (none is: queue `default`)

**Interfaces:**
- `insights.Activity{Kind string; Day time.Time}`. Signals and non-voided ledger events (`session`, `reply`) are mapped into it.
- `func Engagement(acts []Activity, today time.Time) (score int, status Status, first, last time.Time)`, with `Status` one of `StatusNever`, `StatusNew`, `StatusActive`, `StatusFading`, `StatusLost` (ruling 5).
- Jobs on queue `default`, as `vip`'s: `RecomputeTenantEngagementArgs{TenantID uuid.UUID}` (kind `recompute_tenant_engagement`) and `EngagementAllTenantsArgs{}` (kind `engagement_all_tenants`, periodic `jobs.DailyAt(4, Lisbon)`). `(*Service).AddWorkers(*river.Workers)` and `insights.PeriodicJobs() ([]*river.PeriodicJob, error)`.

- [ ] **Step 1: Write the failing tests:**
  - `TestEngagementTable`, one case per status at its boundaries: days 29/30, 89/90/91; a first signal 10 days ago is `new` even though it is also recent;
  - points, including the 10-a-day cap across `style_view` and `post_view`, and voided events excluded;
  - `TestRecomputeTenantJob`: three clients → three rows; worked jobs counted;
  - `TestEngagementFanOut`: two studios → two tenant jobs.
- [ ] **Step 2: Run** `go test ./internal/features/insights/`. Expected: FAIL.
- [ ] **Step 3: Implement**; register the workers and periodic jobs in `cmd/server/main.go`.
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): nightly engagement score and status per client`.

### Task 6: Insights read APIs, docs and the checklist

**Files:**
- Create: `internal/features/insights/{read.go,handler.go,read_test.go,handler_test.go}`
- Modify: `api/openapi.yaml`, `internal/platform/httpx/{server.go,access.go}`, `MVP.md` (tick the slice 1 lines with the PR), `ARCHITECTURE.md`

**Interfaces:** all staff only.
- `GET /insights/overview` `getInsightsOverview` → `{computedAt, months: [{month: "2026-12", new, active, fading, lost}] (last 12, statuses as of each month's last day, computed in Go from ListSignalDays with Engagement), topStyles: [{styleId, name, clients, attributedViews, anonymousViews}] (last 90 days, top 10)}`.
- `GET /insights/engagement` `listEngagement` `?order=most|least|fading&limit=` (default 20, max 100) → `{items: [{clientId, name, score, status, lastAt?, tier?}]}`. `least` excludes `never`.
- `GET /clients/{clientId}/insights` `getClientInsights` → `{score, status, lastAt?, consent, styles: [{styleId, name, views}], recent: [{kind, styleName?, day}] (30)}`.

- [ ] **Step 1: Write the failing tests:**
  - `TestOverviewMonths` (fixed clock, seeded signals → exact counts);
  - `TestListEngagementOrders`;
  - `TestClientInsightsStyles`;
  - `TestGuestForbidden` (403 on all three);
  - `TestOtherStudiosClient` → 404.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.** Add a demo dataset to `cmd/seed`: about 30 seeded signals keyed `seed:`, so the insights screen is not empty in the demo, and `TestSeed…` pins the statuses.
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): insights overview, engagement lists and client insights`, then open the slice 1 PR.

---

## Slice 2: polls, campaigns, posts and the screens (after PR B and Phase 2a)

### Task 7: Polls API

**Files:**
- Create: `db/migrations/00016_polls.sql`, `db/queries/polls.sql`, `internal/features/polls/*`
- Modify: `internal/rlstest/isolation_test.go`, `api/openapi.yaml`, `httpx`

**Interfaces:**
- Tables, all guest `denied`:
  - `polls(tenant_id, id, question, state CHECK (state IN ('draft','open','closed')), closes_at, created_by, created_at, updated_at)`;
  - `poll_options(tenant_id, poll_id, id, label, position, style_id)`;
  - `poll_votes(tenant_id, id, poll_id, option_id, client_id, voter_handle, voter_name, created_at, updated_at)` with:
    - `CHECK (client_id IS NOT NULL OR voter_handle IS NOT NULL)`;
    - `UNIQUE (tenant_id, poll_id, client_id)`;
    - `UNIQUE (tenant_id, poll_id, voter_handle)`.
- Console operations (staff): `listPolls`, `createPoll`, `updatePoll` (draft only), `openPoll`, `closePoll`, `getPollResults` → `{options: [{id, label, votes}], voters: [{name, handle?, clientId?, optionId}]}`, `addVoterAsClient` → 201 client (source `instagram`).
- Public operations (open):
  - `getPublicPoll` → `{question, options, state, visitor: {known, firstName?}}`;
  - `votePublicPoll` `{optionId, handle?, name?}`:
    - known visitor: no handle needed;
    - otherwise a handle is required (422 `invalid_instagram`), normalised with `contact.NormalizeInstagram`, then matched to a client by handle;
    - a repeat replaces the vote, except that a vote cast by handle never overwrites one cast through the client's link (ruling S7);
    - 409 `poll_closed`; 429 `too_many_votes` (20 an hour per bucket);
    - a known client with granted consent, or a client matched by handle, gets a `poll_vote` signal (`subject_id` = the poll); a client matched by handle whose latest insights consent is `withdrawn` gets none (ruling S3, amended).
  - Polls never create clients (spec ruling 7).
- Rulings made while building Task 7:
  - **S3 (amended).** A vote matched to a client by Instagram handle (no valid `tp_c`) writes the `poll_vote` signal unless that client's latest insights consent is `withdrawn`. `unasked` and `granted` still get it. The `Visitors` port has a `ConsentIn(ctx, q, clientID)` lookup for this. It runs on the vote's own transaction and never opens one, so a vote never holds one pooled connection while it waits for a second (PR #22). insights implements it with `consentOf`, so the rule lives in one place.
  - **S7.** `poll_votes.cast_via` (`link` or `handle`, NOT NULL, in 00016 itself since it is unreleased) records how the vote was cast. A handle vote that meets an existing `link` vote leaves it untouched (no option, name or signal change) and answers the same 200. A link vote that meets a handle vote replaces it and becomes `link`. The public vote response no longer has `replaced`. Linking handle votes to a client keeps `cast_via = 'handle'`.
  - **S8.** A voter name holding a control character (`unicode.IsControl`, as `clients` validates names) or a `{` or `}` is 422 `invalid_voter_name`. The 422 for an unknown style is `invalid_style` (the styles feature's `style_not_found` is a 404).
- Not in this migration: `post_styles(tenant_id, post_id, style_id)` and `post_view_daily(tenant_id, post_id, day, views)` reference Phase 2a's `posts`, so Task 9 adds them in `00018_post_styles.sql`, with fixtures: `post_styles` scoped like `post_media`, `post_view_daily` denied.

- [ ] **Step 1: Write the failing tests:**
  - `TestVoteHandleNormalised` (Review Focus 4);
  - `TestVoteKnownVisitorNoHandle`;
  - `TestVoteReplaces`;
  - `TestVoteClosed`;
  - `TestVoteRateLimit`;
  - `TestPollsNeverCreateClients`;
  - `TestAddVoterAsClient` (links the votes to the new client);
  - `TestGuestForbidden`;
  - isolation fixtures.
- [ ] **Step 2: Run.** Expected: FAIL. **Step 3: Implement.** **Step 4:** `task gen && task test && task lint`, PASS.
- [ ] **Step 5: Commit** `feat(api): polls with named voters`.

### Task 8: Personal links in campaigns

**Files:** Modify `internal/features/campaigns/{render.go,jobs.go,service.go,handler.go}` and their tests, `api/openapi.yaml`.

**Interfaces:**
- `{page}` joins the placeholders.
- The email job mints a link with `InsertClientLink` in its own transaction, beside the unsubscribe token. `campaigns` cannot import `insights`, so the email job calls `InsertClientLink` and `token.New` itself, as it does for unsubscribe.
- A WhatsApp message keeps `{page}` unrendered.
- `POST /campaigns/{campaignId}/messages/{messageId}/open` `openCampaignMessage` (staff) → `{waLink}`, rendered with a fresh link (ruling 9).
- **Link previews (decided).** `GET /c/{token}` still sets the cookie and redirects, but records no `link_open` for a HEAD, nor for a GET whose User-Agent (case-insensitive) contains `whatsapp`, `facebookexternalhit`, `facebot`, `telegrambot`, `slackbot`, `twitterbot`, `discordbot`, `linkedinbot`, `skypeuripreview`, `applebot`, `googlebot`, `bingbot`, `preview`, `bot`, `crawler` or `spider` (`insights/preview.go`). A scanner with a browser-like UA still counts as an open: the wording says "can".

- [ ] **Steps 1–5:**
  - Tests: `TestEmailPageLinkMinted` (the link in the body resolves to the client); `TestWhatsAppBodyKeepsPlaceholder`; `TestOpenMessageMintsEachTime`; `TestNoRawTokenInJobArgs` (inspect `river_job.args`).
  - Then implement and run `task gen && task test && task lint`.
  - Commit `feat(api): campaigns carry each client's personal link`.

### Task 9: Post styles and post views (after Phase 2a merges)

**Files:** Create `db/migrations/00018_post_styles.sql`. Modify `internal/features/portfolio/{posts.go,public.go}` and their tests, `internal/features/insights/signals.go`, `internal/rlstest/isolation_test.go`, `api/openapi.yaml`.

**Interfaces:**
- `createPost`/`updatePost` take `styleIds: uuid[]` (0–3, active styles of the studio, else 422 `invalid_style`).
- `PublicPost.styles: [{id, name}]`; `listPublicPosts?style=<id>`.
- `recordSignal` accepts `{kind: "post_view", postId}`. With consent it inserts the signal plus one `style_view` per tag; otherwise it increments `post_view_daily` and the style counters. Only published posts.
- `getInsightsOverview.topPosts` (last 90 days, top 10).
- `post_view` goes through the same limiter `Allow` as `style_view`, so a public caller cannot inflate `post_view_daily` or the style counters past it.

- [ ] **Steps 1–5:**
  - Tests: `TestPostStylesValidate`; `TestGalleryStyleFilter`; `TestPostViewAttributedAndAnonymous`; `TestDraftPostViewDropped`.
  - Then implement and run.
  - Commit `feat(api): style tags on posts and post views in the insights`.

### Task 10: Public web: consent notice, signals, poll page

**Files:**
- Create: `features/visitor/{useVisitor.ts,ConsentNotice.tsx,beacon.ts}`, `features/polls/PollPage.tsx`, `routes/$slug.poll.$pollId.tsx`
- Modify: `features/public/StudioPage.tsx`, the post page and gallery (style filter chips with shadcn `ToggleGroup`), `messages/*.json`

**Interfaces:**
- `useVisitor(slug)` uses TanStack Query on `getVisitor`, run after first paint.
- `ConsentNotice` is loaded with `import()` only when `known && consent === "unasked"`. It uses shadcn `Alert` and `Button`: "Aceitar" / "Agora não", the latter remembered in `sessionStorage`. Its copy names the studio and says what is seen (styles and work viewed) and how to stop.
- `beacon(slug, body)` is `navigator.sendBeacon` with a JSON `Blob`, no library.
  - The body must be `new Blob([JSON.stringify(body)], {type: "application/json"})`: Echo answers 415 to `text/plain`, and `sendBeacon` with a plain string sends `text/plain`.
- The footer has a "Deixar de partilhar" link when consent is granted.
- The poll page is mobile-first, built from shadcn `RadioGroup`, `Input` (handle, with an `@` prefix), `Input` (name), `Button`. A known visitor sees "A votar como Ana" and no fields. Below the handle it shows "O estúdio vê o teu voto e o teu @". After voting it shows a thank-you and the studio link.

- [ ] **Steps 1–5:**
  - Vitest: notice not loaded for an unknown visitor; beacon body.
  - Playwright on a phone viewport, light and dark, with axe:
    - `poll.spec.ts`: vote with a handle;
    - `visitor.spec.ts`: follow a personal link, accept, view a styled post, then the console shows the style (with Task 11).
  - `vp run ready`: `check-bundle.ts` keeps `/$slug` within its gate.
  - Commit `feat(web): consent notice, view signals and the public poll page`.

### Task 11: Console web: insights, polls, styles, client card

**Files:**
- Create: `routes/app.insights.tsx`, `routes/app.polls.index.tsx`, `routes/app.polls.$pollId.tsx`, `routes/app.styles.tsx`, `features/insights/*`, `features/polls/*`, `features/styles/*`
- Modify: `features/clients/ClientPage` (personal link: "Copiar link pessoal", "Revogar"; engagement badge; style interest), the navigation (Shell), the campaign WhatsApp queue (calls `openCampaignMessage`), `messages/*.json`

**Interfaces:**
- The campaign WhatsApp queue calls `openCampaignMessage` when a message's `waLink` is empty (a `{page}` message). The phone currently comes from `waLink`, so add a `phone` to the queue's message or to the open response.
- Poll results offer "Adicionar como cliente" only for voters with no `clientId`.
- Until this task ships, a hand-typed `{page}` in a WhatsApp campaign shows a dead "Open in WhatsApp" button. This is accepted (ruling S9); nothing wrong is sent.
- `vp dlx shadcn@latest add chart table`. Recharts lands only in the lazy `app.insights` chunk.
- Add a `restoreStyle` operation (owner) to the API and the styles screen: archiving keeps the name reserved and there is no unarchive, so an archived style could never come back.
- Insights screen:
  - a stacked bar chart of clients by status per month;
  - a "A perder atenção" table (fading, with last seen and a "Copiar link pessoal" action);
  - most and least engaged tables;
  - top styles (attributed vs anonymous);
  - "Atualizado às …" from `computedAt`.
- Empty states for a studio with no signals: explain personal links and link to a client.
- Polls: a list, an editor (question, 2–6 options, optional style per option), open/close, results with voters and "Adicionar como cliente", and "Copiar link da sondagem" for the Instagram story link sticker.
- Styles (owner): list, add, rename, reorder (move up/down buttons, 44 px, no drag-only control), archive.

- [ ] **Steps 1–5:**
  - Vitest for the chart data mapping and the empty states.
  - Playwright: `insights.spec.ts` (the seeded studio shows the status chart and the fading list); `polls.spec.ts` (create, open, vote from a phone context, results show the voter, add as client).
  - Both themes, axe.
  - `vp run ready` and `task lint && task test`.
  - Tick MVP.md Feature 8 lines with the PR.
  - Commit `feat(web): insights, polls and styles in the console`.
