# MVP checklist

What the MVP is, and what is left. The spec governs
(`docs/superpowers/specs/2026-12-09-tattoo-platform-design.md`, "Features" and "Phases"); this file
tracks it.

**For agents.** Read this before planning work. Tick an item only when it is merged to `main` with its
tests, and write the PR beside it. Do not tick partial work; split the line instead. If the spec and
this file disagree, the spec wins: fix this file in the same change.

**The pilot comes first (owner decision, 2026-12-24).** The spec's MVP is 8 features + the pilot
launch. Done: 4 of 8 (1, clients and VIP; 2, guest artists; 6, studio profile; 8, insights and polls). What a studio
needs every day is built first; the AI chat, the placement sketch (croqui) and the design shop wait
until the pilot goal is met, and what the artists ask for then decides which comes first.

**Pilot goal.** Both artists keep the studio link in their Instagram bio, use the app every week for 4
weeks, and each gets at least 2 real requests a week. `task pilot` shows the numbers; the bio link is
checked by eye.

**Order:** staff access and pilot numbers, public booking (2c slice 2), daily counters, Google
Calendar, reminders, the pre-appointment form, guests in the agenda, Instagram cross-post. All built
on 2026-12-29; Google Calendar and Instagram stay off until the owner's accounts with them exist.
Feature 8 and the lines marked *(feedback)* come from the pilot artist's review (spec, "Pilot feedback (2026-12-17)").

**Phase 2 is planned as four plans** (2a studio page and portfolio, 2b intake, 2c agenda and Instagram, 2d insights and polls from the pilot feedback); see `docs/superpowers/plans/2026-12-16-phase-2a-studio-page-and-portfolio.md`, "Phase 2 split", and the Phase 2d plan below.

## Phase 0: Foundation ✅

- [x] Docs (README, ARCHITECTURE, AGENTS, DESIGN), API and web skeletons, CI (#1)
- [x] Tenancy with Postgres row-level security, isolation test suite (#1)
- [x] Magic-link sign-in, sessions, scanner-safe links, per-requester limits (#1, #2)
- [x] i18n pt-PT / en / es, design tokens, bundle budget gate (#1)
- [x] Demo studio seed (#1)

## Phase 1: CRM, VIP and guest artists ✅

**Feature 1: clients, VIP and campaigns**
- [x] Clients: list, search, create, edit, referrals, source, assigned artists (#4)
- [x] Activity ledger (append-only), VIP score with reasons, tiers, top-20 ranking, tier distribution (#4)
- [x] Consent per channel with proof, one-click unsubscribe (#4)
- [x] Campaigns by tier: email sent by a job, assisted WhatsApp queue (`wa.me`) (#4)
- [x] `create-studio` command: studio, owner and default tiers (#5)

**Feature 2: guest artists**
- [x] Guest role, invites, guest spots, access window, guest-scoped RLS (#4)
- [x] Guest-spot announcement campaign (#4)
- [x] Public side: announced spots on `/{slug}` (#15)
- [x] Booking and intake routed to the guest (2c slice 4, PR #61)
- [x] Guest posts credited (#15)

## Phase 2: intake, agenda, portfolio, studio profile

**Feature 3: AI intake and croqui**
- [x] Public `/{slug}/intake` as a plain form, five steps (2b slice 1, #29)
- [ ] *(after the pilot goal)* The same as a chat (Haiku 5.5, AI disclosure), with quick-reply chips
- [x] Hard no's (`intake_rules`) and minimum session price, checked by the server too; each studio sets its own budget amounts and privacy text (2b slice 1)
- [x] Reference uploads to R2 (presigned, max 3 × 10 MB) and sweep job
- [ ] *(after the pilot goal)* Croqui canvas: body views, zones, move/scale/rotate, size estimate in cm, own chunk and budget
- [x] Abuse limits on the form, per address (2b slice 1, #29)
- [ ] *(after the pilot goal, with the chat)* Cost limits, budget from `llm_usage`, and the fall back to the plain form
- [x] Lead card with prefilled `wa.me` quote; inbox new → replied → booked → archived; lead → client
- [x] *(feedback)* Style step: pick a style from the catalogue, see the studio's posts in it, confirm before the idea step; a personal link prefills a known client

**Feature 4: agenda**
- [x] Services, weekly hours and time off per artist, and appointments: staff book them (from a lead too), move, cancel and close them as done or missed, which feeds the VIP ledger (2c slice 1, #39)
- [x] Public booking request confirmed by the artist, with its mails, a private link to see or cancel it, and a WhatsApp message by hand for a client with no email (2c slice 2, PR #43)
- [x] Google Calendar: push events, free/busy job into `busy_blocks` *(merged, not released (2c, PR #53); off until the owner's Google Cloud client exists)*
- [x] Reminders 48 h / 24 h: email and assisted WhatsApp, and the aftercare message (2c, PR #56)
- [x] *(feedback)* Services with price, duration and deposit (2c slice 1, #39)
- [x] *(feedback)* A booking request names a service (concept page) (2c slice 2, PR #43)
- [x] *(feedback)* Pre-appointment form: details, budget, placement, final design, 18 or over, the policies with pre-care and aftercare acknowledged (2c slice 5, PR #60)
- [ ] *(feedback)* Health questions in that form, under explicit consent (audited reads, retention purge); they wait for the lawyer's text
- [x] *(feedback)* Policies and safety on `/{slug}`: deposit, cancellation, age, pre-care and aftercare text (2c slice 2, PR #43)

**Feature 5: portfolio**
- [x] Posts, uploads, variants, public gallery (#15)
- [ ] Instagram cross-post, token refresh job (2c) *(built; off until the owner's Meta app exists, and ticked after the live check below)*
- [x] *(feedback)* Posts tagged with styles (superseded by tag groups)
- [x] *(feedback)* Tag groups per studio (Estilo, Assunto), a Tipo per photo, and a combinable, shareable gallery filter (#28)

**Feature 6: studio profile**
- [x] Logo, cover, bio, social links, delivered with the public studio data; the owner edits them in the console (#15)
- [x] The owner renames the studio on the same screen; its address stays (#40)

## Phase 2d: insights and polls (pilot feedback, 2026-12-17)

Plan: `docs/superpowers/plans/2026-12-17-phase-2d-insights-and-polls.md`.

**Feature 8: insights and polls**
- [x] Style catalogue per studio, default set, owner edits: API (#8)
- [x] Style catalogue: owner screen
- [x] Personal client links (hash only, global id table), revoke; minted by the campaign email job and the WhatsApp open (`{page}`): API (#8)
- [x] Personal client links: copy/revoke on the client card, WhatsApp queue opens through `openCampaignMessage`
- [x] Insights consent (`consents.channel = 'insights'`), grant and withdraw: API (#8)
- [x] Insights consent: notice on the first visit, withdraw link
- [x] View signals per style: attributed with consent, anonymous counts otherwise: API (#8)
- [x] View signals per post (needs Phase 2a's posts), and the page beacon
- [x] Engagement score and status (new, active, fading, lost), daily recompute (#8)
- [x] Insights read APIs: overview by month, top styles, most and least engaged, fading list, client insights (#8)
- [x] Insights screen: who sees what, most and least engaged, fading list, monthly graph
- [x] Polls API: named voters by link or Instagram handle, "add as client", results (#8)
- [x] Polls: public poll page and the console screens
- [x] Polls: show and edit a poll's last day to vote (`closesOn`) in the console editor

## Pilot numbers (owner decision, 2026-12-24)

What the insights screen does not say: whether the pilot works, where requests come from and what
becomes of them, and what sessions bring in.

- [x] `add-member`: a sign-in for another owner, an artist or an assistant. Until then nobody but the first owner and guests could sign in
- [x] Signed-in people no longer count as visitors or stand for a client whose link they open, and filter chips that were never applied no longer count as views
- [x] `pilot-report`: posts, requests and sessions per studio and week, staff last seen signed in
- [ ] Give the pilot artist a sign-in to `loulopesbeta`, which is registered to the platform team
- [x] Daily counters, because none of this can be recovered later: how often the studio's page, the request form and the booking form are opened, the days a studio's people used the console, and the first reply to a request (migration 00024). `pilot-report` shows them, with each studio against the pilot goal
- [x] "Pedidos" on `/app/insights`: received, answered and booked by month, source, style and placement; time to the first reply; requests waiting (#51)
- [ ] "Sessões e dinheiro", once a studio has closed its first sessions: done, missed and cancelled; for the owner alone, earnings, average per session and unpaid deposits
- [ ] *(feedback)* Who looks at a style, by name, for clients who consented; which posts a client opened
- [x] The number of accounts, for the owner's board of apps (#38)

## Phase 3: design shop *(after the pilot goal)*

**Feature 7: design shop**
- [ ] Stripe Connect Express onboarding, destination charges, platform fee
- [ ] Watermark job (pure Go), originals in a private bucket
- [ ] Checkout; exclusive designs reserved before payment, sweeper for expired reservations
- [ ] Fulfil on webhook only (deduped), licence row, 5-minute download link
- [ ] Certificate of authenticity (PDF + public `/{slug}/certificate/{id}`)
- [ ] Pick a shop design as croqui artwork

## Phase 4: pilot launch

- [x] Production image: web and API on one origin (#6)
- [x] Infra: Postgres, backups, network policies, secrets, Ingress; live at `https://www.betastudio.facorreia.com` (infra LuminaVault/LuminaVaultInfra#769, image tag #771, mail settings #793)
- [x] Mail from `betastudio.facorreia.com`, verified in Resend (#793)
- [x] Media storage on Cloudflare R2 (bucket `tattoo-media`, private), memory limit 512 MiB (infra #809, #810)
- [ ] *(after the pilot goal, with the shop)* Live Stripe
- [x] GDPR export and erase per client, the owner alone, on the client's page. The erase takes past sessions and amounts too. *(It does not reach the backups: ARCHITECTURE.md, Data model, Phase 2c)*
- [x] Alerts for jobs that give up, mail that fails and queues that stand still: the app's log lines (PR #58). *(They ring only once the infra rules are provisioned, after the release)*
- [x] Accessibility pass: every screen in the browser suite, with axe, large text on a small phone, the keyboard alone and reduced motion (#63). *(Not a screen reader, nor a real iPhone: by hand)*
- [x] Load test: the API on large studios (`task load`) and the public pages on 4G (`vp run web#speed`), against the spec's limits (#63)
- [ ] One real artist using it every week in production. Three studios exist, one of them the platform team's own test
- [ ] Delete old requests by themselves: 12 months after the last change, for those with no client. Nothing is due before 2027-12-23
- [x] Second beta studio, `hugorochabeta`, created on 2026-12-23
- [x] Its own address, `https://www.hugorochaart.facorreia.com`: DNS record, R2 CORS origin and ingress host, live on 2026-12-23 (infra #871)

## Before the pilot (found during the build, not in the phase table)

- [x] Confirm before cancelling a guest spot (cancelling cannot be undone) (#25)
- [x] Production database collation is not `C`: checked on 2026-12-22, `en_US.utf8` (libc), and `lower('ÉÁÇ')` folds, so client search ignores case on accented names (#25)
- [x] Client search ignores accents in names: `jose` finds `José`, and `josé` finds `Jose` (#27)
- [x] Vet River v0.51.2 and tidwall gjson v1.20.0, match v1.2.0, pretty v1.2.1, sjson v1.2.5: on 2026-12-22 no known vulnerabilities (govulncheck, Go vulnerability database, GitHub advisories), MPL-2.0 and MIT, all maintained, no upgrade needed (#25); Recharts 3.11.3 (shadcn chart, Phase 2d) is vetted: MIT, trusted publishing, no install scripts
- [x] Bump `getkin/kin-openapi` to v0.149.0 and `golang.org/x/net` to v0.64.0, past their known advisories; neither was reachable in production (#31)
- [x] `INFRA_TOKEN` secret in this repo, so the Image workflow opens promote PRs itself
- [ ] Client-facing consent form (staff record consent by hand in Phase 1)
- [x] After promoting the styles release (PR #8): run `task studio -- -slug <live slug> -name … -owner …` once, so the live studio gets its default styles (ARCHITECTURE.md, Infra). Done for `loulopesbeta` on 2026-12-19, after the promotion of `99b6a08`
- [x] After promoting the gallery tags release: run `task studio` for each live studio (`loulopesbeta`), in the same sitting (#28). Done for `loulopesbeta` on 2026-12-22, right after the promotion of `f5069d5`: Estilo 8, Assunto 3, Tipo 4, nothing skipped, nothing ungrouped
- [ ] Try the gallery filter on a real iPhone, opened from Instagram: it is tested in Chromium only, and that in-app browser is WebKit. The live studio needs a published, tagged post first
- [ ] **Overdue:** the owner of each live studio (`loulopesbeta`, `hugorochabeta`) sets the budget amounts and a privacy text checked by a lawyer, in `/app/studio`. Their forms have been public since 2026-12-23 without either (2b slice 1)
- [ ] Promoting the intake release, if it must be undone: once leads are a week old, the previous image cannot finish that studio's nightly media sweep, until rolling forward again. No image is lost (2b slice 1)
- [x] **Required before real clients:** erase a lead that has no client, with its images (a visitor's request, spam, unlawful images)
- [x] WhatsApp `{page}`: the queue screen opens messages through `openCampaignMessage` (web Task 11; ARCHITECTURE.md, Known issues)
- [x] Polls: read consent on the vote's own transaction, so a handle vote holds one connection (PR #22)
- [x] A shared link shows the studio's or the post's title, text and picture (ARCHITECTURE.md, Shared links)

## Minor findings (Phase 2d reviews, not blocking)

Left by the slice 1 and polls reviews (PR #8) and still true on `main` on 2026-12-21. None blocks
the pilot. Fix one with a test, then tick it here with its PR.

**Polls** (`internal/features/polls`, `db/queries/polls.sql`)
- [ ] One person counted twice: "add as client" (`LinkVotesToClient`) leaves a handle vote unlinked in a poll where the client already voted through their link, so the results show two voters for one client
- [x] Duplicate client: "add as client" matches only by handle, so a voter whose vote is linked to a client whose handle changed since gets a second client
- [ ] Rare 500: "add as client" locks `handle:<h>` and a vote locks `<poll>:handle:<h>` or `<poll>:client:<id>`, so the two can race into a unique violation (23505)
- [x] A closing date in the past is accepted on create, update and open; the poll then reads as closed, but its stored state stays `open`
- [ ] The handles `.` and `..` pass `contact.NormalizeInstagram`, but as a path segment (`/polls/{pollId}/voters/{handle}/client`) the URL collapses, so the web cannot add them as clients
- [ ] `studio`, `today` and `publicStudio` are written twice, in polls and in insights (`visitor.go`)

**Insights** (`internal/features/insights`)
- [ ] The top-10 styles are cut in Go (`read.go`, `rows[:topStylesCount]`), not with a `LIMIT` in `TopStyles`
- [ ] The overview builds each client's status for each of 12 months in memory (clients × 12 × activities): fine at pilot size, slow for a large studio
- [ ] Link previews: the generic `bot` substring in `preview.go` also matches some Cubot phones' in-app browsers, so their link opens are not counted (2 points each)

## Minor findings (gallery tags reviews, not blocking)

Left by the task reviews and the final review of #28, and still true at `f5069d5` (2026-12-22). None
blocks the pilot. Fix one with a test, then tick it here with its PR.

**Public gallery** (`apps/web/src/features/studio`)
- [ ] Back from a post more than 5 minutes after the gallery loaded waits on the post page with no sign of loading; with no network it then shows no tiles
- [ ] Back to the gallery drops the pages added with "Ver mais"
- [ ] A chip pressed while a tapped post is still loading removes every filter, not one
- [ ] `/Demo` (capitals): Back from a post waits silently and the first filter shows nothing pending, because the paths are compared by case (`$slug.index.tsx`, `useGalleryUrl.ts`)
- [ ] The anonymous tag counts include tags switched on in the sheet and never applied
- [ ] `studio_gallery_filter_failed` says "com estes filtros" also when no filter is on
- [ ] A gallery link hovered outside the post pages is fetched twice, on the hover and on the click
- [ ] `/tags` is not cached and `?sort=popular` silently gives recent (until the sorts of Task 11)
- [ ] First-load room: `/u/$token` is at 118.7 of 120 KiB

**Post editor and Etiquetas** (`features/portfolio`, `features/styles`)
- [ ] Two people editing one post: the last save wins, so a tag the other added is dropped
- [ ] "Tipo da foto {number}" does not follow a renamed photo group
- [ ] A move fails without a message when its group or tag has gone in the meantime; "Mover" shows an empty select when there is no other group
- [ ] A failed refetch replaces the loaded Etiquetas screen; restoring, archiving and moving are not announced to a screen reader
- [ ] `invalid_style_group`, `style_group_not_found` and `invalid_style_position` show the general error

**Polls**
- [ ] "(arquivada)" does not agree with the label "Estilo" in pt-PT and es
- [ ] The `invalid_style` note does not say which option it is about, and an archived style is offered in every option's row
- [ ] While the style list loads, or after it fails, an option that holds a style shows "Sem estilo" (the style is kept on save)

**API and tests**
- [ ] The caps (10 groups, 40 values) and positions are checked without a lock, so two requests at once can pass them
- [ ] `create-studio` says "run this again" before the hint to rename a group when both "Tipo" and "Tipo da foto" are taken
- [ ] No HTTP test for the 41st value, `restoreStyleGroup`, or the 422s of `updateStyleGroup`; none for a poll with two options whose styles are gone
- [ ] E2E on a busy machine: two local runs each lost one request that never got an answer (`login.spec.ts:102`, then `vip.spec.ts:115`). Not reproduced in 14,800 requests, and CI was clean. If it comes back, start from the trace

## Intake follow-ups (Phase 2b slice 1 final review, not blocking)

- [x] The confirmation survives a reload
- [x] A second tab cannot send the request twice
- [ ] One store per visit in `features/intake`, before the chat slice
- [x] A phone number without a prefix takes the studio's country (by its time zone: Portugal and Spain; elsewhere the prefix is still asked for)
- [ ] The stuck-media sweep skips media whose job is still queued
- [ ] Undo a wrong client link on a lead
- [ ] An image added in a second tab does not go with a request sent from the first, and the page does not say so
- [ ] Two tabs that send one draft at almost the same moment, each before the other's session is known, still store two leads

## Agenda follow-ups (Phase 2c slice 1 final review, not blocking)

- [ ] A completed session's page shows the amount paid: the API must return it first. Its price can still be edited there, too
- [ ] No false hint about a clock change while a year is half typed (`sessionTime.ts:46`)
- [ ] "Voltar à agenda" keeps the week and the artist
- [ ] `invalid_request` on a write says something: today it shows nothing (`sessionQueries.ts:40`, `useSessionDesk.ts:114`)
- [ ] Test rows for moving only the day and only the length of a session
- [x] An artist who leaves the studio while they have future sessions: the move form keeps them as the artist, and the agenda says they have left (PR #61)
- [ ] A change of time zone minds future time off: `FutureAppointmentsExist` ignores it, so an all-day block is no longer all day in the new zone

## Booking follow-ups (Phase 2c slice 2, not blocking)

- [ ] Before a live studio opens online booking: a public name, weekly hours, services marked for online booking, and its policies. To try it with a guest artist: `docs/manual-tests.md`
- [x] After the first deploy: `Referrer-Policy` of a `/{slug}/booking/{token}` page, checked in production on 2026-12-24. The ingress replaces the header with `strict-origin-when-cross-origin`, so other sites see only the origin, and the page's `<meta>` says same-origin
- [x] `pilot-report` counts booking requests ("asked online"), by the week they were asked for; one called off before an answer is no cancelled session, and a confirmed one counts in the week it was confirmed. The nightly purge still takes old ones that came to nothing out of past weeks
- [ ] Owners already reached are mailed again when a later owner's mail fails; the new-lead mail does the same
- [ ] An idempotency key with the mail provider, if it takes one: a provider that accepts and never answers could mail a client up to 14 times
- [ ] A staff booking and a confirm at the same moment, for one new person with no email, can make two clients: `CreateAppointment` does not take the lock that confirming takes
- [ ] A version check for booking settings and policies: two people saving at once, the last save wins
- [ ] Nothing records that a message was sent by hand, so the session's page keeps offering it
- [ ] The console says that a session was cancelled, not by whom: the API does not return it
- [ ] `invalid_policy` does not name the field
- [ ] In mails, a session that ends at midnight reads as ending the next day at 00:00
- [x] A client with no email whose request expires is told by nobody: such a request is now a card among the messages to send by hand in the agenda
- [ ] A request matched with a client by phone or Instagram alone, with no email typed, mails the stored client a working cancel link: right for a returning client, wrong when the match is
- [ ] The client list still needs the country code of a phone number; the intake, the booking form and a new session take one of the studio's country without it
- [ ] A message prepared in the agenda's list of requests stays when that session changes elsewhere, with its old time; on the session's page it goes
- [ ] A message prepared for a client keeps the old deposit when the price or the deposit is edited while it is on the screen: those edits do not raise the session's revision
- [ ] A message typed with a no is lost without a word when the answer did not get through and somebody else had declined first
- [ ] `Cache-Control: no-store` on the answers to cancelling by link and to preparing a message, as on the link's own page (caches do not keep the answer to a POST, so nothing leaks today)
- [ ] Going back from a post opens `/{slug}` at its top, not where the visitor was (older than public booking)
- [x] Before the production release: what the ingress and Loki logs keep of `/{slug}/booking/{token}` paths, checked 2026-12-24. The API's log redacts the token and Traefik's log has no such path
- [ ] Promoting the booking release, if it must be undone: roll forward, never the image back alone. With the old one nothing expires open requests, and the links already mailed open no page

## Google Calendar (Phase 2c)

Before its release:
- [ ] The owner's Google Cloud project: Calendar API on, OAuth web client, the redirect address, the app "In production"
- [ ] Infra PR: `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` and `TOKEN_ENCRYPTION_KEY` in one merge
- [ ] A copy of `TOKEN_ENCRYPTION_KEY` kept outside the cluster
- [ ] Known by whoever deploys: after the calendar was off or misconfigured, each artist connects again, or sessions changed meanwhile stay wrong in Google (README)
- [ ] Known by whoever deploys: another `TOKEN_ENCRYPTION_KEY` makes every artist connect again, and the old key does not undo it (README)
- [ ] Check that the ingress logs no query of `/api/oauth/google/callback`
- [ ] Live check with the pilot: a session appears in Google; an hour blocked in a second calendar leaves public booking within 15 minutes; a session changes artist and back; an all-day event, an event marked free, a declined and a tentative invitation and a recurring event each block what they should

Before many studios:
- [ ] Google's verification of the app, with the privacy page (`/legal/privacy`, waits for the lawyer's text)
- [ ] A limit on how often an artist can connect or list calendars: one could use up the shared Google quota
- [ ] Removing or demoting a member must delete their calendar connection, or the jobs go on using it

## Instagram (Phase 2c)

Before its release:
- [ ] The owner's Meta app: the product "Instagram", API setup with Instagram login, the permissions `instagram_business_basic` and `instagram_business_content_publish`, and the redirect address `https://www.betastudio.facorreia.com/api/oauth/instagram/callback`
- [ ] Each pilot studio's account is professional, is added as an Instagram tester, and its owner accepted it in Instagram's settings
- [ ] Infra PR: `INSTAGRAM_APP_ID` and `INSTAGRAM_APP_SECRET`, with `TOKEN_ENCRYPTION_KEY` in the same merge if it is not there yet
- [ ] Check that the ingress logs no query of `/api/oauth/instagram/callback`
- [ ] Live check: one photo to a **test** account first, then a carousel, then the pilot. Meta's pages disagree on the most photos in a carousel (10 or 20) and posts a day (50 or 100)

Before many studios:
- [ ] Meta's app review, which needs the privacy page and a way to ask for deletion of data
- [ ] Unpublishing or deleting a post here does not remove it from Instagram, whose API cannot; the page says so

## Reminders follow-ups (Phase 2c, not blocking)

Before release:
- [ ] Known by the owner: the first tick in the day (09:00 to 21:00) mails clients of sessions booked before the release, those booked with "Avisar o cliente" unticked too, and sends the aftercare, where the studio has a text, for sessions that ended one to three days before
- [ ] Known by the owner: a session 24 to 48 hours away at the first tick gets the 48 h reminder at once and the 24 h one later, one 2 to 24 hours away the 24 h one at once (each only if the session was confirmed and had its time 2 hours before that reminder was due), and for a client without an email each of these, and the aftercare of a session that ended 24 to 72 hours before, becomes a card at once
- [ ] Known by whoever deploys: the migration's Down runs only after the image is rolled back, because the new image reads the table on every agenda
- [ ] Known by the owner: the first tick after the cards of expired requests are released makes one for each request that expired before it, whose client has no email and whose time ended less than 72 hours ago, those staff already wrote to by hand too

Later:
- [ ] No switch per studio to turn the 48 h and 24 h reminders off (the aftercare stops when its text is empty)
- [ ] The campaign's WhatsApp queue has the double-press gap the reminders' queue closed: the second of a quick two acts on the next client
- [ ] More than 200 cards are shown in parts
- [ ] A send that outlives the server's stop can go twice
- [ ] An aftercare that was dropped, because the session was marked as missed, brings no message when the outcome is corrected
- [ ] Two tabs that prepared the same message can both send it
- [ ] `/$slug/intake`'s budget has no room
- [ ] An answered request on `/app/agenda` shows a second vermilion button ("Enviar por WhatsApp") beside "Nova sessão"; DESIGN.md allows one
- [ ] A card nobody opens leaves no trace, and the count is only on `/app/agenda`, not on the home
- [ ] "Saltar" and "Enviado" cannot be taken back
- [ ] A mail that lapses overnight or behind a long queue makes no card, only a warning in the log
- [ ] When the end of the queue reads the count, the screen is blank for a moment
- [ ] A client who did not come and was not marked gets the aftercare
- [ ] An older count can stand for a moment after changing week

## Not in the MVP

The spec's non-goals: native apps, live video, AI mockups, WhatsApp Cloud API, Instagram DM inbox, client
accounts, multi-location studios, platform subscription billing, payouts to guests.
Also after the pilot: the self-serve backoffice (profile editor, shop catalogue manager) and studio onboarding
(a guided first run for the owner: Stripe, profile, hard no's, availability). During the pilot
the platform team sets studios up by hand (concierge setup, CLI commands).
