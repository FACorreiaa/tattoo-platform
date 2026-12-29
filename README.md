# Tattoo Platform

> "Tattoo Platform" is a working name. The product name and domain are not decided;
> `tattoo-platform` stays the codename in paths, the Go module and infra.

One place for a tattoo artist to run their studio. Today the work is split across
Instagram (portfolio, DMs), WhatsApp (messages), Google Calendar (appointments) and
nothing at all for client loyalty. This is a multi-tenant SaaS: one codebase, each
studio an isolated space, synced outward where the APIs allow. First market is
Portugal, so the default locale is pt-PT, with English and Spanish from day one.

**Start here:** [AGENTS.md](AGENTS.md) (hard rules) · [ARCHITECTURE.md](ARCHITECTURE.md) ·
[DESIGN.md](DESIGN.md) · [spec](docs/superpowers/specs/2026-12-09-tattoo-platform-design.md) ·
[Phase 0 plan](docs/superpowers/plans/2026-12-09-phase-0-foundation.md)

## What it does

| Feature | One line | Phase |
|---|---|---|
| Studio spaces | Each studio is a tenant with its own public page at `/{slug}` and a console at `/app` | 0 |
| Sign-in | Email magic link, in pt-PT, English or Spanish | 0 |
| VIP ranking and tiers | Scores clients from first-party data; Bronze, Silver, Gold and Black tiers with discounts | 1 |
| Campaigns | One personalised message per client by email, or a WhatsApp send queue of prefilled `wa.me` links | 1 |
| AI intake | A public chat collects the idea, size, placement and references while the artist is away; falls back to a plain form | 2 |
| Croqui | The client places their art on a body outline to show where it goes | 2 |
| Agenda | Availability, appointments, optional deposit, Google Calendar sync, reminders | 2 |
| Portfolio | Posts with media, public gallery, Instagram cross-post | 2 |
| Design shop | Sells watermarked designs, with an exclusivity price that retires the design once sold and a certificate of authenticity | 3 |
| Studio profile | Logo, cover, bio and links on the studio page; set up by the team in the pilot | 2 |

Phase 0 (this branch) builds the foundation only: docs, API and web skeletons, tenancy
with Postgres Row-Level Security, magic-link auth, i18n, design tokens, CI and a seeded
demo studio.

## Quickstart

Needs Go 1.27.5, Docker, [Task](https://taskfile.dev) and the Vite+ CLI (`vp`). `task gen` also
needs [sqlc](https://sqlc.dev) v1.31.1, and `task lint` needs golangci-lint v2.15.0, built from source
under Go 1.27 (`go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0`).

```bash
cp tattoo-platform-api/.env.example tattoo-platform-api/.env   # the Taskfile reads it
(cd tattoo-platform-web && vp install)
task db:up && task migrate && task seed && task dev
```

- `db:up` starts Postgres 18 on port 5432 and creates the two database roles.
- `migrate` applies the migrations as `app_owner`.
- `seed` creates the demo studio. It is safe to run again.
- `dev` runs the API on `http://localhost:8080` and the web app on `http://localhost:5173`.
  The web dev server proxies `/api` to the API.

The connection strings for local development are in `tattoo-platform-api/.env.example`
and listed under [Environment](#environment).

### Demo login

1. Open `http://localhost:5173/login` and enter `demo@estudio.test`.
2. No email is sent in development. The message lands in an in-memory outbox; read it at
   `http://localhost:8080/dev/outbox/latest?email=demo@estudio.test`.
3. Open the link from that message. It works once and expires after 15 minutes.

You land in the console of "Estúdio Tinta Demo" (slug `demo`) with 25 clients. A second
studio, `outro`, is seeded with one client that the demo owner must never see.

The demo studio also opens on a VIP and campaign picture, dated from the day you seed, so
it never decays:

- the default tiers (Bronze 50, Silver 150 at 5%, Gold 350 at 10%, Black 700 at 15%);
- an activity ledger that ranks Marta Costa Black, Inês Rodrigues and João Pereira Gold,
  Diogo Martins, Miguel Sousa and Sofia Almeida Silver, four clients Bronze, and leaves 15
  untiered (Tiago Carvalho among them, with no activity);
- email consent for every client but Sofia Almeida and Vasco Antunes, who has no email and
  whose reminder for tomorrow waits to be sent by hand, and WhatsApp consent for Marta, Inês,
  Diogo and Rita Gomes;
- one sent email campaign ("Oferta Gold e Black") and one guest-spot draft for the guest's
  current spot.

`task seed` puts that back on every run: it deletes activity and campaigns it did not
write, grants again a seeded consent withdrawn since, and rescores the studio. It never
deletes clients. Campaign emails land in the same outbox, under each client's address;
their unsubscribe link opens `/u/<token>`.

Two logins are seeded, both signed in the same way:

| Login | Role |
|---|---|
| `demo@estudio.test` | Owner of the demo studio |
| `guest@estudio.test` | Guest artist at the demo studio (confirmed spot from 3 days ago to 4 days ahead, so access is open; a second invited spot 40 days ahead; 3 assigned clients) and owner of their own studio, "Estúdio Convidado" (slug `guest-studio`), with 2 clients. Signing in opens one of the two, and the studio menu switches between them |

Every seeded phone is in the UK drama range `+447700900000-999` and every Instagram
handle starts with `tp.demo.`, so no demo contact can reach a real person.

## Environment

Read by `tattoo-platform-api/internal/config`.

| Variable | Default | Meaning |
|---|---|---|
| `ENV` | required | One of `dev`, `staging`, `prod`; anything else stops the server. `dev` registers `/dev/outbox/latest` and uses the in-memory mailer. Every other value sets the `Secure` cookie flag and needs the Resend settings. |
| `HTTP_ADDR` | `:8080` | API listen address |
| `DATABASE_URL` | required | Connection as `app_runtime`, the role the API runs as. Dev: `postgres://app_runtime:app_runtime@localhost:5432/tattoo?sslmode=disable` |
| `MIGRATE_DATABASE_URL` | none | Connection as `app_owner`, used by `task migrate` and `task seed` only. Dev: `postgres://app_owner:app_owner@localhost:5432/tattoo?sslmode=disable` |
| `PUBLIC_BASE_URL` | `http://localhost:5173` | Origin used to build links in emails |
| `RUN_JOBS` | `true` | Whether this process works River jobs (sign-in links, campaign emails, score recomputes, the nightly scoring). Every process enqueues them; the worker runs inside `cmd/server` |
| `TRUSTED_PROXIES` | none | CIDRs whose `X-Forwarded-For` is believed (the ingress; on the cluster `10.42.0.0/16`). Required outside `dev` |
| `WEB_DIR` | none | The built web app. Set, the server also serves the pages and takes the API under `/api/`; the image sets it. Empty, it serves the API alone |
| `DB_MAX_CONNS` | `20` | Size of the pool that requests and job workers share; it replaces any `pool_max_conns` in `DATABASE_URL`. Keep it well above 13, the connections the workers can hold. Postgres must allow twice this and a few more |
| `CAMPAIGN_EMAIL_INTERVAL` | `500ms` | Least time between two campaign emails, `0` to `10s`. Not applied in `dev` |
| `RESEND_API_KEY` | none | Ignored in `dev`. Required otherwise: the server will not start without it |
| `MAIL_FROM` | none | Sender address. Ignored in `dev`, required otherwise |
| `MAIL_FROM_NAME` | `Tattoo Platform` | Sender display name |
| `R2_ENDPOINT` | none | Cloudflare R2 host, `<account>.r2.cloudflarestorage.com`, no scheme. Ignored in `dev` (files go to `BLOB_DIR`). With none of the four `R2_*` settings set, uploads are disabled and the server still starts; with only some, it stops |
| `R2_BUCKET` | none | Bucket name |
| `R2_ACCESS_KEY_ID` | none | Object read/write token |
| `R2_SECRET_ACCESS_KEY` | none | Its secret |
| `BLOB_DIR` | `.blobs` | Where the `dev` disk store keeps files (gitignored). Ignored outside `dev` |
| `GOOGLE_CLIENT_ID` | none | The app's OAuth client at Google, for artists who connect their calendar; its redirect address is `PUBLIC_BASE_URL` + `/api/oauth/google/callback`. Goes with the secret and the key: with neither id nor secret Google is off, with only some the server stops. Not used in `dev` (the fake) |
| `GOOGLE_CLIENT_SECRET` | none | Its secret |
| `INSTAGRAM_APP_ID` | none | The Instagram app (in the Meta app, "API setup with Instagram login"; not the Meta app's own id), for studios that publish to their Instagram; its redirect address is `PUBLIC_BASE_URL` + `/api/oauth/instagram/callback`. Goes with the secret and the key, as Google's do. Not used in `dev` (the fake) |
| `INSTAGRAM_APP_SECRET` | none | Its secret |
| `TOKEN_ENCRYPTION_KEY` | none; a fixed development key in `dev` | 32 bytes in base64 (`openssl rand -base64 32`): encrypts the tokens of connected accounts. With another key every artist and studio has to connect again, and putting the old one back does not undo it |
| `INTEGRATIONS_FAKE_SLUGS` | `demo` | Studios, by slug and separated by commas, that get the fake of every integration outside `dev` too, when there is a `TOKEN_ENCRYPTION_KEY`. Empty means `demo` too; to have none, set it to a single comma (`,`) |
| `TEST_DATABASE_URL` | none | Superuser connection for tests. Dev: `postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable`. Unset skips database tests, except in CI where it fails them. |

The dev values (with `ENV=dev`) are in `tattoo-platform-api/.env.example`. The local
database is `tattoo`, and the role passwords equal the role names.

Google Calendar, once artists have connected theirs:

- **Switching it off.** Remove `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` and keep
  `TOKEN_ENCRYPTION_KEY` for one round, which comes 15 minutes after the server starts. That round removes
  the busy times read from Google. If the key goes too, they keep closing hours in public booking.
- **After it was off or misconfigured,** each artist connects again. Sessions that changed
  meanwhile are not repaired by themselves. Where the card still says that Google is connected, they
  disconnect first; the app then makes a second calendar in Google, and the old one can be deleted there.
- **Another `TOKEN_ENCRYPTION_KEY`** makes every artist connect again, with an email each. There is no way
  back: the old key does not repair the connections.
- **`INTEGRATIONS_FAKE_SLUGS`.** Before a studio goes into the list or out of it, its artists disconnect
  their calendars.

Instagram, once studios have connected theirs:

- **It fetches the photos** from `PUBLIC_BASE_URL`, so that address must be public.
- **Until Meta has reviewed the app,** only accounts with a role on it can connect: add the studio's
  account as an Instagram tester, and have the owner accept it in Instagram's settings.
- **"Check Instagram"** on a post means that nobody knows whether it was published. Sending it again only
  asks Instagram what became of it, and never makes a second post.
- **Another `TOKEN_ENCRYPTION_KEY`** makes every studio connect again, with an email to its owners. What was
  published stays known.

## Commands

From the repo root:

| Command | Does |
|---|---|
| `task db:up` | Start Postgres 18 and run `tattoo-platform-api/db/bootstrap/roles.sql` |
| `task migrate` | Apply goose migrations as `app_owner` |
| `task seed` | Create or refresh the demo studio |
| `task studio -- -slug casa-negra -name "Casa Negra" -owner owner@example.com` | Create a real studio with its owner and the default VIP tiers and styles (`-locale`, `-time-zone` optional). Check the address first: whoever reads that mailbox owns the studio, and the command cannot change the owner. It sends no email, so tell the owner to ask for a sign-in link. Running it again with the same slug and owner is safe, and it is how a studio that is already live gets default tiers or styles added by a later release (after the styles release, run it once per live studio) |
| `task member -- -slug casa-negra -email artist@example.com -role artist` | Give someone else a sign-in at a studio: `owner` (a studio can have several), `artist` or `assistant`. Guests are invited in the console instead. Check the address first: whoever reads that mailbox sees the studio's clients. It sends no email, and never changes the role somebody already has |
| `task pilot -- -weeks 8 -except-studio demo -except-user me@example.com` | How much each studio uses the platform: posts, requests and sessions per week, and when its people were last seen signed in, on any page. Counts only, no names. The exceptions leave out the platform team's own studio and accounts |
| `task gen` | Regenerate sqlc code, the Go server from OpenAPI, and the TypeScript API client |
| `task dev` | Run API and web together |
| `task dev:api` | Run the API only |
| `task dev:web` | Run the web app only |
| `task test` | API tests with the race detector, including the tenant isolation suite |
| `task load` | The API under a minute of load, on a database of its own with three large studios (5000 clients, 100 000 things they did). Fails when a request fails, when 95% of any kind of read take over 150 ms, or of any write over 300 ms. Needs `k6`, and `TEST_DATABASE_URL` on this machine: it refuses any other. A busy machine gives wrong times |
| `task lint` | golangci-lint (with the `pgxpool` depguard rule) and gofumpt for the API; oxlint, oxfmt and the i18n key check for the web |

In `tattoo-platform-web/`, use the Vite+ CLI and never the package manager directly
(see `tattoo-platform-web/AGENTS.md`):

| Command | Does |
|---|---|
| `vp install` | Install dependencies |
| `vp check` | Format, lint and type checks |
| `vp test` | Unit tests |
| `vp run web#dev` | Web dev server only |
| `vp run web#e2e` | Playwright end-to-end tests at a phone viewport. Needs a migrated database, `task` on `PATH` (it reseeds) and Chromium (`vp exec playwright install chromium` in `apps/web`); starts the API and web servers unless they are running |
| `vp run web#speed` | How soon the largest thing on each public page shows, on a phone with 4G: over 2 seconds fails. Needs `vp run web#build` first, and what `web#e2e` needs |
| `vp run ready` | i18n key check, format, lint, type checks, tests, build and the bundle budget in one go |
| `vp run check:bundle` | First-load JS per route after a build; fails if `/$slug` is over 102 KiB, `/u/$token` over 130 KiB or `/app` over 200 KiB gzipped |

CI runs on pull requests and pushes to `main`: `ci-api.yml` (generated-code drift, tests with
`-race` against Postgres 18 and 19 (19 may fail), build, lint) and `ci-web.yml` (lint, types, unit tests, i18n keys,
API-client drift, build with the route tree and bundle budget, e2e on a freshly seeded database).
`load.yml` runs the load and page-speed tests, when their own files change or by hand.

## Repo layout

```
tattoo-platform/
  README.md  ARCHITECTURE.md  AGENTS.md  CLAUDE.md  DESIGN.md
  Taskfile.yml  docker-compose.yml
  .github/workflows/         ci-api.yml, ci-web.yml
  docs/superpowers/          spec and phase plans
  docs/manual-tests.md       what to try by hand in the live app
  tattoo-platform-api/       Go module tt-platform-api
    api/openapi.yaml         the API contract; server and client are generated from it
    cmd/server, cmd/migrate, cmd/seed, cmd/create-studio, cmd/add-member, cmd/pilot-report
    db/bootstrap, db/migrations, db/queries
    internal/features/       tenancy, identity, clients, guests, vip, consent, campaigns
    internal/platform/       db, rls, testdb, i18n, mailer, httpx, jobs (River), token, ...
    internal/rlstest/        tenant isolation suite
  tattoo-platform-web/       Vite+ monorepo
    apps/web/                React console and public pages
    packages/api-client/     generated from the OpenAPI contract
    packages/ui-tokens/      theme contract (base.css) and themes from DESIGN.md
    tools/                   check-i18n.ts, check-bundle.ts
```

Deploy manifests are not in this repo. They live in `platform/infra`
(see [ARCHITECTURE.md](ARCHITECTURE.md#infra)).
