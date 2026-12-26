# Phase 2c: Agenda Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A client asks for a session on `/{slug}` from a phone, the artist confirms it with one tap, both are reminded, the client arrives with the form filled in, and the session shows in the artist's Google Calendar.

**Architecture:**
- One `appointments` table. A public request is a row in status `requested` that already holds its slot. A Postgres exclusion constraint per artist makes a double booking impossible, whatever the code does.
- Free slots come from one pure Go function, `agenda.Slots`, never from SQL. Appointments are instants; availability is wall-clock minutes in `tenants.time_zone`.
- One 15-minute job per studio expires requests and queues reminders. Every mail is a job that re-reads the appointment before it sends.
- Clients have no accounts. Each appointment has private links, `/{slug}/booking/{token}`, that show it, cancel it and hold its form.
- Google and Instagram sit behind ports with fakes. Their tokens are sealed with AES-256-GCM.

**Tech Stack:** the Phase 2b stack and the Postgres extension `btree_gist`. No new Go module and no new web package: both vendors are called with `net/http`.

**Spec:** `docs/superpowers/specs/2026-12-09-tattoo-platform-design.md`: Features → Agenda, Portfolio (Instagram), Guest artists; Data model → Agenda; "Pilot feedback", ruling 8 and the concept page (services, policies); Risks (GDPR); open questions 4, 6, 8, 16.

**Depends on:** gallery tags (`00019`) and Phase 2b slice 1 (`00020`) on `main`, and nothing else. 2b's chat slice is built after 2c and takes the next free number then: nothing here uses it. This plan was checked against 2b's final code at `ae34bfe` (PR #29) on 2026-12-23.

**Migrations:** `00022` to `00028`, one per slice. `00021` went to erasing a lead (PR #33). Goose refuses out-of-order files: check the last number on `main` before each slice, and renumber if slices change order.

## Slices

| Slice | Tasks | Migration | Ships alone? |
|---|---|---|---|
| **1. Services and appointments** | 1–6 | `00022_agenda` | Yes. The artist runs the agenda by hand. |
| **2. Public booking and policies** | 7–10 | `00023_booking` | Yes, after 1. |
| **3. Reminders** | 11–12 | `00024_reminders` | Yes, after 2. |
| **4. Guests** | 13–14 | `00025_agenda_guests` | Yes, after 2. Move it later if no guest is due. |
| **5. Pre-appointment form** | 15–17 | `00026_appointment_forms` | Yes, after 2. Health questions stay off. |
| **6. Google Calendar** | 18–20 | `00027_calendar` | Yes, after 2 and Task 15's step 1. |
| **7. Instagram cross-post** | 21–23 | `00028_social` | Yes, after Task 15's step 1. Needs nothing from the agenda. |
| Docs | 24 | none | A part with each slice. |

Task 15's step 1 is one commit with what slices 5, 6 and 7 share: `secretbox`, the `integrations` queue and the vendor error kinds. Whichever slice goes first takes it.

## Questions for the owner

Each has a default that this plan builds unless you say otherwise.

**Answered 2026-12-22:** the owner accepted the plan with all twelve defaults as written, and chose subagent-driven execution, one slice at a time. The pilot's Instagram is Business or Creator, and the pilot uses several Google calendars.

1. **Lead to appointment: a draft?** Default: **no draft status**. "Marcar sessão" on a lead opens the appointment form already filled in; saving creates the client and the appointment and marks the lead `booked`. *Deviates from the spec's "draft appointment": a draft with no time is a second inbox to clean.*
2. **Does a request hold the slot?** Default: yes, for 48 hours or until 2 hours before the start, whichever comes first. Then it expires, the slot opens again and the client is told.
3. **What can be booked directly?** Default: only services you mark "Marcação online". Every other service shows "Pedir orçamento" and opens the intake.
4. **Deposits.** Default: optional per service, shown before the client sends, marked "Sinal pago" by hand. No card payment until Stripe arrives with the shop (Phase 3).
5. **What can a client change?** Default: cancel, at any time before the start. To move a session they write to the studio.
6. **Messages to the client.** Default: request received, confirmed, declined, expired, moved, cancelled; reminders at 48 h and 24 h; one aftercare message the day after.
7. **Final design in the form.** Default: the client describes it in text. No upload and no picture, because intake images are never public. *The spec lists "the final design"; a picture is a later addition.*
8. **Google Calendar.** Default: the app creates its own calendar, named after the studio, and writes sessions only there. The artist ticks which of their calendars block time. *The handoff says "a chosen calendar"; a separate one needs fewer permissions, and our own events never come back as busy.*
9. **Event title in Google.** Default: service and first name ("Fineline · Ana"). No phone, notes or health data.
10. **Photos too tall for Instagram.** Default: crop up to 12.5% of the height, so a normal 3:4 phone photo works. Anything taller than 7:10 is refused before posting, with the reason: that includes 2:3 camera portraits and 9:16 screenshots. A post that mixes very different shapes is refused too.
11. **Under-18s.** Default: the form asks "Tens 18 anos ou mais?" first. "Não" stores nothing and says to contact the studio. The legal rule is for the lawyer (question 16).
12. **Health wording, retention and DPIA.** They wait for the lawyer. Default: the questions are built but stay off behind two switches.

## What to register, and when

| When | Where | What |
|---|---|---|
| **Now** | Lawyer | Question 16: health wording, retention, DPIA, minors; whether reminders and aftercare are service messages; whether proof of health consent must outlive a withdrawal (we delete both); the privacy policy text. Mention that monthly backups are kept with no deletion date. |
| **Now** | Google Cloud | A project with the Calendar API on, and an OAuth web client. Add `calendar.app.created`, `calendar.calendarlist.readonly` and `calendar.freebusy`; **note which ones the console marks sensitive** (Google's docs do not say). |
| **Now** | Meta | An app with "Instagram API with Instagram login". Add the pilot artist's Instagram as a tester; **the artist must accept** in Instagram's settings. |
| Before slice 6 | Google Cloud | Redirect URI `https://www.betastudio.facorreia.com/api/oauth/google/callback`. **Set the app to "In production"** before the pilot connects: while it is in "Testing", access expires after 7 days. Unverified shows a warning, with a lifetime cap of 100 users. |
| Before slice 7 | Meta | Redirect URI `https://www.betastudio.facorreia.com/api/oauth/instagram/callback`. |
| Real domain chosen | Both | Replace the redirect URIs: `betastudio` is a test address. Then start Google verification (domain, home page and privacy policy, demo video) and Meta App Review with Business Verification. **A second studio needs Meta's review.** |

Sources: https://support.google.com/cloud/answer/15549945, https://support.google.com/cloud/answer/13463073, https://developers.facebook.com/documentation/instagram-platform/overview.md, https://developers.facebook.com/documentation/instagram-platform/content-publishing.md.

## Rulings made while planning

1. **A request is an appointment.** `requested → confirmed | declined | expired | cancelled`; `confirmed → cancelled | completed | no_show`; `completed ↔ no_show`, to fix a wrong tap. A move changes the times on the same row. **Every change of status, time, artist, service name or client raises `revision` in the same UPDATE**: the calendar sync and stale mails rely on it. *Cost if wrong:* a table split before there is much data.
2. **The database stops double bookings.** `EXCLUDE USING gist` on tenant, artist and `tstzrange(starts_at, ends_at)`, for `requested` and `confirmed`.
   - `btree_gist` is a trusted extension, and `app_owner` owns the database in dev, tests and production, so the migration creates it with no superuser.
   - Two concurrent inserts under an exclusion constraint can deadlock instead of failing cleanly. So every write that sets a slot first takes `pg_advisory_xact_lock` on (tenant, artist), two artists in id order. The constraint stays the guarantee.
   - `23P01` → 409 `slot_taken`. *Cost if wrong:* none; the lock is a few microseconds.
3. **Availability rules and calendars advise; they never block the artist.** Public slots respect rules, busy blocks, notice and horizon. Staff may book outside them and see a warning. A Google block that lands on a confirmed session shows "Conflito" and changes nothing.
4. **No exceptions table and no buffers.** Time off is a manual busy block. Turnover is part of the service's duration. *Cost if wrong:* one column.
5. **Artists need a public name.** `users` has only an email, which must never be public. `agenda_artists(user_id, display_name, bookable_online)` holds the name and says who takes bookings. The public id of an artist is their user id, which grants nothing.
6. **Time.** Rules are minutes from local midnight. A wall time that does not exist becomes the instant of the jump; one that happens twice is the first. Slots step every 30 minutes of real time. The API sends instants and the zone name; the web formats in the studio's zone, never the browser's. Changing the studio's zone with a future request or session is 422 `time_zone_in_use`.
7. **Policies are versioned rows.** `studio_policies` is append-only, one row per save, so a form can name the exact text a client accepted. Empty texts are not shown, and the app suggests none: it is the studio's text.
8. **Private links are a tenant table.** The slug names the studio first, so no global table is needed (precedent: `intake_sessions`). Only the hash is stored. A link works until 30 days after the session. Reading is `GET`; cancelling is `POST`, so a mail scanner that opens links cancels nothing. An unknown, expired or other studio's token is the same 404.
9. **Nothing tells a visitor that a client exists.** A request is never matched when it arrives, and every valid request gets the same 201. Matching happens at confirmation, by email, phone, then Instagram (2b ruling 12). With a live `tp_c`, "asKnownClient" is resolved on the server and only a first name goes to the browser.
10. **Abuse limits are in the database.** At most 2 open requests per contact and 20 per studio (then `booking_paused`), minimum notice, horizon, an off switch, plus 5 requests an hour per address. *Cost if wrong:* someone can hold 20 slots for up to 48 h; the owner declines them or turns booking off.
11. **One tick job.** Every 15 minutes `agenda_tick_all` enqueues `agenda_tick{TenantID}`, which expires requests, then queues due reminders. So an old request never blocks a slot in between, public reads ignore a request past `expires_at` and write nothing, and every slot write first calls `expireDueIn(ctx, q, enq, tenantID)`, the same function the tick uses, which always enqueues the `expired` mail. **Changed while building (R35):** `expireDue` runs it in a transaction of its own, committed before the slot write's begins, because inside the write's it deadlocked (`TestExpireRace`).
12. **Mail is one job kind,** `send_appointment_email{TenantID, AppointmentID, Kind, Revision, StartsAt}`, on the `email` queue. It re-reads the row and sends nothing if it no longer fits: a status mail compares `revision`; a reminder or aftercare compares `starts_at` and status, so closing a session as `completed` does not lose its aftercare. It mints the link and stores the hash before sending, and deletes that row if the send fails. Delivery is at least once. *Accepted cost:* campaigns share this queue, so a confirmation can wait behind a large one. **Changed while building:** a client's status mail compares the revision of the last mail queued for the client (`client_mail_revision`), not the row's newest, and the studio's only the status (R39); a client's mail gets 14 attempts, the studio's 5, and `confirmed` and `moved` are not sent once the session has started (R40); the link is deleted only when the mail was certainly refused, and kept when nobody knows (R42).
13. **Reminders are a ledger,** `appointment_reminders`, keyed by appointment, kind and start time. A move makes a new key; a cancel makes the job skip.
    - `h48` is due from 48 h to 24 h before, `h24` from 24 h to 2 h before, `aftercare` from 24 h to 72 h after the end. Sent 09:00–21:00 studio time.
    - A kind is skipped if the later of `confirmed_at` and `time_set_at` is less than (kind + 2 h) before the start: the confirmation was the reminder.
    - No email → a card in the WhatsApp queue. This is first-class, because a lead may have only a phone.
    - *Cost if wrong:* around a clock change a reminder is an hour off.
14. **A finished session feeds the VIP ledger** through a port: `completed` records `booking_kept` and `session` (with the amount paid) in the same transaction; switching to `no_show` voids both. The agenda lists past sessions with no outcome, since an unmarked one gives no points.
15. **Guests.**
    - `appointments`, `availability_rules` and `busy_blocks` are guest-**scoped** to their own from `00022`; the operations open to guests in slice 4.
    - A guest cannot assign themselves to an existing client (`00007`), and must not learn that one exists. So a guest's confirm or outcome checks ownership in the guest's own scope, then runs as `rls.System`. It gives the guest access to a client **only if that client was created by this confirmation, or came through their personal link**. A typed email that matches an existing client gives none; staff assign by hand.
    - Everyone else's sessions come from a System-scope query that selects artist and times only.
    - Slots with a guest exist only on days of a confirmed spot. Staff see and can confirm guest requests, because a guest outside their window sees nothing.
16. **Health answers.**
    - Their own table, sealed with `HEALTH_ENCRYPTION_KEY`, so one audited method is the only way to read them. *Cost:* a lost key is lost answers.
    - Read only by the owner and the session's artist. RLS cannot say that (`app_is_staff()` includes assistants, and the policy text is pinned by the isolation suite), so Go checks it: 403 `health_restricted`. A guest is scoped to their own sessions in Postgres too.
    - Consent is stored on the answer row (wording version, time, proof), not in `consents`. Withdrawing deletes the row.
    - Off by default: `HEALTH_FORM_ENABLED` and `agenda_settings.health_form_enabled` must both be true and the key set. Off, a payload with health answers is 422 `health_form_off` and nothing is stored.
    - Purged nightly, default 24 months after the client's last session. GDPR export and erase are not built yet (MVP Phase 4); this phase ships the cascade from `clients` and `forms.ExportClient` for them. When erase is built it must delete the client's Google events before the cascade, because their titles hold a first name (Task 24 records this).
17. **Tokens at rest.** Postitheka's `secretbox` is ported to `internal/platform/secretbox`, bound to purpose, tenant id and row id. `TOKEN_ENCRYPTION_KEY` comes from the sealed secret `horus/tattoo-env`. It protects dumps and database access, not a compromised pod. A vendor's set is its id, its secret and `TOKEN_ENCRYPTION_KEY`. Id and secret both empty → that integration is off, with or without the key; anything else incomplete → startup error, as storage does. So each vendor's infra PR must carry the key if it is not there yet.
18. **OAuth state lives on the connection row,** hashed, valid 10 minutes, and must match the signed-in user's studio. It sits beside `status`, so starting to reconnect and giving up leaves a working connection working. No global `oauth_states` table. *Deviates from the spec; if the user switched studio meanwhile, they connect again.*
19. **Google:** one connection per artist; guests cannot connect. The event id is the appointment's UUID without dashes, so a retry cannot duplicate. Granted permissions are stored, because a user can untick one: writing and reading busy times switch on separately. A stale or broken connection keeps its last busy blocks, shows a banner and never stops booking.
20. **Instagram:** one connection per studio, owner only. The post must be published on the gallery, because Meta fetches the image from our public address. Existing variants cannot be sent (they may be PNG, or taller than 4:5), so a dedicated JPEG is made from the largest variant, never from the original. Instagram crops every photo of a carousel to the first one's shape, so a post is refused (`aspect_mixed`) when that would cut more than 12.5% of any photo. An unclear publish is resolved by asking Instagram for the container's status, never by posting again.
21. **A new queue `integrations`, one worker,** so two jobs never refresh one token at once. Workers can then hold 15 of the pool's 20 connections; update ARCHITECTURE.md.
22. **Fakes.** Dev and tests use fakes. In production, studios in `INTEGRATIONS_FAKE_SLUGS` (default `demo`) always do.
23. **Stripe deposits wait for Phase 3.** The deposit is stored, shown and marked paid by hand (`deposit_paid_at`). Stripe Connect arrives with the shop and needs the owner's identity and bank onboarding, which would hold up the agenda. A guest's deposits belong to the studio. *Cost if wrong:* no-shows cost the artist until then; adding payment later changes no table here.
24. **Cut:** self-rescheduling, swaps, per-artist services, an editor for health questions, guest calendar connections, Instagram comments and stories.

## Global Constraints

- Every Phase 1a, 1b, 2a, 2b and 2d constraint holds (AGENTS.md §3). Money is EUR cents.
- Tenant tables and guest stance. **Scoped:** `availability_rules`, `busy_blocks`, `appointments`, `appointment_forms`, `health_answers`, `health_reads`, and from slice 4 `intakes` and `intake_assets`. **Denied:** `services`, `agenda_artists`, `agenda_settings`, `appointment_links`, `studio_policies`, `appointment_reminders`, `calendar_connections`, `calendar_events`, `social_connections`, `crossposts`. No new global table.
- Limits, lengths in runes: service name 1–80, description ≤ 500; duration 15–720 min in steps of 15; price 0–1 000 000, deposit 0–price; display name 1–60; at most 4 ranges per weekday; notes ≤ 500; each policy text ≤ 2000; age 0–99.
- Settings: `booking_enabled` false; `min_notice_hours` 24 (0–336); `horizon_days` 60 (7–90); `health_form_enabled` false; `health_retention_months` 24 (1–120).
- A request expires at `min(now + 48 h, starts_at − 2 h)`.
- Statuses: `requested`, `confirmed`, `declined`, `expired`, `cancelled`, `completed`, `no_show`.
- **Health data** never goes in a job argument, log, error text, email, Google event, `note` or LLM call. OAuth tokens never go in a job argument or log.
- Public operations are `accessOpen`, not in `staleTabOps`, and take the studio from the slug. Private tokens use the path parameter `{token}`, which the request log redacts.
- New public routes import no console code and each get a gate in `tools/check-bundle.ts`: measured, rounded up to the next 5 KiB. **Every new route, console ones included, adds its stub to the shared entry of every public page, and 2b left little room** (KiB): `/$slug/intake` 0.2, `/u/$token` 0.4, `/$slug/p` 0.5, poll 0.5. So a breach is expected from Task 6 on: first move code out of the first load, and raise a gate only on the owner's yes, in its own commit.
- Days and times use native inputs and `ToggleGroup`; no calendar component (DESIGN.md §8). Every new screen: 390 px first, light and dark, axe clean, screenshots for the owner's verdict.

## Review Focus

1. **Two clients ask for the same slot at the same moment.** One gets 201, the other 409 `slot_taken` with fresh slots, and neither waits a second. Task 8, `TestTwoRequestsOneSlot`.
2. **Clock-change days.** On 2027-03-28 and 2027-10-31 in Lisbon no slot is missing, doubled or shifted, and a session booked before the change keeps its wall time. Task 2, `TestSlotsClockChange`; Task 6, `studioTime.test.ts`.
3. **A client with no email.** They still get their link on the screen, and the artist gets WhatsApp cards for confirmation and reminders. Task 9, `TestConfirmWithoutEmail`; Task 11, `TestReminderWithoutEmail`.
4. **A session moved or cancelled after its reminder was queued.** The old time is never sent. Task 11, `TestReminderAfterMove`.
5. **A stranger books with a guest and types an existing client's email.** The guest sees no more than the stranger typed. Task 13, `TestGuestConfirmMatchedClient`.

## File map

```
tattoo-platform-api/
  db/migrations/00022…00028      db/queries/{agenda,booking,reminders,forms,calendar,social}.sql
  internal/platform/secretbox/   # ported from Postitheka
  internal/platform/vendorapi/   # shared error kinds
  internal/features/agenda/      # slots.go services.go availability.go appointments.go booking.go
                                 # links.go policies.go mail.go jobs.go reminders.go guests.go handler.go
  internal/features/forms/       # details.go health.go jobs.go handler.go
  internal/features/calendars/   # port, fake, connect.go sync.go busy.go jobs.go handler.go
  internal/features/social/      # port, fake, connect.go publish.go jobs.go handler.go
  internal/adapters/{googlecalendar,instagram}/
  internal/features/clients/match.go   vip/outcome.go   intake/lead.go   portfolio/rendition.go
  internal/platform/imaging/instagram.go
  internal/platform/i18n/{messages,templates}/
tattoo-platform-web/apps/web/src/
  lib/studioTime.ts
  features/agenda/               # console: agenda, appointment, requests, reminders, settings
  features/booking/              # public: offer on /$slug, book, manage, form
  features/integrations/         # console: Google and Instagram cards, cross-post panel
  routes/app.agenda.{index,new,$appointmentId,reminders,settings}.tsx  app.services.tsx
  routes/$slug.book.tsx  $slug.booking.$token.index.tsx  $slug.booking.$token.form.tsx  legal.privacy.tsx
  e2e/{agenda,booking,reminders,agenda-guest,forms,integrations}.spec.ts
```

API paths below are relative to `tattoo-platform-api/`, web paths to `tattoo-platform-web/apps/web/`. Every API task also edits `api/openapi.yaml`, `internal/platform/httpx/{access.go,server.go}`, `cmd/server/main.go` and generated code; every web task edits `messages/{pt-PT,en,es}.json`. **API check** means `task gen && task test && task lint`; **web check** means `vp run ready` plus the named e2e spec. Run test packages in parallel (Go's default).

---

# Slice 1: Services and appointments

### Task 1: Migration, queries and isolation

**Files:** Create `db/migrations/00022_agenda.sql`, `db/queries/agenda.sql`, `internal/features/agenda/schema_test.go`. Modify `internal/rlstest/isolation_test.go`.

**Interfaces: Produces** tables, all PK `(tenant_id, id)` unless said, with `ENABLE` + `FORCE` RLS and both policies:
- `services(name, description, price_cents, price_from, duration_minutes, deposit_cents, bookable_online default false, position, archived_at)`.
- `agenda_artists(user_id, display_name, bookable_online)`, PK `(tenant_id, user_id)`.
- `availability_rules(artist_user_id, weekday 1–7, starts_min 0–1439, ends_min 1–1440, CHECK ends_min > starts_min)`, FK to `agenda_artists`.
- `busy_blocks(artist_user_id, starts_at, ends_at, source 'manual'|'google', connection_id, note)`.
- `agenda_settings`, PK `tenant_id`, one column per setting in Global Constraints. No row means the defaults.
- `appointments(artist_user_id, client_id, service_id, service_name, price_cents, price_from, deposit_cents, deposit_paid_at, starts_at, ends_at, status, expires_at, confirmed_at, time_set_at, revision int default 1, intake_id, name, phone_e164, instagram_handle, email, locale, client_note, internal_note, cancelled_by 'studio'|'client', ledger_event_ids uuid[])`, with:

```sql
CREATE EXTENSION IF NOT EXISTS btree_gist;
CONSTRAINT appointments_no_overlap EXCLUDE USING gist (
    tenant_id WITH =, artist_user_id WITH =, tstzrange(starts_at, ends_at) WITH &&)
  WHERE (status IN ('requested', 'confirmed'))
CHECK (ends_at > starts_at) -- busy_blocks too; an empty range would never overlap
CHECK (status NOT IN ('confirmed', 'completed', 'no_show') OR client_id IS NOT NULL)
CHECK ((status = 'requested') = (expires_at IS NOT NULL))
CHECK (client_id IS NOT NULL OR (name IS NOT NULL
       AND (phone_e164 IS NOT NULL OR email IS NOT NULL OR instagram_handle IS NOT NULL)))
```

- Contact CHECKs copy `intakes`. The FK to `clients` is `ON DELETE CASCADE`; the FK to `intakes` is `ON DELETE SET NULL (intake_id)`, because erasing a client also cascades into `intakes` and would otherwise be refused here. **Every later table that points at `appointments` cascades from it.**
- Scoped predicate for the three scoped tables: `artist_user_id = app_current_user_id()`.
- Trigger `appointments_guest_guard` (`SECURITY INVOKER`, 42501): on INSERT, or when `client_id` changes, a guest may not set a client they cannot see; nor may they change `artist_user_id`. It must not check an unchanged `client_id`, or a guest could not move their own session with a matched client. Foreign keys bypass RLS, so the policy alone would accept any client id.
- `app_runtime` has no `DELETE` on `appointments` or `services`; their fixtures set `noDelete`.
- Indexes on `appointments` for `(tenant_id, client_id)` and `(tenant_id, intake_id)`, both partial on not null, as `intakes_client` is: erasing a client looks rows up by them.

- [ ] **Step 1: Write the failing tests.** Fixtures with stance for the six tables. In `schema_test.go`, on `d.Runtime`:
  - `TestNoOverlap`: overlapping `requested` + `confirmed` for one artist → `23P01`; touching ends (10–11, 11–12) → fine; another artist, another studio, or a `cancelled` row → fine.
  - `TestConfirmedNeedsClient`: a confirmed row with no client → `23514`.
  - `TestGuestAppointmentGuard`: a guest sets a hidden client's id → 42501; moves their own row that already has a hidden client → allowed; reads another artist's row → none.
  - `TestEraseClientWithLead`: deleting a client with a lead and its appointment succeeds, and both are gone.
- [ ] **Step 2: Run** `go test ./internal/features/agenda/ ./internal/rlstest/`. Expected: FAIL, no such table.
- [ ] **Step 3: Write the migration** with a `Down`, and the queries. Run `task gen`.
- [ ] **Step 4: Run** the API check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): agenda tables with a no-overlap constraint`.

### Task 2: `agenda.Slots`

**Files:** Create `internal/features/agenda/{slots.go,slots_test.go}`. Pure: no database, no clock.

**Interfaces: Produces**

```go
type Range struct{ Weekday, StartMin, EndMin int } // ISO weekday 1–7, minutes from local midnight
type Span struct{ Start, End time.Time }
// WallTime is the instant of minute min on y-m-d in loc: in a gap, the jump; if it happens twice, the first.
func WallTime(y int, m time.Month, d, min int, loc *time.Location) time.Time
// Slots are the starts, in order, of free spans of length dur inside rules, stepping 30 minutes of
// real time from each opening, from ≤ start and start+dur ≤ to. Overlapping rules are merged.
func Slots(loc *time.Location, rules []Range, busy []Span, dur time.Duration, from, to time.Time) []time.Time
```

`WallTime` uses the before/after-offset method of `guestwindow.localMidnight`, but takes the earlier reading. `localMidnight` takes the later one to match Postgres and stays as it is.

- [ ] **Step 1: Write the failing tests.**
  - `TestSlots`: 09:00–12:00 with 60 min → 09:00, 09:30 … 11:00; a busy 10:00–10:30 removes 09:30 and 10:00; touching a busy edge is allowed; two overlapping rules give no duplicates; `dur` longer than the range → none.
  - `TestSlotsClockChange`, Europe/Lisbon: on 2027-03-28 and 2027-10-31, 10:00–18:00 gives the same wall times as the day before and 15 starts for 60 min; 00:30–02:30 gives 60 minutes of openings in March and 180 in October, with no repeated instant.
  - `TestWallTimeMidnightGap`: America/Havana, spring 2027, 00:00 is the jump.
- [ ] **Step 2: Run** `go test ./internal/features/agenda/ -run 'Slots|WallTime'`. Expected: FAIL, undefined.
- [ ] **Step 3: Implement.** **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): free slots across clock changes`.

### Task 3: Services, artists, availability, busy blocks and settings API

**Files:** Create `internal/features/agenda/{service.go,services.go,availability.go,handler.go}` and tests. Modify `internal/features/guests/service.go` (`UpdateSettings`).

**Interfaces: Produces** `agenda.NewService(db *rls.Runner, now func() time.Time) *Service` and:

| Operation | Access | Notes |
|---|---|---|
| `listServices`, `createService`, `updateService`, `archiveService` | staff read, owner write | 422 `invalid_name`, `invalid_price`, `invalid_duration`, `invalid_deposit` |
| `listAgendaArtists` | staff | `{userId, displayName, bookableOnline, rules}` |
| `putAgendaArtist` (`PUT /agenda/artists/{userId}`) | staff | replaces name, switch and the week's rules in one transaction; a non-owner only for themselves, else 403 `owner_only`; 422 `invalid_display_name`, `invalid_rules`; 404 `artist_not_found` unless the user is an `owner` or `artist` here |
| `createBusyBlock`, `deleteBusyBlock` | staff | own agenda, or any for the owner; `manual` only: deleting a Google block is 409 `block_from_calendar` |
| `getAgendaSettings`, `updateAgendaSettings` | owner | 422 `invalid_min_notice`, `invalid_horizon` |

Also `UpdateSettings` in `guests` → `ErrTimeZoneInUse`, 422 `time_zone_in_use` (ruling 6), through the query `FutureAppointmentsExist`.

- [ ] **Step 1: Write the failing tests:** `TestServiceValidation`, each limit with its code; `TestPutArtistReplacesWeek`; `TestArtistCannotEditAnother`; `TestAssistantIsNotBookable`; `TestTimeZoneInUse`: refused with a future session, allowed with only past or cancelled ones; `TestAgendaStudioIsolation`, another studio's ids → 404.
- [ ] **Step 2: Run** `go test ./internal/features/agenda/ ./internal/features/guests/`. Expected: FAIL.
- [ ] **Step 3: Implement.** **Step 4: Run** the API check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): services, artists and availability`.

### Task 4: Appointments API

**Files:** Create `internal/features/agenda/appointments.go`, `internal/features/clients/match.go`, `internal/features/vip/outcome.go` and tests.

**Interfaces: Produces**

```go
package clients
type Contact struct{ Name, Email, Phone, Instagram, Locale, Source string } // normalised
// MatchOrCreateIn finds a client by email, phone, then Instagram, or creates one, in the caller's transaction.
func MatchOrCreateIn(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, c Contact) (id uuid.UUID, created bool, err error)

package vip // implements agenda.Ledger
func (s *Service) RecordKeptIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID, clientID uuid.UUID, valueCents int64, at time.Time, by uuid.UUID) ([]uuid.UUID, error)
func (s *Service) VoidIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID, clientID uuid.UUID, eventIDs []uuid.UUID, by uuid.UUID) error
```

- 2b has this code: `intake.Service.convert` with the queries `FindClientByContact` and `CreateClientFromIntake` (`ON CONFLICT (tenant_id, email) DO NOTHING`, then find again). Move that part into `clients.MatchOrCreateIn` and call it from `convert`, whose tests must pass unchanged. Lock the lead first (`LockIntake`), as `convert` does.
- `MatchOrCreateIn` assigns nobody. When `created` is true the caller adds the `client_artists` row: `convert` as today, the agenda for the appointment's artist. A client created from a booking or a new contact has source `website` or none.
- `RecordKeptIn` keeps `vip`'s own limits. A value over its maximum is 422 `invalid_value`.
- Operations, all staff in this slice:
  - `listAgenda` (`?from&to&artistId`, at most 42 days) → `{timeZone, artists, appointments, busy, needsOutcome}`. An appointment over a busy block has `conflict: true`.
  - `createAppointment {artistId, serviceId?, serviceName?, startsAt, durationMinutes, priceCents?, depositCents?, clientId? | contact?, internalNote?}` → 201, `confirmed`. Past starts are allowed.
  - `getAppointment`; `updateAppointment` (notes, price, deposit, `depositPaid`).
  - `moveAppointment {startsAt, durationMinutes, artistId?}`: sets `time_set_at`.
  - `cancelAppointment`; `setAppointmentOutcome {outcome, valueCents?}`.
  - Create and move answer `warnings: ("outside_hours" | "over_busy")[]`.
  - Errors: 409 `slot_taken`, `invalid_transition`; 422 `too_early` (outcome before the start), `invalid_time`, `invalid_duration`, `contact_required`; 404 `appointment_not_found`, `client_not_found`, `service_not_found`.
- One helper `lockArtists(ctx, q, tenantID, ids...)`, sorted, called by every slot write (ruling 2).

- [ ] **Step 1: Write the failing tests.**
  - `TestTransitions`: every allowed and refused pair of ruling 1; each allowed one raises `revision` by 1.
  - `TestCreateRace`: 20 rounds of two parallel creates for one slot → exactly one row and one `slot_taken`, no `40P01`, each round under 1 s.
  - `TestSwapArtistsRace`: two moves in opposite directions between two artists → no deadlock.
  - `TestOutcomeLedger`: `completed` with 12000 → `booking_kept` 0 and `session` 12000 dated `starts_at`, one recompute job; again → no new events; `no_show` → both voided; `completed` again → two new ones.
  - `TestMatchOrCreate`: email, phone and handle order; another studio's client is not matched.
  - `TestWarningsDoNotBlock`; `TestAppointmentOtherStudio` → 404.
- [ ] **Step 2: Run** `go test ./internal/features/{agenda,clients,vip}/`. Expected: FAIL.
- [ ] **Step 3: Implement.** **Step 4: Run** the API check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): appointments, moves and outcomes`.

### Task 5: Lead to appointment

**Files:** Create `internal/features/intake/lead.go` and test. Modify `internal/features/agenda/appointments.go`, `internal/features/intake/inbox.go`.

**Interfaces:**
- Consumes 2b's `convertIntake` rules, `setIntakeStatus` transitions and `Intake` schema.
- Produces the port, implemented by `intake.Service`:

```go
package agenda
type Leads interface {
    // BookIn returns the lead's client, matched or created, and sets the lead to booked. Archived is ErrLeadArchived.
    // A new client is assigned to artistID. A lead already booked stays booked, so a second session is allowed.
    BookIn(ctx context.Context, q *sqlc.Queries, tenantID, intakeID, artistID uuid.UUID) (clientID uuid.UUID, err error)
}
```

- `createAppointment` takes `intakeId?` in place of `clientId`/`contact`. Unknown → 404 `intake_not_found`; archived → 409 `invalid_transition`. `Intake` gains `appointment?: {id, startsAt, status}`, the latest by start.
- Cancelling the session leaves the lead `booked`; the card shows the cancelled session.

- [ ] **Step 1: Write the failing tests:** `TestLeadBecomesAppointment` (new client, lead `booked`, `intake_id` set, all in one transaction); `TestLeadSlotTakenRollsBack` (409, lead still `new`, no client created); `TestLeadWithClient` (reuses it); `TestLeadSecondSession` (a `booked` lead takes another session); `TestLeadClientAssigned` (a new client belongs to the appointment's artist); `TestArchivedLead`.
- [ ] **Step 2: Run** `go test ./internal/features/{agenda,intake}/`. Expected: FAIL.
- [ ] **Step 3: Implement.** **Step 4: Run** the API check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): a lead becomes an appointment`.

### Task 6: Console agenda

**Files:** Create `src/lib/studioTime.ts` (+ test), `src/routes/app.agenda.{index,new,$appointmentId,settings}.tsx`, `src/routes/app.services.tsx`, `src/features/agenda/*`, `e2e/agenda.spec.ts`. Modify `src/features/session/ConsoleNav.tsx` (+ test), the 2b lead card, `src/features/home/`, `tattoo-platform-api/cmd/seed/main.go`.

**Interfaces: Produces**

```ts
export function formatInStudio(iso: string, zone: string, locale: string, options: Intl.DateTimeFormatOptions): string;
/** The instant of a wall time in the studio's zone, with the same gap and overlap rules as Go's WallTime. */
export function toInstant(day: string, time: string, zone: string): string;
```

- `/app/agenda`: a week as rows grouped by day, previous/next/today, an artist `Select` when there is more than one. A row shows time, client, service and status `Badge`; busy blocks are muted rows; "Conflito" is a badge. Past sessions with no outcome come first under "Por fechar".
- `/app/agenda/new`: client `Combobox` or new contact, service (fills duration and price), native date and time. `?lead=` fills it from the lead. Warnings appear in place and do not block; `slot_taken` shows on the time field.
- `/app/agenda/$appointmentId`: details, WhatsApp button (`contact.WhatsAppLink` text from the API), "Mudar hora" in place, "Sinal pago", outcome buttons. Cancelling asks in a `ModalDialog`.
- `/app/agenda/settings`: weekly hours per artist, public name, time off. `/app/services`: the list and its form.
- Nav: "Agenda" after "Início" for staff, before 2b's requests item (`INTAKES`); services and settings are linked from it. Home shows today's sessions. The lead card gets "Marcar sessão".
- Seed: three services, the demo artist's hours, six sessions around today. Each run resets them.

- [ ] **Step 1: Write the failing tests.** `studioTime.test.ts`: with the browser in `America/New_York`, 2027-03-29 10:00 Lisbon round-trips and shows "10:00"; both clock-change days; a gap time. `ConsoleNav.test.tsx`: the new order. `agenda.spec.ts` at 390×844: create a service and hours; book from a lead; the same slot again shows the error on the field; move; complete with 120 €, and the client's page shows the session; axe in both modes.
- [ ] **Step 2: Run** `vp test` and `vp run web#e2e -- agenda`. Expected: FAIL.
- [ ] **Step 3: Implement.** **Step 4: Run** the web check. Expected: PASS, `/app` ≤ 200 KiB and every public gate met; its five new routes are the first to spend the room left (Global Constraints). Save screenshots for the owner.
- [ ] **Step 5: Commit** `feat(web): the agenda`.

---

# Slice 2: Public booking and policies

Carried from slice 1:

- **Expiry before the read.** `expireDueIn` runs before `agenda.Service.change` reads the session, or the change works on a row that has just expired.
- **Leads and the erase.** Erasing a lead keeps to the lock order only because every session with an `intake_id` has a lead with a client. A public request that names a lead with no client breaks that: `DeleteIntake` would then null the session's `intake_id` without the artist's lock, and could deadlock with a booking.
- **Purge.** A request with no client keeps its contact on the row, out of reach of a client's erase: `declined` and `expired` ones need a purge rule.
- **"Marcar sessão" again.** A booked lead whose session was declined or expired must get it too, as a cancelled one does (`canBook` in `IntakeActions.tsx`). `GetIntakeAppointment` puts only cancelled sessions last: decide there about these two as well.
- **Moving without touching the time.** The move form must send `startsAt` unchanged when the day and the hour were not touched (`useMoveForm.ts`). Today it works it out again from the wall time, which would shift a start in the second reading of a repeated hour.
- **Indexes.** `busy_blocks (tenant_id, artist_user_id, starts_at)` before the Google blocks arrive, and a partial one for `ListAppointmentsWithoutOutcome`.
- **Tests for the clocks,** when `agenda.Slots` gets its first caller: `WallTime` rows for Sydney 2027-04-04 02:30 and New York 2027-11-07 01:30, and a 60-minute slot across the March jump.

### Task 7: Policies, private links and the public offer

**Files:** Create `db/migrations/00023_booking.sql`, `db/queries/booking.sql`, `internal/features/agenda/{policies.go,links.go,booking.go}` and tests. Modify `internal/rlstest/isolation_test.go`.

**Interfaces: Produces**
- `studio_policies(version int, deposit, cancellation, min_age, pre_care, aftercare, created_by, created_at)`, PK `(tenant_id, version)`, `SELECT, INSERT` only.
- `appointment_links(token_hash bytea, appointment_id, created_at)`, PK `(tenant_id, token_hash)`, cascade from `appointments`, `SELECT, INSERT, DELETE`.
- `func (s *Service) MintLinkIn(ctx, q, tenantID, appointmentID uuid.UUID) (raw string, hash []byte, err error)` and `resolveLinkIn(ctx, q, raw string) (sqlc.Appointment, error)` (ruling 8).
- `getPolicies` (staff), `putPolicies` (owner, inserts the next version; 422 `invalid_policy`).
- `getPublicBooking`, `GET /public/studios/{slug}/booking` → `{open, timeZone, services, artists: {id, displayName}[], policies?}`. Services and policies show even when booking is closed; `artists` holds only bookable owners and artists with hours.
- `listPublicSlots`, `GET …/booking/slots?serviceId&artistId&from&days` (`days` 1–31) → `{slots: string[]}`. It applies notice, horizon, busy blocks and open appointments, and ignores expired requests (ruling 11). A closed studio or a service not bookable online → 404 `booking_closed`.

- [ ] **Step 1: Write the failing tests:** fixtures; `TestPolicyVersions`; `TestLinkResolve`: valid, 31 days after the end, another studio's slug, malformed → the last three the same 404; `TestPublicOfferHidesEmail`: no response contains an `@`; `TestSlotsRespectNoticeAndHorizon`; `TestExpiredRequestFreesSlot`.
- [ ] **Step 2: Run** `go test ./internal/features/agenda/ ./internal/rlstest/`. Expected: FAIL.
- [ ] **Step 3: Implement.** **Step 4: Run** the API check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): studio policies and public free slots`.

### Task 8: Requesting and managing a booking

**Files:** Modify `internal/features/agenda/booking.go`; create `booking_test.go`.

**Interfaces:**
- Consumes `agenda.Visitors` (`Known`, as `intake.Visitors`), implemented by `insights.Service`.
- Produces:
  - `requestBooking`, `POST /public/studios/{slug}/bookings`, body `{serviceId, artistId, startsAt, asKnownClient, name?, phone?, email?, instagram?, note?, locale, website?}` → 201 `{token, expiresAt}`. `website` is a honeypot: filled → 201 with a token that opens nothing, and no row.
  - `getPublicAppointment`, `GET …/bookings/{token}` → `{status, serviceName, artistName, startsAt, endsAt, timeZone, depositCents, depositPaid, policies?, canCancel, formState}`. No client data beyond the first name.
  - `cancelPublicAppointment`, `POST …/bookings/{token}/cancel`: from `requested` or `confirmed`, before the start; again → 200, unchanged.
  - Errors: 409 `slot_taken` (also when `startsAt` is not an offered slot), `booking_paused`, `too_many_open_requests`, `invalid_transition`; 422 per contact field and `contact_required`; 429 `too_many_bookings`.
- The server regenerates the day's slots inside the transaction, after the lock. It never trusts `startsAt`.

- [ ] **Step 1: Write the failing tests.**
  - `TestTwoRequestsOneSlot`: 20 rounds in parallel over HTTP → one 201 and one 409 each, one row, under 1 s.
  - `TestRequestNotAnOfferedSlot`: 10:07, a day off, inside the notice, past the horizon → 409.
  - `TestRequestSameAnswerForKnownEmail`: an existing client's email and an unknown one → same status and body shape, `client_id` NULL in both.
  - `TestKnownVisitorBooks`: live `tp_c` → `client_id` set; revoked → `contact_required`.
  - `TestRequestExpiry`: a start 10 days away → 48 h; a start 25 h away → 2 h before it.
  - `TestOpenRequestCaps`; `TestHoneypot`; `TestCancelByLink`: `GET` changes nothing, `POST` cancels, twice is fine, after the start is 409; `TestBookingTokenRedacted` in the request log.
- [ ] **Step 2: Run** `go test ./internal/features/agenda/`. Expected: FAIL.
- [ ] **Step 3: Implement.** **Step 4: Run** the API check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): public booking requests`.

### Task 9: Deciding requests, expiry and mail

**Files:** Create `internal/features/agenda/{mail.go,jobs.go}` and tests, `internal/platform/i18n/templates/appointment.{html,txt}.tmpl`. Modify `internal/platform/i18n/messages/*.json`.

**Interfaces: Produces**

```go
type Kind string // request_received, request_new, confirmed, declined, expired, moved, cancelled_by_studio, cancelled_by_client, h48, h24, aftercare
// send_appointment_email, queue email. StartsAt is set for h48, h24 and aftercare: with Kind it finds the reminder row.
type SendAppointmentEmailArgs struct { TenantID, AppointmentID uuid.UUID; Kind Kind; Revision int; StartsAt time.Time }
type AgendaTickAllArgs struct{}               // agenda_tick_all, every 15 minutes
type AgendaTickArgs struct{ TenantID uuid.UUID } // agenda_tick, unique per tenant while pending
```

- `confirmBooking` and `declineBooking {message?}`, staff. Confirm runs `clients.MatchOrCreateIn` and answers `{appointment, client: {id, name, created}}`. A decided or expired request → 409 `invalid_transition`.
- `request_new` and `cancelled_by_client` go to the artist, or to every owner when the artist is a guest. Everything else goes to the appointment's own email, or else the client's, in the appointment's `locale`.
- With no address the job sends nothing; the appointment then has `contactByHand: true` and `openAppointmentMessage {kind}` → `{text, whatsappUrl?}` mints a fresh link on open, as `openCampaignMessage` does.
- Create, move and cancel (Task 4) now enqueue their mail in the same transaction; `notifyClient: false` skips it.
- Times read "terça, 30 de março, 10:00 (hora de Lisboa)", in the studio's zone.

- [ ] **Step 1: Write the failing tests**, asserting how many jobs were worked:
  - `TestConfirmSendsOnce`; `TestConfirmWithoutEmail`: no mail, `contactByHand`, and a `wa.me` text with a working link; `TestConfirmExpired`.
  - `TestExpirySweep`: past `expires_at` → `expired`, one mail, slot free; a second tick → nothing. `TestExpiredByNewRequest`: another client takes the slot before the tick → the first still gets one `expired` mail.
  - `TestStaleMailSkipped`: a `moved` job with an old revision → nothing sent.
  - `TestMailFailureLeavesNoLink`; `TestMailRateLimitedSnoozes`.
  - `TestJobArgsHoldNoToken`: no raw token, email or note in `river_job.args`.
- [ ] **Step 2: Run** `go test ./internal/features/agenda/ ./internal/platform/i18n/`. Expected: FAIL.
- [ ] **Step 3: Implement.** **Step 4: Run** the API check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): confirm, decline and expire booking requests`.

### Task 10: Booking in the web

**Files:** Create `src/features/booking/{Offer,BookPage,ManagePage,Policies}.tsx`, `src/routes/{$slug.book,$slug.booking.$token.index}.tsx`, `src/features/agenda/{Requests,PoliciesForm,BookingSettings}.tsx`, `e2e/booking.spec.ts`. Modify `src/features/studio/StudioPage.tsx`, `tools/check-bundle.ts`, the seed.

**Interfaces:**
- `/$slug`: a lazy `Offer` chunk after the gallery: services as rows (name, price or "desde", duration, deposit) with "Marcar" or "Pedir orçamento", then "Políticas e segurança" in a `Collapsible`. Nothing to show → nothing rendered.
- `/$slug/book?service=`: service → artist (skipped when there is one) → day, then times as chips → contact and note → summary with deposit and policies → "Enviar pedido". The note field says not to write health information. On `slot_taken` it keeps the answers, reloads the times and says so.
- The success screen shows the private link with "Copiar" and says to keep it.
- `/$slug/booking/$token`: status, time, deposit, policies, cancel with a dialog. `Referrer-Policy: same-origin`, `noindex`.
- Console: requests come first in `/app/agenda` with "Confirmar" and "Recusar" and the time left. Settings gain policies, notice, horizon and the booking switch.

- [ ] **Step 1: Write the failing tests.** Vitest: `BookPage` keeps answers after `slot_taken`; times show in the studio's zone with a New York browser. `booking.spec.ts` at 390×844: request, confirm in the console, open the link, cancel, slot free again; a second page books the same slot first; booking off hides "Marcar" and keeps the policies; axe in both modes.
- [ ] **Step 2: Run** `vp test` and `vp run web#e2e -- booking`. Expected: FAIL.
- [ ] **Step 3: Implement**, with gates for both routes. The demo studio takes bookings.
- [ ] **Step 4: Run** the web check. Expected: PASS, `/$slug` ≤ 120. Save screenshots.
- [ ] **Step 5: Commit** `feat(web): public booking`.

---

# Slice 3: Reminders

### Task 11: Reminder ledger and job

**Files:** Create `db/migrations/00024_reminders.sql`, `db/queries/reminders.sql`, `internal/features/agenda/{reminders.go,reminders_test.go}`. Modify `internal/features/agenda/{jobs.go,mail.go}`, i18n messages, `internal/rlstest/isolation_test.go`.

**Interfaces: Produces**
- `appointment_reminders(appointment_id, kind 'h48'|'h24'|'aftercare', starts_at, state 'queued'|'sent'|'skipped'|'to_send'|'done', updated_at)`, PK `(tenant_id, appointment_id, kind, starts_at)`.
- `func dueKinds(a Appt, now time.Time, loc *time.Location) []Kind`, pure: ruling 13's windows, quiet hours and late-booking rule. `aftercare` skips `cancelled` and `no_show`, and goes out only when the studio has an aftercare text.
- `agenda_tick` inserts with `ON CONFLICT DO NOTHING` and enqueues only what it inserted.
- From slice 2: `prepareEmail` (`jobs.go`) sends a client's mail only when its `Revision` is the last one queued (`client_mail_revision`). `h48`, `h24` and `aftercare` need their own path past that check, comparing `starts_at` and the status, and must not be queued through `tellIn`, which would make them the last mail and drop a confirmation that still waits. `SendAppointmentEmailArgs` has no `StartsAt` yet (R24): add it here.
- `listReminderQueue` (staff) → cards in `to_send`; `openReminder` → `{text, whatsappUrl?}`; `markReminder {state: "done" | "skipped"}`.

- [x] **Step 1: Write the failing tests.**
  - `TestDueKinds`: 47 h, 25 h, 23 h and 1 h before; booked 30 h before → only `h24`; booked 20 h before → none; requested 60 h and confirmed 30 h before → only `h24`; 08:59 and 21:00 → none, 09:00 → due; across 2027-03-28.
  - `TestReminderOnce`: ticks at 0, 15 and 30 minutes → one mail.
  - `TestReminderAfterMove`: tick, then move, then work the job → nothing for the old time, one for the new.
  - `TestReminderAfterCancel`; `TestReminderWithoutEmail` → a card whose link opens; `TestAftercare`: once, also when the session is closed as `completed` between the tick and the send; not after `no_show`; not without a text.
- [x] **Step 2: Run** `go test ./internal/features/agenda/ ./internal/rlstest/`. Expected: FAIL.
- [x] **Step 3: Implement.** **Step 4: Run** the API check. Expected: PASS.
- [x] **Step 5: Commit** `feat(api): 48 h and 24 h reminders and aftercare`.

### Task 12: Reminder queue in the web

**Files:** Create `src/routes/app.agenda.reminders.tsx`, `src/features/agenda/ReminderQueue.tsx`, `e2e/reminders.spec.ts`. Modify the agenda page (a line "3 lembretes por enviar") and `ManagePage.tsx` (aftercare text after the session).

- [x] **Step 1: Write the failing test** `reminders.spec.ts`: a seeded session tomorrow with a phone and no email → one card, "Abrir WhatsApp" has the right number and a link that opens, "Enviado" removes it and moves focus to the next card; axe.
- [x] **Step 2: Run** `vp run web#e2e -- reminders`. Expected: FAIL.
- [x] **Step 3: Implement**, on the campaign queue's pattern (`app.campaigns.$campaignId.queue.tsx`). **Step 4: Run** the web check. Expected: PASS.
- [x] **Step 5: Commit** `feat(web): WhatsApp reminder queue`.

**Built differently** (Tasks 11 and 12):
- The queue has no route of its own: it opens on `/app/agenda` (`?reminders=open`), because a route adds to every public page's first load.
- `appointment_reminders` (migration 00026) has an `id`, with the plan's key as a `UNIQUE`, and the tick queues every row still `queued`, not only what it inserted.
- A client with an email gets a card too, after a refused mail or 8 failed tries.
- The aftercare mail has the link to the session's page, not the text.
- A card's message is asked for with "Preparar mensagem", which mints its link; "Enviado" comes after it.

---

# Slice 4: Guests

Carried from slice 1:

- **Leads of a session.** The trigger `appointments_guest_guard` does not check `intake_id`. Scope `intakes` by their own `artist_user_id`, as planned, never through `appointments.intake_id`.
- **Emails.** `agenda.Service.Artists` returns the artists' emails and only the HTTP access level keeps guests out: check the role in the service before an operation opens to them. `listAgenda` sends them too, in `artists`.
- **A hidden client must not show.** As a guest, `clients.MatchOrCreateIn` fails with a 500 when a client they cannot see has the email, and 201 otherwise, which tells them that the client exists. So does an answer with a contact and no client.
- **What an answer carries.** `client.name` and `whatsappUrl` come from the stored client, and every session has `internalNote` and `intakeId`: decide what a guest gets.
- **Outcome.** The ledger's `clientReferrer` answers `ErrNotFound` for a client the guest cannot see, and the agenda's handler does not map it.

### Task 13: Guest agenda, guest booking and routed intakes

**Files:** Create `db/migrations/00025_agenda_guests.sql`, `internal/features/agenda/{guests.go,guests_test.go}`. Modify `internal/features/intake/{inbox.go,submit.go}`, `internal/rlstest/isolation_test.go`, `internal/platform/httpx/access.go`.

**Interfaces: Produces**
- `intakes.artist_user_id uuid NULL` with an index; `intakes_guest` scoped by it; `intake_assets_guest` scoped by `EXISTS` on the intake.
- A known client's lead has no name or contacts of its own (`intakes` keeps only `client_id`), and a guest cannot read the client. So `submitIntake` with `artistId` and a live `tp_c` also adds the guest's `client_artists` row, in its System-scope transaction: the client came through their personal link (ruling 15). A typed contact is never matched there, as today.
- The new-lead mail still goes to the owners only, as ruling 12 does for a guest's requests.
- `media_guest`: `created_by = app_current_user_id() OR EXISTS (intake_assets ⋈ intakes WHERE artist_user_id = app_current_user_id())`, keeping the pinned prefix. A trigger (42501) stops a guest updating or deleting media they did not upload, since the policy is `FOR ALL`. It compares with `IS DISTINCT FROM`: `created_by` is NULL on every intake upload, and `<>` would let those through.
- `func (s *Service) asOwnerOf(ctx, p tenancy.Principal, id uuid.UUID, fn func(q *sqlc.Queries, enq rls.Enqueuer) error) error`: staff run in their scope; a guest's ownership is checked in the guest's scope, then `fn` runs as `rls.System` after re-reading the row `FOR UPDATE` with `artist_user_id = p.UserID` (ruling 15). Only confirm and outcome use it; a guest's decline, move and cancel stay in the guest's scope.
- Now `member`: `listAgenda`, `getAppointment`, `confirmBooking`, `declineBooking`, `moveAppointment`, `cancelAppointment`, `setAppointmentOutcome`, `listIntakes`, `getIntake`, `setIntakeStatus`. `createAppointment`, `convertIntake` and every setting stay staff. Someone else's id is that item's 404; use `accessMemberItem` where the operation is on one item.
- `listAgenda` for a guest: own appointments, and `busy: {artistId, startsAt, endsAt}[]` for the others.
- For a guest, `confirmBooking` answers without `client`, whether it matched or created.
- `putAgendaArtist` accepts a guest with a spot. Slots are cut to the days of `confirmed` spots; `getPublicBooking.artists` includes such guests with `from` and `to`. `submitIntake` takes `artistId?`: 422 `invalid_artist` unless it is an announced guest with a spot that has not ended.

- [ ] **Step 1: Write the failing tests**, as `app_runtime` in guest scope:
  - `TestGuestAgenda`: others' sessions have no name, service or id; an inactive guest → 403.
  - `TestGuestConfirmMatchedClient`: a request with an existing client's email → confirmed and linked; the guest gets no `client_artists` row, no client in the answer, 404 on the client, and still sees the typed contact.
  - `TestGuestConfirmNewClient`: created and assigned. `TestGuestMovesMatchedClient`: move and cancel work after a matched confirm.
  - `TestGuestOutcome`: the ledger is written although the guest cannot see the client.
  - `TestGuestKnownClientLead`: a lead sent through a personal link to this guest shows the client's name; a lead with a typed contact gives no client.
  - `TestGuestIntakeMedia`: reads a routed lead's reference; not another's; cannot delete it. 2b's `TestGuestSeesNoIntakeMedia` stays green: its lead is routed to nobody.
  - `TestGuestSlotsOnlyInSpot`; `TestCancelledSpotStopsSlots`.
- [ ] **Step 2: Run** `go test ./internal/features/{agenda,intake}/ ./internal/rlstest/`. Expected: FAIL.
- [ ] **Step 3: Implement.** **Step 4: Run** the API check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): guests take bookings and leads`.

### Task 14: Guests in the web

**Files:** Modify `ConsoleNav.tsx` (+ test), `src/features/{agenda,booking,studio/GuestSpots,intake,guests}`; create `e2e/agenda-guest.spec.ts`.

- A guest's nav gains "Agenda" and "Pedidos". Others' sessions show as "Ocupado". Each announced guest line on `/$slug` links to booking or the intake for that guest. The guest-spot screen lets the owner set the guest's hours.
- [ ] **Step 1: Write the failing tests:** the nav test, and `agenda-guest.spec.ts`: a visitor books with the guest from `/$slug`, the guest confirms, and sees "Ocupado" for the owner's session.
- [ ] **Step 2: Run** `vp test` and `vp run web#e2e -- agenda-guest`. Expected: FAIL.
- [ ] **Step 3: Implement.** **Step 4: Run** the web check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): agenda and leads for guests`.

---

# Slice 5: Pre-appointment form

### Task 15: Shared vendor plumbing, form tables and the health service

**Files:** Create `internal/platform/secretbox/{secretbox.go,secretbox_test.go}`, `internal/platform/vendorapi/errors.go`, `db/migrations/00026_appointment_forms.sql`, `db/queries/forms.sql`, `internal/features/forms/{health.go,details.go,jobs.go}` and tests. Modify `internal/config/config.go`, `internal/rlstest/isolation_test.go`.

**Interfaces: Produces**

```go
package secretbox // ported: AES-256-GCM, version || nonce || ciphertext
func NewFromBase64(encoded string) (*Box, error)
func (b *Box) Seal(plaintext, aad []byte) []byte
func (b *Box) Open(sealed, aad []byte) ([]byte, error)
func AAD(purpose string, tenantID, rowID uuid.UUID) []byte

package vendorapi // shared by the calendars and social features, which may not import each other
var ErrReconnect = errors.New("vendorapi: access revoked or expired")
type RetryAfterError struct{ After time.Duration } // rate limits and 5xx
type PermanentError struct{ Code string }          // will never work; Code is safe to show

package jobs
const QueueIntegrations = "integrations" // one worker (ruling 21)

package forms
const HealthWordingVersion = "health-draft-1" // changes with the lawyer's text
type HealthAnswers struct{ Items map[string]HealthItem } // keys: blood_thinners, allergies, skin, diabetes, heart, pregnancy, other
type HealthItem struct{ Yes bool; Details string } // details ≤ 300 runes
func (s *Service) ReadHealth(ctx context.Context, p tenancy.Principal, appointmentID uuid.UUID) (HealthAnswers, error)
func (s *Service) ExportClient(ctx context.Context, scope rls.Scope, clientID uuid.UUID) (Export, error)
```

- `appointment_forms(appointment_id, idea, budget_cents, view, zone, side, width_cm, design_notes, adult bool CHECK (adult), policy_version, submitted_at)`, PK `(tenant_id, appointment_id)`.
- `health_answers(id, appointment_id, client_id, sealed bytea, wording_version, consent_at, consent_proof, created_at)`, PK `(tenant_id, id)`, `UNIQUE (tenant_id, appointment_id)`: no `UPDATE` grant; cascades from `clients`. A new submission replaces the row.
- `health_reads(id, appointment_id, client_id, read_by, read_at)`: append-only, no foreign keys, so it survives an erase.
- Scoped predicates: `EXISTS` on the appointment's artist; for `health_reads`, `read_by = app_current_user_id()`.
- `ReadHealth` checks the reader, inserts `health_reads` and selects in one transaction, then opens the box. A failed open leaves the audit row and returns `ErrUnreadable`.
- `purge_health_all`, nightly at 04:30 UTC (`jobs.DailyAtTime`, which 2b adds), lists the studios through `Global` and enqueues `purge_health_answers{TenantID}` for each, as `vip`'s and `insights`' nightly jobs do. It deletes where the client's latest `ends_at` is older than `health_retention_months`.

- [ ] **Step 1: Port `secretbox`** with its tests plus `TestAADSeparatesTenants`; add `vendorapi` and the queue. Run `go test ./internal/platform/{secretbox,vendorapi,jobs}/`. Commit `feat(api): sealed secrets and the integrations queue`.
- [ ] **Step 2: Write the failing tests:** fixtures; `TestReadHealthAudited`: owner and artist read, one row each; `TestReadHealthRefused`: assistant and another artist → `ErrHealthRestricted`, no answers; a guest on another's session → not found; `TestHealthSealed`: the raw column does not contain the text; `TestPurge`: 23 and 25 months, and a client with an old and a recent session keeps both; `TestEraseClientCascades`: a session from a lead, with a form, answers, a reminder and a link, all go, and `health_reads` stays; `TestHealthNeverLogged`: errors and logs contain no answer.
- [ ] **Step 3: Run** `go test ./internal/features/forms/ ./internal/rlstest/`. Expected: FAIL.
- [ ] **Step 4: Implement.** `HEALTH_ENCRYPTION_KEY` missing or malformed while `HEALTH_FORM_ENABLED=true` → startup error. **Step 5: Run** the API check. Expected: PASS.
- [ ] **Step 6: Commit** `feat(api): pre-appointment form and sealed health answers`.

### Task 16: The client's form

**Files:** Create `internal/features/forms/handler.go` (+ test), `src/routes/$slug.booking.$token.form.tsx`, `src/features/booking/form/*`. Modify `ManagePage.tsx`, `tools/check-bundle.ts`.

**Interfaces: Produces**
- `getPublicForm`, `GET /public/studios/{slug}/bookings/{token}/form` → `{details?, policies, policyVersion, healthEnabled, healthWordingVersion?, healthSubmitted}`. It never returns answers, not even to the client.
- `submitPublicForm`, `PUT` same path, `{adult, idea?, budgetCents?, placement?, widthCm?, designNotes?, acknowledgedPolicyVersion, health?: {consent, wordingVersion, items}}`. Only for `confirmed`, before the start.
- `deletePublicHealth`, `DELETE …/form/health`: withdraws, at any time while the link works.
- Errors: 422 `adult_required` (nothing stored), `policy_outdated`, `health_form_off`, `health_consent_required`, `health_wording_outdated`, `invalid_health`; 409 `form_closed`.
- The page starts with the age question. Details are filled from the lead. Health is its own section with its own unticked consent box; the form can be sent without it. The confirmation, `h48` and `h24` mails link to the form while it is not filled.

- [ ] **Step 1: Write the failing tests.** Go: `TestFormStates` (requested, confirmed, started, cancelled); `TestUnderageStoresNothing`; `TestHealthOffStoresNothing`; `TestHealthNeedsConsent`; `TestWithdrawDeletes`; `TestPolicyChangedWhileFilling`. Vitest: no health answer reaches `localStorage` or the URL. e2e `forms.spec.ts`: fill, send, reopen shows "Enviado" and no answers; axe.
- [ ] **Step 2: Run** `go test ./internal/features/forms/`, `vp test` and `vp run web#e2e -- forms`. Expected: FAIL.
- [ ] **Step 3: Implement**, with a gate for the route. **Step 4: Run** the API and web checks. Expected: PASS.
- [ ] **Step 5: Commit** `feat: the client's pre-appointment form`.

### Task 17: The form in the console, and its switches

**Files:** Modify `src/features/agenda/` (appointment and settings pages), `internal/features/forms/handler.go`, `e2e/forms.spec.ts`. In `platform/infra`: `secrets/tattoo/seal-app-keys.sh`, `apps/tattoo/api/values-production.yaml`.

**Interfaces: Produces**
- `getAppointmentForm` (member item) → details and `healthState: off | none | submitted`. `readHealthAnswers`, a `POST` because it writes the audit row. `deleteHealthAnswers` (owner). `listHealthReads` (owner).
- The answers load only when the reader presses "Ver respostas de saúde", under a line saying the read is recorded. They are not cached (`gcTime: 0`) and close when the page is left.
- Settings: retention months, and the health switch, disabled with the reason while the environment flag is off.
- Infra PR, **merged only on the owner's yes**: `seal-app-keys.sh` (modelled on `seal-r2.sh`) seals `TOKEN_ENCRYPTION_KEY` and `HEALTH_ENCRYPTION_KEY`; `HEALTH_FORM_ENABLED: "false"`. The owner keeps a copy of both keys outside the cluster.

- [ ] **Step 1: Write the failing tests:** an assistant sees "enviado" and no button; the owner opens the answers and one read is listed; the switch is disabled with the flag off.
- [ ] **Step 2: Run** `vp run web#e2e -- forms`. Expected: FAIL.
- [ ] **Step 3: Implement.** **Step 4: Run** both checks. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): read the pre-appointment form`.

**Turning health on** (owner, after question 16): put the lawyer's text in the messages, change `HealthWordingVersion`, set the flag in infra, then the studio's switch.

---

# Slice 6: Google Calendar

### Task 18: Port, fake, adapter and connecting

**Files:** Create `db/migrations/00027_calendar.sql`, `db/queries/calendar.sql`, `internal/features/calendars/{port.go,fake.go,contract_test.go,connect.go,handler.go}`, `internal/adapters/googlecalendar/{client.go,client_test.go}`. Modify `internal/config/config.go`, `internal/rlstest/isolation_test.go`.

**Interfaces: Produces**

```go
package calendars
type Calendar interface {
    AuthorizeURL(state, redirectURL string) string
    Exchange(ctx context.Context, code, redirectURL string) (Token, error)
    Refresh(ctx context.Context, t Token) (Token, error)
    ListCalendars(ctx context.Context, t Token) ([]Info, error) // ID, Name, Primary
    CreateCalendar(ctx context.Context, t Token, name, timeZone string) (id string, err error)
    PutEvent(ctx context.Context, t Token, calendarID string, e Event) error   // insert; 409 means update
    DeleteEvent(ctx context.Context, t Token, calendarID, eventID string) error // 404 and 410 are success
    // FreeBusy reports calendars Google could not read in failed: that comes as an error inside a 200.
    FreeBusy(ctx context.Context, t Token, calendarIDs []string, from, to time.Time) (busy []Busy, failed []string, err error)
}
type Token struct { Access, Refresh string; ExpiresAt time.Time; Scopes []string }
type Event struct { ID, Title string; Start, End time.Time; TimeZone string }
```

- Errors are `vendorapi`'s: `ErrReconnect` for a 401 after a refresh or `invalid_grant`; `RetryAfterError` for 429, 403 `rateLimitExceeded` or `userRateLimitExceeded`, and 5xx.
- `calendar_connections(id, user_id, status 'pending'|'active'|'needs_reauth', state_hash, state_expires_at, token_sealed, scopes text[], account_label, app_calendar_id, busy_calendar_ids text[], unreadable_calendar_ids text[], last_read_at)`; connecting again sets only the state columns until the callback succeeds (ruling 18), `UNIQUE (tenant_id, user_id)`; `calendar_events(appointment_id, connection_id, synced_revision)`, PK `(tenant_id, appointment_id, connection_id)`, cascade from `appointments`. A foreign key ties `busy_blocks.connection_id` to a connection, with cascade.
- Operations, staff, each user for themselves: `connectCalendar` → `{url}`; `getCalendarConnection` → `{status, canWrite, canReadBusy, calendars: {id, name, selected}[], lastReadAt}`; `updateCalendarConnection {busyCalendarIds}`, at most 20 and never the app's own; `disconnectCalendar`. The first connection preselects the primary.
- `GET /api/oauth/google/callback`, a plain Echo route as `/c/{token}` is; redirects to `/app/agenda/settings?calendar=connected|denied|failed`. `access_type=offline`, `prompt=consent`. `code` and `state` never reach a log.
- Disconnect revokes at Google (best effort), then deletes the row, its blocks and its `calendar_events`. Events already in Google stay, and the screen says so.

- [ ] **Step 1: Check the console's labels** for the three scopes (owner's checklist) and write them in ARCHITECTURE.md. If one is sensitive, the unverified warning is expected in the pilot.
- [x] **Step 2: Write the failing tests.** One contract suite, run on the fake and on the adapter with a stub `http.RoundTripper`: insert twice with one id → one event; delete twice; busy across two calendars. Adapter: 401 → refresh → retry once; `invalid_grant` → `ErrReconnect`; 429 with `Retry-After`. Connect: `TestStateSingleUse`, `TestStateOtherUser`, `TestStateExpired`, `TestAbandonedReconnectKeepsConnection`, `TestPartialScopes` (`canReadBusy` false), `TestTokenSealed`, `TestCallbackNotLogged`.
- [x] **Step 3: Run** `go test ./internal/features/calendars/ ./internal/adapters/googlecalendar/ ./internal/rlstest/`. Expected: FAIL.
- [x] **Step 4: Implement.** **Step 5: Run** the API check. Expected: PASS.
- [x] **Step 6: Commit** `feat(api): connect Google Calendar behind a port`.

### Task 19: Pushing sessions and reading busy times

**Files:** Create `internal/features/calendars/{sync.go,busy.go,jobs.go}` and tests. Modify `internal/features/agenda/appointments.go` (port `agenda.CalendarSync`).

**Interfaces: Produces**

```go
package agenda
type CalendarSync interface { // calendars.Service implements it; nil when the integration is off
    EnqueueIn(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID, appointmentID uuid.UUID) error
}
package calendars
type SyncEventArgs struct{ TenantID, AppointmentID uuid.UUID } // sync_calendar_event, queue integrations
type ReadBusyAllArgs struct{}                                  // read_busy_all, every 15 minutes: lists studios through Global
type ReadBusyStudioArgs struct{ TenantID uuid.UUID }           // read_busy_studio: lists that studio's active connections
type ReadBusyArgs struct{ TenantID, ConnectionID uuid.UUID }   // read_busy, queue integrations
type ReconnectMailArgs struct{ TenantID, ConnectionID uuid.UUID } // send_calendar_reconnect, queue email
```

Three steps, because `calendar_connections` is under RLS and a job with no studio reads nothing.

- `sync_calendar_event` makes Google match the row *now*: `confirmed` → `PutEvent`; anything else → `DeleteEvent`. After a change of artist it deletes from the old connection and writes to the new. Skipped when `synced_revision` is current. `requested` is not pushed. Vendor calls run outside any transaction.
- `read_busy` reads from now to `horizon_days` in 30-day pieces and replaces that connection's `google` blocks in one transaction. Any error leaves the old blocks. A calendar in `failed` is skipped, saved in `unreadable_calendar_ids` and shown in the card; the others are still read.
- `ErrReconnect` → `needs_reauth`, plus one `send_calendar_reconnect` mail to the artist, once per break. `RetryAfterError` → `river.JobSnooze`.
- Every return to `active`, not only the first, pushes all future confirmed sessions and removes cancelled ones.

- [x] **Step 1: Write the failing tests:** `TestSyncIdempotent`; `TestSyncAfterMoveAndCancel`, with jobs worked in reverse order → the final state wins; `TestCancelDeletesEvent`: confirm, sync, cancel, sync → no event; `TestReconnectCatchesUp`; `TestUnreadableCalendarSkipped`; `TestSyncArtistChange`; `TestReadBusyReplaces`; `TestReadBusyKeepsOnError`; `TestBusyOverConfirmed` → `conflict`, session unchanged; `TestRevokedMailsOnce`; `TestEventHasNoPersonalData`: no phone, email or note.
- [x] **Step 2: Run** `go test ./internal/features/{calendars,agenda}/`. Expected: FAIL.
- [x] **Step 3: Implement.** **Step 4: Run** the API check. Expected: PASS.
- [x] **Step 5: Commit** `feat(api): sync sessions and busy times with Google Calendar`.

### Task 20: Calendar settings in the web, privacy page and infra

**Files:** Create `src/features/integrations/CalendarCard.tsx`, `src/routes/legal.privacy.tsx`, `e2e/integrations.spec.ts`. In `platform/infra`: `secrets/tattoo/seal-google.sh`, values.

- The card, in `/app/agenda/settings`: connect; a checkbox per calendar under "Bloqueiam a tua agenda"; last read time; reconnect banner, also on `/app/agenda`; disconnect dialog. If a permission was left out it says what does not work.
- `/legal/privacy` holds the text the owner gets from the lawyer. Google's verification needs it on our domain. Not published with placeholder text.
- Infra PR on the owner's yes: `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`, with `TOKEN_ENCRYPTION_KEY` in the same merge (ruling 17). `horus` has no egress policy, so no network change.
- [x] **Step 1: Write the failing test** with the fake: connect, pick two calendars, a busy time disappears from public booking, disconnect brings it back; axe.
- [x] **Step 2: Run** `vp run web#e2e -- integrations`. Expected: FAIL. **Step 3: Implement.** **Step 4: Run** the web check. Expected: PASS. (Not `/legal/privacy`, which waits for the lawyer's text, nor the infra PR, which waits for the owner's Google Cloud client.)
- [x] **Step 5: Commit** `feat(web): connect Google Calendar`.
- [ ] **Step 6: With the owner,** on production: connect the pilot's account, confirm a session, see it in Google, block an hour in a second calendar, and see it leave public booking within 15 minutes.

---

# Slice 7: Instagram cross-post

### Task 21: The Instagram rendition

**Files:** Create `internal/platform/imaging/{instagram.go,instagram_test.go}`, `internal/features/portfolio/{rendition.go,rendition_test.go}`, `db/migrations/00028_social.sql` (the whole slice's tables, so a merged migration is never edited). Modify `internal/rlstest/isolation_test.go` (fixtures for both tables), `internal/platform/media/media.go`, `db/queries/media.sql`, `internal/features/portfolio/{handler.go,public.go}`.

**Interfaces: Produces**

```go
package imaging
// Instagram makes the JPEG Instagram takes from one of our variants: at most 1440 wide, transparency on
// white, ratio within 4:5–1.91:1 after a centre crop of at most 12.5% of one side. Beyond that, ErrAspect.
func Instagram(variant []byte) (jpeg []byte, w, h int, err error)
// InstagramFits says from a size alone whether Instagram will succeed: the ratio rule, and at least 320 wide.
func InstagramFits(w, h int) bool
// InstagramFitsWith says whether w×h loses at most 12.5% of one side when cropped to the ratio firstW:firstH ends with.
func InstagramFitsWith(firstW, firstH, w, h int) bool
package portfolio
type MakeRenditionArgs struct{ TenantID, MediaID uuid.UUID } // make_instagram_rendition, queue media
```

- `media` gains `ig_width`, `ig_height`, `ig_failure`, all nullable. The blob is `t/{tenant}/m/{media}/ig.jpg`, public at `/api/public/media/{slug}/{mediaId}/ig.jpg` under a `published post` check in SQL, like `PublicMediaVisible`; logo and cover never have one. `DeleteMedia` and the sweep delete it.
- Made on demand when a cross-post is prepared, from the largest stored variant, on the one-at-a-time `media` queue.

- [ ] **Step 1: Write the failing tests:** `TestInstagramRendition`: 3:4 → 4:5; 4:5 unchanged; 9:16 → `ErrAspect`; 2:1 → cropped to 1.91:1; 3:1 → `ErrAspect`; transparent PNG → white JPEG; ≤ 1440 wide and ≤ 8 MB; no EXIF; 319 wide → `InstagramFits` false, and `InstagramFits` agrees with `Instagram` on every case. `TestInstagramFitsWith`: 4:5 then 3:4 → fits; 4:5 then 1:1 → does not (20%). `TestRenditionNeedsPublishedPost`: draft or unpublished → 404. `TestSweepDeletesRendition`.
- [ ] **Step 2: Run** `go test ./internal/platform/imaging/ ./internal/features/portfolio/`. Expected: FAIL.
- [ ] **Step 3: Implement.** **Step 4: Run** the API check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): an Instagram-ready copy of a photo`.

### Task 22: Connecting, refreshing and publishing

**Files:** Create `internal/features/social/{port.go,fake.go,contract_test.go,connect.go,publish.go,jobs.go,handler.go}` and tests, `internal/adapters/instagram/{client.go,client_test.go}`, `db/queries/social.sql`. Modify `internal/config/config.go`.

**Interfaces: Produces**

```go
package social
type SocialPublisher interface {
    AuthorizeURL(state, redirectURL string) string
    Exchange(ctx context.Context, code, redirectURL string) (Account, error) // UserID, Username, Token
    Refresh(ctx context.Context, t Token) (Token, error)
    CreateContainer(ctx context.Context, a Account, p Post) (containerID string, err error) // 1 image, or a carousel of 2–20
    ContainerStatus(ctx context.Context, a Account, id string) (Status, error) // in_progress, finished, published, error, expired
    Publish(ctx context.Context, a Account, containerID string) (mediaID string, err error)
    Permalink(ctx context.Context, a Account, mediaID string) (string, error)
}
type Post struct { Caption string; Images []Image } // Image{URL, Alt}
type PublishArgs struct{ TenantID, CrosspostID uuid.UUID } // publish_crosspost, queue integrations
```

- Ported from Postitheka's `instagram.go`, without comments, with scopes `instagram_business_basic,instagram_business_content_publish`. Errors are `vendorapi`'s.
- Tables, created in Task 21's migration: `social_connections(id, platform 'instagram', external_id, username, token_sealed, issued_at, expires_at, status 'pending'|'active'|'needs_reauth'|'disconnected', state_hash, state_expires_at)`, `UNIQUE (tenant_id, platform)`; `crossposts(id, post_id, external_id, caption, state 'queued'|'container'|'published'|'failed', container_id, poll_count, ig_media_id, permalink, error_code)`, `UNIQUE (tenant_id, post_id, external_id)`, cascade from `posts`. A failed one may be tried again.
- Disconnecting clears the token and keeps the row and the `crossposts`, so reconnecting the same account cannot post a photo twice.
- `GET /api/oauth/instagram/callback`, a plain Echo route with Task 18's rules; redirects to `/app/studio?instagram=connected|denied|failed`.
- Operations, owner: `connectInstagram`, `getInstagramConnection`, `disconnectInstagram`, `createCrosspost {postId, caption}`, `getCrosspost`. 409 `post_not_published`, `already_crossposted`, `not_connected`; 422 `invalid_caption` (2200 runes, 30 hashtags, 20 mentions), `aspect_unsupported` naming the image, and `aspect_mixed`, decided at once by `InstagramFits` and `InstagramFitsWith` on the media's stored sizes. Alt text comes from `post_media.alt`, cut at 1000.
- `publish_crosspost`: wait for renditions → create the container and **commit its id** → snooze 30 s until `finished`, at most 10 times counted in `poll_count` (a snooze spends no River attempt) → publish. On an unclear answer, ask `ContainerStatus`: `published` → done; `finished` → publish again; unknown → failed with `check_instagram`.
- `refresh_social_all`, daily, lists the studios through `Global` and enqueues `refresh_social_token{TenantID}` on `integrations`: tokens older than 7 days; `needs_reauth` with one `send_social_reconnect{TenantID, ConnectionID}` mail to the owners (queue `email`) when it is refused or expired.

- [ ] **Step 1: Check** Instagram's daily limit and the current Graph API version in Meta's docs (they say both 50 and 100 posts); the job treats the limit error as `RetryAfterError` whatever the number.
- [ ] **Step 2: Write the failing tests:** the contract suite on fake and adapter (stub transport); `TestPublishResumes`: a crash after the container → no second container; `TestAmbiguousPublish`: timeout, then `published` → one post; `TestPublishTwiceRefused`, also after disconnecting and reconnecting; `TestUnpublishedPostRefused`; `TestTallPhotoRefusedAtOnce`; the state tests of Task 18; `TestRefreshAtSevenDays`; `TestRevokedToken`; `TestSocialTokenNeverLogged`.
- [ ] **Step 3: Run** `go test ./internal/features/social/ ./internal/adapters/instagram/ ./internal/rlstest/`. Expected: FAIL.
- [ ] **Step 4: Implement.** **Step 5: Run** the API check. Expected: PASS.
- [ ] **Step 6: Commit** `feat(api): publish a post to Instagram`.

### Task 23: Cross-post in the web, and infra

**Files:** Create `src/features/integrations/{InstagramCard,CrosspostPanel}.tsx`. Modify `app.studio.tsx`, `app.portfolio.$postId.tsx`, `e2e/integrations.spec.ts`. In `platform/infra`: `secrets/tattoo/seal-instagram.sh`, values.

- On a published post: "Publicar no Instagram" opens a panel in place with every photo previewed as Instagram will crop it (a carousel at the first photo's shape), an editable caption with a counter and one confirm button. Then the state, and the link to the post. A refused photo says why. Unpublishing here does not remove it from Instagram, and the panel says so.
- Infra PR on the owner's yes: `INSTAGRAM_APP_ID` and `INSTAGRAM_APP_SECRET`, with `TOKEN_ENCRYPTION_KEY` in the same merge if it is not there yet (ruling 17).
- [ ] **Step 1: Write the failing test** with the fake: connect, publish a 3:4 photo, see the link; a 9:16 photo is refused; a second publish is not offered; axe.
- [ ] **Step 2: Run** `vp run web#e2e -- integrations`. Expected: FAIL. **Step 3: Implement.** **Step 4: Run** the web check. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): publish to Instagram`.
- [ ] **Step 6: With the owner,** on production: publish one photo to a **test** Instagram account first, then hand over to the pilot.

---

### Task 24: Docs

One part with each slice's PR: ARCHITECTURE.md (tables and stances, jobs, `integrations` queue and the 15-of-20 pool count, ports, decision log, `btree_gist` in the restore steps), AGENTS.md (`agenda`, `forms`, `calendars`, `social`; `internal/adapters`; a pitfall on formatting times in the studio's zone), DESIGN.md (agenda rows, time chips), MVP.md (tick Features 2, 4 and 5; add to "GDPR export and erase" that erase must delete Google events first, ruling 16).

- [ ] **Step 1:** Write the slice's part. **Step 2:** Run `task lint`. **Step 3: Commit** `docs: agenda slice N`.

## End-to-end verification

After each slice, on `task dev` with a fresh seed, at 390 px in light and dark:
1. Create a service and hours. Book from a second browser set to New York time; the times match the studio's.
2. Confirm. The outbox has one mail; its link opens, cancels and frees the slot.
3. With the clock moved in a test, the 48 h and 24 h reminders go out once, and not for a moved session.
4. As the guest: own sessions, "Ocupado" for the rest, no client list.
5. As an assistant: no health answers. As the owner: one audited read.
6. `task lint && task test`, `vp run ready`, the full e2e suite, and `node tools/check-bundle.ts` within its gates.

## Could not verify

- **The migration on Postgres.** `btree_gist` is marked trusted in the local 18.7 catalogue and `app_owner` owns every database, but nothing was run.
- **Google's scope labels:** only the Cloud Console shows them. The longest `freebusy` range is not checked either, so reads go in 30-day pieces.
- **Instagram's daily limit:** Meta's docs say 50 and 100.
- **Apple Calendar** may hide the new Google calendar until the artist enables it. Ask the pilot.
- **Bundle sizes** of the three new public routes: measured when built.
