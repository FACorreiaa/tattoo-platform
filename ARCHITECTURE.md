# Tattoo Platform — Architecture

How the system is put together and why. Rules for day-to-day work are in
[AGENTS.md](AGENTS.md); the product scope is in the
[spec](docs/superpowers/specs/2026-12-09-tattoo-platform-design.md). "Tattoo Platform" is a
placeholder name.

Each section marks what **exists in Phase 0** and what is **planned**. Do not look for
planned paths in the tree; they arrive with the phase that needs them.

## Context

Tattoo artists run their business across Instagram, WhatsApp and Google Calendar, with
nothing for client loyalty. A pilot artist in Portugal asked for VIP ranking with tiers
and personal promo messages, a shop for watermarked designs with an exclusivity price,
and an AI intake assistant with a placement sketch ("croqui").

Fixed by the owner:

- One codebase, many studios. Each studio is a tenant in a shared Postgres, isolated by
  Row-Level Security.
- The MVP is both a sales demo and a real pilot.
- Locales pt-PT (default), English and Spanish from day one.
- Web first. Native apps are deferred; the OpenAPI contract and bearer-capable sessions
  keep them open.
- Messages are platform-sent email plus assisted WhatsApp. Payments are Stripe Connect.

| Layer | Choice |
|---|---|
| API | Go 1.27.5, Echo v5, oapi-codegen strict server, pgx/v5 + sqlc, goose, caarlos0/env |
| Jobs | River v0.51, in the API process (Phase 1) |
| Database | Postgres 18 |
| Web | React 19 on Vite+, TanStack Router and Query, Tailwind v4, shadcn/ui (Radix), Paraglide JS |
| Client | openapi-typescript + openapi-fetch, generated from the contract |

## System diagram

```mermaid
flowchart LR
  subgraph Browser
    PUB["Public pages /{slug}"]
    CON["Console /app"]
  end
  subgraph Cluster["maat cluster, namespace horus: one pod and its database"]
    WEB["web: React build, served by cmd/server (WEB_DIR)"]
    API["api: cmd/server"]
    WRK["worker: River, inside cmd/server (RUN_JOBS)"]
    PG[("Postgres 18, RLS")]
  end
  subgraph External["External, each behind a port with a fake"]
    MAIL["Resend"]
    LLM["Anthropic Messages API"]
    GCAL["Google Calendar"]
    IG["Instagram"]
    PAY["Stripe Connect"]
    R2["Cloudflare R2"]
  end
  PUB --> WEB
  CON --> WEB
  PUB -- "/api" --> API
  CON -- "/api, cookie tp_session" --> API
  API -- "app_runtime" --> PG
  WRK -- "app_runtime" --> PG
  API --> MAIL
  WRK --> MAIL
  API -.-> LLM
  API -.-> PAY
  WRK -.-> GCAL
  WRK -.-> IG
  WRK -.-> R2
  PAY -. webhook .-> API
```

Solid lines exist in Phase 0; dotted lines are planned. Browser and API share one
origin: the web app calls `/api/...`, and the prefix is stripped before the request
reaches the API's routes. The Vite dev server does this locally. In production `cmd/server`
does it itself: with `WEB_DIR` set, `internal/platform/webapp` sends `/api/...` and
`/healthz` to the API and answers everything else from the web build. `WEB_THEME`
(optional, a theme name such as `cyberpunk`) replaces the shell's `data-theme` once at boot, so
one image serves any theme (DESIGN.md section 3).

**The cover comes first.** The shell of `/{slug}` also carries a preload of the photo the page leads with. The page
itself learns its address only once the app and the studio's data are here, with the gallery's photos right behind
it; on 4G that was 2.3 s to the largest paint, and 1.0 s with the preload (`vp run web#speed`).

**The booking form's files come with the app.** Its route is a lean chunk (`LEAN_CHUNK` in `vite.config.ts`), so the
app does not know what the route loads until the route is here: two trips, one after the other, before anything is
asked of the API. The web build therefore writes `page-files.json`, the files of `/$slug/book` (`pageFiles.ts`), and
at boot `webapp` makes that page a shell that names them. On 4G the largest paint went from 1.8 s to 1.0 s. The
server refuses a list that names a file the build does not have; `tools/check-bundle.ts` fails when the list is
missing or is not what the page loads. The list is not the Vite manifest because the image does not keep that. Another
page joins in `vite.config.ts`, and `checkPageFiles` in `check-bundle.ts` must then expect it.

**Shared links.** The apps that preview a link (WhatsApp, Instagram, iMessage) run no script, so
`webapp` writes the title, the description and the `og:` tags into the shell of the public
pages: `/{slug}`, `/{slug}/p/{id}`, `/{slug}/intake` and `/{slug}/poll/{id}`. What they say comes
from `internal/features/sharing`, through the same public reads as the pages, so a draft shows
nothing; every other path gets the shell as built, and so does any page whose lookup fails or
takes over a second. The picture is the studio's cover, else its newest published photo, else
`/{slug}/card.png`, a card with the studio's name drawn in Go. Photos are shared at the 800
variant and PNGs at 400: WhatsApp drops a picture over 600 KB. There is no `og:url`, because apps would open it
without the gallery filter of the link that was shared. The Vite dev server shows none of this;
run `cmd/server` with `WEB_DIR` on a build.

## Tenancy and RLS

No sibling app has RLS, so this is built from scratch and is the part to get right.

### Model

- Tenant = studio. `memberships(user_id, tenant_id, role)` with role `owner`, `artist`,
  `assistant` or `guest` (a guest artist on a spot). A user can belong to zero, one or
  several studios, with a different role in each.
- Clients belong to exactly one tenant. The same person at two studios is two unrelated
  rows. There is no client-to-client contact anywhere.
- A session carries an `active_tenant_id`. `PUT /me/active-tenant` switches it and
  rejects a studio the user is not a member of.

### Roles

| Role | Attributes | Used by |
|---|---|---|
| `app_owner` | LOGIN, NOSUPERUSER. Owns every table. | Migrations and the seed |
| `app_runtime` | LOGIN, NOSUPERUSER, NOBYPASSRLS. Owns nothing. | API and worker |

`db/bootstrap/roles.sql` creates both, idempotently, and is run by a superuser.

### Policy

Every tenant table has `tenant_id uuid not null`, `ENABLE` and `FORCE ROW LEVEL SECURITY`
and exactly two policies, both `FOR ALL` with the same expression as `USING` and `WITH
CHECK` (`appointments` has a third, for `DELETE`: Data model, Phase 2c). The permissive
`<table>_tenant` isolates studios:

```sql
tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
```

An unset setting yields NULL, the comparison is never true, and the query sees zero rows.
It fails closed. `FORCE` makes the policy apply to the table owner too.

The restrictive `<table>_guest` sets the table's guest stance. Postgres ANDs it with the
tenant policy, so it can only narrow it:

- **denied**: `app_is_staff()`. Guests see and write nothing.
- **scoped**: `app_is_staff() OR (app_current_role() = 'guest' AND <row assigned to
  app_current_user_id()>)`. A guest sees and writes only their own rows. `guest_spots`
  also admits `guest_inactive`, so a guest can always see their own spots.
- **read**: `USING (app_is_staff() OR app_current_role() = 'guest')`, `WITH CHECK
  (app_is_staff())`, with `DELETE` revoked from `app_runtime`. An active guest reads every row
  and writes none.

`app_current_role()`, `app_current_user_id()` and `app_is_staff()` (migration 00005) read
`app.role` and `app.user_id` the same way. Staff are `owner`, `artist`, `assistant` and
`system`. An unset or unknown role is not staff and not `guest`, so it too fails closed. A
guest outside every access window runs as `guest_inactive`, so a missed window check in
Go still reads nothing.

Tenant tables use composite keys `(tenant_id, id)`, composite foreign keys, and
tenant-scoped uniqueness (for example `unique (tenant_id, email)`).

### The single entry point

`internal/platform/rls` is the only way feature code reaches the database:

```go
rls.New(pool *pgxpool.Pool) *rls.Runner
(*rls.Runner).WithTenant(ctx, s rls.Scope, fn func(q *sqlc.Queries) error) error
(*rls.Runner).Global(ctx, fn func(q *sqlc.Queries) error) error

rls.Scope{TenantID, UserID uuid.UUID; Role rls.Role}
rls.System(tenantID uuid.UUID) rls.Scope     // seed, jobs, tests: role system, no user
(tenancy.Principal).Scope() rls.Scope        // a signed-in user
```

- `WithTenant` begins a transaction, sets `app.tenant_id`, `app.user_id` (`''` for no
  user) and `app.role` in one `select set_config(…, true), …`, calls `fn` with queries
  bound to that transaction, and commits. It rolls back on error or panic. A nil tenant
  (`rls.ErrNoTenant`), an unknown role (`rls.ErrBadRole`) or a guest without a user
  (`rls.ErrNoUser`) returns without touching the database.
- The third argument `true` makes the settings transaction-local. The pool reuses
  connections, so a session-level `SET` would leak one studio's id, or one user's role,
  into another request.
- The scope comes from `Principal.Scope()` or `rls.System`, never from request input.
  `Principal.Scope()` maps a guest to `guest` only while one of their spots grants
  access (`GuestActive`), and to `guest_inactive` otherwise.
- `Global` is the same wrapper without the setting, for the global tables only.
- Feature packages hold an `*rls.Runner` and never import pgxpool. A depguard rule allows
  that import only in `internal/platform/{db,rls,testdb}`, `internal/rlstest`,
  `internal/platform/httpx` and `cmd/**`.

### Guest access

A guest artist is a member with role `guest` and one `guest_spots` row per visit.

- **Window.** A `confirmed` spot opens access at 00:00 on `starts_on` −
  `tenants.guest_access_days_before` (default 14) and closes it at 00:00 on `ends_on` + 1 +
  `guest_access_days_after` (default 7), both in `tenants.time_zone` (default
  `Europe/Lisbon`). So access runs through the day `ends_on` + `guest_access_days_after`,
  inclusive. Both settings are per studio, 0 to 60. Each boundary is a local midnight, so
  its UTC instant moves with daylight saving. Example: a spot from 2026-10-12 to 2026-10-20
  in Lisbon with 14/7 opens at 2026-09-28T00:00+01:00 (2026-09-27T23:00Z) and closes at
  2026-10-28T00:00+00:00, after the 25 October change. The guest has access through 27
  October.
  An `invited` spot grants nothing yet, and a `cancelled` one nothing from the next request.
- **Where it is decided.** The middleware runs `GuestAccessActive(now)` under the guest's
  own `guest_inactive` scope, which can read their spots and nothing else, and sets
  `Principal.GuestActive`. `internal/platform/guestwindow` holds the same rule in Go for
  `/me`, the spot lists and the member list (`AccessAt`: `active`, `upcoming`, `ended`, `cancelled`); the
  query and the package must agree. A guest outside every window runs as
  `guest_inactive`, so a missed check still reads nothing.
- **Per operation.** `operationAccess` in `internal/platform/httpx/access.go` gives every
  `operationId` a level: open, member (staff or an active guest), staff (an active guest
  gets 403 `forbidden_for_guest`) or owner (403 `owner_only`). On member, staff and owner
  operations an inactive guest gets 403 `guest_spot_inactive`. An operation missing from
  the table is treated as staff and logged, and a test fails on it. That holds for a caller
  with an active studio; a request with no principal, or none active, reaches the handler,
  which answers 401 or 403 `no_active_studio` itself.
- **Writes RLS cannot judge.** A policy cannot tell a new client from an existing one, or
  limit which columns an UPDATE changes. Triggers in `00007_guest_write_guards.sql`
  refuse, with SQLSTATE 42501, every guest write except two: linking themselves to a client
  created in the same transaction (a deferred constraint trigger on `client_artists`, since
  the link is inserted before the client), and moving their own spot from `invited` to
  `confirmed` with nothing else changed. "Same transaction" is `clients.created_at =
  now()`, and only staff may set `created_at`. The `client_artists` check is deferred to
  COMMIT, so inside the transaction a guest's new link is visible before it is checked: no
  API path may read an existing client after a guest-scope insert in the same transaction
  (the migration's header says so too).
  Migration 00030 adds three for leads: a guest changes only a lead's status and its dates, adds no
  image to a lead (a foreign key check does not go through RLS, so one could open any image of the
  studio through `media_guest`), and changes or deletes only media they uploaded.
- **A failed window check locks the guest out.** If `GuestAccessActive` errors (the
  database is down or slow), authentication fails and the request is a 500, on every
  operation, `GET /me` and `POST /auth/logout` included. This is intended: the check
  fails closed rather than guess, and staff requests never run it. A guest who cannot sign
  out while the database is down loses nothing, since nothing else works either.

### Personal links

A staff member mints a link for a client (`POST /clients/{id}/link`, staff only). The
answer holds `PUBLIC_BASE_URL/c/<token>` once; `client_links` keeps only the SHA-256 of the
token, with the studio and the client. `GET /c/{token}` is a plain Echo route, not an
OpenAPI operation, because it answers with a cookie and a redirect. A live link answers
`303` to `/{slug}` with `tp_c=<token>` (HttpOnly, SameSite=Lax, Path `/`, 180 days, Secure
unless `ENV=dev`) and `Referrer-Policy: same-origin`. An unknown, malformed or revoked token
answers `303` to `/` with no cookie, the same for all three. Slugs have at least 3
characters, so `c` shadows no studio. In production `webapp` hands `/c/…` to the API
unstripped; in dev Vite proxies `/c` as it does `/api`. Revoking
(`POST /clients/{id}/link/revoke`) stops every live link of the client, and a `tp_c`
cookie holding a revoked token resolves to no one. Both writes first check, in the caller's
scope, that the client is visible, then go through `Global` with the caller's studio id.

### The insights read model

The engagement lists are derived, not read live from the signals. The nightly
`recompute_tenant_engagement` job (Jobs, below) writes `client_engagement` (score, status,
first and last day) for every client, and the engagement lists read that table. The overview's
months, the top styles, a client's styles and the recent signals are read live from the
signals and the ledger. `computedAt` describes the lists only: when the job last wrote. Four
staff-only reads, in `insights/read.go` and `insights/requests.go`, serve the console:

- `GET /insights/overview`: for each of the last 12 calendar months, how many clients were
  `new`, `active`, `fading` or `lost` as of the month's last day (today for the current
  month; `never` is left out). `insights.StatusesOn` gives each client's twelve statuses in one
  pass; a test holds it to what `insights.Engagement` says for each day, so the history is as
  the job would have said it then. A status needs only the first and the last activity of each
  month, so Postgres reduces the signals and the non-voided ledger events to those
  (`ListSignalSpans`, `ListLedgerSpans`), the ledger's months cut at midnight in the studio's zone. It also
  returns the 10 most viewed styles of the last 90 days (attributed days with a view, how
  many clients, and anonymous views from `style_view_daily`), the 10 most viewed posts of the
  same 90 days, counted the same way (`post_view` signals and `post_view_daily`; a deleted
  post drops out), and `computedAt`, the newest `client_engagement.computed_at`.
- `GET /insights/engagement?order=most|least|fading&limit=`: `client_engagement` joined to
  the client and its VIP tier name (a join in SQL; `insights` does not import `vip`). `least`
  leaves out `never`; `fading` is status `fading`, latest activity first. `limit` is 1 to 100,
  default 20; `invalid_order` and `invalid_limit` are 422.
- `GET /insights/requests`: what became of the form's requests of the
  last 12 calendar months, in the studio's zone, by month, source, style and zone. Each counts once,
  where it stands now; `booked` is the rule of `PilotWeeks`, so the two agree, and is part of
  `answered`. The median reply time covers only rows with `replied_at`. `waiting` is what has been
  `new` for more than 2 days since `status_changed_at`, so one back from the archive starts again.
- `GET /clients/{id}/insights`: score, status, last day, the latest insights consent
  (`granted`, `withdrawn` or `unasked`), the styles viewed and the 30 latest signals.

Windows are anchored on the studio's calendar day, worked out in Go from `tenants.time_zone`
and the service clock and passed to the query (`TopStyles`), never on the
database session's `current_date`. A signal's `day` is a stored date and is read as it is; a
ledger event's `occurred_at` is converted into the studio's zone. The demo seed deletes the
studio's signals and writes a fixed set, dated from today, then recomputes (`cmd/seed`).

### Global tables and pre-tenant lookups

`users`, `tenants`, `memberships`, `magic_links`, `sessions`, `unsubscribe_tokens` and
`client_links` have no RLS policy. They are read through `Global`. River's own `river_*` tables are global
too; River reaches them itself. (`memberships` has a `tenant_id` column because it links
users to studios, but it is not a tenant table; `unsubscribe_tokens` and
`client_links` name their studio `studio_id`, so the RLS meta-test does not take them for
one.) Resolving a slug to a studio is
a plain query on `tenants`.

Some later lookups must reach *into* tenant data before a tenant is known: an unsubscribe
token or a Stripe webhook keyed by connected account. **They do not use
`SECURITY DEFINER` functions.** A spike on Postgres 18 (2026-12-10) showed that a definer
owned by `app_owner` reads zero rows of a FORCE RLS table, because FORCE binds the owner,
and that a `set_config(…, true)` inside one to get round that leaks into the caller's
transaction. Such lookups go through a global table that holds only ids, after which the
caller enters `WithTenant`. The first is `unsubscribe_tokens` (Phase 1b ruling 6): the
public `/public/unsubscribe/{token}` hashes the raw token, resolves the hash with `Global`
to studio, client and channel, then reads and writes consent in
`WithTenant(rls.System(studio))`. `GET` only reads; only `POST` withdraws. `client_links`
(Phase 2d) is the second: a client's personal link, resolved the same way, to studio and
client.

### Request flow

```mermaid
sequenceDiagram
  participant B as Browser
  participant M as identity.Middleware
  participant H as Handler
  participant R as rls.Runner
  participant P as Postgres
  B->>M: GET /clients (cookie tp_session or Bearer)
  M->>P: Global: session by token hash, membership
  M->>P: guests only: WithTenant(guest_inactive): GuestAccessActive(now)
  M->>H: ctx with tenancy.Principal{UserID, TenantID, Role, GuestActive}
  H->>R: WithTenant(ctx, principal.Scope(), fn)
  R->>P: BEGIN, set_config tenant_id, user_id, role (all local)
  R->>P: ListClients (policies filter rows)
  R->>P: COMMIT (setting is gone)
  H->>B: 200 {items, total}
```

The tenant id is never supplied by the client. Authenticated routes take it from the
principal, public `/{slug}` routes resolve the slug on the server, and jobs carry it in
their arguments.

### Routing

cert-manager on the cluster issues certificates by HTTP-01, which cannot issue wildcards,
so there are no studio subdomains. Everything is one origin:

- Public: `/{slug}`, `/{slug}/p/{post}`, `/{slug}/poll/{poll}`, `/{slug}/intake`, `/{slug}/book` and
  a session's private link `/{slug}/booking/{token}`, and later `/{slug}/shop`.
- Console: `/app/...`: `/app` is the home, the client list is `/app/clients`. Auth: `/login`, `/auth/verify`.
- Slugs match `^[a-z0-9](?:[a-z0-9-]{1,38}[a-z0-9])$`, are stored lowercase, and cannot be
  one of `app, api, admin, auth, static, assets, dev, healthz, login, www, help, legal`.
  The regex is a database check; the reserved list is enforced in `tenancy.NormalizeSlug`.
  Static routes win over `/$slug` in the router.

### Proof

`internal/rlstest` runs in CI as `app_runtime`, with two tenants, over every tenant table:

- A reads zero rows of B.
- An unset setting reads zero rows.
- A write with another tenant's id fails with a row-level security error.
- `TestGuestStance`, per fixture: a guest sees no unassigned row and cannot write one; a
  scoped table shows the guest exactly their assigned row, a denied one shows nothing;
  `guest_inactive` and a transaction with only `app.tenant_id` see nothing; every staff
  role sees every row.
- A meta-test (`TestEveryTenantTableHasForcedRLS`) fails if any table with a `tenant_id`
  column lacks FORCE RLS, has other than one permissive `<table>_tenant` and one
  restrictive `<table>_guest` policy (`appointments` also has `appointments_delete`, pinned
  whole), or lacks a fixture with a stance. A denied table's
  guest policy must read exactly `app_is_staff()`. Its explicit allowlist
  `globalTables = []string{"memberships"}` holds the only exception.

`TestWithTenantDoesNotLeakToNextUse` pins the pooled-connection case with a pool of one.

## Data model

**Phase 0:**

| Table | Scope | Notes |
|---|---|---|
| `tenants` | global | `slug` unique, `name`, `default_locale` in (`pt-PT`, `en`, `es`) |
| `users` | global | `email` unique, stored trimmed and lowercase; `locale` nullable |
| `memberships` | global | pk `(user_id, tenant_id)`, `role` |
| `magic_links` | global | pk `token_hash`, `expires_at`, `used_at`, `requested_from` (inet: caller's IPv4 or IPv6 /64) |
| `sessions` | global | pk `token_hash`, `active_tenant_id`, sliding `expires_at` |
| `clients` | tenant | pk `(tenant_id, id)`, `name`, `email`, `phone_e164`, `instagram_handle` |

**Phase 1a:**

| Table | Scope | Notes |
|---|---|---|
| `tenants` | global | adds `guest_access_days_before` (default 14), `guest_access_days_after` (default 7), both 0 to 60, and `time_zone` (IANA, default `Europe/Lisbon`) |
| `memberships` | global | `role` also allows `guest` |
| `guest_spots` | tenant, scoped (also `guest_inactive`) | `user_id`, `guest_name`, `starts_on`, `ends_on` (dates, inclusive), `status` `invited`/`confirmed`/`cancelled`, `announce`, `cancelled_at`. One row per visit |
| `client_artists` | tenant, scoped | `(tenant_id, client_id, user_id)`: the artists who work with a client. A guest sees a client only through a row here |
| `clients` | tenant, scoped | adds `locale`, `source`, `referred_by_client_id`, `updated_at`; checks that `email` is trimmed lowercase, `phone_e164` is E.164 and `instagram_handle` has no `@`. Normalisers in `internal/platform/contact` |

**Phase 1b:**

| Table | Scope | Notes |
|---|---|---|
| `client_events` | tenant, scoped | Append-only ledger (`app_runtime` has no `UPDATE` or `DELETE`): `kind` `session`/`booking_kept`/`shop_purchase`/`reply`/`void`, `value_cents`, `occurred_at`, `note`, `created_by`. A mistake is cancelled by a `void` row naming the event (`voids_event_id`), one per event |
| `vip_tiers` | tenant, denied | `rank` 1 to 4, `name`, `min_score`, `discount_pct` 0 to 50, `perks`. Rank and minimum unique per studio. A tier's colour comes from its rank (1 Bronze to 4 Black: the `tier-*` tokens of DESIGN.md, `TierBadge`), not a stored badge |
| `client_scores` | tenant, denied | `score`, `tier_id`, `components` (jsonb, what the score is made of), `computed_at`. Written only by the recompute jobs, as `system` |
| `consents` | tenant, scoped | Append-only: `channel` `email`/`whatsapp`/`insights`, `status` `granted`/`withdrawn`, `proof`, `wording_version`, `recorded_by`. The current consent is the latest row per channel. `insights` is the visitor's own opt-in to be tracked through the personal link, so the staff consent reads (`CurrentClientConsents`, the consent list) filter it out; it is read through `LatestInsightsConsent` |
| `unsubscribe_tokens` | global | pk `token_hash` (SHA-256), `studio_id`, `client_id`, `channel`, `used_at`. Ids only; `app_runtime` may insert and stamp `used_at`, never delete |
| `campaigns` | tenant, denied | `kind` `promo`/`promo_reminder`/`new_post`/`guest_spot`, `channel`, `name`, `audience` (`{"tierIds", "includeUntiered"}`), `subject`, `body`, `guest_spot_id`, `link_url`, `status` `draft`/`sent` |
| `campaign_messages` | tenant, denied | One per client a send reached, rendered at send time: `status` `queued`/`sent`/`skipped`/`failed`, `reason`, `wa_link` for WhatsApp |
| `river_*` | global | River's job tables, migrated by `rivermigrate` |

**Phase 2d (migration 00015, pilot feedback):**

| Table | Scope | Notes |
|---|---|---|
| `styles` | tenant, read | The studio's tag values: `name` (1 to 40 characters, unique per studio ignoring case, across groups), `position`, `archived_at`, `group_id` (its `style_groups` row; `NULL` for an ungrouped value, which tags posts). Staff and an active guest read; only staff write. Archived, never deleted (`app_runtime` has no `DELETE`) |
| `client_signals` | tenant, denied | Append-only: what a client did through their link. `kind` `link_open`/`style_view`/`post_view`/`poll_vote`/`intake`, `style_id` (style views only), `subject_id` (post views and poll votes only), `day`. One row per client, kind, subject and day (`UNIQUE NULLS NOT DISTINCT`); a repeat is ignored |
| `client_engagement` | tenant, denied | `score`, `status` `never`/`new`/`active`/`fading`/`lost`, `first_at`, `last_at`, `computed_at`. Written by the engagement recompute |
| `style_view_daily` | tenant, denied | Anonymous style views: one counter per style and day. Nobody signed in to the console is counted here or in `post_view_daily`, or stands for a client: `insights.Service.visitor` ignores the `tp_c` cookie for them, so they cannot consent, vote or send a request in a client's name, and `/c/:token` gives them no cookie. Only people who run a studio have an account. A filter tag counts once it is applied, not when its chip is tapped |
| `client_links` | global | pk `token_hash` (SHA-256), `studio_id`, `client_id`, `revoked_at`. Ids only; `app_runtime` may insert and stamp `revoked_at`, never delete |

`consents.channel` also accepts `insights`, the opt-in to be tracked through the personal link.

**Gallery tags (migration 00019):**

| Table | Scope | Notes |
|---|---|---|
| `style_groups` | tenant, read | The groups of tag values: `name` (1 to 40 characters, unique per studio ignoring case), `target` `post`/`photo`, `position`, `archived_at`. Exactly one active `photo` group (the Tipo), never archived. Staff and an active guest read; only staff write. Archived, never deleted (`app_runtime` has no `DELETE`) |

**Phase 2d (migration 00016, polls):**

| Table | Scope | Notes |
|---|---|---|
| `polls` | tenant, denied | A question (1 to 200 characters), `state` `draft`/`open`/`closed`, optional `closes_at` (an open poll past it answers as closed), `created_by`. Only a draft is edited. The API takes a day, `closesOn`, and stores when it ends in the studio's zone; a day that is over, or more than a year away, is refused on create, update and open. An update that sends back `closesAt` without `closesOn` (a tab from before the day existed) keeps the stored closing time |
| `poll_options` | tenant, denied | 2 to 6 per poll (the service enforces the count): `label` (1 to 80), `position`, optional `style_id`. Cascades with the poll |
| `poll_votes` | tenant, denied | One per poll and client (`UNIQUE (tenant_id, poll_id, client_id)`) or per poll and handle (`voter_handle`, normalised); `CHECK` a client or a handle. A handle that matched a client carries both. `cast_via` is `link` (a live personal link: the voter is proven) or `handle` (typed, so anyone could have typed it); a handle vote never overwrites a link vote, a link vote replaces a handle one. Cascades with the client and the poll |

**Phase 2a:**

| Table | Scope | Notes |
|---|---|---|
| `media` | tenant, scoped (`created_by`, and to read, the images of a guest's own leads) | One uploaded image: `kind` `post`/`logo`/`cover`, or `reference`/`croqui` (a visitor's intake upload: no `created_by`, so a guest sees it only once it is in a lead that is theirs, an `intake_session_id` with no foreign key, and at most 10 MiB; all three by `CHECK`), `content_type`, `bytes` (1 B to 20 MiB), `state` `pending`/`processing`/`ready`/`failed` with `failure_reason`, the oriented `width`/`height`, `widths` (variant box labels) and `variant_format` `jpg`/`png`; `photo_style_id`, a post photo's one Tipo (a value of the photo group, which the service checks). Objects live at `t/{tenant}/m/{id}/…` in the blob store |
| `posts` | tenant, scoped (`artist_user_id`) | `title` (≤ 120), `caption` (≤ 2200), `credit` (≤ 80), `state` `draft`/`published`/`unpublished`, `published_at` set on the first publish and kept after. Indexed for the public gallery's keyset |
| `post_media` | tenant, scoped (through the post's artist; a guest's write must also link media the guest uploaded) | pk `(tenant_id, post_id, position)`, positions 0 to 19, `alt` (≤ 300); a media is in at most one post. Deleting a post removes these rows; a media in a post cannot be deleted |
| `post_styles` | tenant, scoped (through the post's artist) | pk `(tenant_id, post_id, style_id)`: a post's tags, post-group values only, at most 10 (the API's rule). A new tag must be an active value; one archived since the post got it is kept while it is sent back, and the public page hides it. Deleting a post removes these rows |
| `post_view_daily` | tenant, denied | Anonymous post views: one counter per post and day. Deleting a post removes them. A `post_view` beacon (published posts only) also counts a `style_view` for each active tag, as signals for a consenting client or on `style_view_daily` otherwise, and spends one of the caller's 120 signals a minute |
| `studio_visit_daily` | tenant, denied | How often the public pages were opened: one counter per page (`studio_page`, `intake_open`, `booking_open`) and day (migration 00024). A beacon moves it, from the footer's late part (`useCountVisit`), once per page in a browser session, which a mark in `sessionStorage` remembers; it spends one of the caller's 120 signals a minute. Nobody signed in to the console is counted, and a client's link changes nothing: no visitor is stored |
| `console_days` | tenant, denied | pk `(tenant_id, day, user_id)`: the days an owner, artist or assistant used the console, in the studio's calendar (migration 00024). `httpx`'s access guard notes it when it lets somebody through to an operation that is not open, which only the console sends, so a studio's public page opened by its owner is no use of the console. One write per person and day (`identity.Service.RecordConsoleDay` remembers the last); a failed one is logged and costs nobody their request. A guest's days are not written. Kept 180 days |
| `studio_profiles` | tenant, denied | pk `tenant_id`: `bio` (≤ 600), `links` (jsonb, at most 5), `logo_media_id`, `cover_media_id`. No row means the empty profile; the first save inserts it. The same save can rename the studio (`tenants.name`, 1 to 80 characters on one line), never its slug. Deleting the logo or cover media clears only that column |

A campaign's audience is VIP tiers plus, optionally, the clients with no tier. Segments
(by source, last visit and so on), which the spec names, are deferred past Phase 1.

**Phase 2b (migration 00020, intake):**

| Table | Scope | Notes |
|---|---|---|
| `intake_rules` | tenant, denied | pk `tenant_id`: `excluded_style_ids`, `excluded_zones`, `accepts_cover_ups`, `min_session_cents` (0 to 1000000), `reply_days` (1 to 30, nullable), `budget_options_cents` (empty, or 2 to 4 ascending amounts from the minimum to 10000000), `privacy_text` (1 to 5000 characters, nullable). No row means the column defaults. Never deleted |
| `intake_sessions` | tenant, denied | A visitor's draft: `token_hash` (unique per studio), `reference_uploads` and `croqui_uploads` (uploads started, at most 9 each and never given back; a lead takes at most 3 references and 1 croqui), `expires_at`. Deleted on submit and once expired |
| `intakes` | tenant, scoped (`artist_user_id`) | A submitted intake, which is the lead: `artist_user_id`, the guest artist the visitor asked for (`NULL` when they asked the studio, migration 00030), `status` `new`/`replied`/`booked`/`archived`, a `client_id` or else a name and a phone or Instagram handle (`CHECK`; contacts checked as on `clients`), the answers as typed columns and `croqui` (jsonb). `replied_at` is when the studio first answered, by a reply or by booking straight away; later moves leave it alone, and `NULL` is not answered, or answered before migration 00024 and moved on since. Staff may erase one that has no client, in any status (migration 00021); one with a client is only archived, and erasing the client removes it |
| `intake_assets` | tenant, scoped (through its lead; a guest adds none) | A lead's images: `kind` `reference`/`croqui`, `position` 0 to 2; a media is in at most one lead and cannot be deleted while in one. Written once (`app_runtime` has no `UPDATE` or `DELETE`); goes with its lead, by the foreign key's cascade |

**Phase 2c (migrations 00022, agenda, 00023, public booking, 00025, connected calendars, 00027, Instagram, 00028, reminders, and 00029, the form before a session):**

| Table | Scope | Notes |
|---|---|---|
| `services` | tenant, denied | What the studio sells: `name` (1 to 80 characters), `description` (≤ 500), `price_cents` (0 to 1000000), `price_from` (a starting price), `duration_minutes` (15 to 720, in steps of 15), `deposit_cents` (at most the price), `bookable_online`, `position`, `archived_at`. Archived, never deleted (`app_runtime` has no `DELETE`): sessions point at them |
| `agenda_artists` | tenant, denied | pk `(tenant_id, user_id)`: an artist's public `display_name` (1 to 60; `users` has only an email, which is never public) and `bookable_online`. An owner or artist with no row can still have sessions and time off |
| `availability_rules` | tenant, scoped (`artist_user_id`) | An artist's weekly hours: `weekday` 1 (Monday) to 7, `starts_min` and `ends_min` in minutes from local midnight (an end of 1440 is the end of the day). At most 4 ranges a weekday (the API's rule). Saved as a whole week; cascades with the `agenda_artists` row |
| `busy_blocks` | tenant, scoped (`artist_user_id`) | Time an artist is not free: `starts_at`, `ends_at`, `note` (≤ 500), `source` `manual`/`google`. A `connection_id` exactly when it is `google` (`CHECK`), and it goes with that connection, by the foreign key's cascade. `read_busy` writes those (Jobs) |
| `agenda_settings` | tenant, denied | pk `tenant_id`: `booking_enabled`, `min_notice_hours` (0 to 336), `horizon_days` (7 to 90), `health_form_enabled`, `health_retention_months` (1 to 120). No row means the column defaults. The owner saves the first three, which public booking follows, with `bookable_online`; nothing acts on the others until the health form exists |
| `appointments` | tenant, scoped (`artist_user_id`) | A session: `artist_user_id`, `client_id`, `service_id` with a copy of the service's name and price, `starts_at`, `ends_at`, `status`, `revision`, the `intake_id` it was booked from, the contact it was booked with (checked as on `intakes`), `ledger_event_ids`. No client: then a name and a phone, email or handle (`CHECK`). `requested_at`: when a visitor asked for it, `NULL` for what staff booked. `decline_message` (≤ 500): the studio's words to a client it turns down. `client_mail_revision`: the `revision` at the last mail queued for the client (Jobs, Appointment mail). `app_runtime` has `DELETE`, but the RESTRICTIVE policy `appointments_delete` leaves it to the `system` role, for the nightly purge below: from staff or a guest a `DELETE` finds no row |
| `studio_policies` | tenant, denied | pk `(tenant_id, version)`: `deposit`, `cancellation`, `pre_care` and `aftercare` (≤ 2000 each, empty says nothing), `min_age` (0 to 99, 0 says nothing), `created_by`. Every save is a new row and the highest version is in force, so that `appointment_forms` can name the text a client accepted. Append-only (`app_runtime` has no `UPDATE` or `DELETE`) |
| `appointment_links` | tenant, denied | pk `(tenant_id, token_hash)` (SHA-256), `appointment_id`. The private links to a session, several each. `app_runtime` may insert and delete, never update; they go with their session, by the foreign key's cascade |
| `appointment_reminders` | tenant, denied | A reminder of a session: `appointment_id`, `kind` `h48`/`h24`/`aftercare`, or `expired` for a request that ended unanswered and whose client has no email (`to_send`, `done` or `skipped` only), `starts_at` (the session's start it was made for), `state` `queued`/`sent`/`skipped`/`to_send`/`done`. `UNIQUE (tenant_id, appointment_id, kind, starts_at)` makes each go out once, and a session that moves gets new ones. `app_runtime` has no `DELETE`: a row is what says that the client was told, and it goes only with its session, by the foreign key's cascade |
| `appointment_forms` | tenant, scoped (the session's artist) | pk `(tenant_id, appointment_id)`: what the client last said before the session: `adult` (always true, `CHECK`: a "no" leaves no row), `policy_version` (the `studio_policies` they accepted, 0 when the studio had none to show), `idea` and `design_notes` (1 to 1000 each), `budget_cents` (0 to 10000000), `view`, `zone` and `side` (all three or none), `width_cm` (1 to 200), `submitted_at`. All but the first two and the last may be `NULL`: not said. No health information has a place in it. `app_runtime` has no `DELETE`: it goes only with its session, by the foreign key's cascade |
| `calendar_connections` | tenant, denied | One per artist and studio (`UNIQUE (tenant_id, user_id)`), their account at Google: `status` `pending`/`active`/`needs_reauth`, `state_hash` and `state_expires_at` of a sign-in under way, `token_sealed` (an active one has it, `CHECK`), the `scopes` granted, `account_label` (`NULL` while not known), `app_calendar_id`, `app_calendar_created_at` (when the app last made one in this account), `app_calendar_asked_at` (when it asked for one, while nobody knows whether it was made), `busy_calendar_ids`, `unreadable_calendar_ids`, `last_read_at` (Connected calendars, below) |
| `calendar_events` | tenant, denied | pk `(tenant_id, appointment_id, connection_id)`: which sessions are in which connection's calendar, with the `synced_revision` each was written at. 0 means that what is in the calendar is not known: a write or a deletion is under way, or has to be done again. Goes with its session and with its connection. Only `sync_calendar_event` and `calendar_catch_up` write it (Jobs) |
| `social_connections` | tenant, denied | One per studio and platform (`UNIQUE (tenant_id, platform)`, only `instagram` so far): `status` `pending`/`active`/`needs_reauth`/`disconnected`, `external_id` (the account) and `username`, `token_sealed` with `issued_at` and `expires_at` (an active one has them all, a disconnected one no token, `CHECK`), and the state of a sign-in under way: `state_hash`, `state_user_id`, `state_expires_at`. Disconnecting keeps the row |
| `crossposts` | tenant, denied | A post sent to an account, one row for each pair (`UNIQUE (tenant_id, post_id, external_id)`): the `caption` and `media_ids` as they were sent, `state` `queued`/`container`/`published`/`failed`, `container_id`, `publish_asked_at` (publishing was asked for, and nobody knows yet what came of it), `poll_count`, `ig_media_id`, `permalink`, `error_code`, `requested_at`. Goes with its post |

Migration 00027 also gives `media` its Instagram copy: `ig_width` and `ig_height` once it is made, or `ig_failure`.

The public operations run as `rls.System` for the studio the slug names. A guest artist's are below.

- **Statuses.** `requested` becomes `confirmed`, `declined`, `expired` or `cancelled`; `confirmed`
  becomes `completed`, `no_show` or `cancelled`; `completed` and `no_show` can be corrected into
  each other. Staff book straight to `confirmed`, which needs a client (`CHECK`); only a
  visitor's booking starts at `requested`. `revision` goes up in the same `UPDATE` as a
  change of status, time or artist: an answer, an expiry, a move, a cancellation, an outcome.
  Confirming a request sets its client in that `UPDATE` too. The note, the price and the
  deposit leave it alone, and so does a move to the time and artist the session already has. A
  query that comes to change the service name or the client must raise it too.
- **No double bookings.** `appointments_no_overlap` is an exclusion constraint on studio, artist and
  `tstzrange(starts_at, ends_at)`, over `requested` and `confirmed` rows. A range is open at its end,
  so sessions may touch. A refused write is 409 `slot_taken`. It needs `btree_gist`, for `=` on a
  uuid in a GiST index.
- **The lock before it.** Two writes at once under an exclusion constraint can deadlock instead of
  one failing. So every write `agenda.Service` makes to a session first takes `pg_advisory_xact_lock` on (studio, artist),
  before any row lock, and two artists in id order (`lockArtists`). `agenda.Service.change` does it
  even when no time changes, because Postgres may check the constraint again on any `UPDATE` of an
  open session. It learns the artist from an unlocked read, so when the session changed artist
  meanwhile it starts over. Booking from a lead locks the artist's agenda, then the lead; nothing
  that holds a lead waits for an agenda. The purge alone takes no agenda: a closed request holds no
  time. Erasing a lead keeps to that only because it refuses one with
  a client, and booking always gives the lead one: deleting a lead that a session points at would
  write that session without the lock.
- **Hours and time off advise.** Staff may book outside them. The answer then carries the warning
  `outside_hours` (only for an artist who has hours) or `over_busy`, and an open session over a busy
  block has `conflict` true wherever it is read.
- **Guest write guard.** A foreign key check does not go through RLS, so the policy alone would let a
  guest put any client id in their session. The trigger `appointments_guest_guard` (`SECURITY
  INVOKER`, as those of 00007) lets a guest set only a client they can see, and never another
  artist; anything else is SQLSTATE 42501. A client that does not change is not checked, so a guest
  can still move a session that staff matched with a client they do not see.
- **Guest artists** (Phase 2c, slice 4). The agenda's artists are the owners, the artists, and each guest
  with an invited or confirmed spot whose access has not closed. Staff set a guest's hours. A visitor can
  book a guest only on the days of a spot that is confirmed **and announced**, because the free times
  would otherwise publish a visit the owner chose not to announce. They are on offer once one of those days,
  with hours on it, is past the notice and within the horizon, and asked for a quote until then. When a visit
  is over or called off its sessions and requests stay, and staff move, reassign or cancel them. A guest reads their own sessions,
  forms and time off, moves, cancels, answers and closes their own sessions; booking, terms, messages,
  reminders, settings and calendars stay with staff.
  - *What the answers leave out.* Other artists' sessions are `occupied`: the artist's name and the
    hours, nothing of the client, and other artists' time off is not told at all. A guest's own
    session has no internal note, `intakeId` only when the lead is theirs, and, when the visitor typed
    a contact, that contact and never the client it matched, so a new client and a known one look the
    same. A client they do not see is a name alone. One thing still tells: a new client joins the guest's own
    client list and a matched one does not, so a guest who looks can work out that the studio knew that
    contact, though not who it is. Assigning every match would show them the whole record instead.
  - *Confirming and closing.* Matching a client and writing the ledger reach rows a guest may not see,
    so these two check that the session is the guest's in the guest's own scope, then run as `system`
    with the artist checked again under the row's lock, and read the answer back in the guest's scope.
  - *Whose client it becomes.* A new client, or one who came through their personal link, is assigned
    to the guest. One matched by a typed contact is not, nor one staff book in: an assignment
    opens the whole record for good, so staff give it by hand.
- **Time.** Weekly hours are wall-clock minutes in `tenants.time_zone`; sessions and time off are
  instants. `agenda.WallTime` turns the first into the second, and `toInstant` in
  `apps/web/src/lib/studioTime.ts` is its twin for what staff type: keep them in step. A time the
  clocks skip is the instant of the jump, and one that happens twice is the first (the guest
  window's midnight takes the later one, as Postgres does). The API sends instants and the zone's
  name, and the web formats in that zone. The zone cannot change while an open request or a confirmed
  session is not over (422 `time_zone_in_use`). Go (embedded in the server, `time/tzdata`), Postgres
  and the browser each carry their own zone data, so for a zone whose rules changed recently they can
  disagree until all are updated. The agenda's queries compare instants only; Postgres's copy
  decides the guest window.
- **The ledger.** Closing a session as `completed` records `booking_kept` and `session` (worth the
  amount paid, else the price, else 0) on the client's ledger, in the same transaction, and keeps
  their ids in `ledger_event_ids`. Correcting it to `no_show` voids them. `agenda` reaches the
  ledger through its `Ledger` port, which `vip.Service` implements, and the leads through `Leads`,
  which `intake.Service` implements.
- **A visitor's request** (`agenda.Service.RequestBooking`). With the artist's agenda locked, the
  server works out the free starts of that day again and takes only one of them; any other
  `startsAt` is `slot_taken`. A request holds its time until the earlier of 48 hours from now and 2
  hours before the start, and a move by staff works that out again. So a visitor books at least 3
  hours ahead, even when `min_notice_hours` is less: that leaves the artist an hour to answer. A filled
  honeypot field (`website`) gets the answer of a stored request, with a token that opens nothing.
- **Nothing tells a visitor who is a client.** What they typed is matched with a client only when
  staff confirm (`clients.MatchOrCreateIn`: email, phone, then handle). Before that `client_id` is set
  only for a live `tp_c` that asks as its client, and typed contacts are then ignored. The caps
  (API conventions, Booking limits) read requests alone, never `clients` or what staff booked.
- **Expiry.** A request past `expires_at` is over, whether or not its row says so yet: the reads show
  it `expired`, it takes no slot from a visitor, and it cannot be answered. But the exclusion
  constraint still sees a `requested` row. So `expireDue` marks a studio's old requests before every
  write that sets a slot or changes a session, and every 15 minutes, and queues each client's
  `expired` mail. It is a transaction of its own, committed before the write's begins: it takes the
  agendas of all the artists concerned, in id order, then the rows. Inside the write's transaction it
  deadlocked, with or without those agendas (`TestExpireRace`). A request that expires between the two
  still holds its time: a booking over it is `slot_taken`, once, and a change of that request starts
  over, once. The whole order is: `expireDue` and its commit, the artists' agendas, the session's row or the
  lead, and last the studio's request lock (`LockBookingRequests`), under which requests are counted
  and a confirmed one finds its client.
- **Private links.** `/{slug}/booking/{token}` shows a session, never whose it is, and cancels it before
  it starts. Reading is `GET` and writes nothing; only `POST …/cancel` cancels, so a mail scanner that
  opens links changes nothing. A session has several: one from the answer to the request, one for each
  try of a client's mail, and one each time staff open a message to send by hand, because only the
  hash is stored and no earlier link can be shown again. They all work until 30 days after the
  session's end. After that, and for an unknown token or another studio's, the answer is the same 404;
  the rows stay until their session goes. The request log redacts the token, and `webapp` sends the
  page with `Referrer-Policy: same-origin` and `X-Robots-Tag: noindex`.
- **The purge of old requests.** `purge_requests` deletes the requests with no client that were
  declined, expired or cancelled, 30 days after their session would have ended, when their links stop
  working, and the links with them. It is what the `DELETE` on `appointments` is for. One with a client
  is part of the client's record and stays.
- **The form before a session** (`agenda/form.go`). `GET` and `PUT /public/studios/{slug}/bookings/{token}/form`,
  through the session's private link. It is `open` while the session is `confirmed` and has not started,
  `submitted` once the client sent it, and until the start they can send it again, which replaces the row; else it
  is `closed` and shows no details. It starts with what the session's lead says, if it came from one. The client says that they are 18 (422
  `adult_required`, and nothing is stored) and accepts the policies in force (422 `policy_outdated` when the
  studio changed them meanwhile); the rest is theirs to leave out. Who has the link sees what was sent, as they
  see the session. Sending it is no change of the session: it raises no `revision`, mails nobody and is no job, but it
  goes through `agenda.Service.change`, because the row holds its session through the foreign key. Staff read it with `GET
  /agenda/appointments/{id}/form`, whatever became of the session, and it is in the client's export. The health questions
  of the spec are not built: they need a table of their own, sealed, with consent and audited reads, never columns here.
- **The GDPR export and erase** (`internal/features/privacy`, the owner alone). What is a person's:
  every row of their client, and the requests, leads and poll votes of no client that carry the same
  email, phone or Instagram handle, exactly. Both read that from the same two queries.
  `GET /clients/{id}/export` is a zip of `data.json` and the images of their leads, in the largest
  variant, never the original. It names no other client and nobody of the studio. A test compares the
  tables whose foreign keys lead to a client with the list it knows, so a new one cannot be forgotten.
- **The erase** (`DELETE /clients/{id}`) deletes past sessions and amounts too, so the studio's totals
  drop: the owner's decision of 2026-12-28. It is one transaction, as the system role (the only one that
  may delete a session), and takes the agendas of the sessions' artists, the sessions, the leads and
  then the client. Holding the client keeps out whatever would be stored as theirs, because its foreign
  key waits; what was stored just before shows in a second look, and the erase starts over. It also
  starts over when Postgres ends it as a deadlock: storing a reminder holds its session through the
  foreign key, and the tick takes no agenda. The clients they referred stay, referred by nobody. Files
  go in jobs, twice, as for a lead (`EraseMedia`). Every deletion counts its rows, because a policy
  that hides a row from a `DELETE` gives no error.
- **Their events in Google** outlive the rows that say where they are. So the erase queues one
  `remove_calendar_event` per event, with the ids it needs. A write that was on its way while the session was
  erased finds that out afterwards, and queues the same. Where the connection is broken or may not write, the
  event stays, and the answer says how many (`calendarEventsLeft`), so that the artist deletes them.
  If it breaks between the erase and the job, only the log says so (`calendar event left`).
- **What an erase does not reach:** the database's backups, until they expire. After a restore, erase again
  those erased since that backup: the log has their ids (`client erased`), never who they were.

**Connected calendars.** The owner and each artist connect their own Google account, one per studio
(`GET`, `PATCH` and `DELETE /agenda/calendar`, `POST /agenda/calendar/connect`,
`GET /agenda/calendar/calendars`). An assistant gets 404 `artist_not_found`, a guest 403.

- **Signing in.** `connect` answers Google's address with a random state, whose SHA-256 waits on the
  artist's own row for ten minutes. Google sends the browser back to
  `PUBLIC_BASE_URL/api/oauth/google/callback`, a plain Echo route as `/c/{token}` is, so the access
  guard does not run for it: the session cookie says who it is and in which studio, and the service
  checks the role. The state must be on that user's row in that studio. It is used up by the `UPDATE`
  that finds it, before Google is asked. The handler always answers 303 to
  `/app/agenda/settings?calendar=connected`, `denied` or `failed`, and no log has the code or the state.
  Until a sign-in succeeds, the connection that was there keeps working. Once Google has given a token,
  the rest does not hang on the request: the code works once, and the browser may have left.
- **What was granted.** A person can untick any permission, so `scopes` says what the app may do:
  `canWrite` and `canReadBusy` are separate. The account is known by its primary calendar's id, when the
  list may be read. Another account than before starts with its own primary as the only calendar whose
  busy times count, and with no calendar of the app's. `unreadable_calendar_ids` holds chosen calendars
  only, and it and `last_read_at` stay only when the account is known to be the same. So does
  `app_calendar_asked_at`, or a calendar being made for the first account could be stored for another. So do the busy
  blocks read before: otherwise they go in the sign-in's own transaction, and when no calendar is chosen
  any more, in that change's. No later reading might come to replace them.
- **What happens after** is work for jobs: writing the sessions, reading the busy times and the mail
  that asks to connect again (Jobs, Connected calendars).
- **Tokens.** They are sealed with `TOKEN_ENCRYPTION_KEY` (`secretbox`), bound to the studio and the
  row: copied to another row they do not open. One that does not open makes the connection
  `needs_reauth`, as access that Google ended does. `calendars.Service.withToken` is the only way to
  use a stored one, but for the revoke of a disconnect. No transaction is open while Google is asked,
  and a refreshed token is saved, or a connection given up, only while the token it came from is still
  the one stored. So two pods, a job beside a request, or an artist who connects again meanwhile
  cannot break a good connection.
- **Disconnecting** deletes the row, with its busy blocks and `calendar_events`, then revokes the
  access as well as it can within 5 s, in that order (decision 40). A pod that dies between the two
  leaves a grant at Google without a token here. Google ends the whole grant, so another studio where
  the same person connected the same account has to connect again. The app deletes neither the events
  nor its calendar, and the calendar's id goes with the row, so connecting again makes a new one and
  writes the coming sessions into it.

**The studio's Instagram.** The owner connects one account for the studio (`GET` and `DELETE
/studio/instagram`, `POST /studio/instagram/connect`) and sends published posts to it (`GET` and `POST
/posts/{postId}/instagram`). Everybody else gets 403 `owner_only`. It works as connected calendars do, but for this:

- **The way back** is `GET /oauth/instagram/callback`, a plain route, so the service checks the role itself.
  It ends at `/app/studio?instagram=connected`, `denied`, `permission` (publishing was left out) or `failed`.
- **The token** lasts 60 days and there is no other to renew it with. `refresh_social_token` renews one that
  is a week old; one that expired, was refused or does not open makes the connection `needs_reauth`.
- **Disconnecting** clears the token and nothing else. Meta documents no way to end the access from here, so
  the page says how to do it in Instagram. The row and the crossposts stay: the same account connected
  again gets no post twice (decision 43).
- **The photos** are fetched by Instagram from the public media route, as `ig.jpg`: a JPEG of our largest
  variant, cropped around its middle to between 4:5 and 1.91:1. A photo that would lose more than an
  eighth of a side is refused before anything is sent, and so is one that would in the shape of the first,
  which is how Instagram shows them all. So a post must be on the studio's page until it is published there.

**Planned, all tenant-scoped unless noted** (columns in the spec):

- Intake: `llm_usage`
- Shop: `designs`, `orders`, `licenses`, `download_grants`
- Global: `stripe_events`, `passkeys` (Phase 4)

Money is integer cents. Times are `timestamptz`. Ids are UUIDs.

## API conventions

- **OpenAPI first.** `tattoo-platform-api/api/openapi.yaml` is written by hand and is the
  contract. oapi-codegen generates the Echo v5 strict server into `internal/api/api.gen.go`;
  openapi-typescript generates `packages/api-client/src/schema.gen.ts`. Both are committed
  and CI fails on drift.
- **Errors** are always `{"code": "…", "message": "…"}` with a stable snake_case `code`
  (`studio_not_found`, `invalid_link`, `unauthenticated`, `no_active_studio`,
  `not_a_member`). Clients branch on `code`; `message` is for logs and developers.
- **Auth.** An opaque session token in the `tp_session` cookie (HttpOnly, SameSite=Lax,
  Secure unless `ENV=dev`), also accepted as `Authorization: Bearer` for future native
  clients. Only the SHA-256 hash is stored. Magic links are single use with a 15-minute
  TTL. `/auth/verify` sends nothing until the person presses "Entrar": mail scanners
  open links, and spending the token on page load would let them use it up. Passkeys
  are planned for Phase 4.
- **No enumeration.** `POST /auth/magic-link` returns 202 whether or not the email exists.
- **Sign-in limits.** Per account, in a rolling hour: 5 links per requester (an IPv4
  address or an IPv6 /64, stored as `magic_links.requested_from`) and 20 in all. Both
  are silent (still 202), and per requester so a stranger who knows an owner's address
  cannot lock the owner out. A requester whose link was used in the last year skips
  the cap of 20 (not its own 5), so a few addresses together cannot shut the owner out
  of a place they already sign in from; a new address stays capped. Per address,
  whatever the email, outside dev: a burst of 10 then one a minute, over which the
  answer is 429 `too_many_requests` with `Retry-After`; it is in memory, per pod.
- **Sign-in retention.** `purge_expired_auth`, daily at 04:00 UTC, deletes unused magic
  links a day after they expire, used ones after a year (the cap exemption above reads
  them), and expired sessions. `requested_from` is personal data and goes with its row. It
  also deletes `console_days` older than 180 days, studio by studio, each in its own
  scope.
- **Intake sessions.** A visitor's draft has a token of 32 random bytes. Only its SHA-256 is
  stored. It lives 7 days, travels in the `X-Tp-Intake` header, never in a URL, and ends with
  the submit. A missing, malformed, unknown, expired or foreign token all get the same 401
  `intake_session_invalid`.
- **Intake phones.** A number without a country code is one of the studio's country, which its
  time zone names (`contact.CountryIn`: Portugal and Spain); one of another shape, or a zone we
  have no country for, is `invalid_phone`. The form gets the rule in `phoneCountry`. The
  same holds for a number in a booking request, whose page reads the intake for it, and in a
  contact staff type for a new session.
- **What the form keeps in the browser.** The draft, contact details included, in
  `localStorage` for 7 days. Once sent: the draft's random name, so that no other tab sends it
  again, and in `sessionStorage` that it was sent and when the studio replies, nothing of what
  was in it.
- **Intake limits.** Per address (an IPv4 address or an IPv6 /64), in memory, per pod, in a
  fixed window of an hour: 10 sessions started (429 `too_many_sessions`), 5 leads stored and
  30 submits sent, refused ones included (429 `too_many_intakes` for both). A refused submit
  does not count against the 5: visitors on a phone share addresses. Callers whose address is
  unknown share one allowance. Per session: 9 uploads started of each kind, `reference` and
  `croqui` (429 `too_many_uploads`), each at most 10 MiB; a submit takes at most 3 references
  and 1 croqui, so the rest are swaps and retries. Per studio: the owners get no new-lead
  mail for a lead when the studio had 5 others in the last hour or 20 in the last 24 hours,
  because that mail shares one sending quota with sign-in links. The lead is always stored and
  in the inbox.
- **Booking limits.** Per address, in memory, per pod, as the intake's: 5 requests stored and 30 sent an
  hour, refused ones included (429 `too_many_bookings` for both); 60 reads of free times and 10
  cancellations by link and 10 forms a minute (429 `too_many_requests`). In the database: 2 open requests, and 4
  made in 24 hours whatever became of them, for one contact (any of the phone, the email and the
  handle) or one client of a personal link (409 `too_many_open_requests`), because each request mails
  an address that may be a stranger's; for the studio, 20 open, and 40 made in 24 hours whatever became
  of them, because those mails share one sending quota with sign-in links (409 `booking_paused` for
  both). All are counted under one lock per studio. While the studio takes bookings, `GET
  /agenda` tells staff which of the two it is in `bookingPauseReason`: `open_requests` ends when some
  are answered, `daily_requests` by itself, and it is the one given when both hold. So a flood can
  pause a studio's booking for up to a day. Someone with a personal link can hold 2 as the client and
  2 with typed contacts: counting them together would tell a visitor whose contact it is.
- **Private links are not kept.** The 201 that gives a booking's token and every answer of `GET
  /public/studios/{slug}/bookings/{token}` say `Cache-Control: no-store`, and so do those of its `/form` that show it.
- **Caller address.** With no `TRUSTED_PROXIES` (dev) it is the connection's, and
  X-Forwarded-For is ignored. Otherwise X-Forwarded-For is believed only when the
  connection comes from a trusted proxy, and the caller is its last entry outside
  `TRUSTED_PROXIES` (required outside dev). If that still leaves a trusted proxy's own
  address (no header, or only proxies in it), the caller is unknown: a warning is
  logged, the per-address limit does not apply, and unknown callers share one
  per-requester allowance per account.
- **Locale.** `i18n.Negotiate(explicit, userLocale, acceptLanguage, tenantDefault)` picks
  the first valid of those four, then `pt-PT`. Any `pt*` maps to `pt-PT`, any `es*` to `es`.
- **Stale tabs.** Every unsafe request (POST, PUT, PATCH, DELETE) to a studio-scoped
  operation carries `X-Tp-Tenant: <active tenant id>`. A mismatch is 409 `studio_changed`
  and writes nothing; a missing header is 400 `studio_header_required`. A read (GET) may
  leave the header out, but when it carries one that names another studio it is 409
  `studio_changed` too, so a stale tab never gets another studio's data under its own.
  `GET /me`, logout and `PUT /me/active-tenant` are never checked: they are how a stale
  tab finds its way back. The web client sends the id of the session it rendered on every
  request; on a 409 it rechecks `/me` and shows one notice.
- **Validation errors** name the field in the code, never only in the message:
  `invalid_name`, `invalid_email`, `invalid_phone`, `invalid_instagram`, `invalid_locale`,
  `invalid_source`, `invalid_referrer` for clients; `invalid_dates`, `invalid_email`,
  `invalid_guest_name` for invitations. Control characters are refused in names and
  dropped from search text, since Postgres refuses a NUL.
- **JSON** fields are camelCase. List responses are `{items, total}`.
- **Every request** gets an `X-Request-Id` and one structured log line.

Phase 0 endpoints: `GET /healthz`, `GET /public/studios/{slug}`, `POST /auth/magic-link`,
`POST /auth/magic-link/verify`, `POST /auth/logout`, `GET /me`, `PUT /me/active-tenant`,
`GET /clients`, and `GET /dev/outbox/latest` (registered only when `ENV=dev`). Phase 1a
adds `POST /clients`, `GET|PUT /clients/{clientId}`, `PUT|DELETE
/clients/{clientId}/artists/{userId}`, `GET|POST /guest-spots`, `POST
/guest-spots/{spotId}/accept`, `POST /guest-spots/{spotId}/cancel`, `GET /studio/members`
and `GET|PATCH /studio/settings`.

## Ports and adapters

Each integration is a port (a small interface owned by the code that uses it), a fake
and a real adapter. The demo studio and all tests run on fakes; real adapters are tested
against local stub servers, never real keys. Fake and real pass the same contract suite.

| Port | Fake | Real adapter | Phase |
|---|---|---|---|
| `Mailer` | In-memory outbox, readable at `/dev/outbox/latest` | Resend | 0 |
| `ChatModel` | Scripted dialogue | Anthropic Messages API, `claude-haiku-5-5` | 2 |
| `Calendar` (`calendars.Calendar`): confirmed sessions out, busy times in, both by jobs | In memory, the same three calendars for everyone | Google Calendar | 2 |
| `SocialPublisher` (`social.SocialPublisher`): a post to an account, by a job | In memory, one account for everyone unless told otherwise | Instagram, the API with Instagram login | 2 |
| `BlobStore` (`storage.Store`) | Local disk (`.blobs/`), dev-signed PUT at `/dev/blobs/*` | Cloudflare R2, presigned URLs | 2 |
| `Messenger` | Assisted `wa.me` links (this is the MVP behaviour) | WhatsApp Cloud API, after the MVP | 1 |
| `Payments` | Instant success | Stripe Connect Express | 3 |

Phase 1 has no `Messenger` interface yet: a WhatsApp send stores each message's `wa.me` link
(`contact.WhatsAppLink`) and the artist works the queue by hand, marking each card sent or
skipped. The port is drawn when the Cloud API adapter arrives, so there is no fake to keep in
step with nothing.

`mailer.New(settings, env)` returns the outbox when `env` is `dev`. Outside dev it
returns Resend, and an unconfigured mailer is a startup error, so production never
drops sign-in links into an in-memory outbox.

`storage.New(settings, env, publicBaseURL)` returns the disk store in `dev`, R2 when
`R2_ENDPOINT`, `R2_BUCKET`, `R2_ACCESS_KEY_ID` and `R2_SECRET_ACCESS_KEY` are all set, and the
disabled store (every method `ErrUnavailable`) when none are. Unlike the mailer, an
unconfigured store never stops the pod; only a half-set R2 configuration does. Presigned
uploads sign `Content-Type` and `Content-Length`, so a URL takes neither a bigger file nor
another type. The R2 adapter never creates the bucket or sets CORS: its token is object
read/write only. The disk store's upload URL is `{PUBLIC_BASE_URL}/api/dev/blobs/{key}?...`,
HMAC-signed with a key made at boot, served by `PUT /dev/blobs/*` when `ENV=dev`.

Which `Calendar` a studio gets is decided in one function, `calendars.Config.provider`: in `dev` the
fake, for every studio; elsewhere the fake for the slugs in `INTEGRATIONS_FAKE_SLUGS` (default `demo`)
and Google for the others when `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` are set. Without
`TOKEN_ENCRYPTION_KEY` there is none, the fake included, and the connection's status is `off`. One of
the two Google settings without the other, both without the key, or a malformed key stops the pod. `dev`
has a key of its own in the code, which is refused elsewhere. `social.Config.provider` decides the same way
for Instagram, with `INSTAGRAM_APP_ID` and `INSTAGRAM_APP_SECRET`.

The LLM adapter is named for the wire format, not the vendor, so changing
provider is configuration. It follows `platform/infra/docs/llm-haiku-trial.md`: no
`temperature`, `top_p`, `top_k` or assistant prefill.

## Jobs

River on the same Postgres, inside `cmd/server`, as `app_runtime` (Phase 1 ruling 1:
one deployment for the pilot). `RUN_JOBS` (default `true`) decides whether a process
works jobs; every process enqueues them. Moving the worker to its own deployment later
is configuration plus a `main`.

- **Migrations.** `db.Migrate` runs goose, then `rivermigrate`, both as `app_owner`. It
  grants nothing: `app_runtime` reaches River's tables through the default privileges of
  00001 (tables) and 00009 (sequences). A blanket grant after migrating would undo a
  later `REVOKE`, such as an append-only ledger's.
- **Enqueue in the write's transaction.** `rls.Runner.WithTenantJobs` and `GlobalJobs`
  hand `fn` an `Enqueuer` bound to the open transaction, so a job exists exactly when
  the write that caused it commits. The runner gets its insert-only client from
  `jobs.NewInserter` through `WithJobs`; without one, `Enqueue` returns `rls.ErrNoJobs`.
- **Tenancy.** River's tables are global, outside RLS. Every per-tenant job carries
  `tenant_id` in its arguments, and its worker opens
  `WithTenant(ctx, rls.System(args.TenantID), …)` itself. There is no middleware doing
  it: explicit over magic. Platform jobs that touch only global tables
  (`send_login_link`, `purge_expired_auth`) carry no tenant.
- **Queues.** `default` (10 at a time), `email` (1 at a time) for studio mail (campaigns,
  new leads, sessions, a calendar or an Instagram to connect again), `auth_email` (2) for sign-in links alone, so a campaign never holds
  a sign-in up, `media` (1) for image variants, so two large decodes never share the pod's
  memory, and `integrations` (1) for jobs that call a connected vendor, so two jobs of one process
  never refresh one token at once. Two pods still can, during a rollout, and so can a request that
  asks for the list of calendars (`listCalendars`, `updateCalendarConnection`); the way a refreshed
  token is saved copes with that (Connected calendars, above). The numbers are concurrency, not a
  rate. The rate is `CAMPAIGN_EMAIL_INTERVAL` (500 ms, two campaign emails a second), waited before
  each campaign email's first transaction, so a waiting job holds no connection; the dev outbox is not
  paced. Both mail queues share one Resend account, whose limit is 10 requests a second per team by
  default (checked 2026-12-13), whatever the API key, so the pace leaves the rest to sign-in links. It
  is kept per process: Resend's 429 stays the backstop. The adapter turns that into
  `mailer.RateLimited` carrying `Retry-After` (5 s when absent or unusable, at most a minute), and all
  six mail jobs (sign-in links, campaign mail, new-lead mail, appointment mail, the calendar's and
  Instagram's reconnect mails) snooze for it, which spends no attempt. A 429 for a spent daily or monthly quota is
  an ordinary failure instead.
- **No JIT.** `db.Open` turns Postgres's JIT off for every connection. Row-level security makes the
  planner expect long queries, and compiling one took 20 to 30 ms where running it took 6.
- **Connections.** Workers and HTTP requests share one pool of `DB_MAX_CONNS` (20). With
  every queue busy the workers hold 15, so 5 are left for requests; raise it with the
  queue sizes. River's listener takes one more, outside the pool. A rollout runs two pods
  for a moment, so Postgres `max_connections` must cover twice the pool, the listeners, the
  migration and the backup.
- **Retention.** River deletes completed jobs after 24 hours (its default) and, set in
  `jobs.Start`, discarded ones after 24 hours too (its default is a week), because job
  arguments hold email addresses.
- **No reindexer.** River's nightly reindexer is off (`ReindexerIndexNames` is an empty
  list in `jobs.Start`): it runs `REINDEX` on `river_job`'s indexes, which only their
  owner, `app_owner`, may do, so as `app_runtime` it would fail every night. Nothing
  else rebuilds them. Retention keeps the table small (finished jobs go after a day)
  and autovacuum reuses the freed space, but it does not compact the indexes. At pilot
  volume that bloat is negligible; if it ever matters, reindex as `app_owner`, for
  example from the migration job.
- **Schedules.** Periodic jobs are enqueued by the elected leader only.
  `jobs.DailyAt(hour, loc)` fires at an hour on a zone's wall clock, and `jobs.DailyAtTime`
  at an hour and minute. The agenda's tick and the reading of busy times are intervals instead, every
  15 minutes.
- **Failures are heard through the log** (`jobs/watch.go`). River logs a failed job at Info, so
  `jobs.Start` adds an error handler: `job gave up` at Error on the last try, `job failed` at Warn
  before it, with the kind and never the arguments. The Resend adapter logs `resend mail failed` at
  Error for every send that failed, with status 0 when nobody answered; a reminder that is refused
  ends well as a job, so its card and that line are the only signs. `check_queues`, every 5 minutes
  on `default`, logs `job queues checked` with how long the oldest job that is due has waited. As a
  job it proves that River is elected, on schedule, working and connected: when the line stops, that
  is an alert. The alerts are `tattoo-*` in the infra repo's `observability/alerts/platform_rules.py`
  and select on these messages and fields, so change both together.
- **Sign-in links** are a `send_login_link` job on `auth_email` (`identity/jobs.go`).
  Its arguments are the address, the locale inputs and the requester bucket; the job
  mints the token, so no raw token is stored. A failed or panicking send deletes the link
  it inserted before River retries (3 attempts in all), so a mail outage neither spends
  the hourly allowance nor leaves an unsent live token. A rate limit deletes the link too
  and snoozes; the next run mints a fresh one.
- **VIP scores** (`vip/jobs.go`, queue `default`). Recording or voiding an event enqueues
  `recompute_client_score` for the client, and for its referrer when the event is a
  session; replacing the tiers enqueues `recompute_tenant_scores`. Each recompute is a full
  read of the ledger under the client's advisory lock, written as `system`, so a guest who
  records a session never touches scores. The nightly `score_all_tenants` (03:00
  Europe/Lisbon, `jobs.DailyAt`) only fans out one `recompute_tenant_scores` per studio, so
  recency decays without new events. `(*vip.Service).RecomputeTenant` is the one code path,
  shared by that worker and the demo seed.
- **Engagement** (`insights/jobs.go`, queue `default`). Nightly only, there is no per-signal
  job: `engagement_all_tenants` (04:00 Europe/Lisbon, an hour after the VIP job) fans out one
  `recompute_tenant_engagement` per studio. It writes `client_engagement` for every client,
  never-active ones too, from `client_signals` and the non-voided `client_events` (read
  only), as `system`. Days are calendar dates in `tenants.time_zone`; `first_at` and
  `last_at` hold the start of that day in that zone. `insights.Engagement` is the pure
  score-and-status function; `(*insights.Service).RecomputeTenant` is the one code path.
- **Campaign emails** are a `send_campaign_email` job per message on `email`
  (`campaigns/jobs.go`), 5 attempts. The first transaction locks the message, skips it
  (`consent_withdrawn`) if email consent is no longer granted, and stores a fresh
  unsubscribe token before the send, so the link works on arrival; a failed send leaves
  that token row behind, held by no one (`app_runtime` cannot delete tokens). When the
  subject or body uses `{page}`, the same transaction also inserts a `client_links` row for
  the client and the email carries `PUBLIC_BASE_URL/c/<token>`; that row is kept after a
  failed send too, as a second kind of orphan, for the same reason. The stored message keeps
  `{page}`, so no raw token sits in `campaign_messages` or in the job's arguments. A
  WhatsApp message is not a job: `POST /campaigns/{id}/messages/{id}/open`
  (`openCampaignMessage`, staff) mints a fresh link on every call and returns the `wa.me`
  URL with it typed in, so every open leaves one `client_links` row. A second
  transaction marks the message `sent`; the final failed attempt marks it `failed`
  (`send_failed`). A rate limit snoozes the job and leaves the message `queued` (and
  another orphan token, and a link row if the text uses `{page}`). Delivery is at least once: the message stays `queued` until after the
  send, so two overlapping jobs for one message, or a crash between the send and the
  second transaction, can send it twice. The studio name reaches `From` and the subject
  with control characters turned into spaces.
- **Media** (`portfolio/jobs.go`). Completing an upload enqueues `make_media_variants` on
  `media`, in the transaction that moves the row from `pending` to `processing`, so two
  completes queue one job. The worker reads the row, then reads the original (at most
  `media.MaxBytes`), runs `imaging.MakeVariants` and stores the variants with no
  transaction open, then marks the media `ready`. A bad image fails the media for good
  (`too_large`, `unsupported`, or `upload_mismatch` when the decoded format is not the
  declared type) and the job succeeds; a storage error is returned, and River retries
  (3 attempts, 5 minutes each). A job that finds its media deleted removes the
  variants an earlier attempt may have stored. The daily `sweep_media_all_tenants` (03:00 UTC) fans out
  one `sweep_media` per studio. In one transaction it fails as `processing_failed` any
  media still `processing` an hour after its upload completed (its job ran out of
  attempts, or was killed), deletes abandoned media (`ListSweepableMedia`: pending over
  24 h, failed over 7 days, ready over 7 days and not the logo or cover; a visitor's
  `reference` or `croqui` instead goes 8 days after it was created, whatever its state,
  and never while it is in a lead) and enqueues
  `delete_media_objects` with their keys, so objects go only with their rows. Media in a
  post, a draft included, is never swept, whatever its state: it goes when its post is
  deleted, so an abandoned draft keeps its files. `delete_media_objects` and the sweeps
  run on `default`, not `media`: they decode nothing, so they never wait behind image
  work. A stuck media therefore shows `processing` until the next sweep, at most a day.
- **Intake sessions** (`intake/jobs.go`, queue `default`). The daily
  `sweep_intake_sessions_all_tenants` (03:30 UTC) fans out one `sweep_intake_sessions` per
  studio, which deletes its expired sessions. Their uploads are media, swept as above.
- **Erasing a lead** (`DELETE /intakes/{intakeId}`, `intake.Service.erase`; any staff
  member). For a visitor who asks to be forgotten, spam, or images nobody may keep. In one
  transaction that holds the lead it deletes the lead, the media its sender uploaded (the
  ones they swapped out too) and enqueues `delete_media_objects` twice, now and an hour
  later: a presigned upload URL works for 15 minutes and cannot be revoked, so the file
  could be sent again after the first. A lead with a client is
  refused (409 `intake_has_client`): it is part of the client's record. A lead sent without
  images does not know its session, so images uploaded and all removed before sending go
  with the 8-day sweep instead. What it does not reach: the owners' new-lead mail already
  sent (a first name, never contacts or the idea), the database backups until they expire, and an image that a staff
  browser cached (`private`, an hour at most). One rare file can stay in the store, with no
  row and no URL: the variant of an image under 400 px wide whose job was killed between
  storing it and marking the media ready, because its label is the image's own width.
- **New-lead mail** (`intake/jobs.go`, queue `email`, 5 attempts). Submitting an intake
  enqueues `notify_new_intake`, ids only, in the transaction that stores the lead and deletes
  the session, unless the studio is over its mail cap (Intake limits, above). It mails each
  owner of the studio, in `default_locale`, a first name, the style, zone, size and a link to `/app/intakes/{id}`, never contact details or the idea. The first
  name is the name's first word only when it looks like one (letters, apostrophes, hyphens),
  else "Someone" in the studio's language. A rate
  limit snoozes it; any other failure is retried; either mails again the owners already
  reached. A lead that is gone sends nothing. The queue runs one job at a time, so the mail
  waits behind a campaign that is being sent.
- **The agenda's tick and purge** (`agenda/jobs.go`, queue `default`). `agenda_tick_all`, every 15
  minutes, fans out one `agenda_tick` per studio, which runs `expireDue` (Data model, Phase 2c,
  Expiry), `queueExpiredCards` and then `queueReminders` (Reminders, below), each in a transaction of its own:
  one that fails does not stop the others. A studio has one tick waiting or running at a time, and one that fails is not retried:
  the next does its work. `purge_requests_all_tenants` (04:30 UTC) fans out one `purge_requests` per
  studio.
- **Appointment mail** is one kind of job, `send_appointment_email` on `email` (`agenda/jobs.go`,
  `mail.go`). All but the reminders (below) are queued by `tellIn` in the transaction of the change they
  tell, with ids, what the mail says and the session's `revision` as arguments; a decline message waits on the row, because anyone with
  the database can read arguments. The client's own note is in no mail and no WhatsApp text: it may be
  about their health.
  - *To whom.* `request_received`, `confirmed`, `declined`, `expired`, `moved` and `cancelled_by_studio` go
    to the email on the session, else its client's. `request_new` and `cancelled_by_client` go to the
    artist, or to every owner when the artist is a guest or has left. A client with no email gets no mail:
    the session says `contactByHand`, and `openAppointmentMessage` gives staff the text with a new link.
    There the phone, the name and the language on the session come before the client's stored ones.
  - *When it is queued.* A request, an answer, an expiry and a client's cancellation always queue theirs.
    What staff book, move or cancel queues one only while the session has not started, and not when
    they chose not to tell the client (`notifyClient: false`).
  - *When it is skipped.* For all but a reminder, the job reads the row again and writes the mail with what it says now. It sends
    nothing when the status no longer fits, or for `confirmed` and `moved` once the session has started.
    A client's mail must also be the last one queued: `client_mail_revision` is set when one is queued and
    must equal the job's `revision`. So a later mail replaces one that waits, and a change made without a
    mail stops nothing. The studio's two look at the status alone.
  - *The form.* `confirmed`, `h48` and `h24` ask for the form before the session, by the same link, while the client
    has not sent it when the mail is written. So do the messages staff send by hand of the same kinds.
  - *Attempts.* 8 for a reminder, then a card. 14 for any other of a client's, about 25 hours, so that a
    spent daily quota loses no confirmation; 5 for the studio's, about 6 minutes, because the console
    says the same.
  - *The link.* It is stored before the send, and deleted when the mail was certainly not sent
    (`mailer.Refused`: a rate limit, a 4xx other than 408, or a header we refuse ourselves). After a
    timeout, a 408 or a 5xx nobody knows, so it stays: the client may have it. The next try mints its own.
  - Delivery is at least once. A provider that takes every mail and never answers would send a client up
    to 14, and owners already reached are mailed again when a later owner's send fails. The queue is
    shared, so a confirmation can wait behind a large campaign.
- **Reminders** (`agenda/reminders.go`). A confirmed session has `h48`, made from 48 to 24 hours before
  its start, and `h24`, from 24 to 2 hours before; a confirmed or completed one has `aftercare`, from 24
  to 72 hours after its end, when the studio has an aftercare text. A session that was confirmed, or
  last given its time, less than 50 hours before the start gets no `h48`, less than 26 hours no `h24`, and
  one booked, or given a new time, length or artist, once it had started gets no aftercare. A quiet booking or move (`notifyClient: false`) counts
  like any other, and so does a change of length or artist alone, whether or not the client was told. So a
  session booked or moved quietly less than 26 hours before gets no mail before it (the aftercare still
  follows), and such a change between 26 and 24 hours before (50 and 48 for `h48`) drops that reminder.
  `notifyClient: false` stops no other reminder.
  - *Mail.* The kinds are `h48`, `h24` and `aftercare` of `send_appointment_email`. Their arguments are
    ids, the kind and `starts_at`, and no `revision`: they are about the session's time, not a change, so
    they go round `tellIn` and `client_mail_revision`, and a confirmation that waits is still sent. `h48`
    and `h24` share one text. The aftercare mail has a link to the session's page, which shows the text
    once the session is over, and not the text itself.
  - *The tick* stores the reminders that are due (`ON CONFLICT DO NOTHING`), `to_send` for a client with
    no email and `queued` for the others, and enqueues every `queued` row, not only the new ones. A pod
    on the previous image, during a rollout or after a rollback, takes a kind it does not know, sends
    nothing and succeeds; the next tick of a pod that knows the kind queues it again. The job is unique
    by its arguments while it is available, pending, scheduled, running or to be retried, so there is
    one at a time.
  - *Still worth sending.* One rule (`Kind.worthSending`) holds for the job and for staff, and longer
    than the window a reminder is made in: the session still starts at `starts_at`; `h48` until 24 hours
    before it and `h24` until the start, both while confirmed; `aftercare` until 72 hours after the end,
    while confirmed or completed and the studio has a text. `ListReminderQueue` has the same rule in SQL
    (`TestWorthSendingMatchesSQL`). The job stores one that is not as `skipped`.
  - *Quiet hours.* Outside 09:00 to 21:00, by the studio's clock, the tick makes nothing, and a mail's
    job snoozes until 09:00. Staff can send by hand at any hour.
  - *Cards.* `to_send` is what staff send by hand (`listReminderQueue`, at most 200 at a time): a client
    with no email, a mail that was certainly refused, or one that failed on the last of 8 tries. A rate
    limit snoozes and spends no try. `openReminder` writes the message with a new link and changes no
    state; `markReminder` stores `done` or `skipped`. A card leaves the list while it is not worth
    sending.
  - *A request that expired* and whose client has no email is a card too, kind `expired`, in the same table: no mail
    tells them, and no other list of the console has the request any more. It is no reminder (`Kind.reminds`): with
    an email the client gets the `expired` mail, as before. After `expireDue` the tick makes the cards from what is
    stored (`CreateExpiredCards`), at any hour, so a request that a write or a pod on the previous image marked gets
    one as well. It stays until 72 hours after the end of the time that was asked for, because a request can end two
    hours before that time, in the night.
  - Delivery is at least once. The state is stored after the send, in up to 3 tries; if none is stored,
    the row stays `queued` and the next tick mails it again.
- **Connected calendars** (`calendars/jobs.go`, queue `integrations`, but for the mail). No transaction is
  open while Google is asked. Busy times and the account's name are stored only if the connection still has
  the token they were asked with (`current`), and an event is noted only if the app's calendar is still the
  one it went to and the session is as it was sent; if not, the job runs again a second later.

  | Job | Queued by | Does |
  |---|---|---|
  | `sync_calendar_event` | A change of a session that was or is now confirmed, and a booking staff make, in its transaction; `calendar_catch_up` | Makes the event match the session as it is now |
  | `remove_calendar_event` | The erase of a client, in its transaction, once per event of theirs; a write to a calendar whose session was erased meanwhile | Deletes the event. It needs no session: the event's id comes from the session's, which is in its arguments |
  | `calendar_catch_up` | A sign-in that succeeded; a write that found the calendar gone; the 15-minute round, for a connection that may write, has no calendar and may get one | Makes the app's calendar if there is none, and queues a sync for every confirmed session that is not over and every session with a `calendar_events` row |
  | `read_busy_all`, `read_busy_studio` | Every 15 minutes, when there is a `TOKEN_ENCRYPTION_KEY` | Fan out one `read_busy` per active connection, and the catch-ups above. For a studio that has no calendar any more, empty what was read from Google instead |
  | `read_busy` | Those, a sign-in, a new choice of calendars, a catch-up that learns the account | Replaces the connection's `google` blocks |
  | `send_calendar_reconnect` (`email`) | The change from `active` to `needs_reauth`, in its transaction, so once per break | Mails the artist a link to `/app/agenda/settings` |

  - *Sessions out.* `agenda` queues through its port `CalendarSync`, in two places only:
    `agenda.Service.change` and `CreateAppointment`. A confirmed session is in its artist's calendar,
    and keeps its event when it is over; a request never is. A cancelled one is taken out, and so is
    one that is another artist's now. The event has the service, the client's first name and the time,
    nothing else, and its id is the session's. The order of the jobs does not matter, because each
    reads the session again.
  - *A write that is cut short.* The `calendar_events` row is there, at revision 0, before Google is asked,
    and gets the revision that was sent after the answer, only over that 0. So an event whose answer was
    lost is written again, or deleted when the session is cancelled, and when two pods wrote the same
    session at once it is written once more. An error that does not say whether the event was written puts
    the row back if another job deleted it meanwhile.
  - *Making the calendar.* Google has no way to ask twice for the same one, so `app_calendar_asked_at` is set
    before the call, and cleared only by the answer, by a clear refusal (`vendorapi.ErrRefused`, a 401) or by a
    sign-in whose account is not known to be the same. While it is set the app asks again after an hour at the
    soonest, so each lost answer can leave one spare empty calendar; so can such a sign-in while it is set, even
    if it was the same account after all. The id is stored in a transaction of its own, before the sessions are queued.
  - *A calendar the artist deleted* is made again with everything in it, at most once in 24 hours for each
    account (`app_calendar_created_at`). Until one of these waits is over a catch-up is cancelled with a
    warning; then the round queues another. `calendarReady` in the API says whether there is a calendar.
  - *Order.* The queue has one worker, so River's priority decides: a session just changed and what the artist
    does come before the round's `read_busy` and the syncs a catch-up queued.
  - *Busy times in.* From the start of today to the last day a visitor can book, in the studio's zone
    (`agenda.BookingDays`). The app's own calendar is never asked about. An error leaves the old blocks. A
    calendar that cannot be read is named in `unreadable_calendar_ids` while the others count, and its
    old busy times go, since a block does not say which calendar it came from; when none
    can be read the old blocks stay, and `last_read_at` with them. With no calendar chosen, or no permission,
    the blocks, `last_read_at` and `unreadable_calendar_ids` are emptied. So they are in the next round once the
    integration is switched off for a studio, without asking Google. A block over a confirmed session only sets its `conflict`.
  - *The account's name.* When the list of calendars failed at sign-in, `calendar_catch_up` asks again and
    then chooses the primary, apart from the sessions, so neither holds up the other.
  - *Failures.* A `RetryAfterError` snoozes the job, which spends no attempt. A `PermanentError` cancels it,
    with its code in the log; a sync cancelled so is queued again by the session's next change or a
    catch-up. A token refused right after it was renewed waits 15 minutes. A connection that
    is gone or `needs_reauth` leaves a job nothing to do, and Google is not asked. The quarter-hourly jobs
    are not retried, but for a catch-up, and one waits or runs at a time; what an artist does is never dropped for one of them.
- **Instagram** (`social/jobs.go`, queue `integrations`, but for the mail and the photos' copies). No
  transaction is open while Instagram is asked.

  | Job | Queued by | Does |
  |---|---|---|
  | `make_instagram_rendition` (`media`) | Sending a post, for each photo with no copy yet | Makes `ig.jpg` (`portfolio`) |
  | `publish_crosspost` | Sending a post, in its transaction | Waits for the copies, makes a container, waits until Instagram has fetched the photos, publishes, and asks for the address |
  | `refresh_social_all`, `refresh_social_token` | Daily at 04:15 UTC, when there is a `TOKEN_ENCRYPTION_KEY` | Fan out one per studio; renew a token that is a week old |
  | `send_social_reconnect` (`email`) | The change from `active` to `needs_reauth`, in its transaction | Mails the owners a link to `/app/studio` |

  - *Never twice.* The container's id is stored before it is used, and `publish_asked_at` before publishing is
    asked for, which only the job that set it may do. After an answer that got lost, the job asks how far the
    container is; it never makes another. A clear refusal takes `publish_asked_at` back, but only of the
    first request: a refusal of a later one may mean that the first did it.
  - *When nobody knows,* the cross-post ends as `check_instagram` and keeps its container. Sending it again then
    only asks about that one, whatever the post is like by now. After any other failure the way is free.
  - *Waiting* (for a copy, a container, the daily limit) snoozes and spends no attempt. Ten times in a row
    without progress ends it as `not_ready`. The address of a published post is a courtesy: without it the
    post is published all the same.
- **Not every mail is a job.** The guest invitation stays synchronous in Phase 1b:
  `guests.Service` sends it after the commit, in the request, and the answer's `emailSent`
  says whether it went.
- **The demo seed enqueues nothing.** Its runner, `rls.New(ownerPool)`, has no inserter, so
  it writes events, consents and the sent campaign through sqlc and calls
  `RecomputeTenant` inline.
- **Tests** work jobs inline with `jobstest.WorkAvailable(t, pool, workers)`, a real
  River client on the runtime pool. Handler tests sign in with `identitytest.SignIn`.
- Work that spans studios (nightly scoring, token refresh) is a periodic job that only
  fans out one job per tenant.
- Jobs are idempotent; webhooks dedupe through `stripe_events`.
- Image work (watermarks, variants) is pure Go. The cluster has no libvips or ffmpeg.

## Infra

Nothing deploys from this repo by itself. Manifests live in
`~/Work/production/platform/infra`, where ArgoCD auto-syncs `main`. Never add a local
`*-infra/` copy.

- Cluster `maat`, node `lumina-green`, namespace `horus`. The app runs on the
  `charts/norviq-app` chart; Postgres is a StatefulSet with a backup cronjob.
- The test address is `https://www.betastudio.facorreia.com`. Studios must not print it: the
  real domain is still to be chosen, and links to this one break when it comes.
- A beta studio can get an alias host (`ingress.isolatedHosts` in the infra values), such as
  `www.hugorochaart.facorreia.com` for `/hugorochabeta`. It is a second address for the whole app,
  not a host per studio: every studio's page answers on it, and links the app writes (sign-in,
  mail) still use `PUBLIC_BASE_URL`. Each one needs a DNS record before the ingress change, and its
  origin in the R2 bucket's CORS rule, or uploads from it fail.
- The root `Dockerfile` builds one image with `server`, `migrate`, `create-studio`, `add-member`,
  `pilot-report` and the web build. One pod serves everything, because the node has few pod slots.
  The seed is not in it.
- **Who can sign in to a studio** is decided by the platform team: `create-studio` makes the first
  owner, and `add-member` adds another owner, an artist or an assistant. It never changes a role that
  exists, and nothing removes a member yet. The console invites guests only.
- **`pilot-report`** prints, per studio and week, the days its people used the console, how often its
  public pages were opened, the posts, requests, sessions asked for online and sessions, and how it
  stands against the pilot goal (MVP.md, "Pilot numbers"). When each person was last seen signed in is
  for any page: `sessions.last_seen_at` does not tell the console from a public one. It reads each studio through `rls.System` and shows counts,
  dates and roles, never a name or a contact. It is a command and not a route: `/api/internal/metrics`
  answers to a secret that every app on the board shares.
- **Operator step after deploy (the styles release).** Migration 00015 adds the `styles` table
  empty, and only `create-studio` and the seed write the ten default styles. Run
  `task studio -- -slug <live slug> -name … -owner …` once, with the studio's own slug and
  owner, to give an existing studio its default styles. It changes nothing else about a
  studio that exists. Do it once, right after the promote PR that first carries 00015 (the
  merge of PR #8, a856e5c) is merged: until then the live studio's public style list is
  empty and every view signal is dropped as an unknown style.
- **Operator step after deploy (the gallery tags release).** Migration 00019 adds
  `style_groups` empty. Right after the promote PR that first carries 00019 is merged, run
  `task studio -- -slug <live slug> -name … -owner …` once per live studio. It creates Estilo,
  Assunto and Tipo, moves every ungrouped value into Estilo (Assunto for the Greek mythology and
  Roman defaults) and adds Animals and the four photo values, and it prints
  `skipped (name taken): …` for any default whose name the studio already uses. A studio whose
  owner made a group first gets only the photo group, Tipo, with its values; if the owner has a
  "Tipo" of their own it is called "Tipo da foto", and if that is taken too the command fails and
  names both. A studio that has its photo group is left alone, so a re-run changes nothing;
  values the old image writes after that stay ungrouped and the owner places them from "Sem grupo".
- Four database roles: `app_owner` migrates, `app_runtime` is the app, `app_backup` runs
  `pg_dump`, and nothing uses the superuser. The dump needs its own role with `BYPASSRLS`:
  as `app_owner` it fails on the first FORCE RLS table. The app's pod holds only
  `app_runtime`'s password; the migrate hook has a secret of its own.
- **Restoring a dump** needs the `btree_gist` extension (migration 00022): the dump creates it, before
  the tables. It is a trusted extension, so a role that may create objects in the database
  (`app_owner` when it owns it) needs no superuser, but the Postgres image must ship the contrib
  modules, as the official one does.
- `horus` is default-deny ingress: the app needs its own `allow-web-ingress-<app>` and
  `allow-<app>-postgres` entries in `cluster/network-policies/horus.yaml`.
- Migrations run as an ArgoCD PreSync step after a `pg_dump`, before new pods start, so
  every migration must be backward compatible with the running image.
- Object storage is a Cloudflare R2 bucket reached with `R2_*` settings from a sealed secret. The bucket and its CORS rule (PUT from the app's origin, header `Content-Type`) are set once by hand, not by the app.
- Secrets are sealed-secrets in `secrets/<app>/`, bound to namespace and secret name.
- The ingress sends every path of the host to the app. The API is under `/api/`, with its
  slash: `/api-tattoo` is the page of a studio. Traefik's access log is off on the route: it
  writes whole URLs, and sign-in and unsubscribe tokens are in them. A link opened over plain
  http would still be logged by the redirect to https, so links are https.
- TLS is Traefik with letsencrypt-prod over HTTP-01. No wildcard certificates, hence
  path routing.
- `GET /api/internal/metrics` answers `{"users": n}`, the number of accounts, to the board at
  `facorreia.com/apps`, which sends `METRICS_SECRET` as a bearer token (one value shared by every
  app on the board; `secrets/isis/README.md` in the infra repo). Without the secret the route does
  not exist. The board calls it over the public address, through Traefik, and not pod to pod like
  the other apps: this app believes `X-Forwarded-For` from any pod, so its network policy admits
  Traefik alone, and a second peer could choose the address the sign-in limits count.
- The Image workflow builds an image on every push to `main` and opens a promote PR that pins
  its SHA in the infra values files. Production runs whatever SHA is pinned there, so merging
  that PR is the deploy.
- To release a fix while `main` holds work that cannot go out yet, branch from the commit that is
  live, run the workflow by hand on that branch (`gh workflow run image.yml --ref <branch>`), and
  open the promote PR with its SHA by hand. The branch must add no migration, and must be merged
  into `main` too, or the next release drops the fix.

The full checklist is in the spec under "Phase 4 deploy checklist".

## Known issues

Accepted when they shipped, each with its trigger and its fix. The change that fixes one
removes its entry here and ticks its line under "Before the pilot" in MVP.md.

None open.

## Decision log

| # | Decision | Why | Rejected |
|---|---|---|---|
| 1 | Echo v5 with pgx and sqlc | Every sibling Go app uses it. RLS needs explicit control of transactions. | Goravel ("Laravel for Go"): its ORM hides transactions, and no sibling uses it. |
| 2 | React on Vite+ | Same layout as `shield-app-web`; React keeps React Native open for mobile. | SvelteKit: no path to React Native, and the owner asked for Vite+. |
| 3 | Shared Postgres with RLS | One database to migrate, back up and run on a single node. Isolation is enforced by Postgres and proven by a test suite. | Database per tenant: a migration, connection pool and backup per studio. |
| 4 | Assisted WhatsApp (`wa.me` links the artist taps) | Works on day one with the artist's own number. | WhatsApp Cloud API now: needs Meta business verification. It stays behind the `Messenger` port for later. |
| 5 | TanStack Router | Matches `shield-app-web`; typed, file-based routes and route-level code splitting for the bundle budget. | React Router, which the spec named. |
| 6 | Single origin, path routing | HTTP-01 cannot issue wildcard certificates. | Studio subdomains. |
| 7 | Magic link only in Phase 0 | Smallest auth that supports the demo. | Passkeys now; deferred to Phase 4. |
| 8 | OpenAPI-first with committed generated code | One contract for Go, TypeScript and future Swift or Kotlin clients; drift fails CI. | Code-first annotations. |
| 9 | Fakes for every integration | The demo runs offline and tests never touch a real key. | Sandboxes and recorded cassettes as the default. |
| 10 | Opaque session tokens, hashed at rest | Revocable, and a database leak exposes no usable token. | JWTs. |
| 11 | No `SECURITY DEFINER` functions (Phase 1a ruling 1) | A spike on Postgres 18 showed a definer owned by `app_owner` reads zero rows of a FORCE RLS table, and a `set_config(…, true)` inside one leaks into the caller's transaction. The window check is an ordinary query in the guest's own scope; pre-tenant lookups use a global id-only table. | The spec's `guest_access_active` and definer lookups. |
| 12 | Guest spots are calendar days plus a studio time zone (ruling 2) | Spots are announced as day ranges, and the window counts days. `starts_on`/`ends_on` are inclusive dates; `tenants.time_zone` says where a day starts. | The spec's `starts_at`/`ends_at` timestamps. A later migration can add times. |
| 13 | The access window lives in the database role (ruling 3) | An inactive guest runs as `guest_inactive`, which matches only their own `guest_spots`, so a missed check in Go still reads nothing. The Go check stays too. | A Go-only check. |
| 14 | `X-Tp-Tenant` on studio-scoped requests (ruling 7; reads from the final review, I1) | A tab still showing studio A must not write into studio B after a switch in another tab: 409 `studio_changed`, or 400 `studio_header_required`. A read that names another studio is 409 too; a read without the header is allowed. Bearer clients (future mobile) must send it on writes. | Trusting the session's active studio alone. |
| 15 | Guest write guards are `SECURITY INVOKER` triggers (`00007`) | RLS cannot tell a new client from an existing one, nor limit an UPDATE's columns. "Created in this transaction" is `clients.created_at = now()`, with only staff able to set `created_at`. | Comparing `xmin` with the current transaction id: a client inserted under a savepoint has the subtransaction's xid, and any UPDATE makes an old client's row version look new. Definer functions (decision 11). |
| 16 | `GuestSpotSummary.timeZone` in `/me` | The web formats `accessOpensAt` in the studio's zone, not the viewer's. Date-only `startsOn`/`endsOn` are formatted without a zone shift. | Formatting in the browser's zone. |
| 17 | Product input of 2026-12-12: ideas recorded, its stack not | Hard no's, croqui detail, studio profile and certificates are in the spec; the business model is recorded as a proposal. Its subdomains, JWT, Redis, chi, libvips and other-vendor LLMs conflict with decisions above; the spec's "Considered and declined" table gives each reason. | Re-architecting before the product is measured with real users. |
| 18 | The River worker runs inside `cmd/server`, switched by `RUN_JOBS` (Phase 1b ruling 1) | One deployment for the pilot; splitting later is configuration plus a `main`. | A `cmd/worker` deployment now. |
| 19 | Sign-in links are a River job that mints its own token (ruling 3) | A job survives a restart and retries, where the Phase 0 goroutine lost work at shutdown. The arguments hold the address and locale inputs, never a raw token, and completed jobs go after 24 h. | The goroutine and its semaphore. A token minted in the request and passed in the arguments. |
| 20 | Referrals are derived when a score is computed, never written as events (ruling 4) | Referrals converted are counted when the score is computed, so a guest's session never writes to another client's ledger. The ledger is append-only, corrected by `void` rows; score = `round(raw × recency)` over a rolling 24 months, recency from the latest counted activity. | Counters on `clients`; a referral event on the referrer's ledger. |
| 21 | Unsubscribe through a global id-only table (ruling 6) | The link is read before the studio is known; `unsubscribe_tokens` holds only the hash and ids, and only `POST` withdraws, so a mail scanner following the link changes nothing. | A `SECURITY DEFINER` lookup (decision 11). |
| 22 | One template per campaign, in the artist's language (ruling 7) | Defaults come from the studio's `default_locale`; the client's `locale` picks only the email chrome (footer, unsubscribe text). | A translated body per client locale. |
| 23 | `cmd/server` serves the web build too, from `WEB_DIR` | One pod instead of two on a node with 60 pod slots, nearly all taken; one release, so pages and API never differ in version. | A web server pod of its own, with the ingress splitting the paths. |
| 24 | Storage is a port with a disabled adapter (ruling 3) | Production has no R2 bucket yet, and the mailer's refuse-to-start check already caused a 503 loop on a first deploy. With none of the four `R2_*` settings set, the store is `disabled`: uploads answer 503 `uploads_unavailable`, public media answers 404, the rest of the product works, and boot logs `blob_store=disabled`. A half-set configuration is still a startup error. | Failing at startup like the mailer; an in-memory store in production. |
| 25 | Media is served from the same origin, through the API (ruling 4) | `/api/public/media/{slug}/{id}/{box}.{ext}` and `/api/media/{id}/{box}.{ext}`. R2 custom domains need the zone on Cloudflare and `facorreia.com` is on Namecheap; `r2.dev` URLs are rate-limited and not for production; presigned GETs expire and defeat caching. Same origin keeps the CSP unchanged and lets the server decide visibility on every request. The cost is that image bytes pass through the one API pod; a CDN can come later without changing URLs. | A public bucket on `r2.dev`; presigned GETs; a custom domain. |
| 26 | Phase 2 is split into 2a, 2b and 2c (ruling 1) | Storage, profile, portfolio and public gallery need no third-party review and everything later reuses the store (2a); intake, plain form first (2b); agenda, Google Calendar and Instagram cross-post, gated on Meta and Google review (2c). Insights and polls from the pilot feedback are 2d. | One Phase 2 plan; waiting for Meta and Google before shipping the portfolio. |
| 27 | A booking request is an appointment (Phase 2c ruling 1) | One row from the request to the outcome, with a `status`; a move changes the times on the same row. `revision` counts its changes, for the mails and the calendar sync to compare. | A table of requests beside the sessions. |
| 28 | Postgres stops double bookings (ruling 2) | An exclusion constraint per artist holds whatever the code does, and the per-artist advisory lock before it turns a possible deadlock into a clean `slot_taken`. | The constraint alone: two writes at once can deadlock. |
| 29 | Weekly hours are wall-clock minutes, and they advise (rulings 3, 4 and 6) | "10:00 on Mondays" stays 10:00 when the clocks change. Staff who book outside them get a warning, never a refusal. Time off is a manual busy block, and turnover is part of the service's duration. | A table of exceptions to the week; buffers between sessions. |
| 30 | Old requests expire in a transaction of their own, before the write's (rulings R26 and R35, against planning ruling 11) | Expiring them touches sessions of artists whose agenda the write does not hold. Tried inside the write's transaction, with and without those agendas, it deadlocked. The cost: a request that expires in the instant between the two answers `slot_taken` once. | One transaction for both. |
| 31 | A client's mail is compared with the last mail queued for them, not with the session's newest revision (ruling R39, against planning ruling 12) | Staff who correct an hour without telling the client would otherwise silently drop the confirmation that still waits. The mail goes out with the row's current details. | Skipping any mail whose `revision` is not the row's. |
| 32 | The link of an appointment mail is deleted only when the mail was certainly refused (ruling R42) | After a timeout the mail may be in the inbox, and its link must work. The cost is a link row that nobody holds. | Deleting it after any failure, as `send_login_link` does. |
| 33 | A request is matched with a client only when staff confirm it, and the caps count requests alone (ruling 9) | A visitor could otherwise learn, from an answer or a refusal, that a contact is a client's. | Matching on arrival; one cap over a client's link and typed contacts. |
| 34 | `app_runtime` may delete `appointments`, but only as `system`, by a RESTRICTIVE policy (ruling R31) | A stranger's contact must not stay for ever, and staff cancel a session, they do not delete it. | Keeping old requests; `DELETE` for staff. |
| 35 | Private links are a tenant table (ruling 8) | The slug in the address names the studio before the token is looked up, as for `intake_sessions`. | A global id table, as for `unsubscribe_tokens` and `client_links`, whose addresses name no studio. |
| 36 | The state of a sign-in at Google is on the connection's own row (ruling 18) | It must match the signed-in user in their studio, so no lookup before the studio is known is needed. The cost: someone who switches studio before coming back connects again. | The spec's global `oauth_states` table. |
| 37 | The app writes only to a calendar of its own in the artist's account | It asks for less (`calendar.app.created`, not the events of every calendar), and our own sessions never come back as busy times, because that calendar is never asked about. | Writing into the artist's primary calendar. |
| 38 | A finished session keeps its event; only one that is cancelled, or no longer that artist's, loses it | The artist's calendar is also their record of past work. | Removing events once the session is over. |
| 39 | A 403 from Google with no reason is retried, and is no proof that the calendar is gone; nor is one about the grant or our project (`insufficientPermissions`, `accessNotConfigured`) | Making a new calendar for a wrong setting would leave spare ones and report deletes that never happened. The cost: a sync that is late. | Reading every 403 as "calendar gone". |
| 40 | Disconnecting deletes the connection, then revokes the access (Data model, Connected calendars) | The other way round, a job could find the access over and mail an artist who is leaving. Revoking ends the grant for every studio where that account is connected, which is accepted. | Revoking first; not revoking. |
| 41 | Switching to another Google account, or disconnecting in the middle of a sign-in, drops the token without revoking it | Accepted: the grant stays listed in that person's Google account, with no token here, until they remove it. | Revoking the token that is dropped. |
| 42 | A post goes to Instagram at most once, and an outcome nobody knows is shown as such (Jobs, Instagram) | Instagram has no key to ask twice for the same post. A second one on a studio's profile is worse than asking the owner to look. | Trying again after a timeout. |
| 43 | Disconnecting Instagram keeps the row and the crossposts, unlike a calendar's | Connecting the same account again must not offer its posts a second time. | Deleting the connection. |
| 44 | A reminder is a row, and its mail is queued from the rows that still wait | The uniqueness of the row makes each go out once. Queueing only what was just inserted would lose a reminder whose job ended with nothing sent, as one worked by the previous image does. What a mail cannot do becomes a card for staff. | A flag on the session; enqueueing only on insert; `tellIn`, which would make a reminder the session's last mail. |
| 45 | Alerts read the log; there is no `/metrics` for Prometheus yet, which the spec asks for | The log already reaches Loki, and Traefik already counts requests and server errors. A scrape would need a second peer in the app's network policy or a port of its own, and a counter that starts at its first failure shows no increase, which at pilot volume is every failure. Revisit for the cost of the LLM, or when somebody needs a graph. | `client_golang` on a second port; OTLP to Alloy. |
| 46 | A client's Google events are deleted by jobs after the erase commits, not before the sessions go | Asking Google inside the transaction would hold the agendas and the client while a vendor answers, and doing it before would delete events of an erase that then fails. The event's id comes from the session's, so the job needs no row |
| 47 | The form before a session is a part of the private link's page, not a page of its own (Phase 2c, slice 5) | A route puts its stub and its preloads in the entry of every public page, and `/{slug}` has 0.2 KiB left of its budget. The form is a chunk that loads after how the session stands is on the screen. The cost: it has no address, so the mails link to the session. | `/{slug}/booking/{token}/form`. |
| 48 | A guest's confirmation and outcome run as `system` after a check in the guest's scope (Phase 2c, slice 4) | They match a client by contact and write the ledger, rows a guest must not see. The check runs twice, the second time under the row's lock. | Policies that show a guest the client and the ledger for the length of one write; leaving both to staff. |
| 49 | A visitor can book a guest only during an announced spot (Phase 2c, slice 4) | Free times are public, so they would announce a visit the owner has not. The cost: to open booking, the owner must announce. | Every confirmed spot. |
