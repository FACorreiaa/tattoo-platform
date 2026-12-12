# Phase 1b — Jobs, VIP, Consent and Campaigns Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A studio records client activity, sees each client's VIP score, tier and the reasons for it, ranks its top 20, and sends a tiered promotion. By email, it goes only to consenting clients, with a working unsubscribe. By WhatsApp, the artist works through a queue of prefilled `wa.me` messages one client at a time.

**Architecture:**
- River runs in the API process on the same Postgres. Its tables are global.
- Every job carries `tenant_id` and works inside `rls.System(tenant)`. Jobs are enqueued in the same transaction as the write that causes them, through `rls.Runner.WithTenantJobs`.
- Scoring is a pure Go function over the client's event ledger, recomputed by a job after every ledger write and nightly.
- Campaign sends materialise one message per eligible client. Email messages are delivered by a job; WhatsApp messages wait in a queue the artist works by hand.

**Tech Stack:** Phase 0 stack plus `github.com/riverqueue/river`, `river/riverdriver/riverpgxv5` and `river/rivermigrate` (latest at install; pin in `go.mod`).

**Spec:** `docs/superpowers/specs/2026-12-09-tattoo-platform-design.md`. Sections: Features → VIP + campaigns; Data model (CRM, VIP, Campaigns); Tenancy → River; Guest artists → "guest spot announcement"; Phases → 1; Cross-cutting.

**Depends on:** `docs/superpowers/plans/2026-12-10-phase-1a-guests-and-clients.md`, complete. This plan uses:
- `rls.Scope`, `rls.System`, `Principal.Scope()`;
- the guest-stance rule, the access table and the stale-tab guard;
- `client_artists`, `guest_spots` and `contact.*`.

Migrations start at `00009` (Phase 1a used 00005–00008).

## Rulings made while planning

1. **The worker runs inside `cmd/server`, switched by `RUN_JOBS` (default `true`).** ARCHITECTURE.md planned a `cmd/worker`; Task 1 updates it.
   - Why: one deployment for the pilot. Splitting later is config plus a `main`.
   - Cost if wrong: an API pod busy with mail. At pilot volume that is negligible.
2. **The River modules go in unvetted.** Sonatype's token is expired. Record the versions in the ledger and vet them before pilot.
   - Cost if wrong: a vulnerable dependency, until vetted.
3. **Sign-in links are sent by a River job.** This replaces the Phase 0 goroutine and its semaphore, closing the deferred minors on dropped links and lost work at shutdown.
   - The job's arguments are email, locale, Accept-Language and the requester bucket. **The job mints the token, so no raw token is ever stored.**
   - River deletes completed jobs after 24 h (the default), which bounds the personal data held in job arguments.
4. **Scoring choices:**
   - `referrals_converted` is derived when the score is computed: clients whose `referred_by_client_id` is this client and who have a session inside the window. It is not stored as an event, so a guest recording a session never writes to another client's ledger.
   - The ledger is append-only. A mistake is cancelled by a `void` event.
   - Recency comes from the most recent counted activity, a referral's session included.
   - The score is `math.Round(raw × recency)`, half away from zero.
   - The window is `now.AddDate(0, -24, 0)`, exclusive.
   - A day is 24 h.
5. **Package `vip` owns events, tiers and scores**, because they change together. `clients` reads the tier for its list through a join.
6. **Unsubscribe tokens:**
   - They live in a global table, `unsubscribe_tokens(token_hash, tenant_id, client_id, channel)`, which holds ids only. It joins `globalTables` in `rlstest` with a comment saying why: an id-only lookup read before the tenant is known.
   - The raw token is minted in the send job, per message, and never stored.
   - `GET` never acts. Only `POST` withdraws consent.
7. **One template per campaign, in the language the artist writes it in.**
   - The defaults come from the studio's `default_locale`.
   - The client's `locale` picks only the email chrome (greeting line, footer, unsubscribe text). The studio's locale is the fallback.
8. **Tier names default to Bronze, Silver, Gold and Black in every locale.** Perks text is written in the studio's locale when the defaults are inserted. Currency is EUR only.
9. **Staff record consent in the console.** Each record carries:
   - free-text proof, 3–500 characters (for example "Formulário em papel, 10/12");
   - `wording_version = "consent-v1"`. The wording itself is a message key shown when consent is recorded.
   - There is no client-facing consent form in Phase 1; flag it to the user at handoff.
10. **Not in Phase 1:**
    - the tier discount applying automatically at checkout or deposit. Nothing takes payment until Phase 2/3; the discount is stored and shown;
    - GDPR export and erase (Phase 4).
11. **Default tiers are inserted by the seed and by `vip.EnsureDefaultTiers`.** No migration backfills them, because nothing is deployed.

## Global Constraints

- All Phase 1a Global Constraints apply, verbatim.
- New tenant tables and their guest stances:

  | Table | Stance |
  |---|---|
  | `client_events` | scoped, through the client's `client_artists` row |
  | `consents` | scoped, through the client's `client_artists` row |
  | `vip_tiers` | denied |
  | `client_scores` | denied |
  | `campaigns` | denied |
  | `campaign_messages` | denied |

  `client_events` and `consents` are append-only: `REVOKE UPDATE, DELETE … FROM app_runtime`.
- Score: `(40·sessions + 1·spend_per_€10 + 10·bookings_kept + 15·shop_purchases + 25·referrals_converted + 2·replies) × recency`. Recency is 1.0 if the last activity is under 90 days old, 0.75 under 180 days, 0.5 under 365 days, and 0.3 beyond. Window: rolling 24 months. `spend_per_€10 = floor(sum(value_cents of session and shop_purchase) / 1000)`.
- Default tiers:

  | Tier | Min score | Discount | Perks |
  |---|---|---|---|
  | Bronze | 50 | 0% | |
  | Silver | 150 | 5% | |
  | Gold | 350 | 10% | priority booking |
  | Black | 700 | 15% | first refusal on exclusives |

  A score below the lowest tier has no tier.
- Ranking: top 20. Views: `active` (every client by score) and `tattooed` (sessions ≥ 1).
- Campaign kinds: `promo`, `promo_reminder`, `new_post`, `guest_spot`. Channels: `email`, `whatsapp`.
- A client without current `granted` consent for the channel is never in an audience.
- Every campaign email carries:
  - `List-Unsubscribe: <{PUBLIC_BASE_URL}/api/public/unsubscribe/{token}>`;
  - `List-Unsubscribe-Post: List-Unsubscribe=One-Click`;
  - a body link to `{PUBLIC_BASE_URL}/u/{token}`.
- Campaign email From is `"<studio name> <MAIL_FROM>"`.
- WhatsApp link: `https://wa.me/<E.164 digits without +>?text=<url-encoded body>`.
- Every job's arguments include `tenant_id`, except the platform jobs that span tenants or none:
  - `ScoreAllTenants` only fans out one job per tenant;
  - `PurgeExpiredAuth` and `SendLoginLink` touch only global tables.
- Every per-tenant worker opens `rls.System(args.TenantID)`.

## Review Focus

1. **Consent withdrawn after "Enviar" but before the job runs.** The message becomes `skipped` with reason `consent_withdrawn`, and no email is sent. Pinned in Task 7 (`TestSendSkipsWithdrawnConsent`).
2. **A mail scanner opens the unsubscribe link.** `GET` changes nothing. Two `POST`s write exactly one withdrawal. An unknown token gets 404. Pinned in Task 5 (`TestUnsubscribeGetDoesNotAct`, `TestUnsubscribeIdempotent`).
3. **Audience members with no email, no phone or no consent.** They are excluded and counted under `excluded.no_contact` and `excluded.no_consent`, never an error. Pinned in Task 6 (`TestAudienceExclusions`).
4. **Score boundaries and voids.** Pinned in Task 3 (`TestCompute` vectors):
   - activity exactly 90/180/365 days old takes the lower factor;
   - an event 24 months + 1 day old is ignored;
   - a voided session no longer counts;
   - score 50 → Bronze, 49 → no tier.
5. **Template misuse.**
   - `{tier}` or `{discount}` with `include_untiered` → 422 `tier_placeholder_needs_tiers`.
   - An unknown `{nome}` → 422 `unknown_placeholder`.
   - `<script>` in a body is escaped in the HTML part.
   - A second "send" → 409 `campaign_already_sent`, and a retried job never sends a `sent` message twice.
   - Pinned in Tasks 6 and 7.

---

## File map

```
tattoo-platform-api/
  db/migrations/00009_sequence_grants.sql  00010_vip.sql  00011_consent.sql  00012_campaigns.sql
  db/queries/{vip.sql,consent.sql,campaigns.sql,auth.sql}
  internal/platform/jobs/{jobs.go,jobs_test.go}
  internal/platform/db/migrate.go            # goose, then rivermigrate, then grants
  internal/platform/rls/{rls.go,jobs.go}     # WithTenantJobs, GlobalJobs
  internal/platform/mailer/{mailer.go,outbox.go,resend.go,contract_test.go}
  internal/features/identity/{service.go,jobs.go}          # SendLoginLink, PurgeExpiredAuth
  internal/features/vip/{score.go,score_test.go,service.go,handler.go,jobs.go,*_test.go}
  internal/features/consent/{service.go,handler.go,unsubscribe.go,*_test.go}
  internal/features/campaigns/{render.go,render_test.go,service.go,handler.go,jobs.go,*_test.go}
  internal/platform/i18n/templates/campaign_email.{txt,html}.tmpl
  internal/rlstest/isolation_test.go         # fixtures + globalTables entry
  cmd/server/main.go  cmd/seed/main.go
tattoo-platform-web/apps/web/
  src/features/vip/{ActivityLog,RecordActivityForm,ScoreBreakdown,TierBadge,Ranking,TierDistribution,TierEditor}.tsx
  src/features/consent/{ConsentPanel,RecordConsentDialog}.tsx
  src/features/campaigns/{CampaignList,CampaignComposer,CampaignSummary,WhatsAppQueue}.tsx
  src/features/unsubscribe/UnsubscribePage.tsx
  src/routes/{app.vip.tsx,app.campaigns.index.tsx,app.campaigns.new.tsx,app.campaigns.$campaignId.tsx,app.campaigns.$campaignId.queue.tsx,u.$token.tsx}
  e2e/{vip.spec.ts,campaigns.spec.ts}
  tools/check-bundle.ts                      # report /u/$token
```

---

### Task 1: River jobs, in-transaction enqueue, sign-in mail through a job

**Files:**
- Create: `internal/platform/jobs/{jobs.go,jobs_test.go}`, `internal/platform/rls/jobs.go`, `db/migrations/00009_sequence_grants.sql`, `internal/features/identity/jobs.go`
- Modify: `go.mod`, `internal/platform/db/migrate.go`, `internal/platform/testdb/testdb.go`, `internal/features/identity/service.go` (drop the goroutine and semaphore), `cmd/server/main.go`, `internal/config/config.go` (`RUN_JOBS`), `.golangci.yml` (depguard: allow pgxpool in `internal/platform/jobs`), `ARCHITECTURE.md` (Jobs), `AGENTS.md` (§3, §4)

**Interfaces:**
- Produces:
  - Migration 00009: `ALTER DEFAULT PRIVILEGES FOR ROLE app_owner IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO app_runtime`.
  - `db.Migrate` runs goose, then `rivermigrate` up, then `GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO app_runtime; GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO app_runtime`. All of it runs as `app_owner`. `testdb.New` gets the same.
  - `rls.Inserter` interface, which `*river.Client[pgx.Tx]` satisfies:

    ```go
    InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
    ```

  - `rls.Enqueuer` interface: `Enqueue(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error`, bound to the open transaction.
  - `(*Runner).WithJobs(ins Inserter) *Runner` returns a copy.
  - `(*Runner).WithTenantJobs(ctx, s Scope, fn func(q *sqlc.Queries, enq Enqueuer) error) error`.
  - `(*Runner).GlobalJobs(ctx, fn func(q *sqlc.Queries, enq Enqueuer) error) error`.
  - Without an inserter, `Enqueue` returns `rls.ErrNoJobs`.
  - `jobs.NewInserter(pool *pgxpool.Pool) (*river.Client[pgx.Tx], error)`, an insert-only client.
  - `jobs.Start(ctx, pool *pgxpool.Pool, workers *river.Workers, periodic []*river.PeriodicJob) (stop func(context.Context) error, err error)`.
    - Queues: `default` with MaxWorkers 10, `email` with MaxWorkers 2 (Resend's default rate is 2/s).
    - `jobs.QueueEmail = "email"`.
  - `identity.SendLoginLinkArgs{Email, Locale, AcceptLanguage string; RequestedFrom *netip.Prefix}`, kind `send_login_link`, queue `email`. Its worker runs today's `prepareLink` and send.
  - `identity.PurgeExpiredAuthArgs{}`, kind `purge_expired_auth`, periodic daily at 04:00 UTC. It deletes `magic_links` expired more than 1 day ago and expired `sessions`.
  - `RequestLink` enqueues through `GlobalJobs` and returns. The 202 timing no longer depends on whether the email exists.

- [ ] **Step 1: Write the failing tests.**
  - `TestRuntimeRunsJobs`: a River client on `testdb.Runtime` inserts and works a no-op job to `completed`, proving the grants and sequences.
  - `TestWithTenantJobsEnqueuesInTx`:
    - a job enqueued inside `WithTenantJobs` whose `fn` then returns an error does not exist afterwards;
    - on success it exists.
  - `TestEnqueueWithoutInserter` → `ErrNoJobs`.
  - `TestRequestLinkEnqueues`:
    - after `RequestLink`, one `send_login_link` job exists and its encoded args do not contain any token-shaped string;
    - working it puts one message in the Outbox.
  - `TestPurgeExpiredAuth`: rows from 2 days ago are gone; live rows stay.
  - The existing identity tests keep passing, adapted to work the job inline.
- [ ] **Step 2: Run** `go test ./internal/platform/... ./internal/features/identity/`. Expected: FAIL.
- [ ] **Step 3: Implement.** Add the deps with `go get`. Record each module@version in the ledger under "unvetted (Sonatype down)".
- [ ] **Step 4: Run** `task test && task lint`, then `task dev`: request a link and see it in `/dev/outbox/latest`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): River jobs in-process; sign-in links sent by a job`.

### Task 2: Mailer port — sender name and list headers

**Files:**
- Modify: `internal/platform/mailer/{mailer.go,outbox.go,resend.go,contract_test.go,resend_test.go}`, `internal/platform/httpx/server.go` (`/dev/outbox/latest` returns `headers`)

**Interfaces:**
- Produces:
  - `mailer.Message` gains `FromName string` and `Headers map[string]string`.
  - `FromName`, when set, replaces `MAIL_FROM_NAME`. The address is always `MAIL_FROM`.
  - Only `List-Unsubscribe` and `List-Unsubscribe-Post` are accepted. Any other key, or a value or `FromName` containing CR or LF → `mailer.ErrBadHeader`, and nothing is sent.
  - Resend sends `headers` and `from` accordingly.
  - `Outbox.Latest(email)` returns the headers.

- [ ] **Step 1: Write the failing tests.**
  - Contract test, both adapters (Resend against a stub server):
    - `FromName "Estúdio Demo"` gives `from: "Estúdio Demo <noreply@…>"`;
    - the two list headers arrive verbatim;
    - `Headers{"Bcc": …}` → `ErrBadHeader`;
    - `FromName "a\r\nBcc: x"` → `ErrBadHeader`.
- [ ] **Step 2: Run** `go test ./internal/platform/mailer/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task test`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): mailer carries studio sender name and list-unsubscribe headers`.

### Task 3: Event ledger, scoring and tiers (domain + jobs)

**Files:**
- Create: `db/migrations/00010_vip.sql`, `db/queries/vip.sql`, `internal/features/vip/{score.go,score_test.go,service.go,jobs.go,service_test.go,jobs_test.go}`
- Modify: `internal/rlstest/isolation_test.go` (fixtures: `client_events` and `vip_tiers`, `client_scores`), `cmd/server/main.go` (register workers and periodic job)

**Interfaces:**
- Produces:
  - `client_events(tenant_id, id, client_id, kind CHECK IN ('session','booking_kept','shop_purchase','reply','void'), value_cents bigint NOT NULL DEFAULT 0 CHECK (>= 0), occurred_at timestamptz NOT NULL, voids_event_id uuid, note text CHECK (length <= 200), created_by uuid REFERENCES users, created_at)`.
    - CHECK `(kind = 'void') = (voids_event_id IS NOT NULL)`.
    - FKs `(tenant_id, client_id)` → clients ON DELETE CASCADE, and `(tenant_id, voids_event_id)` → client_events.
    - Index `(tenant_id, client_id, occurred_at)`.
  - `vip_tiers(tenant_id, id, rank smallint CHECK 1..6, name text CHECK length 1..30, min_score int CHECK > 0, discount_pct smallint CHECK 0..50, perks text CHECK length <= 200, UNIQUE (tenant_id, rank), UNIQUE (tenant_id, min_score))`.
  - `client_scores(tenant_id, client_id, score int NOT NULL, tier_id uuid, components jsonb NOT NULL, computed_at timestamptz NOT NULL, PRIMARY KEY (tenant_id, client_id))`, FK `(tenant_id, tier_id)` → vip_tiers ON DELETE SET NULL (tier_id).
  - Pure domain types:
    - `vip.Event{Kind string; ValueCents int64; OccurredAt time.Time}`;
    - `vip.Components{Sessions, SpendPoints, BookingsKept, ShopPurchases, ReferralsConverted, Replies, Raw int; Recency float64; LastActivity *time.Time; Score int}`.
  - `vip.Compute(events []Event, referralDates []time.Time, now time.Time) Components`. Voided events are removed by the caller.
  - `vip.Tier{ID uuid.UUID; Rank int; Name string; MinScore, DiscountPct int; Perks string}`.
  - `vip.TierFor(score int, tiers []Tier) *Tier`.
  - `vip.DefaultTiers(locale string) []Tier`.
  - `vip.Service`:
    - `RecordEvent(ctx, p, clientID, EventInput{Kind string; ValueCents int64; OccurredAt time.Time; Note string}) (Event, error)`;
    - `VoidEvent(ctx, p, clientID, eventID) error`;
    - `ListEvents(ctx, p, clientID) ([]LedgerEntry, error)`, where `LedgerEntry` = id, kind, value, occurred_at, note, voided bool;
    - `EnsureDefaultTiers(ctx, tenantID, locale) error`, idempotent.
    - Errors:
      - `ErrNotFound`;
      - `ErrBadKind` (input `void` is rejected; use `VoidEvent`);
      - `ErrBadValue` (a value on `booking_kept`/`reply`, or a negative value);
      - `ErrFuture` (`occurred_at` more than 24 h ahead);
      - `ErrAlreadyVoided`.
  - Record and Void use `WithTenantJobs` and enqueue `RecomputeClientScoreArgs{TenantID, ClientID}`. Unique by args with a 30 s period.
  - Jobs:
    - `RecomputeClientScoreArgs`: reads events and referral dates, writes `client_scores` (upsert);
    - `RecomputeTenantScoresArgs{TenantID}`: every client of the tenant;
    - `ScoreAllTenantsArgs{}`: periodic daily at 03:00 Europe/Lisbon; inserts one `RecomputeTenantScores` per tenant.

- [ ] **Step 1: Write the failing tests.**
  - `TestCompute`, table with `now = 2026-12-10T12:00Z`:
    - (a) No events → Score 0, LastActivity nil.
    - (b) One session of 12000 cents at now−10d → Sessions 1, SpendPoints 12, Raw 52, Recency 1.0, Score 52.
    - (c) The same at exactly now−90d → Recency 0.75, Score 39.
    - (d) At now−90d+1s → 1.0.
    - (e) Exactly now−180d → 0.5. Exactly now−365d → 0.3.
    - (f) A session at `now.AddDate(0,-24,0)` → excluded. At +1s → included.
    - (g) 1999 cents → SpendPoints 1.
    - (h) Raw 51 at 0.75 → 38. Raw 3 at 0.5 → 2.
    - (i) One referral date at now−5d with no own events → ReferralsConverted 1, Raw 25, LastActivity = that date, Score 25.
    - (j) Every component at once → the formula sum.
  - `TestTierFor`: 49 → nil, 50 → Bronze, 349 → Silver, 700 → Black. Tiers given out of order still work.
  - `TestRecordEventRecomputes`: record a session, work the enqueued job inline → `client_scores` has the score from `Compute`. Void it, work again → 0.
  - `TestGuestRecordsEventForOwnClient`: a guest scope records on an assigned client → ok, and the job still recomputes, as system. On an unassigned client → `ErrNotFound`.
  - `TestReferralCountsForReferrer`: B is referred by A; B gets a session → after recompute, A's `ReferralsConverted` is 1.
  - `TestLedgerIsAppendOnly`: `UPDATE client_events` as app_runtime → permission denied.
  - `TestScoreAllTenantsFansOut`: 2 tenants → 2 `recompute_tenant_scores` jobs.
  - Fixtures and stances added; `TestGuestStance` passes.
- [ ] **Step 2: Run** `go test ./internal/features/vip/ ./internal/rlstest/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): client activity ledger, VIP scoring and tiers`.

### Task 4: VIP and activity API

**Files:**
- Modify: `api/openapi.yaml`, `internal/features/vip/{service.go,handler.go,handler_test.go}`, `db/queries/{vip.sql,clients.sql}`, `internal/features/clients/{service.go,handler.go}` (tier on list and detail), `internal/platform/httpx/{server.go,access.go}`

**Interfaces:**
- Produces:

  | Method and path | operationId | Access |
  |---|---|---|
  | GET `/clients/{clientId}/events` | `listClientEvents` | member |
  | POST `/clients/{clientId}/events` | `recordClientEvent` | member |
  | POST `/clients/{clientId}/events/{eventId}/void` | `voidClientEvent` | member |
  | GET `/clients/{clientId}/score` | `getClientScore` | staff |
  | GET `/vip/ranking?view=active\|tattooed` | `getVipRanking` | staff |
  | GET `/vip/distribution` | `getVipDistribution` | staff |
  | GET `/vip/tiers` | `listVipTiers` | staff |
  | PUT `/vip/tiers` | `replaceVipTiers` | owner |

  - `getClientScore` returns `Components`, the tier and `computed_at`.
  - `getVipRanking` returns ≤ 20 items: `{rank, client{id,name}, score, tier, last_activity}`. Ties are ordered by name, then id.
  - `getVipDistribution` returns `{tiers:[{tier, count}], untiered: count}`.
  - `replaceVipTiers` takes 1–6 tiers. `min_score` must be strictly increasing with rank; otherwise 422 `invalid_tiers`. On success it enqueues `RecomputeTenantScores`.
  - `Client` and `ClientDetail` gain `tier: TierBadge{rank, name} | null`. It is a LEFT JOIN on `client_scores`, so a guest gets `null` through RLS with no special code.
  - Errors: 404 `client_not_found` / `event_not_found`; 422 `invalid_event` with the reason (`kind`, `value`, `future`); 409 `already_voided`.

- [ ] **Step 1: Write the failing tests.**
  - The handler table for every code above.
  - `TestRankingViews`: the tattooed view excludes clients with zero sessions; ties are stable.
  - `TestGuestGetsNoTier`: a guest's `GET /clients` items all have `tier: null`, and `GET /vip/ranking` → 403 `forbidden_for_guest`.
  - `TestReplaceTiersRecomputes`.
- [ ] **Step 2: Run** `go test ./internal/features/vip/ ./internal/features/clients/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): VIP ranking, distribution, tiers and activity endpoints`.

### Task 5: Consent and unsubscribe

**Files:**
- Create: `db/migrations/00011_consent.sql`, `db/queries/consent.sql`, `internal/features/consent/{service.go,handler.go,unsubscribe.go,service_test.go,handler_test.go}`
- Modify: `api/openapi.yaml`, `internal/rlstest/isolation_test.go` (`consents` fixture, `unsubscribe_tokens` in `globalTables` with its comment), `internal/platform/httpx/{server.go,access.go}`

**Interfaces:**
- Produces:
  - `consents(tenant_id, id, client_id, channel CHECK IN ('email','whatsapp'), status CHECK IN ('granted','withdrawn'), proof text NOT NULL CHECK length 3..500, wording_version text NOT NULL, recorded_by uuid REFERENCES users, created_at)`. Append-only, index `(tenant_id, client_id, channel, created_at DESC, id DESC)`.
  - `unsubscribe_tokens(token_hash bytea PRIMARY KEY, tenant_id uuid NOT NULL REFERENCES tenants, client_id uuid NOT NULL, channel text NOT NULL, created_at, used_at timestamptz)`. Global, no RLS, ids only.
  - `consent.WordingVersion = "consent-v1"`.
  - `consent.Service`:
    - `Current(ctx, p, clientID) (map[Channel]State, error)`;
    - `History(ctx, p, clientID) ([]Record, error)`;
    - `Record(ctx, p, clientID, channel, status, proof string) (Record, error)`;
    - `MintUnsubscribe(ctx, q *sqlc.Queries, tenantID, clientID uuid.UUID, channel string) (raw string, err error)`. Called inside the send job's transaction.
    - `LookupUnsubscribe(ctx, raw string) (Unsubscribe{StudioName, Channel string; Done bool}, error)`.
    - `Unsubscribe(ctx, raw string) (Unsubscribe, error)`. It runs Global to look up the hash, then `WithTenant(rls.System(t))` to insert `withdrawn` with proof `"unsubscribe_link"` and `recorded_by NULL`, setting `used_at`. A second call returns `Done: true` and writes nothing.
  - The token is 32 random bytes, base64url; the SHA-256 is stored, as for magic links.
  - Endpoints:

    | Method and path | operationId | Access |
    |---|---|---|
    | GET `/clients/{clientId}/consents` | `getClientConsents` | member |
    | POST `/clients/{clientId}/consents` | `recordClientConsent` | member |
    | GET `/public/unsubscribe/{token}` | `getUnsubscribe` | open |
    | POST `/public/unsubscribe/{token}` | `unsubscribe` | open |

    - `getClientConsents` returns current per channel plus history.
    - `getUnsubscribe` is read-only: `{studio_name, channel, done}`.
    - `unsubscribe` accepts an empty body or the form body `List-Unsubscribe=One-Click`, and returns 200 `{studio_name, channel, done: true}`.
    - An unknown token → 404 `unsubscribe_not_found` on both.

- [ ] **Step 1: Write the failing tests.**
  - `TestRecordConsent`: proof `"ab"` → 422 `invalid_proof`; the latest record wins in `Current`; a guest on an unassigned client → 404.
  - `TestUnsubscribeGetDoesNotAct`: GET twice → no consent row, `used_at` null.
  - `TestUnsubscribeIdempotent`: POST twice → exactly one `withdrawn` row, and the second response has `done: true`.
  - `TestUnsubscribeUnknownToken` → 404.
  - `TestOneClickForm`: a POST with `Content-Type: application/x-www-form-urlencoded` and body `List-Unsubscribe=One-Click` → 200.
  - The meta-test accepts `unsubscribe_tokens` only through `globalTables`.
- [ ] **Step 2: Run** `go test ./internal/features/consent/ ./internal/rlstest/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): consent records and one-click unsubscribe`.

### Task 6: Campaigns API — compose, audience, send, WhatsApp queue

**Files:**
- Create: `db/migrations/00012_campaigns.sql`, `db/queries/campaigns.sql`, `internal/features/campaigns/{render.go,render_test.go,service.go,handler.go,service_test.go,handler_test.go}`
- Modify: `api/openapi.yaml`, `internal/rlstest/isolation_test.go` (`campaigns` and `campaign_messages` fixtures), `internal/platform/httpx/{server.go,access.go}`, `internal/platform/i18n/messages/*.json` (default templates)

**Interfaces:**
- Consumes: `consent.Current` semantics (latest record per channel), `vip` tiers and scores, `guest_spots` (1a).
- Produces:
  - `campaigns(tenant_id, id, kind, channel, name text CHECK length 1..80, audience jsonb NOT NULL, subject text, body text NOT NULL CHECK length 1..2000, guest_spot_id uuid, link_url text CHECK (link_url ~ '^https://'), status CHECK IN ('draft','sent'), created_by, created_at, sent_at)`.
    - FK `(tenant_id, guest_spot_id)` → guest_spots.
    - CHECK `channel <> 'email' OR subject IS NOT NULL`.
  - `campaign_messages(tenant_id, id, campaign_id, client_id, channel, status CHECK IN ('queued','sent','skipped','failed'), reason text, subject text, body text NOT NULL, wa_link text, sent_at, UNIQUE (tenant_id, campaign_id, client_id))`. FKs composite.
  - `campaigns.Audience{TierIDs []uuid.UUID; IncludeUntiered bool}`.
  - Placeholders: exactly `{name}`, `{tier}`, `{discount}`, `{studio}`, `{guest}`, `{dates}`, `{link}`.
  - `campaigns.Render(tpl string, v Vars) (string, error)`; any other `{word}` → `ErrUnknownPlaceholder{Name}`. `campaigns.Validate(c Campaign) error` returns:
    - `ErrTierPlaceholderNeedsTiers` for `{tier}`/`{discount}` with `IncludeUntiered`;
    - `ErrGuestPlaceholderNeedsSpot` for `{guest}`/`{dates}` when kind ≠ `guest_spot`;
    - `ErrLinkNeeded` for `new_post` without `link_url`;
    - `ErrSpotNotAnnounceable` for `guest_spot` with a spot that is not `confirmed` and `announce`.
  - `campaigns.Service`:
    - `Defaults(ctx, p, kind, channel) (Template{Subject, Body string}, error)`, from i18n messages in the studio's `default_locale`;
    - `Create(ctx, p, Input) (Campaign, error)`;
    - `Update(ctx, p, id, Input) (Campaign, error)`, drafts only;
    - `Get(ctx, p, id) (CampaignWithCounts, error)`;
    - `List(ctx, p) ([]CampaignWithCounts, error)`;
    - `Preview(ctx, p, id) (Preview{Eligible int; Excluded{NoConsent, NoContact int}; Sample *RenderedMessage}, error)`;
    - `Send(ctx, p, id) (CampaignWithCounts, error)`;
    - `Queue(ctx, p, id) ([]Message, error)`, the queued WhatsApp messages ordered by client name, id;
    - `MarkMessage(ctx, p, messageID, status string) error`, `sent|skipped`, from `queued` only.
  - `Send`, in one `WithTenantJobs`:
    - `draft` → `sent`; a second send → `ErrAlreadySent`;
    - insert one message per eligible client, rendered;
    - for email, enqueue `SendCampaignEmailArgs{TenantID, MessageID}` on queue `email`;
    - for WhatsApp, set `wa_link` and leave the message `queued`.
  - Eligible means all of:
    - current consent `granted` for the channel;
    - an email (for email) or a phone (for WhatsApp);
    - in the audience: tier in `TierIDs`, or no tier and `IncludeUntiered`.
  - Endpoints, all staff. They write with `X-Tp-Tenant`.

    | Method and path | operationId |
    |---|---|
    | GET `/campaigns/defaults?kind=&channel=` | `getCampaignDefaults` |
    | GET `/campaigns` | `listCampaigns` |
    | POST `/campaigns` | `createCampaign` |
    | GET `/campaigns/{campaignId}` | `getCampaign` |
    | PUT `/campaigns/{campaignId}` | `updateCampaign` |
    | GET `/campaigns/{campaignId}/preview` | `previewCampaign` |
    | POST `/campaigns/{campaignId}/send` | `sendCampaign` |
    | GET `/campaigns/{campaignId}/queue` | `getCampaignQueue` |
    | POST `/campaign-messages/{messageId}/status` | `markCampaignMessage` |

  - Errors: 404 `campaign_not_found`; 409 `campaign_already_sent`; 422 `invalid_campaign` with the reason (`unknown_placeholder:<name>`, `tier_placeholder_needs_tiers`, `guest_placeholder_needs_spot`, `link_needed`, `spot_not_announceable`); 409 `message_not_queued`.

- [ ] **Step 1: Write the failing tests.**
  - `TestRender`:
    - `"Olá {name}, como cliente {tier} tens {discount} de desconto."` with Ana/Gold/10 → `"Olá Ana, como cliente Gold tens 10% de desconto."`;
    - `{nome}` → `ErrUnknownPlaceholder{"nome"}`;
    - `{{name}}` → literal braces around Ana (single-brace tokens only);
    - no placeholders → unchanged.
  - `TestAudienceExclusions`: a Gold client with consent and email → eligible; Gold without consent → `NoConsent`; Gold with consent but no email → `NoContact`; Silver → not counted when the audience is Gold-only.
  - `TestSendEmailMaterialises`: 2 eligible → 2 messages and 2 `send_campaign_email` jobs; a second send → `ErrAlreadySent` with no new rows.
  - `TestSendWhatsAppQueue`:
    - phone `+447700900111` and body `"Olá Ana & co"` → `wa_link == "https://wa.me/447700900111?text=Ol%C3%A1%20Ana%20%26%20co"`;
    - `Queue` returns it;
    - `MarkMessage sent` → gone from `Queue`; marking again → `message_not_queued`.
  - `TestGuestSpotCampaign`: a confirmed+announce spot renders `{guest}` as the guest name and `{dates}` as `"12–20 jan."` (pt-PT short month, en dash); a spot with `announce=false` → `spot_not_announceable`.
  - `TestGuestForbidden`: a guest calling `listCampaigns` → 403.
- [ ] **Step 2: Run** `go test ./internal/features/campaigns/ ./internal/rlstest/`. Expected: FAIL.
- [ ] **Step 3: Implement.** Default templates go in Go i18n messages, 3 locales × 4 kinds × 2 channels (subject only for email).
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): campaigns with consented tier audiences and a WhatsApp queue`.

### Task 7: Campaign email job

**Files:**
- Create: `internal/features/campaigns/{jobs.go,jobs_test.go}`, `internal/platform/i18n/templates/campaign_email.{txt,html}.tmpl`
- Modify: `cmd/server/main.go` (register the worker), `internal/platform/i18n/messages/*.json`

**Interfaces:**
- Consumes: `consent.MintUnsubscribe`, `mailer.Message{FromName, Headers}` (Task 2).
- Produces: a `SendCampaignEmailArgs` worker that does the following.
  1. In `WithTenant(rls.System)`:
     - load the message; if it is not `queued`, return nil;
     - if the client's current email consent is not `granted`, set `skipped`, reason `consent_withdrawn`, and return;
     - otherwise mint an unsubscribe token.
  2. Render `campaign_email`:
     - in the client's locale, falling back to the studio's;
     - the body is split into paragraphs on blank lines and HTML-escaped in the HTML part;
     - the footer carries the studio name and "Cancelar subscrição" linking to `{PUBLIC_BASE_URL}/u/{token}`.
  3. Send, with `FromName` = studio name and both list headers.
  4. In a second transaction, set `sent` and `sent_at`.
  - On a send error, return the error so River retries. On the final attempt (`job.Attempt >= job.MaxAttempts`, MaxAttempts 5), set `failed` with reason `send_failed`. Never log the body or a full address.

- [ ] **Step 1: Write the failing tests.**
  - `TestSendCampaignEmail`:
    - the Outbox gets one message whose From name is the studio;
    - `List-Unsubscribe` matches `^<http://localhost:5173/api/public/unsubscribe/[A-Za-z0-9_-]{43}>$`;
    - `List-Unsubscribe-Post` is exact;
    - the text contains `/u/`;
    - the message is `sent`.
  - `TestSendSkipsWithdrawnConsent`: consent is withdrawn after `Send` and before `Work` → `skipped`, and the Outbox is empty.
  - `TestSendIsIdempotent`: working the job twice → one email.
  - `TestHTMLEscaped`: body `"<script>x</script>"` → the HTML part contains `&lt;script&gt;`.
  - `TestFinalAttemptMarksFailed`: a failing mailer stub on attempt 5 → `failed`.
  - `TestUnsubscribeFromSentEmail`: POST to the token parsed from the header → consent `withdrawn`, and a new campaign's preview counts this client in `NoConsent`.
- [ ] **Step 2: Run** `go test ./internal/features/campaigns/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): campaign emails sent by a job with one-click unsubscribe`.

### Task 8: Web — activity, scores, tier badges and the VIP page

**Files:**
- Create: `src/features/vip/{ActivityLog,RecordActivityForm,ScoreBreakdown,TierBadge,Ranking,TierDistribution,TierEditor,vipQueries}.tsx|ts` with tests, `src/routes/app.vip.tsx`, `e2e/vip.spec.ts`
- Modify: `src/features/clients/{ClientList,ClientDetail}.tsx`, `src/features/session/ConsoleNav.tsx` (owner/artist/assistant: + VIP), `messages/*.json`

**Interfaces:**
- Consumes: Task 4 endpoints. `@tp/ui-tokens` tier colours, as DESIGN.md defines them.
- Produces:
  - `TierBadge`: the tier name on its token colour, with text contrast ≥ 4.5:1. It renders nothing for `null`.
  - Client list and detail show the badge.
  - Client detail, for every member:
    - `ActivityLog`: events newest first; voided ones struck through with "Anulado"; an "Anular" action;
    - `RecordActivityForm`: kind (Sessão, Marcação cumprida, Compra na loja, Resposta), an amount in € for session/shop purchase (Intl EUR, sent as cents), a date (default today) and a note.
  - Staff also see `ScoreBreakdown`: the components with their points (`40 × 2 sessões = 80` …), the recency factor in words ("Última atividade há 3 meses → ×0,75") and the total. It is not shown for a guest.
  - `/app/vip`:
    - a view toggle (React Aria `ToggleButtonGroup`): "Mais ativos" / "Já tatuados";
    - the top-20 list: rank, client link, badge, score, last activity relative (`Intl.RelativeTimeFormat`);
    - `TierDistribution`: a row per tier with a token-coloured bar whose width is proportional to its count, the visible count, and the same data as an accessible `<table>` (visually the bars). No chart library.
    - The owner sees `TierEditor`: rows of name, minimum, discount % and perks; add (max 6) and remove; save → PUT; `invalid_tiers` is shown at the row.

- [ ] **Step 1: Write the failing tests.**
  - `RecordActivityForm.test.tsx`: "12,50 €" is sent as `value_cents: 1250`, and the value field is hidden for Resposta.
  - `ScoreBreakdown.test.tsx`: the components from a fixture render the formula lines and the total.
  - `TierDistribution.test.tsx`: bar widths are proportional, and the table has the counts.
  - `Ranking.test.tsx`: the toggle switches `view`.
  - `ConsoleNav.test.tsx`: a guest has no VIP item.
- [ ] **Step 2: Run** `vp test`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Write** `e2e/vip.spec.ts`: the owner records a €400 session for a seeded Bronze client and, within 5 s (polling `/vip/ranking`), sees the client's badge change on the detail page after a reload. The ranking page lists 20 rows, and the axe check passes.
- [ ] **Step 5: Run** `vp run ready && vp run web#e2e`. Expected: PASS, `/app` ≤ 200 KiB.
- [ ] **Step 6: Commit** `feat(web): client activity, score breakdown, tier badges and VIP ranking`.

### Task 9: Web — consent, campaigns, WhatsApp queue, unsubscribe page

**Files:**
- Create: `src/features/consent/{ConsentPanel,RecordConsentDialog}.tsx`, `src/features/campaigns/{CampaignList,CampaignComposer,CampaignSummary,WhatsAppQueue,campaignQueries}.tsx|ts`, `src/features/unsubscribe/UnsubscribePage.tsx`, all with tests; `src/routes/{app.campaigns.index.tsx,app.campaigns.new.tsx,app.campaigns.$campaignId.tsx,app.campaigns.$campaignId.queue.tsx,u.$token.tsx}`
- Modify: `src/features/clients/ClientDetail.tsx`, `ConsoleNav.tsx` (staff: + Campanhas), `messages/*.json`, `tools/check-bundle.ts` (report `/u/$token`)

**Interfaces:**
- Consumes: Task 5 and 6 endpoints.
- Produces:
  - `ConsentPanel` on client detail: per channel, the current state with its date and proof, and a history disclosure.
  - `RecordConsentDialog` (React Aria `Dialog`):
    - shows the exact wording message `consent_wording_email` / `consent_wording_whatsapp` with the version `consent-v1`;
    - status radio, proof text (required, 3–500).
  - `/app/campaigns`: a list with kind, channel and counts (`queued`/`sent`/`skipped`/`failed`).
  - `/app/campaigns/new`, `CampaignComposer`:
    - kind and channel, prefilled from `getCampaignDefaults`;
    - name, tier checkboxes plus "Clientes sem nível", subject (email only);
    - body, with placeholder chips that insert at the cursor;
    - a guest spot select (kind `guest_spot`; only confirmed and announced spots) and a link (kind `new_post`).
    - Save draft → preview panel: eligible and excluded counts, and the sample message.
    - "Enviar" → a confirm dialog "Enviar a {n} clientes?" → send. Validation reasons map to field errors.
  - `/app/campaigns/$campaignId`: `CampaignSummary` with counts. For WhatsApp, "Abrir fila".
  - `/app/campaigns/$campaignId/queue`, `WhatsAppQueue`, one card at a time:
    - client name, phone, message text;
    - the primary link "Abrir no WhatsApp" (`href = wa_link`, `target="_blank"`, `rel="noopener noreferrer"`);
    - then "Marcar como enviada" or "Saltar";
    - progress "{i} de {n}"; done state "Fila concluída".
    - Keyboard: every action reachable in order, and focus moves to the next card's heading.
  - `/u/$token`, a public page with no console imports:
    - loads `getUnsubscribe` and shows "Deixar de receber emails de {studio}?" with a button that POSTs;
    - success "Feito. Não vais receber mais emails de campanha de {studio}.";
    - `done` shows success directly; 404 shows "Este link não é válido.";
    - its locale is the user's (Paraglide strategy), with no studio branding beyond the name.

- [ ] **Step 1: Write the failing tests.**
  - `CampaignComposer.test.tsx`: a chip inserts `{name}` at the caret; `invalid_campaign: tier_placeholder_needs_tiers` marks the body field; the confirm dialog shows the eligible count.
  - `WhatsAppQueue.test.tsx`: the link `href` equals `wa_link`; "Marcar como enviada" POSTs `sent` and advances; the last item shows "Fila concluída".
  - `UnsubscribePage.test.tsx`: GET renders the studio name and **does not** POST on mount; the button POSTs once; 404 shows invalid.
  - `RecordConsentDialog.test.tsx`: the wording is shown, and proof under 3 characters blocks submit.
- [ ] **Step 2: Run** `vp test`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `vp run ready`. Expected: PASS. `/$slug` is unchanged (still ≤ 100 KiB), `/app` ≤ 200 KiB, and `/u/$token` is reported.
- [ ] **Step 5: Commit** `feat(web): consent records, campaigns, WhatsApp queue and unsubscribe page`.

### Task 10: Seed, Phase 1 exit journeys and docs

**Files:**
- Create: `apps/web/e2e/campaigns.spec.ts`
- Modify: `cmd/seed/main.go` (+ test), `README.md`, `ARCHITECTURE.md` (Jobs, Ports, Data model, Decision log: Rulings 1, 3, 4, 6, 7), `AGENTS.md` (§3 jobs rules, §4 layout, §6 pitfall: "never put a raw token in job args"), `docs/superpowers/specs/2026-12-09-tattoo-platform-design.md` (unsubscribe via global id table; worker in-process)

**Interfaces:**
- Consumes: everything above. The dev outbox returns headers (Task 2).
- Produces a demo studio with:
  - the default tiers;
  - events dated relative to seed time, so the clients spread across Black 1, Gold 2, Silver 3, Bronze 4 and untiered 3, after a recompute run inline by the seed;
  - email consent for every client but one, and WhatsApp consent for four;
  - one sent email campaign and one draft `guest_spot` campaign for the 1a guest spot (set `announce` true).
  - It stays idempotent: a re-run adds no events. The seed keys events on a `note` of the form `seed:<n>`.

- [ ] **Step 1: Write the failing seed test** `TestSeedTierSpread`: after the seed, `getVipDistribution` = Black 1, Gold 2, Silver 3, Bronze 4, untiered 3; a second run leaves the event count unchanged.
- [ ] **Step 2: Write** `e2e/campaigns.spec.ts`, the spec Phase 1 exit criteria:
  1. **Tiered promo by email:**
     - the owner creates a promo for Gold+Black by email with `{tier}` and `{discount}`, previews (eligible 3) and sends;
     - within 10 s the dev outbox for the seeded Gold client has a subject from the campaign, text containing "Gold" and "10%", and a `List-Unsubscribe` header;
     - the seeded Silver client's latest message is not this campaign.
  2. **WhatsApp queue worked through:**
     - the owner creates a WhatsApp promo for all tiers and sends;
     - opens the queue; for each card, asserts the link `href` starts `https://wa.me/447700900`, clicks "Marcar como enviada" (the popup is not followed) and reaches "Fila concluída";
     - the summary shows every message `sent`.
  3. **Unsubscribe:**
     - open `/u/<token>` from the Gold client's email text;
     - reloading the page does not unsubscribe (the consent still shows granted in the console);
     - pressing the button does;
     - a new email campaign preview shows `excluded.no_consent` up by 1.
  4. **The guest sees no VIP or campaigns:** the guest signs in, the nav has neither, and `/app/vip` shows the `forbidden_for_guest` message.
  - An axe check runs on every page.
- [ ] **Step 3: Run** `task test && vp run web#e2e`, with `--repeat-each 3` on `campaigns.spec.ts`. Expected: PASS.
- [ ] **Step 4: Sync docs** as listed in Files.
- [ ] **Step 5: Run** `task lint && task test && (cd tattoo-platform-web && vp run ready)`. Expected: PASS.
- [ ] **Step 6: Commit** `test(web): Phase 1 exit journeys; docs: jobs, VIP and campaigns`.
