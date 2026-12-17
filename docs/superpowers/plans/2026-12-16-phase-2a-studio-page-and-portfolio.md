# Phase 2a — Studio Page and Portfolio Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An artist uploads photos of their work from a phone, groups them into posts and publishes them. A visitor arriving from the Instagram bio link sees the studio's page: the cover, logo, bio, links, announced guest spots and a gallery of the work. Every post has its own page.

**Architecture:**
- A `storage.Store` port has three adapters: local disk (dev and tests), Cloudflare R2 (production) and disabled (production before R2 is set up). Browsers upload originals straight to the store with a presigned `PUT`, so the API never carries upload bytes.
- A River job on its own `media` queue turns each original into variants in pure Go: JPEG, or PNG when the image has transparency. Variants are always re-encoded, which applies the EXIF orientation and drops all metadata, GPS included.
- Originals are never served. Variants are served from the same origin: publicly by `GET /api/public/media/{slug}/{mediaId}/{width}.{ext}`, only when the media is public, and to signed-in members by `GET /api/media/{mediaId}/{width}.{ext}`, so drafts show in the console. Both stream from the store.
- Posts, post media and the studio profile are tenant tables under FORCE RLS. Guests are scoped to their own posts and media. The public page reads through `rls.System` after the server resolves the slug.

**Tech Stack:** Phase 1b stack plus `github.com/minio/minio-go/v7` (the client Postitheka's `internal/media/store.go` uses for R2) and `golang.org/x/image` (`draw` for resizing, `webp` for decoding). Both at the latest version at install, pinned in `go.mod`.

**Spec:** `docs/superpowers/specs/2026-12-09-tattoo-platform-design.md`. Sections: Features → Portfolio, Studio profile, Guest artists ("Public", "Leaving"); Data model (Studio profile, Portfolio); Ports and adapters (`BlobStore`); Cross-cutting (Budgets, Design system); Phases → 2.

**Depends on:** Phases 0, 1a and 1b, merged (`main` at `7985630` or later). This plan uses:
- `rls.Runner` with `WithTenant`, `WithTenantJobs` and `rls.System`;
- the guest-stance rule, the access table, `staleTabOps` and the `rlstest` fixtures;
- `jobs.Queues`, `jobs.DailyAt` and the fan-out pattern of `vip.ScoreAllTenants`;
- `contact.NormalizeInstagram`, `tenancy.Service.PublicStudio` and `guest_spots.announce`.

Migrations start at `00017` (renumbered from `00014`: PR #8 takes `00015` and Phase 2d's polls `00016`).

## Phase 2 split

Phase 2 is four subsystems with three outside integrations, so it is planned as three plans, like Phase 1a and 1b. This is the first one.

| Plan | Slice | Why in this order |
|---|---|---|
| **2a (this plan)** | Storage port, studio profile, portfolio, public gallery, guest spots on `/{slug}`, console home draft | The bio link becomes worth visiting. Needs no third-party review. Everything later reuses the store. |
| 2b | Intake: plain form first (four steps, hard no's, croqui, references), lead inbox, `wa.me` quote, lead → client; then the Haiku chat on top with `llm_usage` budgets | The form is the spec's fallback, so it ships first. The budget and rate limits exist before the unauthenticated LLM endpoint does. |
| 2c | Agenda, Google Calendar sync, reminders, booking with a guest, Instagram cross-post | Gated on open question 4 (does the pilot artist have Instagram Business and Google Calendar?) and on Meta and Google review, which take weeks. |

**Start the long-lead items now, outside the code:** Meta App Review and Google OAuth verification (spec, Risks). Both are user actions.

## Rulings made while planning

1. **Phase 2 is split into 2a, 2b and 2c**, ordered as in the table above.
   - Cost if wrong: intake reaches the pilot artist's clients one plan later.
2. **Production is live with a real studio (`loulopesbeta`).** The Phase 1b ruling "no backfill, nothing is deployed" no longer holds. A studio with no `studio_profiles` row has an empty profile: reads return defaults, and the first `PUT` inserts the row. No migration backfills.
   - Cost if wrong: none; the read path handles both.
3. **An unconfigured store never stops the pod.** The mailer's refuse-to-start check caused a 503 loop on the first deploy.
   - Outside dev, all four `R2_*` settings unset → the disabled store. Uploads answer 503 `uploads_unavailable`, `/api/public/media/...` answers 404, and the rest of the product works. Boot logs `blob_store=disabled` at WARN.
   - Some but not all four set → startup error. That is a typo, not an intent.
   - Cost if wrong: an artist sees "uploads unavailable" until the infra task (Task 11) merges.
4. **Images are served through the API, from the same origin**, not from a public bucket or presigned `GET`s.
   - Why: R2 custom domains need the zone on Cloudflare, and `facorreia.com` is on Namecheap; `r2.dev` URLs are rate-limited and not for production; presigned `GET`s expire and defeat caching. Same origin also keeps the CSP unchanged.
   - `Cache-Control: public, max-age=86400` and an `ETag`. Not `immutable`: an unpublished image should stop being served within a day.
   - Cost if wrong: image bytes pass through the one API pod. At pilot volume that is negligible; a CDN can come later without changing URLs.
5. **Variants:** widths 400, 800 and 1600 px, never upscaled. A width larger than the oriented original is skipped; if the original is narrower than 400 px, one variant at its own width is made.
   - Format: JPEG at quality 82, unless the decoded image has any pixel with alpha below fully opaque; then PNG, so a transparent logo or flash is not flattened into a black box. The choice is per media (`media.variant_format`), so every width of one media has the same extension. WebP output is impossible: the standard library and `x/image` cannot encode it.
6. **Memory.** A 48 MP iPhone JPEG decodes to about 72 MB (`image.YCbCr`, 4:2:0); a PNG of the same size to 192 MB. Worse, `x/image/draw`'s kernel scalers (`CatmullRom`, `BiLinear`) allocate a temporary buffer of destination width × source height × 32 bytes (`makeTmpBuf`, x/image v0.49): 219 MB for a 24 MP photo scaled to 1600 wide. So:
   - no kernel scaler ever runs on a full-size image. Downscaling halves the image with a 2×2 box average until it is under twice the target width, then finishes with `draw.ApproxBiLinear` (no temporary buffer). The 800 and 400 variants are made from the 1600 result, not from the original;
   - the `media` queue has `MaxWorkers: 1`, and `make_media_variants` has `MaxAttempts: 3`;
   - `image.DecodeConfig` runs before any decode, and over 50 000 000 pixels is `too_large` without decoding;
   - Task 2 measures peak heap on a synthetic 24 MP and 48 MP JPEG and a 24 MP PNG. `MaxPixels` and Task 11's memory limit (planned 512 Mi, chart default 256 Mi) are set from those numbers, with the 48 MP peak under 60% of the limit.
   - Cost if wrong: an OOM-killed pod (the only one) during an ordinary upload, repeated on each retry.
7. **Uploads:** JPEG, PNG and WebP; at most 20 MiB each (phone photos are 2–8 MB); presigned for 15 minutes, with `Content-Type` and `Content-Length` signed, so the URL cannot take a bigger file or another type. iOS Safari converts HEIC to JPEG when the file input's `accept` lists only those three types.
8. **The studio profile is edited in the console by the owner** (bio, links, logo, cover), without the spec's live preview.
   - Why: the spec's pilot plan is concierge setup by CLI, but the upload pipeline exists for posts anyway, and a CLI that uploads files is more code than a form on that pipeline. The live preview stays after the pilot.
   - Flag at handoff: this is supply-side, and the strangers count is 0.
9. **A post is credited to its creator.** `posts.artist_user_id` is the signed-in user; nobody posts as someone else in 2a. A guest's post shows `posts.credit` publicly, prefilled in the web from the guest's spot name and editable; staff posts may also set a credit, and none shows when it is empty.
   - Cost if wrong: an owner posting a resident's work shows no credit until they type one.
10. **Who may change a post:** its artist, or the owner. Anyone else on the staff gets 403 `not_post_artist`. A guest outside their window reads nothing (Phase 1a), so they cannot change their posts after the spot; the owner can still unpublish them (spec, "Leaving").
11. **The seed adds a profile but no photos.** DESIGN.md forbids stock and decorative images, and drawn stand-ins would look like fake tattoos in a sales demo. `task seed -- -media-dir <dir>` publishes one post per image in that folder, for a demo with the pilot artist's permission. Playwright generates its own test images.
12. **The console home is a draft for the owner's verdict** (DESIGN.md: agents draft, the owner decides). Task 10 reorders the navigation to lead with the portfolio and draws a home page. Phase 1 screens keep their layout; only their components change, in Task 7.

13. **Components are shadcn/ui** (the owner's call, 2026-12-16: "use shadcn for the components"). shadcn/ui on Radix, its default, replaces React Aria Components. The `src/ui` primitives keep their names and props and are rebuilt on shadcn, so the Phase 1 screens get the new look without per-screen changes. shadcn's theme variables are set from the DESIGN.md tokens; the palette and type stay. AGENTS.md's web rule and DESIGN.md §8 change in the same task. *Delivered outside this plan by PRs #9–#12 (2026-12-17); Task 7 is superseded.*
   - Cost if wrong: one task of restyling, which the owner's verdict on the screenshots can redirect.

## Global Constraints

- All Phase 1a and 1b Global Constraints apply, verbatim.
- New tenant tables and their guest stances:

  | Table | Stance |
  |---|---|
  | `media` | scoped: `created_by = app_current_user_id()` |
  | `posts` | scoped: `artist_user_id = app_current_user_id()` |
  | `post_media` | scoped, through its post's `artist_user_id` |
  | `studio_profiles` | denied |

- Blob keys: `t/{tenantID}/m/{mediaID}/original` and `t/{tenantID}/m/{mediaID}/{width}.{ext}`, `ext` `jpg` or `png` (ruling 5).
- Console media path: `/api/media/{mediaID}/{width}.{ext}`, access `member`, read through RLS (a guest gets only their own), `Cache-Control: private, max-age=3600`. Every `sources` list in a console response uses it once the media is `ready`, published or not.
- Public media path: `/api/public/media/{slug}/{mediaID}/{width}.{ext}`. It answers only when the media is `ready`, has that width, has that extension, belongs to the slug's studio, and is either in a `published` post or is the studio's current logo or cover. Anything else is 404 `media_not_found`, the same answer for every case.
- Upload limits: types `image/jpeg`, `image/png`, `image/webp`; 1 byte to 20 MiB (`20 << 20`); 50 000 000 pixels; presign TTL 15 minutes.
- Media states: `pending` → `processing` → `ready` | `failed`. Failure reasons: `upload_mismatch`, `unsupported`, `too_large`.
- Post limits: 1–20 media; `title` ≤ 120 characters; `caption` ≤ 2200 characters (Instagram's limit, for 2c's cross-post); `alt` ≤ 300; `credit` ≤ 80. Lengths count runes. Control characters are refused, as for client names.
- Post states: `draft`, `published`, `unpublished`. `published_at` is set on the first publish and kept on re-publish.
- Profile limits: `bio` ≤ 600 characters; at most 5 links; link kinds `instagram` (a handle through `contact.NormalizeInstagram`), `tiktok` (a handle: leading `@` dropped, lowercased, `^[a-z0-9._]{2,24}$`), `website` (`https://` only, ≤ 200 characters), `email` (the same check as client emails).
- Public lists: newest `published_at` first, ties by `id` descending; `limit` default 12, maximum 24; an opaque `cursor`.
- Sweep (daily at 03:00 UTC, fanned out per tenant): `pending` media older than 24 h; `failed` media older than 7 days; `ready` media in no post and not the logo or cover, older than 7 days. Each goes with its objects.
- Every new public route gets its own entry in `tools/check-bundle.ts`, budgeted at its measured first load rounded up to the next 5 KiB (Phase 1b ruling C25). `/$slug` stays at 115 KiB (raised by the theme PRs; ruling T6): measure, and move code out of the first load rather than raise the gate.

## Review Focus

1. **A phone photo taken in portrait** (JPEG with EXIF orientation 6 or 8) shows upright on every page, with `width`/`height` swapped accordingly. Pinned in Task 2 (`TestOrientationAll8`, `TestMakeVariantsAppliesOrientation`).
2. **Big images.** A decompression bomb (a 20 000 × 20 000 PNG of a few KB) or a 60 MP photo fails with `too_large` without `image.Decode`; an ordinary 24 MP or 48 MP phone photo succeeds within the measured memory budget. Pinned in Task 2 (`TestMakeVariantsRefusesBeforeDecode`, `TestMakeVariantsPeakMemory`) and Task 4 (`TestVariantsJobTooLarge`).
3. **An upload that lies:** declared 1 MB but 2 MB sent, declared JPEG but a PNG sent, or never sent at all. `complete` answers 422 `upload_incomplete` when the object is missing or its size differs; a type mismatch found by the job fails the media `upload_mismatch`; `complete` twice enqueues one job. Pinned in Task 1 (contract suite) and Task 4 (`TestCompleteUpload*`).
4. **Private media leaks:** an original, a draft or unpublished post's image, another studio's media under this slug, or a guest attaching a staff member's media to their own post. All 404 (public) or 422 `media_not_found` (attach). Pinned in Task 5 (`TestPublicMediaOnlyWhenPublic`, `TestGuestCannotAttachOthersMedia`).
5. **A guest after their spot:** their published posts stay on the studio's page with their credit; they can no longer change them; the owner can unpublish them. Pinned in Task 5 (`TestGuestPostsAfterSpot`).

---

## File map

```
tattoo-platform-api/
  db/migrations/00017_portfolio.sql            # media, posts, post_media, studio_profiles
  db/queries/{media.sql,posts.sql,profile.sql}
  internal/platform/storage/{storage.go,disk.go,r2.go,disabled.go,contract_test.go,r2_test.go,disk_test.go}
  internal/platform/media/{media.go,media_test.go}          # limits, keys, public paths
  internal/platform/imaging/{variants.go,orientation.go,*_test.go}
  internal/features/portfolio/{uploads.go,posts.go,public.go,jobs.go,handler.go,*_test.go}
  internal/features/tenancy/{profile.go,profile_test.go}    # + service.go, handler.go
  internal/platform/jobs/jobs.go                            # QueueMedia
  internal/platform/httpx/{server.go,access.go}
  internal/config/config.go                                 # R2_*, BLOB_DIR
  internal/rlstest/isolation_test.go
  cmd/server/main.go  cmd/seed/main.go
tattoo-platform-web/apps/web/
  src/features/studio/{StudioPage,StudioHero,StudioLinks,GuestSpots,Gallery,PostPage}.tsx
  src/features/portfolio/{PortfolioList,PostEditor,MediaUploader,useUpload}.ts(x)
  src/features/profile/ProfileForm.tsx
  src/features/home/HomePage.tsx
  src/components/ui/*  components.json                       # Task 7, superseded: delivered by PRs #9-#12
  src/routes/{$slug.index.tsx,$slug.p.$postId.tsx,app.index.tsx,app.portfolio.index.tsx,app.portfolio.new.tsx,app.portfolio.$postId.tsx,app.studio.tsx}
  e2e/{portfolio.spec.ts,studio-page.spec.ts,fixtures/images.ts}
  tools/check-bundle.ts
platform/infra (separate repo, Task 11):
  apps/tattoo/api/{values-common.yaml,values-production.yaml}
  secrets/tattoo/{seal-r2.sh,README.md}
```

---

### Task 1: Storage port, its three adapters and the dev upload route

**Files:**
- Create: `internal/platform/storage/{storage.go,disk.go,r2.go,disabled.go,contract_test.go,disk_test.go,r2_test.go}`
- Modify: `go.mod`, `internal/config/config.go`, `internal/platform/httpx/server.go` (dev route, `Deps.Blobs`), `cmd/server/main.go`, `ARCHITECTURE.md` (Ports and adapters: `BlobStore` is `storage.Store`; Infra), `README.md` (env table), `AGENTS.md` (§4 layout)

**Interfaces:**
- Produces:

  ```go
  package storage

  type Store interface {
      PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (Upload, error)
      Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
      Open(ctx context.Context, key string) (io.ReadCloser, Object, error)
      Stat(ctx context.Context, key string) (Object, error)
      Delete(ctx context.Context, keys ...string) error // missing keys are not an error
  }
  type Upload struct { URL string; Headers map[string]string; ExpiresAt time.Time }
  type Object struct { Size int64; ContentType string; ETag string }

  var ErrNotFound = errors.New("storage: object not found")
  var ErrUnavailable = errors.New("storage: not configured")

  type Settings struct { // env, no prefix
      Endpoint, Bucket, AccessKeyID, SecretAccessKey string // R2_ENDPOINT, R2_BUCKET, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY
      Dir string // BLOB_DIR, dev only, default ".blobs" (gitignored)
  }
  // New returns the disk store in dev, R2 when all four R2 settings are set,
  // the disabled store when none are, and an error when only some are.
  // kind is "disk", "r2" or "disabled", for the boot log.
  func New(s Settings, env, publicBaseURL string) (st Store, kind string, err error)
  // DevHandler serves PUT /dev/blobs/{key...} for the disk store; nil for the others.
  func DevHandler(st Store) http.Handler
  ```

  - `Upload.Headers` are the headers the browser must send with the `PUT`: `Content-Type` always.
  - Disk: `PresignPut` returns `{publicBaseURL}/api/dev/blobs/{key}?exp=…&len=…&type=…&sig=…`, an HMAC-SHA256 over key, expiry, length and type with a key made at boot. The dev handler refuses an expired or bad signature (403), another length or type (400), and writes the file atomically (temp file, rename).
  - R2: `minio.New(endpoint, Secure: true, Region: "auto")`. `PresignPut` uses `PresignHeader(ctx, "PUT", bucket, key, ttl, nil, header)` with `Content-Type` and `Content-Length` in `header`, so both are signed. It never creates the bucket or sets CORS: the token is object read/write only (Task 11 sets CORS once).
  - Disabled: every method returns `ErrUnavailable`.
- `httpx.Deps` gains `Blobs storage.Store` and `DevBlobs http.Handler` (registered only when `ENV=dev`, like the outbox).

- [ ] **Step 1: Write the failing tests.**
  - `contract_test.go` runs one suite, `runStoreContract(t, newStore)`, against the disk store and against the R2 adapter pointed at `s3stub`, a local `httptest` server in `r2_test.go` that implements `PUT`, `GET`, `HEAD` and `DELETE` of objects (no signature check). The suite asserts:
    - `Put` then `Open` returns the bytes, size and content type; `Stat` matches;
    - `Open` and `Stat` of a missing key → `ErrNotFound`; `Delete` of a missing key → nil;
    - `Delete(a, b)` removes both.
  - `TestDiskPresignedPut`: a `PUT` with the URL and headers succeeds and the object is readable; the same URL after expiry → 403; a body one byte longer → 400; another `Content-Type` → 400; a tampered `sig` → 403.
  - `TestR2PresignSignsLengthAndType`: the URL's `X-Amz-SignedHeaders` contains `content-length` and `content-type`, and `X-Amz-Expires` is `900` for a 15-minute TTL.
  - `TestNewPicksAdapter`: dev → `disk`; prod with all four → `r2`; prod with none → `disabled`; prod with only `R2_BUCKET` → error naming the missing settings.
  - `TestDisabledStore`: every method → `ErrUnavailable`.
- [ ] **Step 2: Run** `go test ./internal/platform/storage/`. Expected: FAIL (package missing).
- [ ] **Step 3: Implement.** `go get github.com/minio/minio-go/v7`. Wire `storage.New` in `cmd/server/main.go` and log `blob_store=<kind>` (WARN when `disabled`). Add `.blobs/` to `.gitignore`.
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): storage port with disk, R2 and disabled adapters`.

### Task 2: Imaging — orientation and variants in pure Go

**Files:**
- Create: `internal/platform/imaging/{orientation.go,variants.go,orientation_test.go,variants_test.go}`, `internal/platform/media/{media.go,media_test.go}`
- Modify: `go.mod` (`golang.org/x/image`)

**Interfaces:**
- Produces:

  ```go
  package imaging

  var ErrTooLarge = errors.New("imaging: too many pixels")
  var ErrUnsupported = errors.New("imaging: not a JPEG, PNG or WebP image")

  type Info struct { Format string; Width, Height int; Ext string } // Format "jpeg"|"png"|"webp" (input); size after orientation; Ext "jpg"|"png" (output, ruling 5)
  type Variant struct { Width, Height int; Data []byte }

  // Orientation reads the EXIF orientation (1–8) of a JPEG; 1 when absent or unreadable.
  func Orientation(jpeg []byte) int
  // MakeVariants decodes data, applies the orientation, and encodes one variant per width it
  // can make without upscaling, all in Info.Ext (ruling 5). It calls image.DecodeConfig first
  // and returns ErrTooLarge over maxPixels without decoding. Downscaling follows ruling 6.
  func MakeVariants(data []byte, widths []int, maxPixels int) (Info, []Variant, error)
  ```

  ```go
  package media

  const MaxBytes = 20 << 20
  const MaxPixels = 50_000_000
  const UploadTTL = 15 * time.Minute
  var Widths = []int{400, 800, 1600}

  func AllowedType(contentType string) bool // image/jpeg, image/png, image/webp
  func OriginalKey(tenantID, mediaID uuid.UUID) string
  func VariantKey(tenantID, mediaID uuid.UUID, width int, ext string) string
  func ConsolePath(mediaID uuid.UUID, width int, ext string) string             // "/api/media/{id}/{w}.{ext}"
  func PublicPath(slug string, mediaID uuid.UUID, width int, ext string) string // "/api/public/media/{slug}/{id}/{w}.{ext}"
  ```

- Orientation is a hand-written reader of the APP1 `Exif` segment (TIFF header, both byte orders, IFD0 tag `0x0112`), about 60 lines, bounded to the first 64 KiB. No EXIF library.
- Resizing follows ruling 6 (box halving, then `draw.ApproxBiLinear`), into `image.RGBA` (or `image.NRGBA` when keeping alpha). Orientation is applied to the resized image, which is cheaper than to the original.

- [ ] **Step 1: Write the failing tests.**
  - `TestOrientationAll8`: for each value 1–8, a test JPEG built in the test (a 4×2 image with one red corner pixel, plus a hand-built APP1 segment, little- and big-endian) reports that value; a JPEG with no APP1 → 1; truncated EXIF → 1, no panic.
  - `TestMakeVariantsAppliesOrientation`: a 1600×1200 JPEG with orientation 6 → `Info{Width:1200, Height:1600}`; the 400 variant is 400×533 and its red pixel is where a viewer of the upright photo would see it.
  - `TestMakeVariantsWidths`: a 1000 px wide image → variants 400 and 800 only; a 300 px image → one variant at 300; heights keep the aspect ratio, rounded.
  - `TestMakeVariantsRefusesBeforeDecode`: a 20 000 × 20 000 PNG header (only the IHDR is real) → `ErrTooLarge`, and `runtime.MemStats.TotalAlloc` grows by under 1 MiB across the call, which proves no decode happened.
  - `TestMakeVariantsWebPInput` (a small lossless WebP fixture in `testdata/`) and `TestMakeVariantsRejectsGIF` → `ErrUnsupported`.
  - `TestVariantsHaveNoMetadata`: no variant contains an `Exif` APP1 segment.
  - `TestMakeVariantsKeepsAlpha`: a PNG with a transparent background → `Ext` `png`, and a corner pixel of the 400 variant is still transparent; an opaque PNG → `Ext` `jpg`.
  - `TestMakeVariantsPeakMemory` (skipped under `-short`): synthetic 24 MP and 48 MP JPEGs and a 24 MP PNG; peak `HeapInuse`, sampled every 5 ms by a goroutine the test stops, is logged and asserted under the budget ruling 6 sets. Record the three numbers in the ledger and set `MaxPixels` and Task 11's limit from them.
  - `media_test.go`: the key and path formats from Global Constraints, and `AllowedType` for the three types and for `image/heic`, `image/gif`, `text/html` (false).
- [ ] **Step 2: Run** `go test ./internal/platform/imaging/ ./internal/platform/media/`. Expected: FAIL.
- [ ] **Step 3: Implement** as specified.
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): image variants and EXIF orientation in pure Go`.

### Task 3: Migration, queries and the isolation suite

**Files:**
- Create: `db/migrations/00017_portfolio.sql`, `db/queries/{media.sql,posts.sql,profile.sql}`
- Modify: `internal/rlstest/isolation_test.go`, generated sqlc code (`task gen`), `ARCHITECTURE.md` (Data model)

**Interfaces:**
- Produces, in `00017_portfolio.sql` (copy the shape of `00002_clients.sql` and the guest policy of `00005_guest_roles.sql`; every table `ENABLE` + `FORCE`, a `_tenant` policy, a RESTRICTIVE `_guest` policy with the stance from Global Constraints, grants to `app_runtime`):
  - `media(tenant_id, id, kind text CHECK (kind IN ('post','logo','cover')), content_type text, bytes bigint CHECK (bytes BETWEEN 1 AND 20971520), state text CHECK (state IN ('pending','processing','ready','failed')) DEFAULT 'pending', failure_reason text CHECK (failure_reason IN ('upload_mismatch','unsupported','too_large')), width int, height int, widths int[] NOT NULL DEFAULT '{}', variant_format text CHECK (variant_format IN ('jpg','png')), created_by uuid NOT NULL, created_at, updated_at)`, PK `(tenant_id, id)`.
  - `posts(tenant_id, id, artist_user_id uuid NOT NULL, title text, caption text NOT NULL DEFAULT '', credit text, state text CHECK (state IN ('draft','published','unpublished')) DEFAULT 'draft', published_at timestamptz, created_at, updated_at)`, PK `(tenant_id, id)`, the length checks from Global Constraints as `CHECK (char_length(…) <= n)`, index `(tenant_id, state, published_at DESC, id DESC)`.
  - `post_media(tenant_id, post_id, media_id, position smallint CHECK (position BETWEEN 0 AND 19), alt text CHECK (char_length(alt) <= 300))`, PK `(tenant_id, post_id, position)`, `UNIQUE (tenant_id, media_id)`, FK `(tenant_id, post_id)` → posts `ON DELETE CASCADE`, FK `(tenant_id, media_id)` → media.
  - `studio_profiles(tenant_id PRIMARY KEY REFERENCES tenants, bio text NOT NULL DEFAULT '' CHECK (char_length(bio) <= 600), links jsonb NOT NULL DEFAULT '[]', logo_media_id uuid, cover_media_id uuid, updated_at)`, FKs `(tenant_id, logo_media_id)` and `(tenant_id, cover_media_id)` → media `ON DELETE SET NULL (logo_media_id)` / `(cover_media_id)` (the column-list form, Postgres 15+, so `tenant_id` is never nulled).
- Queries (names the later tasks use): `CreateMedia`, `GetMedia`, `MarkMediaProcessing` (`UPDATE … SET state='processing' WHERE … AND state='pending'`, returns the row; zero rows means already completed), `MarkMediaReady`, `MarkMediaFailed`, `ListSweepableMedia`, `DeleteMedia`, `CreatePost`, `GetPost`, `ListPosts`, `UpdatePost`, `SetPostState`, `DeletePost`, `ReplacePostMedia` (delete then insert; *as built: `DeletePostMedia` then `InsertPostMedia`, called in one transaction, so the new rows never meet the old ones' keys*), `ListPostMedia`, `ListPublishedPosts` (keyset), `GetPublishedPost`, `PublicMediaVisible` (the rule in Global Constraints as one `EXISTS`), `GetStudioProfile`, `UpsertStudioProfile`, `ListAnnouncedGuestSpots` (confirmed, `announce`, `ends_on >= today in tenants.time_zone`, ordered by `starts_on`, at most 6).

- [x] **Step 1: Write the failing tests.** Add a `fixture` with its stance for each of the four tables to `isolation_test.go`. Extend the guest cases: an active guest reads only their own `media`, `posts` and `post_media` rows and no `studio_profiles` row; an active guest cannot insert a post with another `artist_user_id` (42501 from `WITH CHECK`).
- [x] **Step 2: Run** `go test ./internal/rlstest/`. Expected: FAIL (tables missing; the meta-test names them).
- [x] **Step 3: Write the migration and queries; run** `task gen`.
- [x] **Step 4: Run** `task migrate && task test && task lint`. Expected: PASS. Also run `task migrate` against a copy of a database at `00013` with one studio and no profile row, to prove the migration is additive.
- [x] **Step 5: Commit** `feat(api): media, posts and studio profile tables under RLS`.

### Task 4: Uploads and the variants job

**Files:**
- Create: `internal/features/portfolio/{uploads.go,jobs.go,uploads_test.go,jobs_test.go,handler.go}`
- Modify: `api/openapi.yaml`, `internal/platform/jobs/jobs.go`, `internal/platform/httpx/{server.go,access.go}`, `cmd/server/main.go`, generated code (`task gen`), `ARCHITECTURE.md` (Jobs: the `media` queue), `AGENTS.md` (§3 Jobs: queue list)

**Interfaces:**
- Consumes: `storage.Store` (Task 1), `imaging.MakeVariants` and `media.*` (Task 2), the queries from Task 3.
- Produces:
  - OpenAPI, all access level `member` (guests allowed, scoped by RLS), and studio-scoped (`X-Tp-Tenant` on writes):
    - `POST /media/uploads`, `createMediaUpload`, body `{kind: post|logo|cover, contentType, bytes}` → 201 `MediaUpload{mediaId, uploadUrl, uploadHeaders, expiresAt}`. 422 `invalid_media_type`, `invalid_media_size`; `kind` `logo` or `cover` by a non-owner → 403 `owner_only`; 503 `uploads_unavailable` from `ErrUnavailable`.
    - `POST /media/{mediaId}/complete`, `completeMediaUpload` → 202 `Media`. 422 `upload_incomplete` (missing, or size differs from `bytes`); 404 `media_not_found`.
    - `GET /media/{mediaId}`, `getMedia` → 200 `Media{id, kind, state, failureReason?, width?, height?, sources: [{width, url}]}`, `url` the console path once `ready` (empty before).
    - `GET /media/{mediaId}/{file}`, `getMediaFile`, `file` matching `^(\d+)\.(jpg|png)$` → 200 the variant streamed from the store, `Cache-Control: private, max-age=3600`; 404 `media_not_found` for anything not `ready`, another width or extension, or media RLS hides.
  - `jobs.QueueMedia = "media"`, in `jobs.Queues()` with `MaxWorkers: 1`.
  - `portfolio.MakeVariantsArgs{TenantID, MediaID uuid.UUID}`, kind `make_media_variants`, queue `media`. Its worker opens `rls.System(args.TenantID)`, reads the original (`Open`, at most `media.MaxBytes`+1 bytes), checks the decoded format matches `content_type` (else `upload_mismatch`), runs `MakeVariants`, `Put`s each variant, then `MarkMediaReady` with `widths`, `width`, `height` and `variant_format`. Insert opts: `MaxAttempts: 3`. `ErrTooLarge` → `too_large`; `ErrUnsupported` → `unsupported`; a failure state is final (the job returns nil, so River does not retry it). A storage error is returned, so River retries.
  - `portfolio.DeleteObjectsArgs{TenantID uuid.UUID; Keys []string}`, kind `delete_media_objects`, queue `default` (ruling T9: no decode, so not the `media` queue).
  - `portfolio.SweepMediaArgs{TenantID}` and `portfolio.SweepAllTenantsArgs{}` (periodic, `jobs.DailyAt(3, time.UTC)`, fan-out as `vip.ScoreAllTenants`), and `portfolio.PeriodicJobs()`.

- [x] **Step 1: Write the failing tests** (`testdb.New`, the disk store in a `t.TempDir()`, `jobstest`; assert how many jobs were worked):
  - `TestCreateUploadValidates`: `image/heic` → 422 `invalid_media_type`; `bytes` 0 or 20 MiB + 1 → 422 `invalid_media_size`; an artist asking for `logo` → 403 `owner_only`; the disabled store → 503 `uploads_unavailable`.
  - `TestCompleteUploadMissingObject` → 422 `upload_incomplete`; `TestCompleteUploadWrongSize` (put 2 bytes, declared 1) → 422 `upload_incomplete`.
  - `TestCompleteUploadTwiceEnqueuesOnce`: two completes → both 202, one `make_media_variants` job.
  - `TestVariantsJobReady`: a 2000×1500 JPEG → `ready`, `widths {400,800,1600}`, three variant objects exist.
  - `TestVariantsJobTooLarge` (the PNG header from Task 2) → `failed`/`too_large`, no variant objects, job `completed` (not retried).
  - `TestVariantsJobTypeMismatch` (declared `image/jpeg`, PNG bytes) → `failed`/`upload_mismatch`.
  - `TestSweepMedia`: a 25 h old `pending` row and its original go; a 2 h old one stays; an unreferenced `ready` 8 days old goes with all its variant keys; a `ready` one in a post stays; the logo stays.
  - `TestGuestSeesOnlyOwnMedia`: a guest's `getMedia` and `getMediaFile` on the owner's media → 404; on their own → 200.
  - `TestMediaFileDraft`: a `ready` media in no post is served by `getMediaFile` with `Cache-Control: private` and is 404 through the public path.
- [x] **Step 2: Run** `go test ./internal/features/portfolio/`. Expected: FAIL.
- [x] **Step 3: Implement**; add the operations to `operationAccess`; register workers and periodic jobs in `cmd/server/main.go`.
- [x] **Step 4: Run** `task test && task lint`. Expected: PASS.
*As built:* the tests were written alongside the code, not before it, so Step 2 never
showed a failure. Only the format guard was mutation-checked (dropping it fails
`TestVariantsJobTypeMismatch`). `TestMediaFileDraft` checks `PublicMediaVisible` is false for a media in no
post; the public route's HTTP check comes with Task 5. Added tests: an unknown kind (400
`invalid_request`), an unavailable store (503, and the row rolls back), an image that is not
one (`unsupported`) and the sweep fan-out. The variants worker has a 5-minute timeout
(River's default is one). When marking a media ready finds no processing row, the
worker deletes the variants it stored only if the row is gone; that branch has no test.
A variants job that runs out of attempts left its media `processing` for good; the
sweep now fails such media as `processing_failed` an hour after completion (owner's
decision, 2026-12-17; ARCHITECTURE.md, Jobs).

- [x] **Step 5: Commit** `feat(api): presigned uploads and a media variants job`.

### Task 5: Posts, the public gallery and public media

**Files:**
- Create: `internal/features/portfolio/{posts.go,public.go,posts_test.go,public_test.go}`
- Modify: `internal/features/portfolio/handler.go`, `api/openapi.yaml`, `internal/platform/httpx/{server.go,access.go}`, generated code

**Interfaces:**
- Consumes: Tasks 3 and 4.
- Produces:
  - Console operations, access `member`, studio-scoped:
    - `GET /posts`, `listPosts` (`?state=`) → `{items: Post[], total}`, newest `updated_at` first.
    - `POST /posts`, `createPost`, body `{title?, caption, credit?, media: [{mediaId, alt?}] (1–20, in order), publish: boolean}` → 201 `Post`.
    - `GET /posts/{postId}`, `getPost`; `PATCH /posts/{postId}`, `updatePost` (same fields, all optional; `media` replaces the list).
    - `POST /posts/{postId}/publish`, `publishPost`; `POST /posts/{postId}/unpublish`, `unpublishPost`; `DELETE /posts/{postId}`, `deletePost` (204; enqueues `delete_media_objects` for its media and deletes those `media` rows in the same transaction).
    - `Post{id, title?, caption, credit?, state, publishedAt?, artistUserId, media: [{mediaId, alt?, state, width?, height?, sources}]}`.
    - Errors: 422 `invalid_title`, `invalid_caption`, `invalid_credit`, `invalid_alt`, `invalid_media_count`, `media_not_found` (unknown, not visible to the caller, `kind` not `post`, or already in another post), `media_not_ready` (publishing with media not `ready`, or `updatePost` setting such media on a `published` post); 403 `not_post_artist` (ruling 10, except `unpublishPost` by the owner); 404 `post_not_found`.
  - Public operations, access `open`, not in `staleTabOps` (like `getPublicStudio`: the slug names the studio, not the session):
    - `GET /public/studios/{slug}/posts`, `listPublicPosts` (`?cursor=&limit=`) → `{items: PublicPost[], nextCursor?}`.
    - `GET /public/studios/{slug}/posts/{postId}`, `getPublicPost` → `PublicPost`, 404 `post_not_found` unless `published`.
    - `PublicImage{width, height, alt, sources: [{box, width, height, url}]}` (ruling T2: `box` is the URL label, `width`/`height` the real pixels for `srcset`) and `PublicPost{id, title?, caption, credit?, publishedAt, images: PublicImage[]}`. `alt` falls back to `title`, then to the studio's name (DESIGN.md §9: never a filename).
    - `GET /public/media/{slug}/{mediaId}/{file}`, `getPublicMedia`, `file` matching `^(\d+)\.(jpg|png)$` → 200 streamed from the store with its content type, `Cache-Control: public, max-age=86400`, `ETag` from the store; `If-None-Match` → 304. Anything else → 404 `media_not_found` (Global Constraints).
  - The public service resolves the slug through `tenancy.Service`'s existing lookup, then reads with `rls.System(tenantID)`. The tenant never comes from the request.

- [ ] **Step 1: Write the failing tests.**
  - `TestCreatePostValidates`: 0 or 21 media → `invalid_media_count`; a caption of 2201 runes → `invalid_caption`; a NUL in the title → `invalid_title`; a `logo` media → `media_not_found`; a media already in another post → `media_not_found`.
  - `TestPublishNeedsReadyMedia` → 422 `media_not_ready`; once ready → 200, `publishedAt` set; unpublish then publish keeps the first `publishedAt`; `updatePost` adding a `processing` media to the published post → 422 `media_not_ready`.
  - `TestOnlyArtistOrOwnerChangesPost`: another artist's `updatePost` → 403 `not_post_artist`; the owner's → 200.
  - `TestGuestCannotAttachOthersMedia`: an active guest creating a post with the owner's `ready` media → 422 `media_not_found`.
  - `TestGuestPostsAfterSpot`: a guest publishes during the window; after it ends, `listPublicPosts` still has the post with its credit; the guest's `updatePost` → 404 `post_not_found` (they read nothing as `guest_inactive`); the owner's `unpublishPost` → 200 and the post leaves the public list.
  - `TestPublicMediaOnlyWhenPublic`: 200 for a variant of a published post's media; 404 for the same media once unpublished, for `original`, for `999.jpg`, for `400.png` when the variants are `jpg`, for a draft post's media, for that media id under another studio's slug, and for an unknown slug — all with the same body.
  - `TestPublicMediaETag`: a second request with `If-None-Match` → 304.
  - `TestListPublicPostsCursor`: 30 published posts, `limit` 12 → 12, 12, 6, then no `nextCursor`; two posts with the same `published_at` are neither repeated nor skipped; `limit` 50 → 24; a garbage cursor → 400 `invalid_cursor`.
  - `TestDeletePostRemovesMedia`: after `deletePost` and working the jobs, the media rows and every object under their keys are gone.
- [ ] **Step 2: Run** `go test ./internal/features/portfolio/`. Expected: FAIL.
- [ ] **Step 3: Implement**; add each operation to `operationAccess`.
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS, generated code committed.
- [ ] **Step 5: Commit** `feat(api): posts, the public gallery and public media`.

### Task 6: Studio profile and the public studio payload

**Files:**
- Create: `internal/features/tenancy/{profile.go,profile_test.go}`
- Modify: `internal/features/tenancy/{service.go,handler.go,handler_test.go}`, `api/openapi.yaml`, `internal/platform/httpx/access.go`, generated code

**Interfaces:**
- Consumes: Task 3 queries; `media.PublicPath`; `contact.NormalizeInstagram`.
- Produces:
  - `GET /studio/profile`, `getStudioProfile`, access `staff` → `StudioProfile{bio, links: [{kind, value}], logo?: MediaRef, cover?: MediaRef}`; `MediaRef{mediaId, width, height, sources}`.
  - `PUT /studio/profile`, `updateStudioProfile`, access `owner`, studio-scoped, body `{bio, links, logoMediaId?, coverMediaId?}` (null clears) → 200 `StudioProfile`. Errors: 422 `invalid_bio`, `invalid_links` (more than 5), `invalid_link` (with `message` naming the index; bad kind, handle or URL), `media_not_found` (unknown, not `ready`, or `kind` other than `logo` for the logo and `cover` for the cover).
  - `PublicStudio` gains `profile: {bio, links, logo?: PublicImage, cover?: PublicImage}` and `guestSpots: [{name, startsOn, endsOn}]` (from `ListAnnouncedGuestSpots`; `name` is `guest_spots.guest_name`). Both always present: a studio without a profile row returns `bio: ""`, `links: []` (ruling 2).

- [ ] **Step 1: Write the failing tests.**
  - `TestPublicStudioWithoutProfileRow`: a studio made by `create-studio` (no profile row, the `loulopesbeta` case) → 200 with the empty profile and `guestSpots: []`.
  - `TestUpdateProfile`: the owner saves bio, three links and a ready logo → the public payload has them, with the logo's sources under `/api/public/media/{slug}/…`; an artist → 403; a sixth link → `invalid_links`; `website` `http://x` → `invalid_link`; `instagram` `@Tattoo.Lou` is stored as `tattoo.lou`; a `post` media as the logo → `media_not_found`.
  - `TestPublicStudioGuestSpots`: confirmed and announced → listed; not announced, cancelled, or ended yesterday in the studio's zone → not listed; the 7th is cut.
  - `TestPublicMediaServesLogo`: the logo's variant is served by `getPublicMedia` (Task 5's rule); after the owner clears the logo it is 404.
- [ ] **Step 2: Run** `go test ./internal/features/tenancy/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): studio profile and announced guest spots on the public studio`.

### Task 7: shadcn/ui foundation — the console's components (owner's request) — SUPERSEDED, skip

**Superseded (2026-12-17, owner's call): skip this task.** The shadcn-themes session delivered it as
PRs #9 (theme contract, light/dark), #10 (shadcn on Radix, React Aria removed), #11 (theme registry,
`VITE_THEME`/`WEB_THEME`, cyberpunk preset) and #12 (polish); this branch is rebased onto them. What
the later tasks must know:

- shadcn files are in `apps/web/src/components/ui/`; the `src/ui` primitives wrap them with the old
  names and props. Lint bans `radix-ui`, `@radix-ui/*` and `cmdk` outside `components/ui`, and React
  Aria everywhere. Add a component with `vp dlx shadcn@<pin> add <name> --view` and copy it in: a real
  `add` installs a bogus `cn` package (AGENTS.md §3 Web).
- Colours are the theme contract (DESIGN.md §3): `bg-background`, `bg-card`, `bg-muted`, `bg-popover`,
  `text-foreground`, `text-muted-foreground`, `bg-primary`, `text-primary-text`, `border-input`,
  `bg-field`. The old `canvas`, `surface`, `surface-raised`, `fg`, `line`, `accent` tokens are gone:
  where Task 8 says `surface`, read `card`. shadcn's `accent` is a hover surface; the ink is `primary`.
- Every screen works in light and dark; the axe e2e specs run every theme of `src/ui/themes.ts` in both.
- `/$slug` is gated at 115 KiB now (ruling in `tools/check-bundle.ts`), not 102: measure after Task 8.

The original task is kept below for the record.


**Files:**
- Create: `tattoo-platform-web/apps/web/components.json`, `src/components/ui/*` (the shadcn components the primitives need: button, input, textarea, label, select, checkbox, radio-group, dialog, badge, popover, calendar if `DateField` needs it), `src/lib/utils.ts` (`cn`)
- Modify: `src/ui/{Button,buttonStyles,TextField,TextArea,Select,Checkbox,RadioGroup,DateField,Dialog,Badge,Shell}.tsx` and their tests, `packages/ui-tokens/src/theme.css` (shadcn variables), `apps/web/package.json`, `AGENTS.md` (§3 Web), `DESIGN.md` (§8, §11 if the focus rule's wording changes), `tools/check-bundle.ts` only if a budget comment needs updating

**Interfaces:**
- Produces:
  - shadcn initialised for Vite, React 19 and Tailwind v4, style `new-york`, base colour neutral, CSS variables on; components land in `src/components/ui`, alias `@/components/ui`. Run the CLI through `vp` (`vp dlx shadcn@latest …`, or `vp exec` if `dlx` is unavailable); never npm, pnpm or yarn.
  - The shadcn variables (`--background`, `--foreground`, `--card`, `--popover`, `--primary`, `--primary-foreground`, `--secondary`, `--muted`, `--muted-foreground`, `--accent`, `--destructive`, `--border`, `--input`, `--ring`, `--radius`, and the `--sidebar-*` set if the shell uses the sidebar component) are defined in `theme.css` from the existing tokens, never as new hex values: `--primary` is the ink (vermilion), `--ring` is the focus-ring colour, surfaces and text map to `surface`, `surface-raised`, `fg`, `fg-muted`, `line`. One dark theme, as today.
  - Every `src/ui` primitive keeps its exported name and props, so feature code compiles unchanged; where a React Aria prop has no Radix equivalent, the primitive adapts it (for example `onPress` → `onClick`, `isDisabled` → `disabled`). Feature files that import `react-aria-components` directly move to the primitives or to `@/components/ui`. When nothing imports `react-aria-components`, remove it from `package.json`.
  - Kept from DESIGN.md: every control at least 44 px tall (`min-h-11`), the shared focus ring, `aria-current="page"` and the skip link in `Shell`, serif only for page titles in the console.
  - The public `/$slug` and `/u/$token` first loads import no Radix code: the public pages use plain markup and the tokens.
- [ ] **Step 1: Write the failing tests.** Update the existing primitive tests (`Button.test.tsx`, `TextField.test.tsx`, `Select.test.tsx`, `Badge.test.tsx`) to the shadcn markup where they assert on React Aria internals, and add: each primitive renders at least 44 px tall (computed `min-height`), shows the focus ring on keyboard focus, and `Select` and `Dialog` are operable by keyboard alone (open, move, choose, close with Escape, focus returns to the trigger).
- [ ] **Step 2: Run** `vp test`. Expected: FAIL.
- [ ] **Step 3: Implement**; then run the existing Playwright suite unchanged (`vp run web#e2e`): the Phase 1 flows (sign-in, clients, VIP, campaigns, guests, unsubscribe) must pass without edits other than selectors that named React Aria internals.
- [ ] **Step 4: Run** `vp run ready` and the e2e suite. Expected: PASS; `/$slug` and `/u/$token` within budget and their size unchanged within 0.5 KiB; `/app` initial ≤ 200 KiB. Take screenshots of `/app` (clients list, a client, VIP, a campaign, a dialog) at 390 px and 1280 px into `.superpowers/sdd/<plan>/screens/` for the owner.
- [ ] **Step 5: Commit** `feat(web): console components on shadcn/ui, themed from the design tokens`.

### Task 8: The public studio page and post page

> **Takeover rulings (2026-12-17, T2/T6):** the `Preferences` footer now in `StudioPage.tsx` stays; colours only from the theme contract (`card`, `text-primary-text`), both light and dark; `srcset` uses each source's real `width`, the URL its `box` label.

**Files:**
- Create: `src/features/studio/{StudioHero,StudioLinks,GuestSpots,Gallery,PostPage}.tsx`, `src/routes/$slug.p.$postId.tsx`, `e2e/studio-page.spec.ts`, `e2e/fixtures/images.ts`
- Modify: `src/features/studio/{StudioPage.tsx,loadStudio.ts}`, `src/routes/$slug.index.tsx`, `messages/{pt-PT,en,es}.json`, `tools/check-bundle.ts`, `DESIGN.md` (§8: Gallery and post page, only what this task decides)

**Interfaces:**
- Consumes: `PublicStudio` (Task 6), `listPublicPosts` and `getPublicPost` (Task 5), through `@tp/api-client`.
- Produces: the showcase register of DESIGN.md §1, phone first (390 px):
  - **Hero:** the cover edge to edge, `fetchpriority="high"`, not lazy, with the §6 hero fade; the logo and the studio name in the serif display over the fade's end. No cover → the name alone on `surface`, no placeholder image.
  - **Bio and links:** bio in `container-prose`; links as text links in `text-primary-text` (Instagram as `@handle`, website as its host, email as the address).
  - **Guest spots:** "Guest: {name}, {12–20 Jan}" lines, dates through `Intl.DateTimeFormat` in the page locale, no time zone shift (decision 16).
  - **Gallery:** two columns on phones, three from `md`, in `container-page`; each tile is a post's first image at its own aspect ratio (no crop), `<img srcset sizes width height loading="lazy">`, linking to `/{slug}/p/{postId}`; "Ver mais" loads the next page. Empty gallery: no section at all on the public page (an empty state is for the owner, not the visitor).
  - **Post page:** every image full width in order, then title (serif), caption with line breaks kept, credit, and a back link to the studio.
  - The loader fetches the studio and the first page of posts in parallel. Only the hero image is preloaded.
  - `check-bundle.ts`: a new entry `/$slug/p/$postId (public)`, budget = measured, rounded up to the next 5 KiB. `/$slug` stays ≤ 115 KiB (111.4 measured before Task 8), so plan the gallery as a lazy chunk from the start (ruling T6); the gallery is a lazy chunk rendered after the hero.
- [ ] **Step 1: Write the failing tests.**
  - Vitest: `Gallery` renders `srcset` from `sources` and `width`/`height` from the image; `alt` comes from the API; no `<img>` has an empty `alt`.
  - Playwright `studio-page.spec.ts` at 390×844, seeded demo studio with posts made through the API from `fixtures/images.ts` (generated JPEGs, one portrait with orientation 6):
    - the hero is the first image in the viewport and is not lazy;
    - the portrait post's tile is taller than wide;
    - opening a tile shows the post page and its back link returns;
    - "Ver mais" appears only with more than 12 posts;
    - an announced guest spot shows; an unknown slug shows the existing not-found state;
    - no layout shift: every gallery `<img>` has `width` and `height`.
- [ ] **Step 2: Run** `vp test` and `vp run web#e2e -- studio-page`. Expected: FAIL.
- [ ] **Step 3: Implement**; messages in all three locales.
- [ ] **Step 4: Run** `vp run ready` and the e2e suite. Expected: PASS, bundle report within budgets.
- [ ] **Step 5: Commit** `feat(web): the studio's public page with its gallery and post pages`.

### Task 9: Portfolio and studio profile in the console

> **Takeover rulings (2026-12-17, T6/T10):** controls only from `@/ui` / `@/components/ui` (shadcn; file picker is `input type="file"`, progress is shadcn `progress` added by the `--view` copy). "Retry" on a media stuck in `processing` is not offered: the daily sweep fails it after an hour, and the artist re-uploads. Image edits are a diff (T10).

**Files:**
- Create: `src/features/portfolio/{useUpload.ts,MediaUploader.tsx,PostEditor.tsx,PortfolioList.tsx}`, `src/features/profile/ProfileForm.tsx`, `src/routes/{app.portfolio.index.tsx,app.portfolio.new.tsx,app.portfolio.$postId.tsx,app.studio.tsx}`, `e2e/portfolio.spec.ts`
- Modify: `messages/{pt-PT,en,es}.json`

**Interfaces:**
- Consumes: Tasks 4–6.
- Produces:
  - `useUpload(kind)` returns `{add(files: File[]), items: UploadItem[], remove(id), move(id, toIndex)}`; per file: `createMediaUpload` → `PUT` with `uploadHeaders` (`fetch`, progress through `XMLHttpRequest` only if `fetch` lacks it) → `completeMediaUpload` → poll `getMedia` every 1.5 s until `ready` or `failed` (stop after 2 min with a retry button). States shown: uploading (percent), processing, ready, failed with the reason's message.
  - The file input `accept="image/jpeg,image/png,image/webp"` with `multiple`; a file over 20 MiB or of another type is refused in the browser with the same messages as the API's codes.
  - `PostEditor`: thumbnails in order with move earlier/later buttons (shadcn `Button`, 44 px, no drag-only control), an alt field per image, title, caption with a counter to 2200, credit (prefilled from the guest's spot name for a guest), "Guardar rascunho" and "Publicar" (disabled until every image is ready).
  - `PortfolioList`: rows per DESIGN.md §8 (first image thumbnail, title or first caption line, state, date); empty state "As tuas publicações aparecem aqui." with one button "Nova publicação".
  - `/app/studio` (owner only; others get the existing forbidden state): `ProfileForm` with bio (counter to 600), up to 5 links, logo and cover uploaders, and a link "Ver página" to `/{slug}`.
- [ ] **Step 1: Write the failing tests.**
  - Vitest: `useUpload` against a mocked client: happy path to `ready`; a 21 MiB file is refused before any request; a `failed` media shows its reason; the 2-minute stop shows retry.
  - Playwright `portfolio.spec.ts` (phone and desktop viewports): sign in as the demo owner; create a post with three generated images; save it as a draft; reload and reopen it: its thumbnails show (console path); reorder; set alt text; publish; the post appears first on `/{slug}` with that order and alt; unpublish; it is gone from `/{slug}`. Then set bio, an Instagram link and a cover in `/app/studio` and see them on `/{slug}`. Sign in as the seeded guest during their spot: create a post, see the credit prefilled.
- [ ] **Step 2: Run** `vp test` and `vp run web#e2e -- portfolio`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `vp run ready` and the e2e suite. Expected: PASS, `/app` initial ≤ 200 KiB.
- [ ] **Step 5: Commit** `feat(web): portfolio posts and studio profile in the console`.

### Task 10: Console home and navigation — a draft for the owner's verdict

> **Takeover note (2026-12-17):** read the rebuilt `Shell.tsx` first. This task is supply-side polish while the strangers count is 0: keep it minimal, and flag it to the owner.

**Files:**
- Create: `src/features/home/HomePage.tsx`
- Modify: `src/routes/app.index.tsx`, `src/ui/Shell.tsx` (navigation order only), `messages/{pt-PT,en,es}.json`, `cmd/seed/main.go` (profile for the demo studio; `-media-dir`, ruling 11)

**Interfaces:**
- Produces:
  - Navigation order: Início, Portfólio, Clientes, VIP, Campanhas, Convidados, Estúdio (owner only). The Phase 1 screens themselves are unchanged.
  - `HomePage`: the studio name (serif page title) with a "Ver página" link to `/{slug}`; a strip of the latest 6 published post thumbnails with "Nova publicação" as the one accent action; below the strip, whatever `app.index.tsx` shows today, unchanged. 2b adds new leads above the strip.
  - Seed: the demo studio gets a bio and two links; `-media-dir <dir>` publishes one post per JPEG/PNG/WebP file in it through the same service code (not raw SQL), so the variants job runs.
- [ ] **Step 1: Write the failing test.** Playwright: the navigation's first two items are Início and Portfólio; the home's accent button opens `/app/portfolio/new`; the strip shows the six newest published posts.
- [ ] **Step 2: Run** it. Expected: FAIL.
- [ ] **Step 3: Implement**; then take screenshots of `/app` and `/{slug}` at 390 px and 1280 px with the seed and the Playwright images, and save them under `.superpowers/sdd/<plan>/screens/` for the owner.
- [ ] **Step 4: Run** `vp run ready`, `task test`, the e2e suite. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): console home leads with the portfolio (draft for review)`. The PR description shows the screenshots and asks the owner for a verdict on the home and the navigation order before merge.

### Task 11: Infra — R2 bucket, sealed settings, memory (in `platform/infra`, separate PR)

> **Ruling R2i:** also set `GOMEMLIMIT` to about 80% of the pod memory limit.

**Files (in `~/Work/production/platform/infra`, a branch from its `main`):**
- Create: `secrets/tattoo/seal-r2.sh` (copy `seal-mail.sh`: prompts for the access key id and secret, `--merge-into tattoo-env.yaml`, refuses an empty value)
- Modify: `secrets/tattoo/README.md`, `apps/tattoo/api/values-production.yaml` (`R2_ENDPOINT: a1140e077254a0b458a463c8af1247b0.r2.cloudflarestorage.com`, the Cloudflare account Postitheka uses, if the owner confirms it; `R2_BUCKET: tattoo-media`), `apps/tattoo/api/values-common.yaml` (`resources.limits.memory` from Task 2's measurement, planned `512Mi`; `requests.memory: 192Mi`)

**User actions, before this PR merges** (they need the Cloudflare dashboard; list them in the PR body):
1. Create the R2 bucket `tattoo-media` (location hint Western Europe). Keep it private: no public access, no `r2.dev` URL.
2. Set its CORS: origin `https://www.betastudio.facorreia.com`, method `PUT`, allowed header `Content-Type`, max age 3600.
3. Create an R2 API token with Object Read & Write on `tattoo-media` only.
4. Run `KUBECONFIG=~/.kube/maat.yaml secrets/tattoo/seal-r2.sh` in a terminal.

- [ ] **Step 1:** Render the chart for tattoo before and after (`helm template`); the only differences are the two env values and the memory figures. Render all other releases: byte-identical.
- [ ] **Step 2:** `kubeseal --validate` on the updated `tattoo-env.yaml`.
- [ ] **Step 3:** Open the PR; ask before merging (merging deploys).
- [ ] **Step 4: After merge and promotion of the 2a image,** verify in production: boot log `blob_store=r2`; an upload from a phone to a new post reaches `ready`; a `PUT` with a body one byte longer than declared is refused by R2 (proves the signed length); the variant is served at `/api/public/media/loulopesbeta/…` with `Cache-Control: public, max-age=86400`; the original key answers 404 through the API.
- [ ] **Step 5:** Record the R2 bucket and token owner in `platform/infra/docs` next to Postitheka's R2 notes.

### Task 12: Docs and the MVP checklist

> **Takeover note (2026-12-17):** add `portfolio` (and `storage`, `imaging`, `media`) to AGENTS.md §4.

**Files:**
- Modify: `ARCHITECTURE.md` (decision log: 24 storage port with a disabled adapter, ruling 3; 25 same-origin media, ruling 4; 26 phase split, ruling 1), `AGENTS.md` (§6 pitfalls: "Decoding before checking the pixel count", "Serving an original"), `MVP.md`

- [ ] **Step 1:** In `MVP.md`: tick Feature 6 (studio profile) and split Feature 5 into "Posts, uploads, variants, public gallery (#PR)" ticked and "Instagram cross-post, token refresh (2c)" open; split Feature 2's public line into "announced spots on `/{slug}` (#PR)" ticked and "booking/intake routed to the guest (2b/2c)", "guest posts credited (#PR)" ticked.
- [ ] **Step 2:** Run `task lint` (docs links) and `vp run ready`. Expected: PASS.
- [ ] **Step 3: Commit** `docs: Phase 2a in the architecture, agent guide and MVP checklist`.
