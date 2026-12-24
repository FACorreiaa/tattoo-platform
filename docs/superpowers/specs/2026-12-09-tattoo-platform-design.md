# Tattoo studio platform — MVP plan

## Context

Tattoo artists run their business across Instagram (portfolio, DMs), WhatsApp (messages), Google Calendar (appointments) and nothing at all for client loyalty. Goal: one platform, same codebase, each studio an isolated space, synced outward where APIs allow. A pilot artist (pt-PT) asked for: VIP client ranking + YouTube-members-style tiers with discounts and individual promo/invite messages; a shop that sells watermarked designs with an exclusivity price; an AI intake assistant for when they are away (referral, source, art, size, body placement) with a "croqui" so the client can show placement.

Proposed positioning (2026-12-12, not decided): "Shopify for tattoo artists". Each studio gets one branded place, its link in the Instagram bio, that replaces the DMs, the WhatsApp back-and-forth and the manual flash sales. Generic booking tools (Calendly, Fresha) cover the calendar only. What they lack, and the pilot artist asked for, is the product: **VIP loyalty**, a **protected design shop**, and **24/7 AI intake with a croqui**. The 2026-12-12 input adds that the shop could sell to people abroad who love the art but cannot travel to be tattooed (open question 12).

Scope warning (owner's rule): branding, certificates and anything sold beyond the studio's own clients are supply-side scope. While the count of strangers using the product is 0, they wait behind what gets the first artists and clients onto it.

MVP serves **both** a sales demo and a real pilot with one or more artists → demo-grade polish on production-grade foundations. UI/UX is the selling point; clean code and performance are non-negotiable.

`apps/tattoo-platform/` is empty, not a git repo. Architecture pass done by a Fable 5.2 Plan agent, merged here.

## Decisions (made by user)

- MVP features: VIP CRM + campaigns, AI intake + croqui, design shop, agenda (Google Calendar sync) + portfolio (Instagram cross-post).
- Tenancy: shared Postgres + Row-Level Security.
- i18n day one: **pt-PT (default), EN, ES**.
- Messages: platform-sent **email** + **assisted WhatsApp** (prefilled `wa.me` links, artist taps send per client). WhatsApp Cloud API adapter later, after Meta business verification.
- Payments: **Stripe Connect** (cards, MB WAY, Multibanco), test mode for demo, live for pilot.
- Web first, Go API.
- Guest artists (2026-12-09): guests come and go; the same guest returns for several spots. **The studio keeps everything** that comes in during a spot (clients, leads, bookings; studio stays GDPR controller); the guest loses access when the spot ends. **While visiting, a guest sees only their own work**: their own bookings, leads and clients, plus the studio agenda; never the studio's client list, VIP ranking, campaigns or shop revenue.

## Business model and go-to-market (proposed 2026-12-12, not decided)

The platform earns where it brings money in (shop sales, kept VIP bookings), not only where it saves time, so subscription and transaction fees can be combined. Candidate numbers, for the user to decide (open question 2):

| Stream | Candidate | Notes |
|---|---|---|
| Studio subscription | €29–€79 / month | Tiers by active clients, AI intake volume and, later, custom domain. Needs platform billing, a non-goal for the MVP. |
| Shop commission | 10–15 % of each design sold | Stripe Connect `application_fee_amount`, already in the shop design. With destination charges the platform pays Stripe's fees and carries disputes (open question 13). |
| Deposit fee | 2–3 %, optional | Same mechanism. At 2–3 % it barely covers Stripe's own fee, and at 0 % in the pilot each charge costs the platform. |
| Concierge setup | €150–€300 one-off | The platform team sets up the studio profile and the first shop catalogue until the self-serve backoffice exists. |

**Founding artists (proposal).** 3–5: the pilot artist plus 2–4 peers, offered free setup and 6 months free in exchange for weekly feedback and the studio page as their primary Instagram bio link. Success measure: artists who use it every week as their bio link, and clients who complete an intake from it. During the pilot every fee is 0 %.

**Pilot goal and order (owner decision, 2026-12-24).** The pilot works when both artists (`loulopesbeta`, `hugorochabeta`) keep the link in their bio, use the app every week for 4 weeks, and each gets at least 2 real requests a week. Until then the AI chat, the croqui and the design shop wait, although the phases below list them earlier; what the artists ask for decides which comes first. In the agenda, Google Calendar comes right after public booking. The numbers that show it are in MVP.md, "Pilot numbers".

**Link-in-bio first.** Most clients arrive from Instagram on a phone, so `/{slug}` and everything under it (intake, croqui, shop, booking) is mobile-first. Each is a lazy route; only the first load of `/{slug}` is gated, at 100 KiB (Cross-cutting), and it already measures 99.3, so nothing new may land in it.

## Stack (my picks — correct me)

| Layer | Pick | Why |
|---|---|---|
| API | Go, **Echo v5**, pgx/v5 + sqlc, goose, caarlos0/env, oapi-codegen strict server, **River** jobs | Every sibling app uses it (aaru, lumina, north, norviq, shield-app). RLS needs explicit tx control → pgx. "Laravel-Go"/Goravel rejected: ORM hides transactions, no sibling uses it, magic fights clean code. |
| Web | **React 19 on Vite+** monorepo, TanStack Query, React Router, Tailwind v4, openapi-typescript + openapi-fetch | Copies `shield-app/shield-app-web` layout; you named Vite+; React keeps React Native open. |
| UI | React Aria Components (new dep), Paraglide JS i18n (used in LuminaVaultWebApp) | Accessible primitives; typed, tree-shaken messages. |
| Email | Resend (port `norviq/.../internal/platform/mailer`) | Existing pattern. |
| Storage | Cloudflare R2 presigned (port `postitheka/internal/media/store.go`) | Instagram fetches media by URL; private bucket for shop originals. |
| LLM | Anthropic Messages API, `claude-haiku-5-5` per `platform/infra/docs/llm-haiku-trial.md` | Platform rule. No temperature/top_p/top_k/prefill. Adapter named for wire format, not vendor. |
| Mobile | **Deferred.** Lean native Swift first for artist app (Apple-heavy users), Kotlin later | OpenAPI contract + bearer-capable sessions keep Swift/Kotlin or RN open. Client-facing pages are mobile-first web (clients arrive from Instagram bio links). |

## Repo layout

```
tattoo-platform/
  README.md ARCHITECTURE.md AGENTS.md CLAUDE.md(→AGENTS.md) DESIGN.md
  docs/superpowers/specs/2026-12-09-tattoo-platform-design.md   # this plan, committed
  api/
    api/openapi.yaml
    cmd/{server,worker,seed}/          # Phase 1b: no cmd/worker; the River worker runs in-process in cmd/server (RUN_JOBS)
    db/{migrations,queries}/
    internal/features/{identity,tenancy,clients,vip,campaigns,intake,agenda,portfolio,shop,billing}/
    internal/platform/{db,rls,jobs,mailer,storage,llm,imaging,i18n,httpx,ratelimit,metrics}/
    internal/adapters/{resend,messagesapi,gcal,instagram,stripe,r2,fake}/
  web/
    apps/web/src/{routes/(studio),routes/(public),features,ui,i18n}
    packages/{api-client,ui-tokens}
```
Layering template: `norviq/norviq-backend-v2` (`features/` + `platform/`). Deploy manifests live in `platform/infra`, never in this repo.

## Tenancy + RLS (built from scratch — no sibling has RLS)

- Tenant = studio. `memberships(user_id, tenant_id, role: owner|artist|assistant|guest)`. A user can belong to several studios (a guest usually also owns their own studio on the platform). Clients belong to one tenant; same person at two studios = two unrelated rows. No client-to-client contact anywhere.
- Roles: `app_owner` (migrations, owns tables), `app_runtime` (non-superuser, no BYPASSRLS, owns nothing).
- Every tenant table: `tenant_id uuid not null`, `ENABLE` + `FORCE ROW LEVEL SECURITY`, policy `tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid` → unset fails closed (zero rows).
- `rls.WithTenant(ctx, pool, tenantID, fn func(q *sqlc.Queries) error)`: opens tx, `set_config('app.tenant_id', $1, true)` (transaction-local — pool reuses connections), runs fn. Feature code never touches the pool; lint forbids it outside `platform/db`.
- Composite FKs `(tenant_id, id)`; tenant-scoped uniqueness.
- **Within-tenant scoping for guests (Phase 1).** `WithTenant` grows to take the principal and also sets `app.user_id` and `app.role` with `set_config(…, true)`; jobs run as role `system`. Each tenant table gets a `RESTRICTIVE` policy declaring its guest stance: *scoped* (guest sees rows assigned to them: `artist_user_id = app.user_id`, or for clients a row in `client_artists`) or *denied* (VIP scores, campaigns, shop orders, billing). The policy admits `app.role` in `owner|artist|assistant|system`, admits `guest` only through the scope predicate, and an unset role matches nothing → fails closed like the tenant policy. Meta-test: every tenant table declares a guest stance; no silent default.
- River: tables outside RLS; job args carry `tenant_id`; worker middleware wraps `Work` in `WithTenant`. Cross-tenant periodic work (nightly scoring) fans out one job per tenant. *(Phase 1b: the River worker runs in-process in `cmd/server`, switched by `RUN_JOBS`, not in a separate `cmd/worker`; and there is no middleware: each per-tenant worker opens `WithTenant(rls.System(args.TenantID))` itself, explicit over magic.)*
- Pre-tenant lookups (slug → tenant, Stripe webhook by connected account, OAuth callbacks, unsubscribe tokens) via narrow `SECURITY DEFINER` functions returning only `tenant_id`. *(Changed in Phase 1a: no `SECURITY DEFINER` functions. A definer owned by `app_owner` reads zero rows under FORCE RLS, and a `set_config` inside one leaks into the caller's transaction. These lookups go through a global table holding only ids, then `WithTenant`.)* Global tables: `users`, `tenants`, `memberships`, `oauth_states`, `stripe_events`. *(As built through Phase 1b: `users`, `tenants`, `memberships`, `magic_links`, `sessions`, `unsubscribe_tokens` and River's `river_*` tables; `oauth_states` and `stripe_events` come with their phases.)*
- Routing: cert-manager HTTP-01 can't issue wildcards → single origin. Public `/{slug}`, `/{slug}/intake|shop|book|p/{post}`; console `/app/...`. Reserved-slug list.
- **Isolation suite** (CI, as `app_runtime`): two tenants, every table — A reads 0 rows of B; unset setting → 0 rows; cross-tenant write fails. Meta-test fails if any table with `tenant_id` lacks FORCE RLS + policy.

## Data model (core)

- Identity: `users, passkeys, magic_links, sessions, tenants(slug, locale, stripe_account_id), memberships`
- Guests: `guest_spots(user_id, starts_on, ends_on, status: invited|confirmed|cancelled, announce)` *(Phase 1a: inclusive calendar dates, not `starts_at/ends_at` timestamps; days count in the studio's `tenants.time_zone`)* (tenant table, history of every visit); `client_artists(client_id, user_id)` links a client to the artists who work with them; work rows (`appointments`, `intakes`, `posts`) carry `artist_user_id`.
- CRM: `clients(name, email, phone_e164, instagram_handle, locale, source, referred_by_client_id)`, `client_events(kind, value_cents, occurred_at)` append-only ledger, `consents(channel, status, proof, wording_version, at)`
- VIP: `vip_tiers(name, min_score, badge, discount_pct, perks)`, `client_scores(score, tier_id, components jsonb)` *(Phase 1b: no `badge` column. A tier has a `rank`, 1 to 4, and its colour is the rank's token, Bronze to Black, in DESIGN.md.)*
- Campaigns: `campaigns(kind, channel, audience, template)`, `campaign_messages(client_id, channel, status, wa_link, sent_at)`
- Intake: `intakes(status, structured jsonb, transcript, client_id)`, `intake_assets(kind, placement jsonb)`, `llm_usage(tokens, cost_micros)`, `intake_rules(styles_offered, excluded_styles, excluded_placements, min_session_cents)` per studio
- Studio profile: `studio_profiles(logo_key, cover_key, bio, links)`
- Agenda: `availability_rules, appointments(starts_at, ends_at, status, deposit_cents, gcal_event_id), calendar_connections, busy_blocks`
- Portfolio: `posts, media, social_connections, crossposts(status, ig_media_id)`
- Shop: `designs(price_cents, exclusive_price_cents, state, original_key, preview_key), orders(kind, state, stripe_pi, expires_at), licenses(type, terms_version, certificate_id, certificate_sha256), download_grants`

## Ports and adapters

Each integration = port in its feature package + **fake** (demo tenant, tests) + real adapter:
`Mailer` (in-memory outbox w/ console viewer | Resend) · `ChatModel` (scripted dialogue | Messages API) · `Calendar` (static busy | Google) · `SocialPublisher` (mark published | Instagram, ported from `postitheka/internal/publisher/instagram`) · `Payments` (instant success | Stripe Connect) · `BlobStore` (local disk | R2) · `Messenger` (assisted wa.me now | WhatsApp Cloud API later).

## Features

**VIP + campaigns** (artist's top ask)
- Score from first-party data only (Instagram doesn't expose who liked a post), rolling 24 months:
  `(40·sessions + 1·spend_per_€10 + 10·bookings_kept + 15·shop_purchases + 25·referrals_converted + 2·replies) × recency` (1.0 <90d, 0.75 <180d, 0.5 <365d, 0.3 beyond). Components stored → console shows *why* a client ranks.
- Default tiers (editable): Bronze 50 / Silver 150 (5%) / Gold 350 (10%, priority booking) / Black 700 (15%, first refusal on exclusives). Badges everywhere the client appears; discount auto-applies at checkout/deposit.
- Ranking view: top-20 leaderboard, toggle "most active" / "already tattooed", tier distribution chart.
- Campaign: audience by tier/segment *(Phase 1: tiers plus, optionally, the clients with no tier; segments are deferred)* + template (promo, promo reminder, "new post — like & share"; later: priority slots for VIPs and a discount code per campaign, not in Phase 1), one personalised message per client ("Como cliente Gold VIP…"). Email via River job; WhatsApp "send queue" screen, one card per client, tap → prefilled wa.me, mark sent, next.
- Consent per channel with proof; no consent → excluded from audience. Email carries List-Unsubscribe + tokenised link. *(Phase 1b: the token's hash resolves through `unsubscribe_tokens`, a global table of ids only, before the studio is known; opening the link only reads, the page's button or the one-click `POST` withdraws.)* GDPR: studio = controller, platform = processor; export + erase per client ship in MVP.

**AI intake + croqui**
- Public `/{slug}/intake` chat, AI disclosure upfront. Tools: `submit_intake` (referral, source, idea, size cm, placement, references, budget range, availability), `request_croqui`. Studio locale + FAQ in system prompt. No health questions. *(2026-12-17: still true for the intake and anything the LLM sees; health questions move to the pre-appointment form, see "Pilot feedback", ruling 8.)*
- *(2026-12-17)* Before the idea step, the client picks a style from the studio's catalogue and sees the studio's posts in that style, then confirms "this is what I want" (or picks another). A visitor who arrives through a personal link is a known client and is prefilled. See "Pilot feedback".
- Flow in four steps (2026-12-12): (1) idea and triage in the chat; (2) croqui placement; (3) size and budget: the croqui's estimate in cm, checked against the studio's minimum session price; (4) contact details (name, WhatsApp or Instagram, preferred days) and submit. The client sees a summary before sending.
- Hybrid chat. Short questions with quick-reply chips (source: Instagram, referral, walk-in…, the values of `clients.source`), because typing everything is slow on a phone. Extra fields: style, cover-up yes/no, first tattoo or returning client (a flag, not a source), budget acknowledged.
- **Hard no's.** Each studio lists styles and placements it does not do (cover-ups, fingers…) and its minimum session price. They go into the system prompt, and the server also checks the submitted fields. A request for something on the list gets a polite decline before the client invests any time; no lead is created and the conversation is not kept (its `llm_usage` row is).
- References: up to 3 images (JPEG, PNG or WebP, 10 MB each), uploaded straight to R2 through presigned PUTs, so the API never carries the bytes. The URL is issued per intake session, rate limited, short-lived and signed with the declared `Content-Length` and type, so it cannot take a bigger file; uploads never attached to a submitted intake are swept by a periodic job. The bucket's CORS allows the app origin, so the croqui canvas can export a composite that contains them.
- The draft is kept on the device (`localStorage`, per studio) so an accidental reload keeps the progress: answers and upload keys only, never image data, and it expires after 7 days. It is deleted on submit.
- Croqui: client-side canvas over a front, back, left or right SVG body outline (gender-neutral line art, shipped in the bundle), with zoom presets for detail zones (arm/forearm, leg/calf, torso/ribs, hands/neck). The artwork is the client's upload or a design picked from the studio's shop. Move, scale and rotate by pointer and pinch; opacity slider and `multiply` blending so a white sketch background disappears; flip; reset.
- Size estimate: each zone has a calibrated cm-per-unit ratio (a forearm is about 26 cm), so the croqui shows a live `~14 × 6 cm`. It is labelled an estimate; the artist quotes.
- It saves a composite PNG and `{view, zone, artwork, x, y, scale, rotation, opacity, flipped, width_cm, height_cm}`, with x and y normalised to 0–1 so it renders the same on any screen. AI-generated mockups = later.
- Canvas library: chosen in the Phase 2 plan by bundle weight. `react-konva` is the candidate, but with `konva` and React's reconciler it is roughly 90–100 KiB gz on its own; a hand-written canvas is the fallback. Either way the croqui loads as its own chunk when the step opens, with its own budget set in that plan, and never counts against the first load of `/{slug}`.
- Picking a shop design as the artwork arrives with the shop (Phase 3); before that the artwork is an upload.
- Lead card for the artist: croqui snapshot beside the references; zone, size and style; client name, source and first tattoo or returning; one tap opens a prefilled `wa.me` quote in the studio's language ("Olá Mariana! Vi o teu pedido e o croqui para o antebraço (~14 cm)…"). A client who left only an Instagram handle gets the same text to copy into a DM.
- Cut from v1: 3D body models (slow and fiddly on phones); background removal on uploads (`multiply` covers white backgrounds, and libraries like `rembg` need Python or a GPU); booking from the intake (the artist confirms by WhatsApp first, because session lengths vary).
- Cost/abuse (unauth endpoint, shared $20 cap): per-IP + per-session rate limit, 12-turn cap, low output cap, per-tenant + global daily budget from `llm_usage`. Budget hit or API error → same screen becomes plain form with same fields + croqui. Demo tenant always uses fake.
- Artist inbox: leads new → replied (quoted) → booked → archived; declined requests never become leads. One action converts lead → client + draft appointment.

**Agenda**
- Availability rules, appointments, optional Stripe deposit; public booking request confirmed by artist.
- Google: push events to chosen calendar (store event id); periodic River job reads free/busy into `busy_blocks`. Each side owns its own truth — no merge logic.
- Reminders 48h/24h: email + assisted-WhatsApp card.
- *(2026-12-17)* Pre-appointment form: once an appointment is confirmed, the client fills in details, budget, placement, the final design and health questions, and acknowledges the studio's pre-care and aftercare text, so the session day is only tattooing. See "Pilot feedback", ruling 8.

**Portfolio**
- Posts with 1–20 media; direct-to-R2 presigned PUT; River job makes variants.
- Instagram cross-post via ported publisher (Business/Creator accounts; pilot artists get a role on the Meta app → no App Review needed for pilot; 60-day token refreshed by periodic job). Public gallery at `/{slug}`.

**Design shop**
- Stripe Connect Express, destination charges + platform fee.
- Watermark: River job, pure Go (`image/draw`, `x/image`) — no libvips/ffmpeg in cluster. Tiled diagonal mark + studio handle on downscaled preview; input megapixel cap. Originals in private bucket only. Accept JPEG/PNG/WebP (iOS converts HEIC on selection).
- Exclusivity: `UPDATE designs SET state='reserved' WHERE id=$1 AND state='available'` — row count picks winner. Order holds reservation with `expires_at`; sweeper releases expired. Exclusive = cards + MB WAY only by default (Multibanco settles in days).
- Fulfil only on webhook (dedupe via `stripe_events`): `sold`, retire from catalogue, license row (terms version), download grant → 5-min presigned URL. Non-exclusive = personal-use license, stays listed.
- Because the design is reserved before payment, two buyers never both pay for one exclusive, so no refund flow is needed.
- Certificate of authenticity and exclusive licence (2026-12-12), for exclusive buyouts. An exclusive licence is not a transfer of copyright, so it is not called ownership (open question 10). A PDF names the design, the buyer, the date and the licence terms version; it carries a random certificate id, and the license row stores the id and the PDF's SHA-256. A public page `/{slug}/certificate/{id}` shows the design, the date and whether it is valid, never the buyer, so an erase request leaves nothing public. Phase 3.
- Protection is deterrence, not DRM: a browser cannot stop screenshots. Previews are downscaled and watermarked on the server, originals sit in a private bucket and leave only through short-lived URLs after payment. Invisible buyer marks embedded in the file come later, if piracy shows up.

**Studio profile** (2026-12-12; concierge in the pilot, self-serve later)
- Per studio: logo, cover image, bio and social links, on top of the one shared theme of DESIGN.md. A per-studio accent colour is **not** adopted: DESIGN.md has one theme and forbids a second accent, and an accent is four tokens plus a fixed `on-accent`, so one brand colour cannot be checked by a single contrast test (open question 14; the owner keeps design verdicts).
- Delivered with the public studio data the page already loads, not a separate call.
- Pilot: the platform team configures it (concierge setup). Later: a backoffice with logo and cover upload and a live preview.
- Custom domains (`inkbyjoao.com`) are **not planned**. They would mean resolving the tenant from `Host`, several origins (the session cookie is host-only), an apex that cannot take a CNAME, and an Ingress plus certificate per domain merged in `platform/infra`. That needs a decision replacing ARCHITECTURE decision 6 (open question 11). Studio subdomains stay out (no wildcard certificates).

**Guest artists** (guest spots)
- Owner invites a guest by email (magic link) and schedules one or more spots (dates, optional announce). Guest accepts → spot `confirmed`. Same guest, many spots over time; one membership, many `guest_spots` rows.
- Access window: a guest can act in the host studio only while a confirmed spot is current, from 00:00 on `starts_on` − 14 days (answer leads, take bookings) until 00:00 on `ends_on` + 1 + 7 days (aftercare follow-ups), so through `ends_on` + 7 inclusive, both in the studio's `tenants.time_zone`; both editable per studio. Checked on every request by the ordinary query `GuestAccessActive`, run in the guest's own `guest_inactive` scope (Phase 1a; not a `SECURITY DEFINER` function `guest_access_active`), and a guest outside the window runs as `guest_inactive`; outside the window the studio shows in the guest's studio switcher as an upcoming/past spot with no data. Owner ending a spot early cuts access on the next request.
- While active, guest sees: own appointments, leads, clients (via `client_artists`), the studio agenda (others' slots as busy, no client names), own portfolio posts. Never: studio client list, VIP ranking/scores, campaigns, shop, revenue, settings.
- Leaving: nothing moves. Clients, leads, bookings stay with the studio. Posts made during the spot stay on the studio gallery credited to the guest; the studio can unpublish. The guest's own studio is untouched; no cross-studio copy of clients.
- Public: `/{slug}` lists upcoming announced spots ("Guest: @artist, 12–20 Jan") with booking/intake routed to that guest (Phase 2). Campaign kind "guest spot announcement" to studio clients, consent rules as any campaign (Phase 1).
- Money (MVP): deposits for guest bookings go to the studio's Stripe account; studio settles with the guest outside the platform. Guest clients' activity counts toward the studio's VIP scores.

## Pilot feedback (2026-12-17)

The pilot artist reviewed the product. In their words, the asks were: one platform for photos, calendar and clients; data on **which client sees what** ("this client sees more of this, that one more of that"); a catalogue of **styles** (freestyle, Greek mythology, Roman…) to query who looks at which; a **participation metric** that shows who takes part most and least, and **when a regular is losing interest**; **polls** on the platform, because names from Instagram story polls are copied by hand today; **AI pre-scheduling** that asks where the client came from, who referred them, what tattoo and style, and makes them **look at the work first** (many Instagram messages come from people who have never seen it); and a **pre-booking quiz** (name, date, budget, placement, which tattoo, pre- and post-care) so the client arrives and is tattooed, with everything else already filled in.

Owner decisions on the same day: viewers are identified by **personal links with opt-in consent** (client login stays open, question 15); **health questions are allowed** in the pre-appointment form; and all UI is **shadcn/ui on Radix** (AGENTS.md §3 Web holds the rule).

| Ask | Status | Lands in |
|---|---|---|
| Photos and calendar in one place | Already planned | 2a portfolio, 2c agenda |
| Style catalogue | New | 2d taxonomy; post tags and a gallery filter once 2a's posts exist; intake style step (2b); shop designs (3) |
| Who sees what, per client and per style | New | 2d: personal links, consent, view signals |
| Participation metric, losing-attention graph | New | 2d: engagement score and status, insights screen |
| Polls with named voters | New | 2d |
| Pre-scheduling: source, referrer, idea, style, see the work first | Mostly in the intake (2b) | 2b adds the style step with the studio's posts |
| Pre-booking quiz, pre/post-care, health | New | Pre-appointment form, with the agenda (2c) |

**Rulings**

1. **One style taxonomy.** `styles` is a tenant table used by post tags, shop designs, the intake (`intake_rules.styles_offered` and `excluded_styles` hold style ids) and the insights. Each studio starts with a default set (fineline, blackwork, realism, old school, neo-traditional, Japanese, Greek mythology, Roman, freestyle, lettering) that the owner edits. *Cost if wrong:* separate lists to merge later.
2. **Engagement is not the VIP ledger.** Views are high-volume and say nothing about value, so they stay out of `client_events` and the VIP score. `client_signals` is append-only, at most one row per client, kind, subject and day, and feeds `client_engagement`. The engagement recompute also reads `client_events` (sessions, replies). *Cost if wrong:* the two scores can be merged later; unpicking a merged ledger would be harder.
3. **Personal links follow `unsubscribe_tokens`.** `client_links` is a global table of ids only (`token_hash`, `studio_id`, `client_id`, `created_at`, `revoked_at`; `studio_id`, like `unsubscribe_tokens`, so it is not taken for a tenant table): the hash only, no `SECURITY DEFINER`. The raw token never sits in job arguments or in `campaign_messages`: the email job mints it at send time, and the WhatsApp queue when a card opens. `GET /c/{token}` sets an HttpOnly cookie `tp_c` (SameSite=Lax, 180 days) and redirects to the clean `/{slug}`, with `Referrer-Policy: same-origin`. Staff copy a fresh link from the client page and can revoke all of a client's links.
4. **Consent before attribution.** `consents.channel` gains `insights`. The first visit through a personal link shows a notice; until the client accepts, nothing is attributed to them. Withdrawal is one link in the footer. *Cost if wrong:* if counsel says legitimate interest is enough (question 17), the data of people who ignored the notice is lost.
5. **Anonymous visitors are counted, not tracked.** day counters only, `style_view_daily(tenant, style_id, day, views)` and, once posts exist, `post_view_daily(tenant, post_id, day, views)`: no cookie, no IP stored, a per-IP rate limit on the endpoint. From 2026-12-24 also `studio_visit_daily(tenant, day, kind, visits)`, how often the public pages are opened, once per browser session: a mark in `sessionStorage`, gone with the tab, says that the page was counted.
6. **Engagement score and status**, recomputed nightly (views are high-volume; a day-old status is fine). Score: points from the last 90 days (poll vote 5, intake 20, link open 2 once a day, post view 1 up to 10 a day, reply 3, session 10). Status: `new` (first signal under 30 days ago), `active` (a signal in the last 30 days), `fading` (last signal 30–90 days ago after an active period), `lost` (nothing for 90 days, something before), `never`. The insights screen shows most and least engaged clients, the fading list, a monthly graph of clients by status, and each client's style interest.
7. **Poll voters without a link.** Voters from an Instagram story arrive with no token, so the public poll page asks for an Instagram handle (required) and a name. The handle goes through `contact.NormalizeInstagram` and matches an existing client; otherwise the vote keeps `voter_handle` and `voter_name` and the console offers "add as client". Polls never create clients on their own. Rate limited per IP.
8. **Health questions in the pre-appointment form**, built with appointments (2c), never in the intake:
   - a plain form only: never in the LLM chat, a transcript, an `llm_usage` row or job arguments;
   - separate explicit consent with proof and a wording version;
   - its own tenant table under FORCE RLS, read by the owner and the appointment's artist; a guest is scoped to their own appointments; every read is audited;
   - retention per studio, default 24 months after the last appointment, with a purge job; covered by the GDPR export and erase;
   - the studio's pre-care and aftercare text, which the client acknowledges, and aftercare reminders;
   - wording, retention and the DPIA are question 16.
9. **Budgets.** Tracking adds no library to the first load of `/$slug`, only a `sendBeacon` call. The chart library (Recharts, through shadcn's chart) loads only in the lazy `/app` insights chunk.
10. **New dependencies are vetted** before the pilot (MVP.md, "Before the pilot").
11. **Migrations follow Phase 2a's.** 2a takes `00014`; 2d starts at `00015` and merges after 2a, or renumbers.
    *Superseded 2026-12-17: 2d's `00015` and `00016` merged first (PR #8); 2a renumbered its portfolio migration to `00017`.*

**Concept reference (owner, 2026-12-17).** The owner shared a booking-marketplace studio page as a concept for the public `/{slug}` page. The screenshot is not kept in the repo because it shows a real studio and person. Take its ideas, not its look; DESIGN.md governs the look:
- photos first: a cover image, a strip of recent work with "+N" and "show all photos" (2a gallery);
- name, address and the studio's badges, then a **policies and safety** entry: deposit, cancellation, age, pre-care and aftercare, the same studio text the pre-appointment form uses (ruling 8);
- sections as tabs: services, portfolio, reviews, details;
- **services with a price and duration and a "book" button**, including a paid consultation or deposit. This is the agenda's public booking request (2c): `services(name, description, price_cents or "from", duration_minutes, deposit_cents)` per studio, and a booking request names a service. Fixed-price small pieces (a word, a symbol up to 5 cm) are bookable directly; custom work goes through the intake. Decided in the 2c plan;
- **reviews** with a star rating: new, open question 18.

The task-level plan is `docs/superpowers/plans/2026-12-17-phase-2d-insights-and-polls.md`.

## Cross-cutting

- Auth: email magic link, passkey offered after first login (go-webauthn, as norviq/lumina). Opaque session token in httpOnly cookie, also accepted as bearer (future mobile). Clients have no accounts in MVP; signed links for orders/bookings.
- i18n: Paraglide catalogs pt-PT/EN/ES; Go email templates per locale; CI fails on missing key; `Intl` for money/dates.
- Design system (written with the `impeccable` skill → DESIGN.md): dark-first editorial — warm near-blacks, one ink accent, high-contrast serif display + grotesque UI, big imagery. Tokens in `packages/ui-tokens` as Tailwind v4 `@theme`. WCAG 2.2 AA, visible focus, reduced motion, 44px targets.
- Budgets: API p95 <150ms read / <300ms write. Public pages LCP <2.0s on 4G, <90KB gz JS first load (target; CI gates `/$slug` at 100 KiB since React + TanStack Router alone are 91.5 KiB, Phase 0 Task 13); console routes split, <200KB initial. CI enforces bundle size.
- Observability: structured logs (request, tenant, job ids); Prometheus for HTTP, River, LLM cost, webhook lag; alert at 70% LLM budget.
- Tests: real Postgres (`TEST_DATABASE_URL`), RLS suite, port contract tests vs fakes, stub servers for LLM/Stripe/Google/Instagram (never real keys), Playwright smoke for 4 public flows.
- CI: lint, sqlc + OpenAPI drift check, tests, bundle budget, image build → promote PR pins SHA in infra.

## Execution

### Step 0 — docs by Fable (your request: "advise the plan with Fable to write a guide for agents, README and architecture")
Read as: after approval, Fable 5.2 agents (Agent tool, `model: fable`) write the docs. Correct me if you meant otherwise.
1. `git init`; commit this plan as `docs/superpowers/specs/2026-12-09-tattoo-platform-design.md`.
2. Run `superpowers:writing-plans` for the task-level plan of Phase 0.
3. Fable agents in parallel, each given this design + template paths:
   - **README.md** — what it is, quickstart, env table, seed + demo login, commands.
   - **ARCHITECTURE.md** (model: `shield-app/docs/ARCHITECTURE.md`, `north/north-client/ARCHITECTURE.md`) — context, system diagram, tenancy/RLS, data model, API conventions, ports/adapters, jobs, infra, decision log.
   - **AGENTS.md** (model: `skyvisor/AGENTS.md`, philosophy from `north/north-client/AGENTS.md`) — vision, layout, hard rules (`WithTenant` only, no pool access, ports before vendors, LLM param rule, backward-compatible migrations, fakes for demo, i18n keys in all 3 locales), how to add a feature, pitfalls, commands. `CLAUDE.md` = pointer.
   - **DESIGN.md** (model: `shield-app/DESIGN.md`, via `impeccable` skill) — principles, voice, palette, type, shape, screens, motion, a11y, "don't" list.
4. I review all four for consistency before commit.

### Phases (each a demoable slice)

| Phase | Slice | Exit criteria |
|---|---|---|
| 0 Foundation | Docs, skeletons, tenancy + RLS, auth, i18n, tokens, CI, `cmd/seed` demo studio | Log in to seeded studio in pt-PT/EN/ES; RLS suite green |
| 1 CRM + VIP + guests | Clients, event ledger, score, tiers, ranking, campaigns, consent, unsubscribe; guest role, invites, `guest_spots`, access window, guest RLS scoping, guest-spot announcement | Tiered promo sent by email; WhatsApp queue worked through; invited guest sees only their own clients during the spot and nothing after it |
| 2 Intake, agenda, portfolio | Chat + form fallback, hard no's (`intake_rules`), croqui, lead card with `wa.me` quote, studio profile (logo, cover, bio, links), inbox, appointments, Google sync, reminders, IG cross-post; booking/intake with a guest, guest spots on public page, guest posts credited | Phone visitor completes intake → lead → appointment in Google Calendar; post lands on test IG account |
| 2d Insights + polls (2026-12-17) | Style catalogue, personal client links with consent, view signals, engagement score and status, insights screen (who sees what, who is fading), polls with named voters, post style tags. The pre-appointment form ships with the agenda (2c). Phase 2 is split into 2a–2c in the Phase 2a plan | The artist sees which styles a named client looks at, who is fading, and an Instagram-story poll's voters by name with no typing |
| 3 Shop | Connect onboarding, watermark job, checkout, exclusivity, downloads, certificate of authenticity, shop design as croqui artwork | Test-mode exclusive purchase retires design; two concurrent buyers → one winner |
| 4 Pilot | Infra, backups, live Stripe, GDPR export/erase, load + a11y pass | One real artist live in production |

After the pilot (direction, not planned; ordered by what artists ask for):
- **Self-serve backoffice**: studio profile editor with live preview, shop catalogue manager.
- **Studio onboarding**: a guided first run for the owner of a new studio, so setup stops needing the platform team. The studio itself is still created by an operator (`create-studio`; nothing in the API creates studios). Each step sets something the product acts on:
  - Payments first: Stripe Connect Express, because only the owner can complete it (identity, bank account). The shop and deposits need it (Feature 7).
  - Studio profile: logo, cover, bio, links (Feature 6).
  - Hard no's: excluded styles and placements (`intake_rules`) and the minimum session price. The intake's system prompt uses them and the server checks them (Feature 3).
  - Availability rules, which decide what public booking offers (Feature 4).
  - Default locale and time zone. `create-studio` sets both today, and the default VIP tiers take their perks' language from the locale. Theme: nothing to pick while there is one shared theme (open question 14); if that reopens, pre-verified presets only, never free hex.
  - VIP tiers are not a step: whatever creates a studio calls `vip.EnsureDefaultTiers`, as `create-studio` does, after the locale is set. Owners edit tiers later.
  - Order: it can only ship once Features 3, 4, 6 and 7 exist, since each step writes their settings; the shop is Phase 3. Until then setup stays concierge (the Concierge setup line in "Business model", and Studio profile above).
  - Gap during the pilot: `create-studio` takes only slug, name, owner, locale and time zone. It cannot set `intake_rules`, that table does not exist yet, and no staff editor for it is specified. How a pilot studio's hard no's get set is undecided (open question 19).
- **WhatsApp Cloud API** behind the `Messenger` port, for VIP campaigns and aftercare reminders sent without a tap per client, once Meta business verification is done.
- **Photo placement preview**: the client photographs their own arm, leg or back and sees the design on their skin. Needs image segmentation and an image model, neither of which is in the stack (Haiku reads images but does not make them, and there is no GPU in the cluster), so it is a new decision when it comes.
- **Native apps** (Swift first, then Kotlin), on the same OpenAPI contract and bearer sessions:
  - artist app: push for new leads and sales, a quote or deposit link from the chair, iPad export from Procreate into the shop;
  - client app or wallet: bought designs and certificates, aftercare timers, VIP tier, alerts when a favourite artist drops designs or opens guest spots. It needs client accounts, a non-goal today.

Long-lead items started in Phase 2: Meta App Review (IG publish), Google OAuth verification (Calendar scopes are sensitive; pilots as test users meanwhile).

### Phase 4 deploy checklist (from `platform/infra`, never an app-local infra copy)
- `argocd/apps/tattoo-production.yaml`: `-data` (prune false) + `-production` on `charts/norviq-app`; namespace `horus`; resource names prefixed.
- `cluster/network-policies/horus.yaml`: `allow-web-ingress-<app>`, `allow-<app>-postgres` (matchLabels only).
- Postgres StatefulSet on PV `/data/pg-<app>` (mkdir on `lumina-green`, owner 999:999), backup cronjob, runtime role per `docs/runbook-db-roles.md`; migrations PreSync after pg_dump → backward compatible.
- Sealed secrets in `secrets/<app>/` (namespace + name bound): Anthropic key (add row to `llm-haiku-trial.md`), Resend, Stripe, Google, Instagram, R2.
- Traefik Ingress + letsencrypt-prod, A record at registrar.

## Considered and declined (input of 2026-12-12)

A business plan and technical sketch (2026-12-12) proposed a stack and schema of its own. The product ideas are folded in above. These technical parts conflict with decisions already made and built, so they stay as they are. Changing them would be a re-architecture, which waits for measured use.

| Proposal | Stays | Why |
|---|---|---|
| Tenant per artist subdomain (`artist.platform.com`) | Path routing `/{slug}`; custom domains not planned (open question 11) | No wildcard certificates on the cluster. |
| Tenant from an `X-Tenant-Slug` header | Server resolves `/{slug}`; console reads the session's principal | The tenant is never taken from the client. `X-Tp-Tenant` only guards stale tabs. (`Host` would only matter with custom domains, open question 11.) |
| JWT for artists and apps | Opaque hashed session token, cookie or bearer | Revocable, nothing usable leaks (ARCHITECTURE decision 10). |
| Redis for tenant config and rate limits | Postgres; per-pod in-memory limiter | One fewer service on a single node; the lookups are cheap. |
| chi / `net/http`, `domain/`, `middleware/`, `pkg/` layout | Echo v5, `internal/features` + `internal/platform` | Built and working, and shared with the sibling apps. |
| `bimg`/libvips watermarking, WebP previews | Pure Go (`image/draw`, `x/image`), JPEG previews | No cgo or libvips in the cluster; the standard library and `x/image` only decode WebP. |
| Gemini Flash or GPT-4o-mini for intake | `claude-haiku-5-5` behind a wire-format adapter | Platform rule (Haiku trial). |
| Theme hex codes in a JSONB column | One shared theme; studios add logo, cover, bio, links | DESIGN.md is the selling point; free colours break contrast. |
| Counters on `clients` (`tattoo_count`, `total_spent_cents`, `vip_tier`) | Append-only `client_events`, computed `client_scores` | The score explains itself and is recomputable. |
| Unique `(tenant_id, whatsapp_number)` | Phase 1a contact normalisation and its uniqueness rules | Already built; phone is optional. |
| Refund the second buyer of an exclusive | Reserve before payment | Nobody pays for a design they cannot get. |
| One tenant per artist | Tenant = studio; a solo artist is a studio of one | Studios with residents and guests are the pilot's reality. |
| Platform wordmark, "Powered by" footer, B2B landing page (second input, 2026-12-12) | The studio's name wherever a brand would go (DESIGN.md) | Supply-side; waits for strangers. Pitch founding artists with their own page, logo and work instead. |

## Non-goals (MVP)
Native apps, live video, Apple photo/video integration, AI-generated mockups, WhatsApp Cloud API, Instagram DM inbox (API is reply-only within 24h), client accounts, multi-location studios, platform subscription billing, revenue splits or payouts to guests, guests selling designs in the host shop, moving clients between studios.

## Risks
| Risk | Mitigation |
|---|---|
| Meta App Review | Pilot artists get a role on Meta app; submit during Phase 2 |
| Google OAuth verification | Test users for pilot; start verification Phase 2 |
| $20 shared LLM cap | Budgets, turn caps, form fallback, fake for demo |
| RLS mistakes | Single DB entry point, FORCE RLS, fail-closed policy, meta-test, runtime role owns nothing |
| GDPR (EU/PT) | Consent with proof, DPA template, export/erase, no health data in intake. *(2026-12-17: health data is collected in the pre-appointment form only, under ruling 8 of "Pilot feedback": explicit consent, restricted reads, audit, retention purge; open question 16.)* |
| Multibanco delay | Excluded from exclusive purchases by default |
| Guest sees studio data | Restrictive guest policies in Postgres (fail closed on unset role), access window checked per request, isolation-suite guest cases |

## Open questions (not blocking Phase 0 — defaults in brackets)
1. Product name + domain [codename `tattoo-platform`]. Needed before the first founding artist's bio link (Phase 4 deploy): with path routing the domain is in every studio link and in email, so changing it afterwards is a rename. Pick it once, deliberately; not a 30-minute placeholder.
2. Platform fee on sales/deposits; artist subscription [0% during pilot]. Candidates from 2026-12-12 in "Business model": €29–79/month, 10–15% shop, 2–3% deposits, €150–300 setup.
3. Who drafts license terms (exclusive vs personal use), jurisdiction [PT].
4. Do pilot artists have Instagram Business/Creator + Google Calendar?
5. Email sending domain; studios send under own name? [platform domain, studio as From name].
6. Deposits default required or optional; refund policy [optional].
7. Guest access window around a spot [14 days before, 7 days after; editable per studio].
8. Can a guest message the clients they tattooed after the spot, through the studio? [no; studio decides].
9. Founding-artist terms: who besides the pilot artist, and what they commit to [free setup + 6 months free for weekly feedback and the bio link].
10. Certificate wording: what an exclusive licence grants and whether any rights transfer [same lawyer as question 3, PT].
11. Custom domains at all? [no; would replace ARCHITECTURE decision 6].
12. Sell designs to buyers abroad, outside the studio's own clients? Brings VAT (OSS) and merchant-of-record questions [studio's own market first].
13. Who carries Stripe fees and disputes on destination charges, and do fees cover them [decide before live payments]. Also check which name buyers see on Stripe receipts and card statements (unverified for Connect).
14. A per-studio accent colour? [no: logo, cover, bio and links only; DESIGN.md unchanged]. Test with the founding artists instead of deciding blind: build each one's `/{slug}` by hand with their logo, cover and work in the shared theme, show it on their phone, note unprompted reactions, and count who puts the link in their bio. Reopen only if at least 2 name colour, unprompted, as a reason not to use it; if reopened, weigh a few pre-verified accent presets (each a full token set plus `on-accent`), never free hex.
15. Client login (2026-12-17)? [no; clients are identified by personal tokenised links, ruling 3 of "Pilot feedback"]. A magic-link client sign-in would let a client see their own bookings, votes and VIP tier, but it is the "client accounts" non-goal. Reopen if the founding artists ask for it.
16. Health form (2026-12-17): its wording, the retention period [24 months after the last appointment, editable per studio], and whether a DPIA is needed [ask the same PT lawyer as questions 3 and 10, before the form reaches a real client].
17. Legal basis for attributing views to a named client (2026-12-17) [explicit opt-in consent, `consents.channel = 'insights'`]. If counsel says legitimate interest is enough, the consent notice can become an information notice with an opt-out.
18. Client reviews on `/{slug}` (2026-12-17, from the owner's concept page)? [later; only from clients with a kept appointment, through a personal link, studio may reply but not delete, no reviews from strangers]. Reviews are supply-side social proof (scope warning), so they wait until bookings run on the platform.
19. How a pilot studio's hard no's and minimum session price get set, before the intake goes live [undecided]. `create-studio` cannot set `intake_rules` and no staff editor is specified; studio onboarding comes after the pilot.

## Verification
- `go test ./...` against real Postgres incl. RLS isolation suite run as `app_runtime`.
- Guest cases in the isolation suite: active guest reads only assigned rows; denied tables return 0 rows; outside the window `GuestAccessActive` is false and requests get 403 `guest_spot_inactive`; unset `app.role` returns 0 rows.
- Contract tests: each fake and real adapter (vs stub servers) pass the same port suite.
- Playwright on phone viewport: intake (chat + fallback form + croqui), booking request, shop exclusive purchase (Stripe test mode), unsubscribe.
- Demo walkthrough on seeded tenant in pt-PT, EN, ES; missing-key CI check green.
- Lighthouse on public pages within budget; bundle-size check in CI.
- Concurrency test: parallel exclusive checkouts → exactly one sold.
