# MVP checklist

What the MVP is, and what is left. The spec governs
(`docs/superpowers/specs/2026-12-09-tattoo-platform-design.md`, "Features" and "Phases"); this file
tracks it.

**For agents.** Read this before planning work. Tick an item only when it is merged to `main` with its
tests, and write the PR beside it. Do not tick partial work; split the line instead. If the spec and
this file disagree, the spec wins: fix this file in the same change.

**MVP = 7 features + the pilot launch.** Done: 2 of 7 (Phase 1). Status on 2026-12-14.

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
- [ ] Public side: announced spots on `/{slug}`, booking/intake routed to the guest, guest posts credited (Phase 2)

## Phase 2: intake, agenda, portfolio, studio profile

**Feature 3: AI intake and croqui**
- [ ] Public `/{slug}/intake` chat (Haiku 5.5, AI disclosure), quick-reply chips, four steps
- [ ] Hard no's (`intake_rules`) and minimum session price, checked by the server too
- [ ] Reference uploads to R2 (presigned, max 3 × 10 MB) and sweep job
- [ ] Croqui canvas: body views, zones, move/scale/rotate, size estimate in cm, own chunk and budget
- [ ] Cost and abuse limits, budget from `llm_usage`; plain-form fallback with the same fields
- [ ] Lead card with prefilled `wa.me` quote; inbox new → replied → booked → archived; lead → client

**Feature 4: agenda**
- [ ] Availability rules, appointments, public booking request confirmed by the artist
- [ ] Google Calendar: push events, free/busy job into `busy_blocks`
- [ ] Reminders 48 h / 24 h: email and assisted WhatsApp

**Feature 5: portfolio**
- [ ] Posts with 1–20 media, R2 uploads, variants job, public gallery on `/{slug}`
- [ ] Instagram cross-post, token refresh job

**Feature 6: studio profile**
- [ ] Logo, cover, bio, social links, delivered with the public studio data (set up by the platform team in the pilot)

## Phase 3: design shop

**Feature 7: design shop**
- [ ] Stripe Connect Express onboarding, destination charges, platform fee
- [ ] Watermark job (pure Go), originals in a private bucket
- [ ] Checkout; exclusive designs reserved before payment, sweeper for expired reservations
- [ ] Fulfil on webhook only (deduped), licence row, 5-minute download link
- [ ] Certificate of authenticity (PDF + public `/{slug}/certificate/{id}`)
- [ ] Pick a shop design as croqui artwork

## Phase 4: pilot launch

- [x] Production image: web and API on one origin (#6)
- [ ] Infra: Postgres, backups, network policies, secrets, Ingress (infra PR LuminaVault/LuminaVaultInfra#769, draft; image tag in #771). See `HANDOFF.md` if present
- [ ] Live Stripe
- [ ] GDPR export and erase per client
- [ ] Load test and accessibility pass
- [ ] One real artist live in production

## Before the pilot (found during the build, not in the phase table)

- [ ] Confirm before cancelling a guest spot (cancelling cannot be undone)
- [ ] Production database collation is not `C` (accent-insensitive client search)
- [ ] Vet River v0.51.2 and tidwall gjson/match/pretty/sjson (Sonatype check was down)
- [ ] `INFRA_TOKEN` secret in this repo, so the Image workflow opens promote PRs itself
- [ ] Client-facing consent form (staff record consent by hand in Phase 1)

## Not in the MVP

The spec's non-goals: native apps, live video, AI mockups, WhatsApp Cloud API, Instagram DM inbox, client
accounts, multi-location studios, platform subscription billing, payouts to guests.
Also after the pilot: the self-serve backoffice (profile editor, shop catalogue manager). During the pilot
the platform team sets studios up by hand (concierge setup, CLI commands).
