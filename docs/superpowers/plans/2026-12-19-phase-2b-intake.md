# Phase 2b — Intake and Lead Inbox Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A visitor who opens `/{slug}/intake` on a phone does four things:
- picks a style and sees the studio's work in it;
- describes the idea, by form or by a short chat;
- places it on a body outline, and gets a size estimate;
- leaves a WhatsApp number or an Instagram handle.

The artist then gets a lead card in the console with the references and the croqui. One tap opens a prefilled `wa.me` quote. The artist moves the lead from new to replied to booked to archived, and turns it into a client.

**Architecture:**
- The plain form is the product; the chat is a layer on step 1.
  - Every step is a screen of the form.
  - The Haiku chat (slice 2) only fills step 1's fields.
  - Any chat failure therefore leaves the visitor on the same form, with the same fields.
- A public intake is anonymous. It holds an **intake session**: a random token whose hash is stored in `intake_sessions`. The session authorises reference uploads, chat turns and one submit.
- References and the croqui composite reuse 2a's upload flow:
  - presign, then `PUT` to the store, then complete, then `make_media_variants` on the `media` queue;
  - as two new `media` kinds, `reference` and `croqui`;
  - reached through a small `Uploads` port that `portfolio.Service` implements.
  - They are never served publicly. Staff see them through 2a's console media path.
- Hard no's are a pure function, `intake.Decline`. It runs on every submit and on every model tool call. A declined request leaves no row.
- `llm_usage` is a global table of numbers per studio, so both the per-studio and the global daily budget can be read.

**Tech Stack:** The Phase 2a stack, plus `github.com/anthropics/anthropic-sdk-go` in slice 2. It is the client Shield's `backend/internal/agent/messages` uses; take the latest at install and pin it in `go.mod`. The croqui uses no canvas library (ruling 14).

**Spec:** `docs/superpowers/specs/2026-12-09-tattoo-platform-design.md`. The sections this plan implements:
- Features → "AI intake + croqui" (every bullet);
- "Pilot feedback (2026-12-17)": the style step, personal links, and ruling 8 on health;
- Data model → Intake;
- Ports and adapters (`ChatModel`, `BlobStore`);
- Cross-cutting (Budgets, Observability);
- Risks ("$20 shared LLM cap").

**Depends on:** Phases 0–2a, and 2d's merged work (styles, `client_links`, insights, polls; **not** 2d Task 9, see ruling 15), (`main` at `a82d541` or later). This plan uses:
- `storage.Store`, `media.*` and `portfolio.Service`'s upload flow and sweep;
- `jobs.QueueMedia` and `jobs.QueueEmail`;
- `insights.Service.Known` (a `tp_c` cookie → client) and `client_signals.kind = 'intake'`, already in the CHECK;
- `styles.Service.ListActive`;
- `ratelimit.New` and `clientip.Bucket`;
- `tenancy.Service.PublicStudio`, `identitytest.SignIn` and `jobstest`.

**Migrations:** `00018` (post styles) and `00019` (gallery tags) come first. Slice 1 takes `00020_intake.sql` and slice 2 the next free number when it is built (Phase 2c is built first and takes `00021` to `00027`). Slice 3 adds no migration. Goose runs without allow-missing, so slice 1 merges only after `00019_gallery_tags.sql` is on `main`. *(Renumbered 2026-12-22; the branch is stacked on `feat/gallery-tags`.)*

**Parallel work:** session A edits `api/openapi.yaml`, `messages/*.json` and the posts and styles code on `feat/phase-2d-screens`. Rebase onto `main` before each PR. A conflict in a generated file is resolved by running `task gen` again, never by hand.

## Phase 2b slices

| Slice | Tasks | Ships alone? |
|---|---|---|
| **1. Plain form and lead inbox** | 1–8 | Yes. The visitor places the idea by view and zone and types a size in cm; the artist works the leads. |
| **2. Haiku chat and `llm_usage`** | 9–12 | Yes, after slice 1. Task 12 is the infra PR in `platform/infra`. |
| **3. Croqui canvas** | 13–14 | Yes, after slice 1. It does not depend on slice 2, so it can run in parallel with it. |
| Docs | 15 | After the last slice that merges. |

## Questions for the owner

Each has a default that this plan builds unless you say otherwise.

**Answered 2026-12-20:** the owner accepted all eight defaults as written. The style step (ruling 15) will read the gallery tags design (`docs/superpowers/specs/2026-12-20-gallery-tags-design.md`) once it lands.

1. **Hard-no defaults for a studio.** Default: nothing excluded, cover-ups accepted, no minimum price (`0`), until the owner sets them in `/app/studio`. The pilot studio's values come from the pilot artist (concierge setup).
2. **Minimum-price UX.** Default:
   - Step 3 shows "Sessão mínima: 80 €" above the budget, with a required checkbox "Sei que o mínimo é 80 €".
   - The budget chips start at the minimum (×1, ×2, ×4, "mais", "ainda não sei").
   - A budget below the minimum cannot be picked in the web. The server refuses it as `declined_below_minimum`.
   - With a minimum of 0, there is neither a line nor a checkbox.
3. **Croqui body views.** Default:
   - four views (front, back, left, right), as gender-neutral line art drawn by an agent as SVG paths;
   - 16 zones (Global Constraints);
   - screenshots for your verdict before Task 14 merges.
4. **Routing an intake to a guest artist: 2b or 2c?** Default: **2c**.
   - In 2b every lead goes to the studio (staff), and guests see no leads.
   - Routing needs a scoped guest stance on `intakes` and on the intake media, which `media_guest` cannot express today (ruling 4).
   - Meanwhile an announced guest's line on `/{slug}` links to the intake as usual.
5. **Reply-time promise to clients.** Default: none unless the owner sets `reply_days` (1–30). When set, the confirmation screen says "O estúdio responde normalmente em 3 dias".
6. **What the lead's client gets by email.** Default: nothing.
   - The intake asks for WhatsApp or Instagram; email is optional, and the confirmation screen shows the summary.
   - The studio side does get mail: each owner gets one "Novo pedido" email per lead, through a job (ruling 11). Say no to drop it.
7. **LLM money.** Default:
   - $0.25 a day per studio, $1.00 a day across all studios;
   - 12 turns per session, 600 output tokens per turn.
   - With Norviq's measured ~$0.0009 a turn, a full chat costs about 1¢, so that is ~25 chats a studio a day, inside the shared $20 cap.
8. **`/$slug` bundle.** It is at 113.8 of 115 KiB, and every new route adds a stub to the shared entry.
   - Default: if Task 6 pushes `/$slug` past 115, first move code out of the first load, starting with the footer pickers' `cn`/tailwind-merge.
   - If that is not enough, raise the gate to 120 KiB only on your yes, in its own commit (Phase 1b ruling C25).

## Rulings made while planning

1. **Three slices, form first** (the table above). Slice 1 ships with no LLM and no canvas.
   - Cost if wrong: none for the visitor; the chat and the croqui arrive one PR later.
2. **Names follow the spec's data model:**
   - `intake_rules`, `intakes` (a submitted intake *is* the lead; declined ones are never stored), `intake_assets`, plus `intake_sessions`;
   - the API and code say `intake`, and the console's copy says "Pedidos";
   - typed columns, not the spec's `structured jsonb`, so the server checks and the inbox filters are SQL. The geometry stays `jsonb`.
   - Cost if wrong: a rename before any data exists.
3. **No transcript is kept.**
   - The chat's messages live in `intake_sessions.messages` while the chat runs, so the browser cannot forge an assistant turn.
   - They are cleared in the transaction that submits or declines, and by the sweep 24 h after the last turn.
   - A lead keeps only its structured fields.
   - This keeps any health detail a visitor types out of every stored row (spec ruling 8), and it is the spec's "the conversation is not kept" for declines.
   - **A deviation from the spec**, whose data model lists `intakes.transcript`; the owner can overrule it.
   - Cost if wrong: the artist cannot reread the chat; they have the idea text and the fields.
4. **Guest routing waits for 2c** (question 4). Every new tenant table is guest *denied*.
   - Intake media have `created_by` NULL, so `media_guest` (`created_by = app_current_user_id()`) already hides them from guests.
   - 2c adds `intakes.artist_user_id`, a scoped stance, and a media policy branch through `intake_assets`.
   - Cost if wrong: one migration in 2c, and until then the owner forwards a guest's lead by WhatsApp.
5. **Intake media are 2a media.** One flow, one queue, one sweep (the handoff: "don't build a second one").
   - `media.kind` gains `reference` and `croqui`.
   - `created_by` becomes nullable and is NULL exactly for those kinds.
   - A new `intake_session_id` column is set exactly for those kinds. It has no foreign key, because sessions are deleted.
   - At most 10 MiB each: a CHECK, and `media.MaxIntakeBytes`.
   - A `croqui` is `image/png` only.
   - `PublicMediaVisible` is unchanged, so intake media are never public. Staff read them at `/api/media/{id}/{box}.{ext}`.
   - The sweep:
     - offers intake media that are in no `intake_assets` row 8 days after creation (the 7-day draft plus a day), whatever their state;
     - never offers intake media that are in a lead;
     - never applies 2a's "ready, unused, 7 days" clause to them.
   - Cost if wrong: a lead's references deleted by the sweep. Task 3 pins it.
6. **Uploads and visitors are ports**, like `polls.Visitors`.
   - `intake` defines `Uploads` (implemented by a small adapter over `portfolio.Service`) and `Visitors` (implemented by `insights.Service`).
   - Both are wired in `cmd/server/main.go`. `intake` imports neither feature.
7. **Intake sessions:**
   - The token is 32 random bytes (`token.New`), and only its SHA-256 is stored. It travels in the `X-Tp-Intake` header, never in a URL.
   - TTL 7 days, the draft's lifetime (spec).
   - Per session: 3 references, 3 croqui exports, 12 chat turns, one submit. The submit deletes the session in its transaction.
   - Per address (`clientip.Bucket`): 10 sessions an hour, 5 submits an hour, 30 chat turns an hour.
   - An unknown and an expired token get the same answer, 401 `intake_session_invalid`.
   - Upload counts are a conditional `UPDATE … SET reference_uploads = reference_uploads + 1 WHERE reference_uploads < 3 RETURNING` (the same for `croqui_uploads`), taken before the presign. A failed presign spends its slot; the web then starts a new session.
   - *2026-12-23, after the final review:* a session may start 9 uploads of each kind (the `CHECK`s and the conditional `UPDATE`s say 9 too), of which a submit still takes at most 3 references and 1 croqui, so that a swapped or failed image no longer ends the session. The 5 submits an hour per address count stored leads only; attempts, refused ones included, have their own limit of 30. The new-lead mail (ruling 11) is not sent for a lead when the studio had 5 others in the last hour or 20 in the last 24 hours.
8. **Hard no's.**
   - `intake.Decline(rules, req)` returns the first matching code, in this order: `declined_style`, `declined_placement`, `declined_cover_up`, `declined_below_minimum`.
   - Submit answers it as a 422 with that code and writes nothing; the session survives, so the visitor can change the answer.
   - The web checks the same rules from `getPublicIntake` and declines at the step where the answer is given, before the visitor invests more time.
   - The offered styles are the active catalogue minus `excluded_style_ids`. There is no `styles_offered` column (spec ruling 1: one taxonomy).
   - Cost if wrong: one column later.
9. **Zones are an OpenAPI enum**, so Go and TypeScript share one list.
   - The cm-per-unit calibration lives in the web only: the estimate is client-side and labelled as an estimate.
   - The server checks `width_cm` and `height_cm` are 1.0–200.0.
10. **A personal link prefills a first name and nothing else.**
    - The page calls `getVisitor`. A known visitor sees "Olá Ana" and a contact step reduced to preferred days, with a link "Não és a Ana?" that brings back the full contact step.
    - The submit carries `asKnownClient: true`. The server resolves `tp_c` itself and stores `client_id`; it never sends the client's phone or Instagram to the browser.
    - An `intake` signal is recorded only with insights consent (2d ruling 4), best effort, outside the submit transaction.
11. **New-lead mail.**
    - `notify_new_intake` on the `email` queue, enqueued in the submit transaction, sends one email to each owner of the studio.
    - Its arguments are ids only. The mail says the first name, style, zone, size and a link to `/app/intakes/{id}`: no contact details and no idea text.
    - The client gets no email (question 6).
12. **Lead to client.**
    - One `WithTenant` transaction.
    - If the lead has a `client_id`, return it with `created: false`.
    - Otherwise match an existing client by email, then by phone, then by Instagram handle (exact, normalised: only `(tenant_id, email)` is unique in the database), and link to it. Failing that, create the client with the lead's name, contacts, locale and source.
    - There is no draft appointment until 2c.
    - Cost if wrong: a duplicate when a returning client typed a new number; the client page's edit fixes it.
13. **Statuses:**
    - new → replied; new or replied → booked; any but archived → archived; archived → new ("Repor").
    - Setting the current status again is a no-op 200. Anything else is 409 `invalid_transition`.
    - `booked` is set by hand in 2b; 2c sets it from an appointment.
    - Opening the `wa.me` quote does not change the status; the card then offers "Marcar como respondido", as the campaign queue does.
14. **The croqui is a hand-written Canvas 2D with Pointer Events, with no library** (spec: react-konva alone is ~90–100 KiB gz).
    - The artwork is drawn from the visitor's local `File` (`createImageBitmap`) and never fetched back: R2's CORS is `PUT` only and originals are never served (2a ruling 4 supersedes the spec's CORS sentence).
    - After a reload the draft keeps the placement numbers and the upload ids. The croqui asks the visitor to pick the image again before it can redraw or export.
    - The composite PNG is uploaded as a `croqui` media when the visitor leaves the croqui step.
    - Cost if wrong: one extra tap after a reload.
15. **The style step depends on one interface.**
    - It is `fetchStyleWork(slug: string, styleId: string): Promise<StyleWork | null>` in `src/features/intake/styleWork.ts`, the only intake code that asks for filtered posts.
    - Post tagging is being redesigned beyond styles (theme, style, stage), so this function follows whatever the gallery-tagging design settles. Its signature stays, and only its body changes.
    - The generated server ignores an unknown query parameter (`listPublicPosts` binds `cursor` and `limit` only), so `?style=` on today's `main` would return *unfiltered* posts under a style's heading. The function therefore never sends a filter the contract does not have.
    - While `@tp/api-client` has no post filter, it returns `null`. The step then shows the style chips without a grid, plus a "Ver o portfólio" link to `/{slug}` in a new tab; the draft keeps the progress.
    - When the filter lands, Task 7's follow-up is a one-file change plus its test.
16. **The LLM:**
    - Port `llm.Model` in `internal/platform/llm`; Messages API adapter in `internal/adapters/messagesapi`, named for the wire format, following Shield's `backend/internal/agent/messages`; scripted fake in `intake`.
    - `max_tokens` 600, so thinking is never sent. No `temperature`, `top_p` or `top_k`, and the last message is always the user's.
    - Three tools, with `tool_choice` `any`:
      - `ask(text, chips)`, where `chips` names a fixed set (`source`, `first_tattoo`, `cover_up`, `none`) whose labels come from the web's messages;
      - `submit_intake(step-1 fields)`;
      - `decline_request(code)`.
    - **History shape.** Every assistant turn is a tool call, and the Messages API requires the next user message to answer each tool call with a `tool_result` carrying that call's id (Shield's `AddToolResults` does this). So `intake_sessions.messages` stores each assistant tool call with its id, and the next user turn is one user message: the `tool_result` for that id ("shown to the visitor"), then the visitor's text. Task 9 pins it with a two-turn stub test.
    - The chat covers step 1 only (source, referrer, first tattoo, cover-up, idea). **A deviation from the spec**, whose `submit_intake` also carries size, placement, references, budget and availability: those come from the shared screens of steps 2–4. The spec's `request_croqui` is folded in: `submit_intake` moves to step 2.
    - The system prompt carries the studio's locale and rules, but not the spec's studio FAQ: no FAQ field exists yet. It is a field on `intake_rules` when the owner asks for it.
    - The model call runs outside any database transaction: take the slot and read the messages in one transaction, call the model, then record usage and save the messages in another. A 20 s call never holds one of the pool's 20 connections.
    - Chat is on only when `ANTHROPIC_API_KEY` is set and `ANTHROPIC_FIRST` is `"true"`; otherwise `getPublicIntake.chat` is false and the app boots normally (2a ruling 3).
    - Studios whose slug is in `INTAKE_FAKE_CHAT_SLUGS` (default `demo`) always get the fake.
    - Any failure (refusal, empty `max_tokens`, non-2xx, "usage limit"/"credit balance" 400, timeout, budget) → 503 `chat_unavailable`, and the web switches to the form, keeping what the chat filled in.
    - Cost if wrong: a less conversational step 1; the form is unaffected.
17. **Budgets need a global table.**
    - A sum over a FORCE-RLS table cannot see other studios, so `llm_usage` is global, with a `studio_id` column (2d ruling 1, the `client_links.studio_id` precedent) and numbers only, no text.
    - `app_runtime` gets `SELECT, INSERT` only.
    - Before each turn: the studio's UTC-day `cost_micros` sum against `INTAKE_LLM_STUDIO_DAILY_USD`, and the global sum against `INTAKE_LLM_DAILY_USD`.
    - After each call, a row with the outcome, failures included.
    - Cost is tokens × `ANTHROPIC_PRICE_IN_PER_MTOK` / `ANTHROPIC_PRICE_OUT_PER_MTOK`. The defaults are copied from Shield's `internal/app/providers.go` (0.10 and 0.50); Task 9 checks them against Anthropic's pricing page.
    - The app has no Prometheus, so crossing 70% of either budget logs one WARN `llm_budget_70` per day.
    - Concurrent turns can overshoot by a turn each; acceptable.
18. **Bundle gates.**
    - `/$slug/intake` gets its own entry, at its measured first load rounded up to the next 5 KiB.
    - The croqui loads with `import()` when step 2 opens. It is gated as its *own* weight (chunks in its static closure that the intake route's first load does not already load), through a new `lazyOf` field in `tools/check-bundle.ts`, at the measured size rounded up to the next 5 KiB.
    - `/$slug` reaches the intake through a plain `<Link>` and imports no intake code (question 8).
19. **Money is EUR in cents.** `tenants` has no currency, and the pilot is in Portugal; amounts are formatted with `Intl.NumberFormat`. A currency column comes with Stripe (Phase 3).
20. **No marketing consent at intake.** Consent stays the Phase 1 way, per channel with proof, recorded by staff.
    - Cost if wrong: the studio asks each client once.
21. **No health questions anywhere in the intake** (spec ruling 8). There are no health fields; the system prompt forbids health questions; the idea text is free.

## Global Constraints

- Every Phase 1a, 1b, 2a and 2d constraint holds (AGENTS.md §3).
- New tenant tables, all guest **denied**: `intake_rules`, `intake_sessions`, `intakes`, `intake_assets`. New global table: `llm_usage`, `studio_id` column, `SELECT, INSERT` for `app_runtime`.
- Steps, in order:
  - 0, style (optional);
  - 1, idea and triage;
  - 2, placement;
  - 3, size and budget;
  - 4, contact and preferred days;
  - then a summary with "Enviar".
- Views: `front`, `back`, `left`, `right`. Sides: `left`, `right`, `center`.
- Zones (`Zone` enum): `head_neck`, `chest`, `stomach`, `ribs`, `upper_back`, `lower_back`, `shoulder`, `upper_arm`, `forearm`, `hand`, `fingers`, `hip`, `thigh`, `calf`, `ankle_foot`, `other`.
- Field limits, with lengths in runes and control characters refused as for client names:
  - `idea` 1–1000; `referrerName` ≤ 80; `name` 1–80; `availabilityNote` ≤ 200;
  - `widthCm` and `heightCm` 1.0–200.0, one decimal;
  - `preferredDays` ⊆ `mon`…`sun`;
  - `source` is a `clients.source` value;
  - at least one of phone (`contact.NormalizePhone`) and Instagram (`contact.NormalizeInstagram`), unless the visitor is a known client; email optional (`contact.NormalizeEmail`).
- Rules limits: `min_session_cents` 0–1 000 000; `reply_days` NULL or 1–30; excluded styles are active styles of the studio; excluded zones come from the enum.
- Uploads:
  - `reference`: JPEG, PNG or WebP, 1 byte–10 MiB (`10 << 20`), 3 per session;
  - `croqui`: PNG, same size cap, 3 per session;
  - presign TTL 15 min (`media.UploadTTL`).
- Croqui geometry, stored as `jsonb`: `{x, y, scale, rotation, opacity, flipped, artworkMediaId}` (the spec's `artwork`; one of the lead's references), with `x` and `y` in 0–1, `scale` > 0, `rotation` in degrees in [−180, 180), and `opacity` in 0.1–1.
- Chat:
  - a user message is 1–500 runes;
  - at most 12 turns per session and 30 an hour per address;
  - `max_tokens` 600; a 20 s timeout per call.
- Statuses: `new`, `replied`, `booked`, `archived` (ruling 13).
- Draft: `localStorage` key `tp-intake:{slug}`, holding answers, the session token and media ids only (never image data); it expires 7 days after it is written and is deleted on submit.
- Public operations are `accessOpen` and not in `staleTabOps`, because the slug names the studio. Console operations are `accessStaff`, except `updateIntakeRules`, which is `accessOwner`.

## Review Focus

1. **A hard no sent straight to the API**, skipping the web: an excluded style or zone, a cover-up the studio refuses, or a budget under the minimum. The answer is 422 with the code and no `intakes` row; the session survives. Pinned in Task 4 (`TestSubmitDeclinedLeavesNoRow`).
2. **Abuse of the anonymous endpoints.** Each is refused and no object is left behind:
   - a fourth reference;
   - an 11 MiB declaration;
   - a croqui declared as JPEG;
   - a complete for an object that was never sent;
   - another studio's session token;
   - a second submit with the same session.
   
   Pinned in Task 3 (`TestIntakeUploadLimits`, `TestIntakeSessionWrongStudio`) and Task 4 (`TestSubmitOnce`).
3. **A lead's references outlive the sweep, and abandoned uploads do not.** A reference in a lead survives 30 days of sweeps; one in no lead goes after 8 days; neither is ever served by the public media route. Pinned in Task 3 (`TestSweepKeepsIntakeAssets`, `TestIntakeMediaNeverPublic`).
4. **A forwarded personal link.** Whoever holds the cookie sees a first name only, never a phone or a handle. "Não és a Ana?" submits a lead with no `client_id`. Pinned in Task 4 (`TestKnownVisitorPrefill`) and Task 6 (the e2e spec).
5. **The chat breaking mid-conversation:** a credit-balance 400, a refusal, a timeout, or the budget reached on turn 5. The same screen becomes the form with the answers already given, and an `llm_usage` row records the failure. Pinned in Task 10 (`TestChatFailuresFallBack`) and Task 11 (`IntakeChat.test.tsx`).

---

## File map

```
tattoo-platform-api/
  db/migrations/00020_intake.sql  000NN_llm_usage.sql
  db/queries/{intake.sql,llm.sql}  db/queries/media.sql (sweep)
  internal/features/intake/
    rules.go decline.go sessions.go uploads.go submit.go inbox.go quote.go
    jobs.go chat.go prompt.go fakechat.go handler.go  *_test.go
  internal/platform/llm/{llm.go,llmtest/contract.go}
  internal/adapters/messagesapi/{client.go,client_test.go}
  internal/platform/contact/whatsapp.go          # WhatsAppLink, moved from campaigns
  internal/platform/media/media.go               # MaxIntakeBytes
  internal/platform/i18n/templates/new_intake.{html,txt}.tmpl  messages/*.json
  internal/features/portfolio/{intake.go,jobs.go,uploads.go}
  internal/features/insights/signals.go          # RecordIntake
  internal/features/campaigns/render.go          # uses contact.WhatsAppLink
  internal/platform/httpx/{server.go,access.go}  internal/config/config.go
  internal/rlstest/isolation_test.go  cmd/server/main.go  cmd/seed/main.go
tattoo-platform-web/
  apps/web/src/routes/{$slug.intake.tsx,app.intakes.index.tsx,app.intakes.$intakeId.tsx}
  apps/web/src/features/intake/
    IntakePage.tsx steps/{StyleStep,IdeaStep,PlacementStep,SizeBudgetStep,ContactStep,Summary}.tsx
    IntakeChat.tsx useIntakeDraft.ts useIntakeSession.ts useReferenceUploads.ts
    styleWork.ts decline.ts zones.ts
    croqui/{Croqui.tsx,geometry.ts,outlines.ts,gestures.ts,exportPng.ts}
  apps/web/src/features/intakes/{IntakeList,IntakeCard,IntakeRulesForm,NewIntakes}.tsx  intakeQueries.ts
  apps/web/src/lib/storePut.ts                   # the store PUT, out of features/portfolio
  apps/web/src/features/studio/StudioHero.tsx    # the intake link
  apps/web/src/ui/Shell.tsx  apps/web/src/features/home/HomePage.tsx  apps/web/src/routes/app.studio.tsx
  apps/web/messages/{pt-PT,en,es}.json
  apps/web/e2e/{intake.spec.ts,intakes.spec.ts}
  tools/check-bundle.ts
platform/infra (separate repo, Task 12):
  secrets/tattoo/{seal-anthropic.sh,README.md}  apps/tattoo/api/values-production.yaml  docs/llm-haiku-trial.md
```

---

## Slice 1: plain form and lead inbox

### Task 1: Migration, queries and the isolation suite

**Files:**
- Create: `db/migrations/00020_intake.sql`, `db/queries/intake.sql`
- Modify: `db/queries/media.sql`, `internal/rlstest/isolation_test.go`, generated sqlc code, `internal/features/portfolio/*.go` (the `created_by` type change only), `ARCHITECTURE.md` (Data model)

**Interfaces:**
- Produces, in `00020_intake.sql`. Copy the shape of `00017_portfolio.sql`: `ENABLE` + `FORCE`, a `_tenant` policy and a RESTRICTIVE `_guest` policy `USING (app_is_staff()) WITH CHECK (app_is_staff())`.
  - `intake_rules(tenant_id PRIMARY KEY REFERENCES tenants, excluded_style_ids uuid[] NOT NULL DEFAULT '{}', excluded_zones text[] NOT NULL DEFAULT '{}', accepts_cover_ups bool NOT NULL DEFAULT true, min_session_cents int NOT NULL DEFAULT 0 CHECK (… BETWEEN 0 AND 1000000), reply_days smallint CHECK (… BETWEEN 1 AND 30), updated_at)`. A studio without a row has the defaults (2a ruling 2). Grants: `SELECT, INSERT, UPDATE`.
  - `intake_sessions(tenant_id, id, token_hash bytea NOT NULL, reference_uploads smallint NOT NULL DEFAULT 0 CHECK (≤ 3), croqui_uploads smallint NOT NULL DEFAULT 0 CHECK (≤ 3), created_at, expires_at)`, with PK `(tenant_id, id)` and `UNIQUE (tenant_id, token_hash)`. Grants: `SELECT, INSERT, UPDATE, DELETE`.
  - `intakes`:
    - columns:
      - `tenant_id`, `id`;
      - `status text NOT NULL DEFAULT 'new' CHECK (IN ('new','replied','booked','archived'))`;
      - `client_id uuid`, with FK `(tenant_id, client_id)` → `clients ON DELETE CASCADE` (an erased client takes their leads);
      - `name text`, `phone_e164 text`, `instagram_handle text`, `email text`, with the same CHECKs as `clients`;
      - `locale text NOT NULL`;
      - `source text` (the `clients.source` CHECK), `referrer_name text`;
      - `first_tattoo bool`, `cover_up bool NOT NULL DEFAULT false`;
      - `style_id uuid`, with FK → `styles`;
      - `idea text NOT NULL`;
      - `view text NOT NULL`, `zone text NOT NULL`, `side text NOT NULL`;
      - `croqui jsonb`;
      - `width_cm numeric(4,1) NOT NULL`, `height_cm numeric(4,1)`;
      - `budget_max_cents int`, `budget_acknowledged bool NOT NULL`;
      - `preferred_days text[] NOT NULL DEFAULT '{}'`, `availability_note text`;
      - `mode text NOT NULL CHECK (IN ('form','chat'))`;
      - `created_at`, `status_changed_at`, `updated_at`.
    - `CHECK (client_id IS NOT NULL OR (name IS NOT NULL AND (phone_e164 IS NOT NULL OR instagram_handle IS NOT NULL)))`, plus the length CHECKs from Global Constraints.
    - Index `(tenant_id, status, created_at DESC, id DESC)`.
    - Grants: `SELECT, INSERT, UPDATE`.
  - `intake_assets(tenant_id, intake_id, media_id, kind text CHECK (IN ('reference','croqui')), position smallint CHECK (BETWEEN 0 AND 2))`:
    - PK `(tenant_id, intake_id, media_id)`, `UNIQUE (tenant_id, media_id)`;
    - FK `(tenant_id, intake_id)` → `intakes ON DELETE CASCADE`, FK `(tenant_id, media_id)` → `media`.
    - Grants: `SELECT, INSERT`.
  - `media`, all additive:
    - the kind CHECK is replaced to add `reference` and `croqui` (look up the constraint's name with `\d media`);
    - `created_by DROP NOT NULL`;
    - `ADD COLUMN intake_session_id uuid`;
    - `CHECK ((kind IN ('reference','croqui')) = (created_by IS NULL))`;
    - `CHECK ((kind IN ('reference','croqui')) = (intake_session_id IS NOT NULL))`;
    - `CHECK (kind NOT IN ('reference','croqui') OR bytes <= 10485760)`.
  - The image already running reads `created_by` only for media it lists, and no intake media exist before this release, so the change is backward compatible.
- Queries, by the names later tasks use:
  - rules and sessions: `GetIntakeRules`, `UpsertIntakeRules`, `CreateIntakeSession`, `GetIntakeSessionByHash` (also `expires_at > now`), `TakeReferenceSlot` and `TakeCroquiSlot` (the conditional `UPDATE … RETURNING`), `DeleteIntakeSession`, `DeleteExpiredIntakeSessions`;
  - leads: `CreateIntake`, `AddIntakeAsset`, `ListSessionMedia`, `ListIntakes` (keyset by `created_at, id`, `?status`), `CountIntakesByStatus`, `GetIntake` (joins the client's name and contacts, and the style's name), `ListIntakeAssets`, `SetIntakeStatus`, `SetIntakeClient`, `FindClientByContact`, `CreateClientFromIntake`;
  - in `media.sql`, `CreateIntakeMedia`, and `ListSweepableMedia` updated as ruling 5 says.

- [ ] **Step 1: Write the failing tests.**
  - Add a `fixture`, stance denied, for each of the four tables.
  - Guest cases: an active guest reads no row of any of them.
  - `TestIntakeMediaChecks` (owner pool):
    - a `reference` row with a `created_by` → CHECK violation;
    - a `post` row with an `intake_session_id` → violation;
    - a `reference` of 10 MiB + 1 → violation.
- [ ] **Step 2: Run** `go test ./internal/rlstest/`. Expected: FAIL; the meta-test names the four tables.
- [ ] **Step 3: Write the migration and queries; run** `task gen`. Fix the `portfolio` compile errors from `created_by`'s new type, with no change in behaviour.
- [ ] **Step 4: Run** `task migrate && task test && task lint`. Expected: PASS. Also run `task migrate` on a `00019` database that holds media and posts, to prove the migration is additive.
- [ ] **Step 5: Commit** `feat(api): intake tables under RLS and intake kinds on media`.

### Task 2: Intake rules, the public intake config and `intake.Decline`

**Files:**
- Create: `internal/features/intake/{rules.go,decline.go,handler.go,rules_test.go,decline_test.go}`
- Modify: `api/openapi.yaml`, `internal/platform/httpx/{server.go,access.go}`, `cmd/server/main.go`, generated code

**Interfaces:**
- Consumes: Task 1's queries, `styles.Service.ListActive`, `tenancy.Service.PublicStudio`.
- Produces:

  ```go
  package intake

  type Rules struct {
      ExcludedStyleIDs []uuid.UUID
      ExcludedZones    []string
      AcceptsCoverUps  bool
      MinSessionCents  int32
      ReplyDays        *int16
  }
  // Request is what Decline judges: the submitted fields, or a model's tool arguments.
  type Request struct {
      StyleID        *uuid.UUID
      Zone           string
      CoverUp        bool
      BudgetMaxCents *int32 // nil = "ainda não sei"
  }
  // Decline returns the first hard no the request meets, in ruling 8's order; declined is false when none applies.
  func Decline(r Rules, req Request) (code string, declined bool)
  ```

  - OpenAPI:
    - `GET /intake/rules`, `getIntakeRules`, `staff` → `IntakeRules{excludedStyleIds, excludedZones: Zone[], acceptsCoverUps, minSessionCents, replyDays?}`.
    - `PUT /intake/rules`, `updateIntakeRules`, `owner`, the same body → 200. Errors: 422 `invalid_style`, `invalid_zone`, `invalid_minimum`, `invalid_reply_days`.
    - `GET /public/studios/{slug}/intake`, `getPublicIntake`, `open` → `PublicIntake{studioName, locale, styles: [{id, name}] (offered, in catalogue order), excludedZones, acceptsCoverUps, minSessionCents, currency: "EUR", replyDays?, chat: boolean}`. 404 `studio_not_found`.
  - `Zone`, `BodyView` and `BodySide` are schema enums (Global Constraints).
  - `chat` is `false` until Task 10.
  - A `budgetMaxCents` of nil is never `declined_below_minimum`.

- [ ] **Step 1: Write the failing tests.**
  - `TestDecline`, table-driven:
    - excluded style → `declined_style`;
    - `fingers` excluded → `declined_placement`;
    - cover-up refused → `declined_cover_up`;
    - budget 5000 with minimum 8000 → `declined_below_minimum`;
    - budget nil with minimum 8000 → none;
    - style and zone both excluded → `declined_style` (order).
  - `TestRulesDefaultsWithoutRow`: a fresh studio → the Global Constraints defaults.
  - `TestUpdateRules`:
    - an artist → 403;
    - an archived style → `invalid_style`;
    - another studio's style id → `invalid_style`;
    - `knee` → 400 (not in the enum);
    - −1 → `invalid_minimum`;
    - `replyDays` 31 → `invalid_reply_days`.
  - `TestPublicIntakeOffersStyles`: two of ten styles excluded → eight offered, in catalogue order; an unknown slug → 404.
- [ ] **Step 2: Run** `go test ./internal/features/intake/`. Expected: FAIL.
- [ ] **Step 3: Implement**, add the operations to `operationAccess`, and wire `intake.NewService` in `cmd/server/main.go`.
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): intake rules and the public intake config`.

### Task 3: Intake sessions, reference uploads and the sweep

**Files:**
- Create: `internal/features/intake/{sessions.go,uploads.go,jobs.go,sessions_test.go,uploads_test.go}`, `internal/features/portfolio/intake.go`
- Modify: `internal/features/portfolio/{jobs.go,jobs_test.go}`, `internal/platform/media/media.go` (`MaxIntakeBytes = 10 << 20`), `api/openapi.yaml`, `internal/platform/httpx/access.go`, `cmd/server/main.go`, generated code

**Interfaces:**
- Consumes: Task 1, `token.New`, `ratelimit.New`, `clientip.Bucket`.
- Produces:

  ```go
  package portfolio
  // CreateIntakeUpload presigns an anonymous upload of kind reference or croqui for an
  // intake session, under rls.System(tenantID). Limits: Global Constraints.
  func (s *Service) CreateIntakeUpload(ctx context.Context, tenantID, sessionID uuid.UUID, kind, contentType string, size int64) (Upload, error)
  // CompleteIntakeUpload is Complete for a media of that session; another session's → ErrNotFound.
  func (s *Service) CompleteIntakeUpload(ctx context.Context, tenantID, sessionID, mediaID uuid.UUID) (Media, error)
  ```

  ```go
  package intake
  type Upload struct { MediaID uuid.UUID; URL string; Headers map[string]string; ExpiresAt time.Time }
  type Uploads interface { // adapter over *portfolio.Service in cmd/server
      Create(ctx context.Context, tenantID, sessionID uuid.UUID, kind, contentType string, size int64) (Upload, error)
      Complete(ctx context.Context, tenantID, sessionID, mediaID uuid.UUID) (state string, err error)
  }
  var ErrSessionInvalid = errors.New("intake: session unknown or expired")
  // session resolves the X-Tp-Intake header for the slug's studio.
  func (s *Service) session(ctx context.Context, studioID uuid.UUID, raw string) (sessionID uuid.UUID, err error)
  ```

  - OpenAPI, all `open`, with the session in header `X-Tp-Intake`:
    - `POST /public/studios/{slug}/intake/sessions`, `startIntakeSession` → 201 `{token, expiresAt}`. 429 `too_many_sessions`.
    - `POST /public/studios/{slug}/intake/uploads`, `createIntakeUpload`, body `{kind: reference|croqui, contentType, bytes}` → 201 `MediaUpload` (2a's schema). Errors:
      - 422 `invalid_media_type`, `invalid_media_size`;
      - 429 `too_many_uploads`;
      - 401 `intake_session_invalid`;
      - 503 `uploads_unavailable`.
    - `POST /public/studios/{slug}/intake/uploads/{mediaId}/complete`, `completeIntakeUpload` → 202 `{state}`. Errors: 422 `upload_incomplete`, 404 `media_not_found`, 401 `intake_session_invalid`.
  - Sweep:
    - `portfolio.SweepMedia` gets ruling 5's clauses;
    - `intake.SweepSessionsArgs{TenantID}` deletes expired sessions;
    - `intake.SweepAllTenantsArgs{}` runs daily at 03:30 UTC, fanned out as `portfolio.SweepAllTenantsArgs` is;
    - `intake.PeriodicJobs()`.

- [ ] **Step 1: Write the failing tests** (disk store in `t.TempDir()`, `jobstest`, and assert how many jobs were worked).
  - `TestStartSessionRateLimited`: the 11th session from one bucket within an hour → 429; another bucket → 201.
  - `TestIntakeUploadLimits`:
    - the fourth reference → 429 `too_many_uploads`;
    - 10 MiB + 1 → `invalid_media_size`;
    - a `croqui` as `image/jpeg` → `invalid_media_type`;
    - the disabled store → 503;
    - a complete before the PUT → `upload_incomplete`.
  - `TestIntakeSessionWrongStudio`: studio A's token on studio B's slug → 401; an expired token → the same 401 body.
  - `TestIntakeUploadVariants`: a completed reference → `make_media_variants` worked once → `ready`, with variants. A staff member's `getMediaFile` serves it.
  - `TestIntakeMediaNeverPublic`: that ready reference → 404 on `getPublicMedia` for every width.
  - `TestSweepKeepsIntakeAssets`:
    - a reference in an `intake_assets` row, created 30 days ago → kept;
    - one in no lead, 9 days old → deleted with its objects;
    - one in no lead, 2 days old → kept;
    - 2a's post, logo and cover cases → unchanged.
  - `TestSweepSessions`: an expired session row → gone; a live one → kept.
- [ ] **Step 2: Run** `go test ./internal/features/intake/ ./internal/features/portfolio/`. Expected: FAIL.
- [ ] **Step 3: Implement**, add the operations to `operationAccess`, and register the workers and periodic job.
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): anonymous intake sessions and reference uploads on the media flow`.

### Task 4: Submitting an intake

**Files:**
- Create: `internal/features/intake/{submit.go,submit_test.go}`, `internal/platform/i18n/templates/new_intake.{html,txt}.tmpl`
- Modify: `internal/features/intake/jobs.go`, `internal/features/insights/signals.go` (`RecordIntake`), `internal/platform/i18n/messages/*.json`, `api/openapi.yaml`, `internal/platform/httpx/access.go`, `cmd/server/main.go`, generated code

**Interfaces:**
- Consumes: Tasks 1–3, `insights.Service.Known`.
- Produces:

  ```go
  package intake
  type Visitors interface { // insights.Service implements it
      Known(ctx context.Context, studioID uuid.UUID, cookie string) (clientID uuid.UUID, firstName string, known, consented bool, err error)
      RecordIntake(ctx context.Context, studioID, clientID uuid.UUID) error // inserts today's intake signal
  }
  type NotifyNewIntakeArgs struct{ TenantID, IntakeID uuid.UUID } // kind notify_new_intake, queue email
  ```

  - `POST /public/studios/{slug}/intakes`, `submitIntake`, `open`, header `X-Tp-Intake`.
    - Body `SubmitIntake`:
      - `styleId?`, `source`, `referrerName?`, `firstTattoo?`, `coverUp`, `idea`;
      - `placement{view, zone, side}`, `croqui?{x, y, scale, rotation, opacity, flipped, artworkMediaId}`, `croquiMediaId?` (`artworkMediaId` must be one of `referenceMediaIds`, else `invalid_placement`);
      - `widthCm`, `heightCm?`, `referenceMediaIds` (0–3);
      - `budgetMaxCents?`, `budgetAcknowledged`;
      - `asKnownClient`, `name?`, `phone?`, `instagram?`, `email?`;
      - `preferredDays`, `availabilityNote?`, `locale`, `mode: form|chat`.
    - 201 `{replyDays?}`. No id is returned to the visitor.
    - Errors:
      - 422: `invalid_style` (not offered), `invalid_idea`, `invalid_placement`, `invalid_size`, `invalid_budget`, `minimum_not_acknowledged` (minimum > 0 and not acknowledged), `invalid_name`, `invalid_phone`, `invalid_instagram`, `invalid_email`, `contact_required`, `reference_not_found` (not this session's, or never completed);
      - 422 with the four `declined_*` codes (ruling 8);
      - 401 `intake_session_invalid`;
      - 429 `too_many_intakes`.
  - The transaction:
    - insert the intake and its assets;
    - delete the session (in slice 2 its chat messages go with it);
    - enqueue `notify_new_intake`.
  - `submitIntake` declares the `tp_c` cookie as an OpenAPI cookie parameter (`VisitorCookie`), as `votePublicPoll` does (`polls/handler.go`, `cookieValue`).
  - `asKnownClient` with no live `tp_c` → `contact_required`, unless the contact fields are present (they are then used, with no `client_id`).
  - The `notify_new_intake` worker opens `rls.System(args.TenantID)`, reads the intake and the studio's owners (`ListStudioMembers`, role `owner`), and sends `new_intake` in the studio's `default_locale`, with ruling 11's content. A retry after a partial send mails the owners already reached again. That is accepted, as for campaigns: studios have one or two owners.

- [ ] **Step 1: Write the failing tests.**
  - `TestSubmitCreatesLead`: a full form submit → one `intakes` row `new`, two `intake_assets`, the session gone, and one `notify_new_intake` worked. The outbox has one mail per owner, with neither the phone nor the idea text in it.
  - `TestSubmitDeclinedLeavesNoRow`: each `declined_*` case → 422 with its code, zero `intakes` rows, zero jobs, and the session still valid.
  - `TestSubmitOnce`: the same session twice → 201, then 401.
  - `TestSubmitValidates`:
    - an idea of 1001 runes;
    - `widthCm` 0 and 200.1;
    - neither phone nor Instagram;
    - a reference from another session;
    - a style not offered;
    - minimum 8000 without the acknowledgement.
    
    Each gets its code.
  - `TestKnownVisitorPrefill`:
    - with a live `tp_c` and `asKnownClient` → `client_id` set, contacts NULL;
    - with insights consent → one `intake` signal;
    - without consent → none;
    - a revoked link → `contact_required`;
    - `asKnownClient: false` with contacts → `client_id` NULL.
  - `TestSubmitRateLimited`: the 6th submit from one bucket within an hour → 429.
- [ ] **Step 2: Run** `go test ./internal/features/intake/`. Expected: FAIL.
- [ ] **Step 3: Implement**; wire `insightsSvc` as `intake.Visitors` in `cmd/server/main.go`.
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): submit an intake as a lead, with hard no's and the new-lead mail`.

### Task 5: The lead inbox API, the `wa.me` quote and lead → client

**Files:**
- Create: `internal/features/intake/{inbox.go,quote.go,inbox_test.go,quote_test.go}`, `internal/platform/contact/whatsapp.go` (+ test)
- Modify: `internal/features/campaigns/render.go` (use `contact.WhatsAppLink`; delete `whatsAppLink`, and move `TestWhatsAppLink`), `internal/platform/i18n/messages/*.json`, `api/openapi.yaml`, `internal/platform/httpx/access.go`, generated code

**Interfaces:**
- Produces:
  - `func WhatsAppLink(phoneE164, text string) string` in `contact`, with the same output as today's `campaigns.whatsAppLink`.
  - Console operations, all `staff`, studio-scoped:
    - `GET /intakes`, `listIntakes` (`?status=&cursor=&limit=`) → `{items: IntakeSummary[], counts: {new, replied, booked, archived}, nextCursor?}`. `IntakeSummary` is `{id, status, name, styleName?, zone, widthCm, createdAt, thumbnail?: MediaRef}`, where `thumbnail` is the croqui or else the first reference.
    - `GET /intakes/{intakeId}`, `getIntake` → `Intake`:
      - every field;
      - `client?: {id, name}`;
      - `references: MediaRef[]` and `croqui?: MediaRef`, with console sources;
      - `quote: {text, whatsappUrl?, instagramUrl?}`.
    - `POST /intakes/{intakeId}/status`, `setIntakeStatus`, body `{status}` → `Intake`. 409 `invalid_transition` (ruling 13).
    - `POST /intakes/{intakeId}/client`, `convertIntake` → `{clientId, created}` (ruling 12).
    - Errors: 404 `intake_not_found`.
  - `quote.text`:
    - the message `intake_quote` in the studio's `default_locale`, with `{first}`, `{zone}` (localised) and `{size}` (`~14 cm`, or `~14 × 6 cm`): "Olá Mariana! Vi o teu pedido e o croqui para o antebraço (~14 cm)…";
    - `whatsappUrl` when there is a phone (the lead's, or its client's);
    - `instagramUrl` (`https://instagram.com/{handle}`) when there is only a handle, and the web then offers "Copiar texto".

- [ ] **Step 1: Write the failing tests.**
  - `TestWhatsAppLink` (moved, unchanged).
  - `TestQuote`:
    - pt-PT text with a localised zone and `~14 × 6 cm`;
    - a phone lead → `whatsappUrl`, URL-encoded with `%20`;
    - a handle-only lead → `instagramUrl` and no `whatsappUrl`;
    - a known-client lead takes the client's phone.
  - `TestStatusTransitions`: the full table of ruling 13, each allowed and refused pair.
  - `TestConvertIntake`:
    - no match → a client created with the lead's source and locale, `created: true`;
    - a client with the same email → linked, `created: false`;
    - the same phone → linked;
    - a second convert → the same `clientId`, `created: false`;
    - another studio's client with the same phone → not matched.
  - `TestListIntakes`: the counts per status, newest first, the cursor over 30 leads, and `?status=archived`.
  - `TestGuestSeesNoIntakes`: an active guest → 403 `forbidden_for_guest` on all four operations.
- [ ] **Step 2: Run** `go test ./internal/features/intake/ ./internal/platform/contact/ ./internal/features/campaigns/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): lead inbox, wa.me quote and lead to client`.

### Task 6: The public intake form

**Files:**
- Create:
  - `src/routes/$slug.intake.tsx`;
  - `src/features/intake/{IntakePage,steps/IdeaStep,steps/PlacementStep,steps/SizeBudgetStep,steps/ContactStep,steps/Summary}.tsx`;
  - `src/features/intake/{useIntakeDraft,useIntakeSession,useReferenceUploads,decline,zones}.ts` and their tests;
  - `src/lib/storePut.ts`;
  - `e2e/intake.spec.ts`.
- Modify: `src/features/portfolio/uploadSteps.ts` (import the PUT from `src/lib/storePut.ts`), `src/features/studio/StudioHero.tsx` (one link, "Pedir orçamento"), `messages/{pt-PT,en,es}.json`, `tools/check-bundle.ts`

**Interfaces:**
- Consumes: `getPublicIntake`, `startIntakeSession`, `createIntakeUpload`, `completeIntakeUpload`, `submitIntake` and `getVisitor`, through `@tp/api-client`.
- Produces:
  - `useIntakeDraft(slug)` → `{draft, update(patch), clear()}`, stored per Global Constraints. A draft older than 7 days is discarded on load.
  - `useIntakeSession(slug)` → `{token, ensure(): Promise<string>}`. It starts a session on first need and starts a new one on a 401.
  - `useReferenceUploads(slug, session)` → `{add(files), items, remove(id)}`:
    - at most 3 files; `accept="image/jpeg,image/png,image/webp"`;
    - over 10 MiB is refused in the browser with the API's message;
    - previews are `URL.createObjectURL` of the local file, never fetched;
    - it uses `storePut`.
  - `declineFor(rules, answers)` mirrors `intake.Decline`. The decline screen says no politely, names the reason in plain words, and has a link back to `/{slug}`.
  - The steps are shadcn controls only:
    - `IdeaStep`:
      - `source` chips from the `clients.source` values (shadcn `ToggleGroup`);
      - first tattoo yes/no;
      - cover-up yes/no;
      - idea `TextArea` with a counter to 1000;
      - reference uploader.
    - `PlacementStep`: view (4 toggles), zone (`Select`, zones of that view), side.
    - `SizeBudgetStep`:
      - width and height in cm (numeric `TextField`, `inputmode="decimal"`, height optional);
      - the minimum line and its checkbox (question 2);
      - budget chips.
    - `ContactStep`: name, WhatsApp (`autocomplete="tel"`), Instagram (with an `@` prefix), email (optional), preferred days, a note. A known visitor gets ruling 10.
    - `Summary`: every answer with an edit link per step; "Enviar"; then the confirmation, with `replyDays` if set.
  - The AI disclosure is not shown in slice 1 (there is no AI).
  - `check-bundle.ts`: a new entry `/$slug/intake (public)` with a budget of the measured size, rounded up to the next 5 KiB. `/$slug` stays within its gate (question 8).

- [ ] **Step 1: Write the failing tests.**
  - Vitest:
    - `useIntakeDraft`: the expiry at 7 days; `clear` on submit; no `data:` or `blob:` string is ever written.
    - `declineFor`: the same table as `TestDecline`.
    - `useReferenceUploads`: a fourth file is refused; an 11 MiB file is refused before any request.
  - Playwright `intake.spec.ts`, at 390×844 against the seeded demo studio:
    - fill every step, upload two generated images, submit → the confirmation, and the lead is in `listIntakes` for the signed-in owner (the `/app/intakes` screen is Task 8);
    - reload at step 3 → the answers are kept;
    - pick a zone the seed excludes (`fingers`) → the decline screen at step 2;
    - open the demo client's personal link, then the intake → "Olá …", no contact fields, submit → the lead links to that client;
    - axe: no serious or critical violations, in light and dark.
- [ ] **Step 2: Run** `vp test` and `vp run web#e2e -- intake`. Expected: FAIL.
- [ ] **Step 3: Implement**, with messages in the three locales. Seed (`cmd/seed/main.go`): the demo studio's rules exclude `fingers` and set a minimum of 6000, through the service. On the owner pool, `task seed` also deletes the demo studio's intakes and sessions and resets its rules to those values, as it resets VIP and campaign state (AGENTS.md §6, "Counting on the demo studio's numbers"). `intake.spec.ts` and `intakes.spec.ts` reseed before each test, as `campaigns.spec.ts` does, so counts like "the badge shows 1" hold.
- [ ] **Step 4: Run** `vp run ready` and the e2e suite. Expected: PASS, and the bundle report within its gates.
- [ ] **Step 5: Commit** `feat(web): the public intake form`.

### Task 7: The style step

**Files:**
- Create: `src/features/intake/{steps/StyleStep.tsx,styleWork.ts,styleWork.test.ts,StyleStep.test.tsx}`
- Modify: `src/features/intake/IntakePage.tsx`, `messages/*.json`, `e2e/intake.spec.ts`

**Interfaces:**
- Consumes: `PublicIntake.styles` (Task 2), and the post filter through `fetchStyleWork` only (ruling 15).
- Produces:

  ```ts
  export interface StyleWork { posts: PublicPost[] } // at most 6, newest first
  /** The studio's published work in one style, or null while the contract has no post filter. */
  export function fetchStyleWork(slug: string, styleId: string): Promise<StyleWork | null>;
  ```

  - Step 0 shows:
    - the offered styles as chips;
    - a choice opens up to 6 of its posts, using `features/studio/StudioImage.tsx` (public code), each linking to its post page in a new tab;
    - "É isto que quero" (sets `styleId`, then on to step 1), "Escolher outro", and "Ainda não sei" (`styleId` stays null).
  - With `null` from `fetchStyleWork`, the step is the chips plus "Ver o portfólio" (`/{slug}`, new tab).
  - With an empty list: "Ainda não há trabalhos neste estilo", and the same buttons.
  - Write the body that matches `@tp/api-client` *at implementation time*:
    - if `listPublicPosts` has no filter parameter, it returns `null` and makes no request;
    - if 2d Task 9, or the tagging redesign that replaces it, has merged, it calls that filter;
    - the test file holds both cases' expectations, and the one that does not apply is skipped with a comment naming the contract change that enables it.

- [ ] **Step 1: Write the failing tests.**
  - `StyleStep.test.tsx`:
    - chips render the offered styles only;
    - confirming sets `styleId`; "Ainda não sei" leaves it null;
    - `fetchStyleWork` returning `null` shows the portfolio link and no grid;
    - returning 0 posts shows the empty line.
  - `styleWork.test.ts`: against a mocked client, the filter value is passed as the contract names it, or no request is made at all when the contract has none.
  - e2e: the style step appears before step 1.
- [ ] **Step 2: Run** `vp test`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `vp run ready` and `vp run web#e2e -- intake`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): intake style step behind fetchStyleWork`.

### Task 7b: Each studio's own budget buttons and privacy text

Owner, 2026-12-22, on the budget buttons and the contact step's privacy line: "this should be individual per client". Read as: per studio (the platform's client). Not in the original plan; runs after Task 7 and before Task 8, whose IntakeRulesForm edits both.

**Data** (`00020_intake.sql`, unreleased; apply the same change by hand to the local tattoo_intake database), on `intake_rules`:
- `budget_options_cents int[] NOT NULL DEFAULT '{}'`: empty, or 2 to 4 amounts.
- `privacy_text text`: NULL, or 1 to 5000 runes; line breaks allowed (normalised to LF), other control characters refused.

**API**
- `IntakeRules`, `IntakeRulesInput` and `PublicIntake` gain `budgetOptionsCents: int[]` and `privacyText?`.
- `updateIntakeRules` stays owner only. New 422 codes:
  - `invalid_budget_options`: not empty and not 2 to 4 values, not strictly ascending, a value <= 0 or over 10 000 000, or one below `minSessionCents`;
  - `invalid_privacy_text`.
- Submitting is unchanged: `budgetMaxCents` is any amount, and `declined_below_minimum` still guards the minimum.

**Public form**
- Budget chips: the studio's own amounts when set; otherwise today's defaults (minimum x1, x2, x4; or 100, 200 and 400 EUR with no minimum). "Mais" and "Ainda nao sei" always follow.
- Contact step: the line already names the studio ("{studio} recebe estes dados para responder ao teu pedido.", fixed in 87a209e; do not add "O estúdio" back). When `privacyText` is set, a "Privacidade" button beside it opens the studio's text in the existing dialog primitive: plain text, line breaks kept, never HTML. When it is not set, there is no button. No new route.
- A known visitor, who has no contact fields, sees the line and the button too.

**Seed:** the demo studio gets its own amounts (80, 150, 300 and 600 EUR) and a short demo privacy text, through the service.

**Tests**
- Go: defaults without a row; each invalid case; raising the minimum above an option is `invalid_budget_options`; studio A's text and amounts never appear on studio B's `getPublicIntake`; CRLF normalised; NULL slices as in TestIntakeNilSlices.
- Web: chips from the studio's amounts and from both defaults; the dialog shows text holding `<b>` literally; no button without a text; e2e with axe in both modes.

Commit: `feat: each studio's own budget amounts and privacy text in the intake`.

### Task 8: The console inbox, the lead card and the intake rules

**Files:**
- Create: `src/routes/{app.intakes.index.tsx,app.intakes.$intakeId.tsx}`, `src/features/intakes/{IntakeList,IntakeCard,IntakeRulesForm,NewIntakes}.tsx`, `src/features/intakes/intakeQueries.ts`, `e2e/intakes.spec.ts`
- Modify: `src/ui/Shell.tsx` (a "Pedidos" item after Início, with the `new` count as a `Badge`), `src/features/home/HomePage.tsx` (`NewIntakes` above the posts strip, as the 2a plan's Task 10 foresaw), `src/routes/app.studio.tsx` (an intake-rules section, owner only), `messages/*.json`

**Interfaces:**
- Consumes: Task 5's operations, and `getIntakeRules` and `updateIntakeRules`.
- Produces:
  - `IntakeList`:
    - a status filter (`ToggleGroup`: Novos, Respondidos, Marcados, Arquivados, each with its count);
    - rows per DESIGN.md §8: thumbnail, name, style · zone · `~14 cm`, age;
    - empty state "Os pedidos aparecem aqui." with a link "Ver o formulário" to `/{slug}/intake`.
  - `IntakeCard`:
    - the croqui beside the references (`srcset` from `MediaRef.sources`);
    - zone, size, style; name, source, and first tattoo or returning;
    - idea, budget, preferred days.
    - Its one primary action is "Responder no WhatsApp" (`whatsappUrl`, new tab), or "Abrir Instagram" plus "Copiar texto". After it come "Marcar como respondido", "Marcado", "Arquivar"/"Repor", and "Criar cliente" (or "Ver cliente" once linked).
  - `IntakeRulesForm`: excluded styles (checkboxes from the catalogue), excluded zones (checkboxes), cover-ups (a switch done as a `Checkbox`), minimum session (€, `inputmode="decimal"`, stored in cents), reply days (optional).
  - `/app` stays within 200 KiB; the inbox routes are lazy.

- [ ] **Step 1: Write the failing tests.**
  - Vitest: `IntakeCard` with a handle-only lead shows "Copiar texto" and no WhatsApp button; a converted lead shows "Ver cliente".
  - Playwright `intakes.spec.ts`, at phone and desktop sizes:
    - submit an intake through the API;
    - sign in as the demo owner: the nav badge shows 1;
    - open the card: references and the quote button, whose `href` starts with `https://wa.me/`;
    - mark replied → it leaves "Novos";
    - "Criar cliente" → the client page opens with the lead's name;
    - the owner sets a minimum and excludes `ribs` in `/app/studio`, and `/{slug}/intake` then declines `ribs`;
    - an artist opening `/app/studio` gets its existing owner-only forbidden state;
    - axe in both modes.
- [ ] **Step 2: Run** `vp test` and `vp run web#e2e -- intakes`. Expected: FAIL.
- [ ] **Step 3: Implement**, then take screenshots of the inbox, a card and the home page at 390 px and 1280 px into `.superpowers/sdd/phase-2b/screens/` for the owner's verdict (DESIGN.md: agents draft, the owner decides).
- [ ] **Step 4: Run** `vp run ready`, `task test` and the e2e suite. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): lead inbox, lead card and intake rules in the console`. The PR body shows the screenshots. **Slice 1 can merge here.**

## Slice 2: the Haiku chat and `llm_usage`

### Task 9: `llm_usage`, budgets and the Messages API adapter

**Files:**
- Create: `db/migrations/000NN_llm_usage.sql`, `db/queries/llm.sql`, `internal/platform/llm/{llm.go,llmtest/contract.go}`, `internal/adapters/messagesapi/{client.go,client_test.go}`, `internal/features/intake/{budget.go,budget_test.go,fakechat.go,fakechat_test.go}`
- Modify: `internal/config/config.go`, `README.md` (env table), `go.mod`, `internal/rlstest/isolation_test.go` (privileges test), `AGENTS.md` (§3 global-table list gains `llm_usage`; §4 gains `llm` and `adapters/messagesapi`)

**Interfaces:**
- Produces:
  - `000NN_llm_usage.sql`:
    - `llm_usage(id uuid PK, studio_id uuid NOT NULL REFERENCES tenants, day date NOT NULL, model text NOT NULL, input_tokens int NOT NULL, output_tokens int NOT NULL, cost_micros bigint NOT NULL, outcome text NOT NULL CHECK (IN ('ok','refusal','empty','error','out_of_credits','timeout')), created_at)`, with an index `(day, studio_id)`, `REVOKE ALL`, then `GRANT SELECT, INSERT` to `app_runtime`;
    - `ALTER TABLE intake_sessions ADD COLUMN messages jsonb, ADD COLUMN turns smallint NOT NULL DEFAULT 0 CHECK (turns <= 12), ADD COLUMN last_turn_at timestamptz`.
  - Queries: `InsertLLMUsage`, `SumLLMCostForStudioDay`, `SumLLMCostForDay` (both through `Global`), `TakeChatTurn` (conditional `UPDATE … turns = turns + 1 WHERE turns < 12 RETURNING messages`), `SaveChatMessages`, `ClearChatMessages`, `ClearStaleChatMessages` (`last_turn_at` older than 24 h).

  ```go
  package llm
  type ToolCall struct { ID, Name string; Input json.RawMessage }
  type ToolResult struct { CallID, Content string }
  // Message is one turn. An assistant turn has Text and/or ToolCall; a user turn has
  // ToolResult (answering the previous assistant ToolCall) and/or Text (ruling 16).
  type Message struct { Role string; Text string; ToolCall *ToolCall; ToolResult *ToolResult } // Role "user"|"assistant"
  type Tool struct { Name, Description string; Schema json.RawMessage }
  type Request struct { System string; Messages []Message; Tools []Tool; ForceTool bool; MaxTokens int }
  type Usage struct { InputTokens, OutputTokens int }
  type Response struct { Text string; ToolCall *ToolCall; Usage Usage }
  type Model interface { Complete(ctx context.Context, r Request) (Response, error) }
  var ErrOutOfCredits, ErrRefused, ErrEmpty = errors.New("llm: out of credits"), errors.New("llm: refused"), errors.New("llm: empty reply")
  ```

  - `messagesapi.New(Options{APIKey, BaseURL, Model, Effort string; Thinking string}) *Client` implements `llm.Model`. It follows Shield's `backend/internal/agent/messages/messages.go`: its stop-reason switch, its `usage` mapping, its error classification and its no-long-waits middleware.
    - It never sends `temperature`, `top_p` or `top_k`, and never ends on an assistant message.
    - It sends thinking only when `MaxTokens` ≥ 1024 and `Thinking` is not `disabled`.
    - It maps `ForceTool` to `tool_choice: {type: "any"}`. **Check `tool_choice` and stop reasons against the Messages API docs** (the `claude-api` skill or the platform docs) before writing the adapter. If forcing a tool is refused with thinking off on Haiku 5.5, send `auto` and treat a plain-text reply as `ask` with no chips.
  - Config, with `caarlos0/env` (this service stays on it):
    - the shared `ANTHROPIC_*` names (`API_KEY`, `BASE_URL` for stubs only, `FIRST`, `MODEL` default `claude-haiku-5-5`, `EFFORT` default `low`, `THINKING` default `adaptive`);
    - `ANTHROPIC_PRICE_IN_PER_MTOK` 0.10 and `ANTHROPIC_PRICE_OUT_PER_MTOK` 0.50 (ruling 17);
    - `INTAKE_LLM_STUDIO_DAILY_USD` 0.25, `INTAKE_LLM_DAILY_USD` 1.00, `INTAKE_FAKE_CHAT_SLUGS` `demo`.
  - `intake.Budget`:
    - `Allow(ctx, studioID) (bool, error)` (both sums against both caps);
    - `Record(ctx, studioID uuid.UUID, model string, u llm.Usage, outcome string) error`, which logs the once-a-day WARN `llm_budget_70`.
  - `intake.FakeChat` implements `llm.Model` as a scripted dialogue. It asks source, first tattoo, cover-up and idea, in order, with the matching chip sets, then calls `submit_intake` with the answers given.

- [ ] **Step 1: Write the failing tests.**
  - `llmtest.RunContract(t, newModel)`, run on `FakeChat` and on `messagesapi` against a stub server: a reply is text or one tool call; `Usage` is non-zero; a cancelled context returns promptly.
  - `TestRequestBody` (stub records the JSON):
    - none of `temperature`, `top_p`, `top_k`;
    - no `thinking` at `MaxTokens` 600;
    - `thinking` present at 2048;
    - the last message is `user`;
    - the model is `claude-haiku-5-5`.
  - `TestTwoTurnHistory`: the stub rejects (400) any request where an assistant `tool_use` is not answered by a `tool_result` with its id in the next user message, as the real API does. A two-turn exchange through `messagesapi` (turn 1 → `ask` tool call; turn 2 → the user's answer) succeeds, and the second request body has the `tool_result` block before the text.
  - `TestErrorClasses`:
    - a 400 whose body mentions "credit balance" → `ErrOutOfCredits`, and "usage limit" → the same;
    - `stop_reason: refusal` → `ErrRefused`;
    - `max_tokens` with no content → `ErrEmpty`;
    - 529 → an error that is not one of those three.
  - `TestBudget`:
    - studio A at $0.25 today → `Allow` false for A, true for B;
    - the global sum at $1.00 → false for all;
    - yesterday's spend does not count;
    - crossing 70% logs one WARN, and a second crossing the same day logs none.
  - `TestLLMUsagePrivileges`: `app_runtime` inserts and selects; `UPDATE` and `DELETE` → 42501.
  - `TestConfigChatOff`: the key unset, or `ANTHROPIC_FIRST` not `"true"`, → no real model built, and the server boots.
- [ ] **Step 2: Run** `go test ./internal/platform/llm/... ./internal/adapters/... ./internal/features/intake/ ./internal/rlstest/`. Expected: FAIL.
- [ ] **Step 3: Implement.** `go get github.com/anthropics/anthropic-sdk-go`. Check the two price defaults against Anthropic's pricing page and note the date in a comment.
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): llm_usage budgets and a Messages API adapter`.

### Task 10: The chat endpoint

**Files:**
- Create: `internal/features/intake/{chat.go,prompt.go,chat_test.go,prompt_test.go}`
- Modify: `internal/features/intake/{rules.go,submit.go,jobs.go}`, `api/openapi.yaml`, `internal/platform/httpx/access.go`, `cmd/server/main.go`, generated code

**Interfaces:**
- Consumes: Task 9, `intake.Decline`.
- Produces:
  - `POST /public/studios/{slug}/intake/chat`, `sendIntakeChat`, `open`, header `X-Tp-Intake`, body `{message}` → 200 `ChatTurn{reply, chips: none|source|first_tattoo|cover_up, fields?: IntakeIdea, declined?: string}`.
    - `IntakeIdea` is `{source?, referrerName?, firstTattoo?, coverUp?, idea?}`.
    - Errors:
      - 503 `chat_unavailable`: chat off, budget reached, or any `llm` error, recorded with its outcome;
      - 429 `too_many_turns`: 12 per session, or 30 an hour per address;
      - 422 `invalid_message`;
      - 401 `intake_session_invalid`.
  - Each turn:
    - take a turn slot;
    - check the budget;
    - append the user message to `intake_sessions.messages`;
    - call the model (studio's slug in `INTAKE_FAKE_CHAT_SLUGS` → `FakeChat`) with a 20 s timeout and `MaxTokens` 600;
    - record `llm_usage`;
    - save the messages.
  - Tool handling:
    - `submit_intake` → `fields`, validated with the submit's step-1 rules (an invalid field is dropped, and the form asks for it);
    - `decline_request` → `declined`, only when `intake.Decline` on the fields so far agrees; the messages are then cleared.
  - `prompt.go`: `systemPrompt(studio, rules, styles, locale) string`. It holds the AI disclosure line, the studio's name, the offered styles and the hard no's, and it forbids health questions, prices beyond the minimum, and booking promises. It is a Go `text/template` per locale, under `internal/platform/i18n/templates/intake_system.txt.tmpl`.
  - `getPublicIntake.chat` becomes true when the studio would get a model (real or fake) and `Budget.Allow` holds.
  - `submitIntake` and the daily sweep clear `messages` (ruling 3).

- [ ] **Step 1: Write the failing tests** (`FakeChat`, plus a stub-server `messagesapi` for the failure cases).
  - `TestChatHappyPath`: four turns with the fake → `fields` complete on the fourth; four `llm_usage` rows, `ok`.
  - `TestChatFailuresFallBack`:
    - a credit-balance 400 → 503 `chat_unavailable` and one row `out_of_credits`;
    - a refusal → `refusal`;
    - a stub that sleeps 25 s → `timeout`, answered within 21 s;
    - the studio's budget reached → 503 and no model call;
    - in every case the session is still valid for `submitIntake`.
  - `TestChatTurnCap`: the 13th turn → 429 `too_many_turns`.
  - `TestChatDecline`:
    - the model declines a cover-up at a studio that accepts them → no `declined` (the server disagrees);
    - at a studio that refuses them → `declined_cover_up`, and `messages` is NULL.
  - `TestNoTranscriptKept`: after a submit, no row in any table holds the chat text (search `intakes`, `intake_sessions`, `llm_usage` and `river_job` for a marker string).
  - `TestSystemPrompt`: it names the excluded styles and zones, holds the disclosure, and has the "no health questions" line, in each locale.
  - `TestPublicIntakeChatFlag`: key unset → `chat: false`; the demo slug with the key unset → `chat: true` (fake).
- [ ] **Step 2: Run** `go test ./internal/features/intake/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): intake chat on step 1 with budgets and a form fallback`.

### Task 11: The chat in the web

**Files:**
- Create: `src/features/intake/{IntakeChat.tsx,IntakeChat.test.tsx}`
- Modify: `src/features/intake/{IntakePage.tsx,steps/IdeaStep.tsx}`, `messages/*.json`, `e2e/intake.spec.ts`

**Interfaces:**
- Consumes: `sendIntakeChat`, `PublicIntake.chat`.
- Produces:
  - When `chat` is true, step 1 opens as `IntakeChat`:
    - the disclosure "Estás a falar com um assistente de IA do {studio}. Podes usar o formulário a qualquer momento.", always visible at the top;
    - bubbles; chips by chip set (labels from messages);
    - a `TextField` with a send `Button`;
    - a "Usar o formulário" link.
  - `fields` fill the draft and move to step 2.
  - 503 or 429 switch to `IdeaStep` with the fields gathered so far, and the line "O assistente não está disponível; continua aqui."
  - `declined` shows the decline screen.
  - The chat code is a lazy chunk, loaded only when `chat` is true, so it does not count in `/$slug/intake`'s first load.

- [ ] **Step 1: Write the failing tests.**
  - Vitest:
    - chips render for `source`;
    - a 503 on the third turn shows `IdeaStep` with the source and first-tattoo answers already set;
    - "Usar o formulário" keeps what was said;
    - the disclosure is present before the first message.
  - e2e on the demo studio (fake chat): answer by chips and text → step 2 with the idea filled; submit → the lead's `mode` is `chat` on its card.
- [ ] **Step 2: Run** `vp test`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `vp run ready` and the e2e suite. Expected: PASS, with `/$slug/intake` unchanged within 0.5 KiB.
- [ ] **Step 5: Commit** `feat(web): intake chat with AI disclosure, chips and form fallback`.

### Task 12: Infra — the Anthropic key for tattoo (in `platform/infra`, separate PR)

`secrets/tattoo/tattoo-env.yaml` has no `ANTHROPIC_*` key, and `apps/tattoo/api/values-production.yaml` has no `ANTHROPIC_*` literal (checked 2026-12-19). `horus` has no egress policy, so no network policy changes.

**Files (in `~/Work/production/platform/infra`, on a branch from its `main`):**
- Create: `secrets/tattoo/seal-anthropic.sh`. Copy `seal-r2.sh`: it prompts for the key, runs `--merge-into tattoo-env.yaml` for namespace `horus` and secret `tattoo-env`, and refuses an empty value.
- Modify:
  - `secrets/tattoo/README.md`;
  - `apps/tattoo/api/values-production.yaml`: `ANTHROPIC_FIRST: "true"`, `ANTHROPIC_MODEL: claude-haiku-5-5`, `ANTHROPIC_EFFORT: low`, and a comment pointing at `docs/llm-haiku-trial.md`;
  - `docs/llm-haiku-trial.md`: a tattoo row in the env table (`apps/tattoo/api/values-production.yaml` | `secrets/tattoo/tattoo-env.yaml` (`horus/tattoo-env`)), and its cost source (`llm_usage`).

**User actions, before this PR merges** (they need the Anthropic Console; list them in the PR body):
1. Create an API key named `tattoo` in the `haiku-trial` workspace.
2. Run `KUBECONFIG=~/.kube/maat.yaml secrets/tattoo/seal-anthropic.sh` in a terminal.

- [ ] **Step 1:** `helm template` the tattoo release before and after: the only difference is the three env literals. Render every other release: byte-identical.
- [ ] **Step 2:** `kubeseal --validate` on the updated `tattoo-env.yaml`.
- [ ] **Step 3:** Open the PR and ask before merging (merging deploys). A Secret change alone never restarts the pod; the values change rolls it.
- [ ] **Step 4: After merge and promotion of the slice 2 image** (by hand: `INFRA_TOKEN` is unset), verify in production:
  - `getPublicIntake` for `loulopesbeta` has `chat: true`;
  - one chat turn from a phone answers, and its `llm_usage` row shows the tokens and a non-zero `cost_micros`;
  - setting `ANTHROPIC_FIRST: "false"` would turn the chat off (do not merge that; just check the rendered diff).

## Slice 3: the croqui canvas

### Task 13: Croqui geometry, body outlines and the size estimate

**Files:**
- Create: `src/features/intake/croqui/{geometry.ts,outlines.ts,geometry.test.ts}`

**Interfaces:**
- Produces:

  ```ts
  // BodyView, BodySide and Zone are the generated enums from @tp/api-client (Task 2).
  export interface ZoneBox { zone: Zone; view: BodyView; side: BodySide; box: { x: number; y: number; w: number; h: number }; cmPerUnit: number } // box in outline units
  export const OUTLINES: Record<BodyView, { viewBox: string; path: string }>;
  export const ZONES: ZoneBox[];
  export interface Placement { x: number; y: number; scale: number; rotation: number; opacity: number; flipped: boolean } // x, y in 0–1 of the outline
  /** The artwork's size on the body in cm, one decimal: its outline-unit size × the zone's cmPerUnit. */
  export function estimateCm(p: Placement, art: { width: number; height: number }, zone: ZoneBox): { widthCm: number; heightCm: number };
  export function zoneAt(view: BodyView, x: number, y: number): ZoneBox | undefined;
  ```

  - Outlines are agent-drawn, gender-neutral single-stroke SVG paths, under 3 KiB gz for all four views.
  - Calibration anchors: a forearm zone spans 26 cm (spec); the others come from average adult proportions, written next to each zone with its source.
  - Every `Zone` except `other` appears in at least one view.

- [ ] **Step 1: Write the failing tests.**
  - `estimateCm`: an artwork scaled to exactly the forearm box's length → 26.0 cm; half the scale → 13.0;
  - rotation by 90° swaps width and height;
  - `zoneAt` hits the forearm on the front view and on the left view;
  - every `Zone` enum value is covered;
  - the outlines are under 3 KiB gz (`gzipSync` in the test).
- [ ] **Step 2: Run** `vp test`. Expected: FAIL.
- [ ] **Step 3: Implement**, then render the four outlines with their zone boxes at 390 px into `.superpowers/sdd/phase-2b/screens/` for the owner (question 3).
- [ ] **Step 4: Run** `vp run ready`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): croqui body outlines, zones and size estimate (draft for review)`.

### Task 14: The croqui canvas in step 2

**Files:**
- Create: `src/features/intake/croqui/{Croqui.tsx,gestures.ts,exportPng.ts,gestures.test.ts,Croqui.test.tsx}`
- Modify: `src/features/intake/steps/{PlacementStep,SizeBudgetStep}.tsx`, `tools/check-bundle.ts` (the `lazyOf` field, ruling 18), `messages/*.json`, `e2e/intake.spec.ts`

**Interfaces:**
- Consumes: Task 13, `useReferenceUploads` (the local files), and `createIntakeUpload` with kind `croqui`.
- Produces:
  - `PlacementStep` loads `Croqui` with `import()` once a reference is picked. With no reference, it stays Task 6's zone picker.
  - `Croqui`:
    - a `<canvas>` over the view's outline;
    - the artwork is the chosen reference's bitmap;
    - Pointer Events give drag to move, two-pointer pinch to scale and rotate, and wheel to scale;
    - controls (all 44 px shadcn `Button`s, DESIGN.md §11 "anything dragged also has buttons"): the four views; zoom presets (arm, leg, torso, hands/neck); nudge in four directions; larger and smaller; rotate ±15°; flip; an opacity slider (shadcn `Slider`, added with the `--view` copy); reset;
    - `multiply` blending;
    - a live label "~14 × 6 cm (estimativa)".
  - The zone comes from `zoneAt` on the artwork's centre, editable through Task 6's `Select`.
  - The estimate prefills step 3's width and height, which the visitor can still change.
  - `gestures.ts`: `applyPinch(start: Placement, a0, b0, a1, b1: Point): Placement`, a pure function.
  - `exportPng(canvas): Promise<Blob>`: the outline and the artwork composited at 1080 px wide. It is uploaded as `croqui` on leaving step 2 and its media id goes into the draft. The `croqui` geometry, with `artworkMediaId` (the reference drawn), goes into the submit.
  - After a reload (ruling 14), "Escolhe a imagem outra vez para ver o croqui" is shown with the file button; the placement is restored on pick.
  - `check-bundle.ts`: `Route.lazyOf?: string`. With it, measured = the static closure of `sources` minus the first load of the route named by `lazyOf`. New entry `croqui (lazy, after /$slug/intake)`, with a budget of the measured size rounded up to the next 5 KiB.

- [ ] **Step 1: Write the failing tests.**
  - `applyPinch`: fingers moving apart to double their distance → `scale` ×2; rotating the pair 90° → `rotation` +90; the midpoint moving → `x`/`y` follow.
  - `Croqui.test.tsx`:
    - each button changes the placement by its step;
    - keyboard alone can place and size the artwork;
    - flip toggles `flipped`;
    - reset restores the defaults.
  - e2e at 390×844:
    - upload a generated image;
    - step 2 shows the canvas;
    - "Maior" three times changes the cm label;
    - continue → step 3's width is prefilled;
    - submit → the lead card shows the croqui image;
    - reload at step 2 → the re-pick prompt.
  - A `check-bundle` unit check: an entry with `lazyOf` excludes the named route's chunks.
- [ ] **Step 2: Run** `vp test` and `vp run web#e2e -- intake`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `vp run ready` and the e2e suite. Expected: PASS; `/$slug/intake`'s first load unchanged within 0.5 KiB; the croqui entry within its gate.
- [ ] **Step 5: Commit** `feat(web): croqui canvas with gestures, buttons and a composite export`.

## Docs

### Task 15: Docs and the MVP checklist

**Files:**
- Modify:
  - `ARCHITECTURE.md`:
    - Data model;
    - Jobs: `notify_new_intake` and the intake sweep;
    - Ports: `llm.Model`, `intake.Uploads`, `intake.Visitors`;
    - decision log: 27 intake media on the 2a flow (ruling 5), 28 no transcript (ruling 3), 29 `llm_usage` global (ruling 17), 30 hand-written croqui canvas (ruling 14).
  - `AGENTS.md`:
    - §4 layout: `intake`, `llm`, `adapters/messagesapi`;
    - §6 pitfalls: "Storing the chat", "A filter the contract does not have" (ruling 15), and "Sweeping a lead's references".
  - `MVP.md`.

- [ ] **Step 1:** In `MVP.md`, tick each Feature 3 line whose slice has merged, with its PR. Split "Booking and intake routed to the guest (2b/2c)" into "intake routed to the guest (2c)" and "booking with the guest (2c)", per question 4's answer. Tick the style-step line only if `fetchStyleWork` calls a real filter; otherwise split it, and leave "studio's posts in the style" open.
- [ ] **Step 2:** Run `task lint` and `vp run ready`. Expected: PASS.
- [ ] **Step 3: Commit** `docs: Phase 2b in the architecture, agent guide and MVP checklist`.
