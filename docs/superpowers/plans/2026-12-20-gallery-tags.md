# Gallery Tags Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A visitor taps "Mitologia grega" and "Cicatrizada" on `/{slug}`, sees only healed Greek work with a healed photo as each cover, and shares that URL. The studio defines the tag groups and pins up to 12 posts first.

**Architecture:**
- The `styles` catalogue gains groups (`style_groups`, target `post` or `photo`). There is no new tag system, so insights, polls and the intake keep reading `style_id`.
- Post tags reuse `post_styles`, which is already on `main`. A photo's one Tipo is `media.photo_style_id`.
- The public list takes `tag` (repeatable) and `sort`, and filters with one visible-posts predicate in SQL. Facets are their own call, which the filter sheet fetches when it opens.
- The filter sheet is a dynamic `import()` from the gallery chunk, which is already lazy, so `/$slug`'s first load gains only the search parsing.

**Tech Stack:** The Phase 2a and 2d stack (Go, pgx, sqlc, oapi-codegen; React, TanStack Router and Query, shadcn/ui). There are no new modules. The web adds no shadcn component: `sheet`, `toggle-group`, `radio-group` and `badge` are already vendored.

**Spec:** `docs/superpowers/specs/2026-12-20-gallery-tags-design.md` (binding; its "my call" rulings are decided).

**Depends on:** `main` at `75c81cd` or later. That includes PR #17, which already shipped the old Phase 2d Tasks 9–11:
- `00018_post_styles.sql`: `post_styles` and `post_view_daily`;
- `styleIds` (0–3), `?style=`, `post_view` and `topPosts`;
- the style chips, the styles screen with `restoreStyle`, and the insights `TopPosts` card.

This plan changes that code; it does not build it again.

## Slices

| Slice | Tasks | Ships alone? |
|---|---|---|
| **1. Groups, tags, Tipo, the filter** | 1–9 | Yes. The gallery sorts by `recent` only. Task 9 waits for the polls branch (Coordination), and the rest of the slice does not wait for it. |
| **2. Pins, `featured`, `popular`** | 10–11 | Yes, after slice 1. `post_view`, `post_view_daily`, `topPosts` and its card are already on `main`. |

## Rulings made while planning

1. **The migration is `00019_gallery_tags.sql`, not `00018`.**
   - `00018_post_styles.sql` is on `main` (fe5d732, PR #17), and was deployed with `7d1dd38`, before this plan's release (it was not when the plan was written).
   - The new migration only adds, and it reuses `post_styles` and `post_view_daily` as they are: their shape is the spec's, and the 3-tag cap is an API rule, not SQL.
   - 2b's migrations move to `00020_intake.sql` and `00021_llm_usage.sql`. 2b's plan already allows this ("keep 2b's numbers above whatever is on `main`").
   - Cost if wrong: none, unless the owner would rather rewrite `00018` in place (question 1).
2. **The guest read stance is one policy, plus `REVOKE DELETE`.**
   - `TestEveryTenantTableHasForcedRLS` requires exactly one RESTRICTIVE `<table>_guest` policy `FOR ALL`. So the spec's split (a `FOR SELECT` policy plus staff-only writes) becomes one policy:
     - `<table>_guest` with `USING (app_is_staff() OR app_current_role() = 'guest')`;
     - `WITH CHECK (app_is_staff())`.
   - `USING` alone governs `DELETE`, so `styles` and `style_groups` also get `REVOKE DELETE … FROM app_runtime`. Neither is ever deleted; both are archived.
   - The result is what the spec asks: guests read and never write.
   - The suite gains a third stance, `read`, and a fixture flag, `noDelete`.
   - Cost if wrong: a later need to delete a style takes a `GRANT` migration.
3. **The editor reads `listStyleGroups`, a new member-level operation**, not `listPublicStyles`.
   - `listPublicStyles` and `listStyles` become post-group values only (the "who sees which groups" table). The polls editor keeps `listStyles`.
4. **`setStyles` reads the catalogue in the write's own transaction.** Guests can now read `styles`, so `activeStyles`' separate system-scope read (`posts.go:457`) is deleted.
5. **An archived tag already on a post, or an archived Tipo already on a photo, is kept when it is sent back.** Only a newly added one must be active.
   - This replaces `main`'s rule, which refuses it even when the post already has it. It fits the spec's "an archived value still shows … the owner can clear or change it" and "a restore brings everything back".
   - Cost if wrong: a guest can keep an archived tag on their own post until they clear it. The public page hides it either way.
6. **`?style=` is replaced by `?tag=`**, with no alias. `?style=` is not deployed, and the web and API ship in one image. 2b's `fetchStyleWork` calls `?tag=`.
7. **`create-studio`'s defaults run once per studio.**
   - `EnsureDefaultGroups` acts only when the studio has no `style_groups` row, archived ones included, as `EnsureDefaultStyles` acts only on a studio with no styles.
     *Superseded by the final review: a studio with groups but no photo group gets the photo group alone, named "Tipo da foto" when the owner already has a "Tipo".*
   - A later re-run changes nothing. Values the old image writes after that stay ungrouped, and the owner places them from "Sem grupo".
   - A default value whose name the studio already uses is skipped (the `styles_name` index is per studio, across groups), and `create-studio` prints its name.
   - Cost if wrong: the owner places a value or two by hand.
8. **Facets are their own call, `listPublicTags`**, fetched by the filter sheet when it opens.
   - The list echoes the tags it applied, with their names, in `applied`. The active-filter row and the first page therefore need no facets.
9. **The cover is an index.** `PublicPost.cover` is the index in `images` of the cover: 0 when no photo-group value is selected. The images keep their order.
10. **The cursor is opaque.** It is base64url over text prefixed by the sort:
    - `r.<micros>.<id>` for `recent`;
    - `f.p.<pin>` or `f.r.<micros>.<id>` for `featured` (slice 2);
    - `p.<offset>` for `popular` (slice 2).

    A cursor of another sort, or in the pre-change form, gets 400 `invalid_cursor`. That costs a visitor who is mid-scroll during the deploy one "start again".
11. **More than 20 `tag` values:** the first 20 distinct ones apply and the rest are ignored, like an unknown id. A filter never fails a shared link.
12. **The URL needs a custom `stringifySearch`.**
    - TanStack's default JSON-encodes arrays (`?tag=%5B…%5D`; `router-core` 1.171.39, `searchParams.ts` and `qss.ts`, where `encode` uses `set`).
    - The default `decode` already reads repeated keys into an array, so only stringify changes: `src/searchParams.ts` writes a string array as repeated keys and passes everything else to `defaultStringifySearch`.
    - `router.tsx` and `testing/renderRoutes.tsx` both use it.
    - The version was read from the main checkout's `node_modules`. Confirm it against this worktree's lockfile at install.
13. **Slice 1's `sort` enum is `[recent]`, which is also its default.** Slice 2 widens it to `[featured, recent, popular]`, with `featured` as the default. `?sort=recent` is valid in both.
14. **Pins are for the owner and artists, as the spec decides.**
    - The operations are `accessStaff`.
    - The service answers an assistant 403 `owner_or_artist_only`.
    - Any artist may pin any post: pinning is studio curation, not a change to the post (2a ruling 10 still governs post changes).
    - Question 2 can widen this to assistants.
15. **No CHECK ties `pin_position` to `state`, and gaps in the pin order are legal.**
    - The old image's unpublish does not clear a pin, so a rollback would hit such a CHECK.
    - The service clears a post's pin when it unpublishes it. That may run in a guest's scope, which cannot see the other pins to renumber them.
    - `PinPost` therefore takes the lowest free position, the cap counts pinned rows, and only `ReorderPins` compacts.
    - The public queries order by `pin_position` and read pins of visible posts only.
16. **The pin trigger lets a guest's unpublish clear their own pin.**
    - Allowed: `NEW.pin_position IS NULL AND NEW.state <> 'published'`.
    - Refused, with SQLSTATE 42501: any other change to `pin_position` by a non-staff role, and an `INSERT` that carries one.
17. **`popular` takes no snapshot.**
    - It pages by offset, capped at 240 posts.
    - Its counts are `TopPosts`': attributed `post_view` signals plus `post_view_daily`, over today and the 89 days before.
18. **A studio has at most 10 active post groups** (`too_many_style_groups`). The spec sets no cap. Cost if wrong: the owner cannot add an 11th group (question 3).
19. **`createStyle.groupId` is optional**, and absent means ungrouped. The console always sends one.
20. **`topStyles` hides** archived values, values of archived groups and photo-group values. `TopStyle.archived` stays in the contract and is now always false.

## Questions for the owner

Each has a default that this plan builds unless you say otherwise.

**Answered 2026-12-20:** the owner accepted all three defaults.

1. **`00019` beside `00018`, or `00018` rewritten?** Default: a new `00019_gallery_tags.sql`, with 2b at `00020`/`00021`. Rewriting `00018` is possible only while it is undeployed, and every local and CI database at version 18 would have to be rebuilt.
2. **Can assistants pin?** Default: no, only the owner and artists, as the spec says.
3. **A cap of 10 post groups?** Default: 10.

## Global Constraints

- Every AGENTS.md §3 rule and every Phase 2a and 2d constraint holds.
- **Groups.**
  - `name` is 1–40 runes after trimming, unique per studio ignoring case.
  - `target` is `post` or `photo`.
  - There is exactly one active `photo` group per studio. It can be renamed, but neither archived nor moved into or out of.
  - At most 10 active `post` groups.
- **Values.** At most 40 active per group, with ungrouped values counted as one group. A name is unique per studio across all groups (the existing `styles_name`).
- **Ungrouped** (`group_id` NULL) is a post-group value for every consumer. The console shows it under "Sem grupo" and the public facets under "Outros".
- **Archived** means the value's `archived_at`, or its group's.
  - Archived values are hidden from the pickers, `/styles`, new poll options, the facets, the filter, the public tags and `topStyles`.
  - The links to them (`post_styles` rows, `media.photo_style_id`) are kept.
- **Post tags:** 0–10 in all (`too_many_tags`), each an active post-group value or one the post already has (`invalid_style`). A photo-group id is `invalid_style`.
- **Tipo:** one per photo (`media.kind = 'post'`), an active photo-group value or the one the photo already has (`invalid_photo_style`).
- **Public list:**
  - `tag` is repeatable, and the first 20 distinct values apply.
  - An unknown, archived, malformed or foreign id is ignored.
  - Values match OR within a group and AND across groups.
  - `limit` is 1–24, 12 by default.
  - A visible post is `state = 'published'` with at least one ready image (`media.state = 'ready'` and at least one variant).
- **Pins** (slice 2): at most 12, positions 0–11 with gaps allowed, published posts only, the owner and artists only.
- **Popular** (slice 2): today and the 89 days before, in the studio's time zone, as `TopPosts`. Ties by `published_at DESC`, then `id DESC`. Offset paging capped at 240.
- **Signals:** `post_view`, `post_view_daily`, the limiter (120 a minute per bucket, dropped above) and `topPosts` stay as Phase 2d Task 9 shipped them (fe5d732).
  - A post view counts for the post's active post-group tags only.
  - A chip tap on a post-group value is a `style_view`. A Tipo tap records nothing.
- **Bundle:** `/$slug` is gated at 115 KiB (measured 113.8) and `/$slug/p/$postId` at 115 KiB (measured 113.4).
  - If either goes over, first move code out of the first load.
  - Raise a gate only on the owner's yes, to 120 at most, in its own commit (spec, Bundle; AGENTS.md §3).
- **Copy:** pt-PT is the base, and every key goes in `pt-PT.json`, `en.json` and `es.json`, in the API catalogue too.
- **Every control** is at least 44 px, with the DESIGN.md focus ring, contract colours only, and light and dark.

## Review Focus

1. **A Tipo id sent where a style is expected:**
   - in `styleIds` → 422 `invalid_style`;
   - as a `style_view` signal → dropped;
   - in `/styles` → never listed;
   - as a poll option → 422 `invalid_style`.

   Pinned in Task 4 (`TestPostTagsValidate`, `TestTipoIsNotAStyle`) and Task 9 (`TestPollOptionTipoRefused`).
2. **A filter combining two groups**, one post group and the photo group: only posts matching both show, each with the matching photo as cover. Two values of one group widen the result. Pinned in Task 5 (`TestGalleryTagFilter`) and the Task 8 e2e.
3. **An archived tag in a shared URL:** the page opens, the tag is ignored and not in `applied`, and the other tags still filter. Pinned in Task 5 (`TestGalleryIgnoresDeadTags`) and Task 8 (`gallery-tags.spec.ts`).
4. **A guest acting beyond their own posts:**
   - tagging another guest's post → 404 `post_not_found`;
   - changing the catalogue → refused (42501 in SQL, 403 in the API);
   - pinning → refused (42501 in SQL, 403 `forbidden_for_guest` in the API).

   Pinned in Task 1 (`TestStyleGroupsGuestRead`, `TestPinGuestGuard`), Task 4 (`TestGuestTagsOnlyOwnPosts`) and Task 10.
5. **A pin on an unpublished post** → 409 `post_not_published`. Unpublishing a pinned post clears its pin, also when a guest does it. Pinned in Task 10 (`TestPins`).
6. **A `create-studio` re-run on a studio that already has "Flash"** succeeds. "Flash" goes to Estilo, the other three Tipo values are added, and "Flash" is reported as skipped. Pinned in Task 3 (`TestCreateAgainGroupsAnExistingStudio`).

---

## File map

```
tattoo-platform-api/
  db/migrations/00019_gallery_tags.sql                       Task 1
  db/queries/styles.sql  posts.sql  engagement.sql           Tasks 2, 4, 5, 10
  internal/features/styles/{service.go,groups.go,defaults.go,handler.go}+tests   Tasks 2–3
  internal/features/portfolio/{posts.go,public.go,cursor.go,tags.go,pins.go,handler.go}+tests   Tasks 4, 5, 10
  internal/features/insights/{signals.go,read.go}+tests      Task 4
  internal/features/polls/{service.go,tags_test.go}          Task 9 (after the polls branch)
  internal/platform/httpx/access.go                          Tasks 2, 5, 10
  internal/platform/i18n/messages/*.json                     Task 3
  internal/rlstest/{isolation_test.go,guest_test.go,guest_writes_test.go}   Task 1
  cmd/create-studio/  cmd/seed/                              Task 3
  api/openapi.yaml + generated                               Tasks 2, 4, 5, 10
tattoo-platform-web/apps/web/src/
  searchParams.ts  router.tsx  testing/renderRoutes.tsx      Task 8
  routes/$slug.index.tsx                                     Task 8
  features/studio/{gallerySearch.ts,loadStudio.ts,Gallery.tsx,ActiveFilters.tsx,FilterSheet.tsx,PostPage.tsx}   Tasks 8, 11
  features/styles/*                                          Task 6
  features/portfolio/{TagPicker.tsx,usePostTags.ts,PostImages.tsx,postForm.ts,PinnedPosts.tsx,PostRow.tsx}   Tasks 7, 11
  messages/{pt-PT,en,es}.json                                Tasks 6–8, 11
  e2e/{gallery-tags.spec.ts,styles.spec.ts}                  Tasks 6, 8, 11
```

Deleted: `features/studio/StyleChips.tsx` and `features/portfolio/{StylePicker.tsx,usePostStyles.ts}` (Tasks 7 and 8).

---

## Slice 1: groups, post tags, Tipo and the filter

### Task 1: Migration `00019_gallery_tags.sql` and the isolation suite

**Files:**
- Create: `tattoo-platform-api/db/migrations/00019_gallery_tags.sql`
- Modify: `internal/rlstest/isolation_test.go` (fixtures, the `read` stance, `noDelete`), `internal/rlstest/guest_test.go`, `internal/rlstest/guest_writes_test.go`; generated `internal/db/sqlc/models.go`; `AGENTS.md` (§3 "Guest stance" and §5 step 1 name the third stance, `read`)

**Interfaces:**
- Produces, in the migration (it only adds, so the running image, `7d1dd38`, keeps working). Copy the shape of `00015_styles_and_signals.sql`.
  - **`style_groups`:**
    - columns: `tenant_id uuid NOT NULL REFERENCES tenants`, `id uuid DEFAULT gen_random_uuid()`, `name text CHECK (char_length(name) BETWEEN 1 AND 40)`, `target text CHECK (target IN ('post','photo'))`, `position smallint NOT NULL`, `archived_at timestamptz`, `created_at`, `updated_at`;
    - `PRIMARY KEY (tenant_id, id)`;
    - `CHECK (target <> 'photo' OR archived_at IS NULL)`;
    - `UNIQUE INDEX style_groups_name (tenant_id, lower(name))`;
    - `UNIQUE INDEX style_groups_one_photo (tenant_id) WHERE target = 'photo' AND archived_at IS NULL`;
    - `ENABLE`, `FORCE`, the `_tenant` policy and `style_groups_guest` (ruling 2);
    - `GRANT SELECT, INSERT, UPDATE`, then `REVOKE DELETE … FROM app_runtime` (the 00001 defaults grant all four).
  - **`styles`:**
    - `ADD COLUMN group_id uuid`, with `FOREIGN KEY (tenant_id, group_id) REFERENCES style_groups (tenant_id, id)`;
    - `INDEX styles_group (tenant_id, group_id)`;
    - `DROP POLICY styles_guest`, then recreate it with the `read` shape of ruling 2;
    - `REVOKE DELETE ON styles FROM app_runtime`.
  - **`media`:**
    - `ADD COLUMN photo_style_id uuid`, with `FOREIGN KEY (tenant_id, photo_style_id) REFERENCES styles (tenant_id, id)`;
    - `CHECK (photo_style_id IS NULL OR kind = 'post')`;
    - `INDEX media_photo_style (tenant_id, photo_style_id) WHERE photo_style_id IS NOT NULL`.
  - **`posts`:**
    - `ADD COLUMN pin_position smallint CHECK (pin_position BETWEEN 0 AND 11)`;
    - `CONSTRAINT posts_pin UNIQUE (tenant_id, pin_position) DEFERRABLE INITIALLY IMMEDIATE`.
  - **`posts_pin_guest_guard()`:** `SECURITY INVOKER` plpgsql, owned by `app_owner`, as in `00007_guest_write_guards.sql`.
    - It runs `BEFORE INSERT OR UPDATE ON posts FOR EACH ROW`.
    - When `NOT app_is_staff()`, it refuses an `INSERT` with a non-null `pin_position`, and an `UPDATE` whose `pin_position` changes, except to NULL with `NEW.state <> 'published'` (ruling 16).
    - It raises `USING ERRCODE = '42501'`.
  - **Down:** reverses all of it, restores the denied `styles_guest`, and runs `GRANT DELETE ON styles`.
- Produces, in `rlstest`:
  - the stance `read stance = "read"`, meaning guests see every row and write none;
  - the constants `guestReadUsing` and `guestReadCheck` (= `guestDeniedExpr`), each read back from `pg_policies` after migrating, never typed by hand;
  - the fixture field `noDelete bool`: `DELETE` is revoked, so `TestTenantCannotModifyOtherTenant` expects permission denied for `DELETE` and still 0 rows for `UPDATE`.

- [ ] **Step 1: Write the failing tests.**
  - Fixtures:
    - `styles` → `stance: read, noDelete: true`;
    - a new `style_groups` fixture (`read`, `noDelete`), with a `fixtureStyleGroup` helper that inserts a `post` group with a random name;
    - the `post_styles` fixture comment, which still says `styles` is denied, is reworded.
  - `TestEveryTenantTableHasForcedRLS`:
    - a `read` table's `_guest` `USING` equals `guestReadUsing` and its `WITH CHECK` equals `guestReadCheck`;
    - the stance check accepts `read`;
    - `onePerTenant` is still `denied` only.
  - `TestGuestStance`, `case read`:
    - an active guest sees both rows;
    - their `INSERT` and their `UPDATE … SET name = name` are RLS violations;
    - their `DELETE` is permission denied;
    - a `guest_inactive` sees none.
  - `TestStyleGroupsGuestRead` (`guest_writes_test.go`):
    - a guest reads `style_groups` and `styles` of their studio;
    - a guest cannot archive a value or rename a group (42501).
  - `TestPinGuestGuard`:
    - a guest's `UPDATE posts SET pin_position = 0` on their own published post → 42501;
    - their unpublish of their own pinned post that sets `pin_position = NULL` → allowed;
    - their `INSERT` with a `pin_position` → 42501;
    - staff set and clear a pin → allowed.
  - `TestPinUniqueDeferrable`: two published posts swap pins 0 and 1 in one `UPDATE … FROM unnest` statement → OK.
  - `TestPhotoStyleOnlyOnPostMedia`: `photo_style_id` on a `logo` media → check violation.
  - `TestOnePhotoGroup`:
    - a second active `photo` group → unique violation;
    - archiving the `photo` group → check violation.
- [ ] **Step 2: Run** `cd tattoo-platform-api && go test ./internal/rlstest/`. Expected: FAIL (no table, no stance).
- [ ] **Step 3: Write the migration, then run** `task migrate && task gen`. `sqlc.Style`, `sqlc.Media` and `sqlc.Post` gain fields, and nothing else changes behaviour.
- [ ] **Step 4: Run** `go test ./internal/rlstest/ && task lint`. Expected: PASS. Also migrate a copy of a `00018` database that holds posts, media and styles, to prove the migration is additive.
- [ ] **Step 5: Commit** `feat(api): style groups, photo Tipo and pin columns, with the guest read stance`.

### Task 2: Tag groups in the styles API

**Files:**
- Create: `internal/features/styles/groups.go`, `internal/features/styles/groups_test.go`
- Modify: `internal/features/styles/{service.go,handler.go,handler_test.go,service_test.go}`, `db/queries/styles.sql`, `api/openapi.yaml`, `internal/platform/httpx/access.go`, generated code

**Interfaces:**
- Queries in `styles.sql`:
  - `ListStyleGroups :many`: archived last, then `position`, then `lower(name)`.
  - `GetStyleGroup :one`, `CreateStyleGroup :one` (`tenant_id, name, target, position`), `UpdateStyleGroup :one` (`name, position`), `ArchiveStyleGroup :one` (`archived bool`, as `ArchiveStyle`).
  - `CountActivePostGroups :one`.
  - `CountActiveStylesInGroup :one` (`group_id` narg, where NULL means ungrouped). It replaces `CountActiveStyles`.
  - `CreateStyle` gains `group_id`.
  - `MoveStyle :one` (`group_id`, `position`).
  - `ListActivePostStyles :many`:
    - active values of active `post` groups, plus active ungrouped values;
    - ordered by the group's position (ungrouped last), then the value's position, then `lower(name)`.
  - `GetActivePostStyle :one`: no row means unknown, archived, in an archived group, or a photo-group value.
- In Go:
  - `Style` gains `GroupID *uuid.UUID`.
  - `type Group struct { ID uuid.UUID; Name, Target string; Position int; Archived bool; Values []Style }`
  - `type Catalogue struct { Groups []Group; Ungrouped []Style }`
  - `const ( TargetPost = "post"; TargetPhoto = "photo"; MaxGroups = 10 )`. `MaxActive = 40` now counts per group.
  - Errors: `ErrGroupNotFound`, `ErrBadGroupName`, `ErrGroupNameTaken`, `ErrTooManyGroups`, `ErrPhotoGroupLocked`, `ErrBadGroup`.
  - `func (s *Service) Catalogue(ctx context.Context, p tenancy.Principal, archived bool) (Catalogue, error)`: any member, read in `p.Scope()`.
  - `func (s *Service) CreateGroup(ctx context.Context, p tenancy.Principal, name string) (Group, error)`: owner only; the target is always `post`, and the group goes last.
  - `func (s *Service) UpdateGroup(ctx context.Context, p tenancy.Principal, id uuid.UUID, name *string, position *int) (Group, error)`
  - `func (s *Service) ArchiveGroup(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Group, error)`, which returns `ErrPhotoGroupLocked` for the photo group, and `RestoreGroup` (same signature, `ErrTooManyGroups` over the cap).
  - `Create(ctx, p, name string, groupID *uuid.UUID) (Style, error)` and `Update(ctx, p, id uuid.UUID, name *string, position *int, groupID *uuid.UUID) (Style, error)`:
    - a move goes last in its new group;
    - an unknown or archived group → `ErrBadGroup`;
    - into or out of the photo group → `ErrPhotoGroupLocked`;
    - the per-group cap → `ErrTooMany`.
  - `List` (staff, `listStyles`) and `ListActive` (public `/styles`, the seed, 2b) return post-group values only, through `ListActivePostStyles`. `List(archived=true)` also gives the archived post-group ones.
- Operations, all with `operationId`, in `access.go`:
  - `GET /style-groups`, `listStyleGroups` (`?archived=`) → `StyleGroupList {items: StyleGroup[], ungrouped: Style[]}`, with `StyleGroup {id, name, target, position, archived, values: Style[]}`. Access: `accessMember`.
  - `POST /style-groups`, `createStyleGroup` (`{name}`) → 201 `StyleGroup`. Access: `accessOwner`.
  - `PATCH /style-groups/{groupId}`, `updateStyleGroup` (`{name?, position?}`). Access: `accessOwner`.
  - `POST /style-groups/{groupId}/archive`, `archiveStyleGroup`, and `/restore`, `restoreStyleGroup`. Access: `accessOwner`.
  - `Style` gains `groupId?`. `StyleInput` and `StyleUpdate` gain `groupId?`.
  - Errors:
    - 404 `style_group_not_found`;
    - 422 `invalid_style_group_name`, `style_group_name_taken`, `too_many_style_groups`, `invalid_style_group`;
    - 409 `photo_group_locked`;
    - `too_many_styles` now means "a group has at most 40 active values".

- [ ] **Step 1: Write the failing tests.**
  - `TestCatalogueGroupsValues`:
    - two post groups and the photo group, each with values in position order;
    - an ungrouped value is in `Ungrouped`;
    - `archived=false` hides an archived group with its values.
  - `TestGroupWritesValidate`:
    - an empty or 41-rune name, a duplicate ignoring case;
    - the 11th active post group;
    - archiving the photo group → `ErrPhotoGroupLocked`;
    - an artist's create → `ErrOwnerOnly`.
  - `TestMoveStyleBetweenGroups`:
    - a move into another post group lands last;
    - into the photo group, or out of it → `ErrPhotoGroupLocked`;
    - into an archived group → `ErrBadGroup`.
  - `TestCapPerGroup`: 40 active in Estilo does not stop a value in Assunto; the 41st in Estilo → `too_many_styles`.
  - `TestPublicStylesPostGroupsOnly`: `listPublicStyles` lists Estilo, Assunto and ungrouped values, and no Tipo value and no value of an archived group. Rework `TestPublicStylesHidesArchived` into this test.
  - `TestGuestReadsStyleGroups`:
    - an active guest gets 200 on `listStyleGroups`;
    - they get 403 `owner_only` on `createStyleGroup`;
    - they still get 403 `forbidden_for_guest` on `listStyles`.
- [ ] **Step 2: Run** `go test ./internal/features/styles/`. Expected: FAIL.
- [ ] **Step 3: Implement.** Write the contract first, then run `task gen`.
- [ ] **Step 4: Run** `task gen && go test ./internal/features/styles/ ./internal/platform/httpx/ && task lint`. Expected: PASS (`TestEveryOperationHasAccess` included).
- [ ] **Step 5: Commit** `feat(api): tag groups in the style catalogue`.

### Task 3: Default groups for new and existing studios

**Files:**
- Modify: `internal/features/styles/defaults.go`, `internal/features/styles/service_test.go`, `internal/platform/i18n/messages/{pt-PT,en,es}.json`, `cmd/create-studio/{main.go,main_test.go}`, `cmd/seed/{portfolio.go,insights.go}` and their tests, `ARCHITECTURE.md` (Infra, the operator step)

**Interfaces:**
- Consumes `CreateStyleGroup`, `MoveStyle` and `CreateStyle` with `group_id` (Task 2).
- Produces:
  - `func (s *Service) EnsureDefaultGroups(ctx context.Context, tenantID uuid.UUID, locale string) (skipped []string, err error)`.
    - It runs as `rls.System(tenantID)` in one transaction, and does nothing when the studio has any `style_groups` row (ruling 7).
    - Otherwise it:
      1. creates Estilo (post, position 0), Assunto (post, 1) and Tipo (photo, 2), named in `locale`;
      2. moves each ungrouped style into Assunto when its name equals, exactly, the `locale` name of `styles.default.greek_mythology` or `styles.default.roman`, and into Estilo otherwise;
      3. adds `styles.default.animals` to Assunto, and the four Tipo values to Tipo, each unless the name is taken ignoring case; a taken name goes into `skipped`.
  - New API message keys, in all three catalogues:

    | Key | pt-PT | en | es |
    |---|---|---|---|
    | `styles.group.style` | Estilo | Style | Estilo |
    | `styles.group.subject` | Assunto | Subject | Tema |
    | `styles.group.photo` | Tipo | Type | Tipo |
    | `styles.default.animals` | Animais | Animals | Animales |
    | `styles.photo.healed` | Cicatrizada | Healed | Cicatrizado |
    | `styles.photo.fresh` | Fresca | Fresh | Reciente |
    | `styles.photo.flash` | Flash | Flash | Flash |
    | `styles.photo.sketch` | Esboço | Sketch | Boceto |

  - `create` calls `EnsureDefaultGroups` after `EnsureDefaultStyles`. `result` gains `Skipped []string`, and `run` prints `skipped (name taken): Flash`.
  - The seed calls it after `EnsureDefaultStyles`.
    - `insights.go` keeps indexing `ListActive`, which is now post-group values only.
    - The demo's posts come from an optional media dir (`PublishMediaDir`), so no e2e relies on seeded tags; the specs make their own posts (Task 8).

- [ ] **Step 1: Write the failing tests.**
  - `TestEnsureDefaultGroupsNewStudio`:
    - Estilo has the 8 non-subject defaults;
    - Assunto has Mitologia grega, Romano and Animais;
    - Tipo has Cicatrizada, Fresca, Flash and Esboço;
    - no value is left ungrouped.
  - `TestEnsureDefaultGroupsOnce`: a second call returns no error and changes nothing, and a value created ungrouped in between stays ungrouped.
  - `TestCreateStudioAddsGroups` (`cmd/create-studio`): a new studio gets the three groups, in `es` for an `es` studio.
  - `TestCreateAgainGroupsAnExistingStudio`, on a studio from before the groups (delete its groups on the owner pool, as `TestCreateAgainGivesAnExistingStudioItsStyles` does):
    - its 10 styles are grouped;
    - a style renamed "Grego" stays in Estilo;
    - a style named "Flash" goes to Estilo, and `Skipped` is `["Flash"]`;
    - Tipo has the other three values.
  - `TestMessageKeyParity` already covers the new keys.
- [ ] **Step 2: Run** `go test ./internal/features/styles/ ./cmd/create-studio/ ./cmd/seed/`. Expected: FAIL.
- [ ] **Step 3: Implement.** In `ARCHITECTURE.md`, Infra, extend the operator step: after the promote PR that first carries `00019`, run `task studio` once per live studio.
- [ ] **Step 4: Run** `go test ./internal/features/styles/ ./cmd/... ./internal/platform/i18n/ && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): default tag groups in create-studio and the seed`.

### Task 4: Post tags, the photo Tipo, and the consumers that see post groups only

**Files:**
- Create: `internal/features/portfolio/tags.go`, `internal/features/portfolio/tags_test.go` (replaces `styles_test.go`'s `TestPostStylesValidate`)
- Modify: `internal/features/portfolio/{posts.go,handler.go}`, `db/queries/{posts.sql,media.sql,engagement.sql}`, `internal/features/insights/{signals.go,read.go}`, `internal/features/insights/{signals_test.go,read_test.go,postview_test.go}`, `api/openapi.yaml`, generated code

**Interfaces:**
- Queries:
  - `ListTaggableStyles :many`: `id`, `target` (`coalesce(g.target, 'post')`) and `active` (the value and its group both not archived), for every style of the studio.
  - `ListPostMedia` gains `m.photo_style_id`.
  - `SetMediaPhotoStyles :exec`:
    - takes the parallel arrays `media_ids uuid[]` and `style_ids uuid[]`, where the zero UUID means none, as `MovePostLinks`;
    - is one statement, run in the caller's scope, so RLS limits a guest to their own media.
  - `ListPostStyles` also hides values of an archived group, and `RecordPostView` follows it. Nothing else changes there.
  - `TopStyles` filters to active post-group values (ruling 20).
- In Go:
  - `maxStyles = 3` becomes `maxTags = 10`.
  - `var ErrTooManyTags = errors.New("portfolio: too many tags")` → 422 `too_many_tags`.
  - `ImageInput` and `Image` gain `PhotoStyleID *uuid.UUID`.
  - `type taggable map[uuid.UUID]tagInfo`, with `type tagInfo struct{ photo, active bool }`, and `func loadTaggable(ctx context.Context, q *sqlc.Queries) (taggable, error)`.
  - `func setStyles(ctx context.Context, q *sqlc.Queries, tenantID, postID uuid.UUID, ids, have []uuid.UUID, t taggable) error`:
    - more than 10 → `ErrTooManyTags`;
    - a duplicate, unknown, photo-group, or newly added inactive id → `ErrInvalidField{Field: "style"}`;
    - an id in `have` is kept even if archived (ruling 5).
  - `func setPhotoStyles(ctx context.Context, q *sqlc.Queries, images []ImageInput, have map[uuid.UUID]*uuid.UUID, t taggable) error`:
    - a non-photo-group id, or a newly set inactive one → `ErrInvalidField{Field: "photo_style"}`;
    - an image the scope cannot see is untouched.
  - `CreatePost` and `UpdatePost` read `loadTaggable` in their own transaction (ruling 4). `activeStyles` is deleted.
- Contract:
  - `PostMediaInput` and `PostMedia` gain `photoStyleId?: uuid`. On a write that sends `media`, a missing `photoStyleId` means none.
  - `styleIds` is described as 0–10, and the `Post.styleIds` description says an archived tag stays listed and may be sent back.
  - `createPost` and `updatePost` 422s add `too_many_tags` and `invalid_photo_style`.
- Insights: `RecordStyleView` uses `GetActivePostStyle`, so a Tipo id, an archived value or a value of an archived group is dropped.

- [ ] **Step 1: Write the failing tests.**
  - `TestPostTagsValidate`:
    - 10 tags across two groups → OK;
    - 11 → 422 `too_many_tags`;
    - a Tipo id in `styleIds` → 422 `invalid_style`;
    - another studio's id, or a newly added archived id → `invalid_style`;
    - an archived id the post already has, sent back → kept;
    - an ungrouped value → OK.
  - `TestPhotoTipo`:
    - setting Cicatrizada on image 2 → `GET` shows it on that `mediaId`;
    - a reorder keeps it on the same photo;
    - a post-group id → 422 `invalid_photo_style`;
    - leaving `photoStyleId` out on a `media` write clears it;
    - an archived Tipo the photo has, sent back → kept.
  - `TestGuestTagsOnlyOwnPosts`:
    - a guest tags their own post and sets a Tipo on their own photo → OK;
    - a guest updating another guest's post → 404 `post_not_found`, and that post's `post_styles` rows are unchanged;
    - a guest's save of their post that holds the owner's hidden image leaves that image's Tipo unchanged.
  - `TestTipoIsNotAStyle`:
    - `recordSignal {style_view, styleId: <Tipo>}` → 204 and no `style_view_daily` row;
    - a `post_view` of a post with a Tipo photo counts its post-group tags only.
  - `TestOverviewTopStyles` gains: an archived value, a value of an archived group and a Tipo value with views are absent.
  - `TestPostStylesGuestWrites` (rlstest) needs no change. Its comment about `styles` being denied is reworded.
- [ ] **Step 2: Run** `go test ./internal/features/portfolio/ ./internal/features/insights/`. Expected: FAIL.
- [ ] **Step 3: Implement.** Write the contract first, then run `task gen`.
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): up to 10 tags per post and a Tipo per photo`.

### Task 5: The public filter, the facets and the photo cover

**Files:**
- Create: `internal/features/portfolio/cursor.go`, `internal/features/portfolio/cursor_test.go`, `internal/features/portfolio/gallery_test.go`
- Modify: `internal/features/portfolio/{public.go,handler.go,public_test.go}`, `db/queries/posts.sql`, `api/openapi.yaml`, `internal/platform/httpx/access.go`, generated code. Delete `ListPublishedPosts`, and `TestGalleryStyleFilter` in `styles_test.go`.

**Interfaces:**
- The visible-posts predicate is one SQL fragment, used word for word in each query below:
  ```sql
  p.state = 'published' AND EXISTS (
    SELECT 1 FROM post_media pm JOIN media m ON m.tenant_id = pm.tenant_id AND m.id = pm.media_id
    WHERE pm.tenant_id = p.tenant_id AND pm.post_id = p.id
      AND m.state = 'ready' AND cardinality(m.widths) > 0)
  ```
- Queries:
  - `ListVisiblePosts :many`:
    - `tag_ids uuid[]`, already reduced to active values by the service; empty means no filter;
    - keyset `after_published_at`/`after_id` nargs, and `row_limit`;
    - matching groups the tags by `coalesce(group_id, <zero uuid>)` and requires, per group, a `post_styles` match (post groups) or a ready photo with `photo_style_id` in the set (the photo group).
  - `ResolvePublicTags :many` (`ids uuid[]`) → `id`, `name`, `target`, for active ids of the studio only. This is how unknown, archived and foreign ids are dropped.
  - `ListPostCovers :many` (`post_ids`, `photo_style_ids`) → `post_id, media_id`: the lowest-position ready photo carrying one of the ids.
  - `ListPublicTagFacets :many` → `group_id` (nullable), `group_name`, `group_position`, `target`, `style_id`, `name`, `count`:
    - each active value of an active group, or ungrouped, that at least one visible post carries;
    - for a photo value, through a ready photo.
- In Go:
  - `type PublicQuery struct { Cursor, Sort string; Tags []string; Limit int }`
  - `type PublicPage struct { Posts []PublicPost; Next, Sort string; Applied []PublicStyle }`
  - `func (s *Service) ListPublicPosts(ctx context.Context, slug string, in PublicQuery) (PublicPage, error)` replaces today's signature.
  - `PublicPost` gains `Cover int`. `PublicImage` gains `Tag *PublicStyle`: the photo's active Tipo.
  - `type PublicTagGroup struct { ID *uuid.UUID; Name string; Photo bool; Values []PublicTagValue }` and `type PublicTagValue struct { ID uuid.UUID; Name string; Count int }`
  - `func (s *Service) ListPublicTags(ctx context.Context, slug string) ([]PublicTagGroup, error)`: post groups in position order, then the photo group, then the ungrouped values as a group with a nil `ID` and an empty `Name`.
  - `type cursor struct { sort string; pinned bool; pin, offset int; at time.Time; id uuid.UUID }`, with `func encodeCursor(c cursor) string` and `func decodeCursor(s, sort string) (*cursor, error)` (ruling 10). Slice 1 writes and reads `r.` only.
  - The post-filter `slices.DeleteFunc` in today's `ListPublicPosts` is removed, because the predicate does that work.
- Contract:
  - `listPublicPosts` replaces `style` with `tag` (`type: array`, `items: uuid string`, `style: form`, `explode: true`), and adds `sort` (`enum: [recent]`, default `recent`).
  - `PublicPostList` gains `applied: PublicStyle[]` (required) and `sort` (required).
  - `PublicPost` gains `cover: integer` (required). `PublicImage` gains `tag?: PublicStyle`.
  - New `GET /public/studios/{slug}/tags`, `listPublicTags` → `PublicTagList {groups: PublicTagGroup[]}`, with `PublicTagGroup {id?, name?, target, values: [{id, name, count}]}`; 404 `studio_not_found`. Access: `accessOpen`, not in `staleTabOps`.
  - `GetPublicPost` returns the same `PublicPost`, with `cover` 0 and each image's `tag`.

- [ ] **Step 1: Write the failing tests** (`gallery_test.go`).
  - `TestGalleryTagFilter`. Fixture: A is Greek with a healed photo 2; B is Greek, fresh; C is Roman, healed; D is untagged.
    - `tag=Greek` → A and B;
    - `tag=Greek&tag=Roman` → A, B and C;
    - `tag=Greek&tag=Cicatrizada` → A only, with `cover` 1 (photo 2);
    - `tag=Cicatrizada` → A and C;
    - `applied` names each id that applied.
  - `TestGalleryIgnoresDeadTags`:
    - an archived value, a value of an archived group, another studio's id and a malformed string → the same posts as no filter, with `applied` empty;
    - mixed with a live tag → filtered by the live one alone;
    - 21 distinct tags → the first 20 apply.
  - `TestVisiblePostsAgree`:
    - a published post whose only image is `processing` is in no page and in no facet count;
    - a page of 12 is never short when 13 visible posts exist;
    - a photo value's facet count ignores a non-ready photo.
  - `TestPublicTagFacets`:
    - only values that tag a visible post, with counts;
    - groups in position order, the photo group after them, ungrouped values last with no `id`;
    - no archived value or group.
  - `TestCursorRoundTrip` (`cursor_test.go`):
    - `encodeCursor` then `decodeCursor` gives the same cursor;
    - an `r.` cursor read as another sort → `ErrInvalidCursor`;
    - the pre-change form (`<micros>.<uuid>`) → `ErrInvalidCursor`.
  - `TestListPublicPostsCursor` (existing) is adapted to the new signature and still pages 30 posts without a gap.
- [ ] **Step 2: Run** `go test ./internal/features/portfolio/`. Expected: FAIL.
- [ ] **Step 3: Implement.** Write the contract first, then run `task gen`.
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): filter the public gallery by tags, with facets and a photo cover`.

### Task 6: The console "Etiquetas" screen

**Files:**
- Create: `features/styles/{GroupSection.tsx,AddGroupForm.tsx,MoveToGroup.tsx,groupsQueries.ts}` (+ `GroupSection.test.tsx`)
- Modify: `features/styles/{StyleLists.tsx,StyleList.tsx,ArchivedStyles.tsx,AddStyleForm.tsx,StyleDialogs.tsx,useReorder.ts,useStyleWrites.ts,stylesQueries.ts,stylesFixtures.ts,StylesPage.tsx,StylesPage.test.tsx}`, `messages/*.json`, `e2e/styles.spec.ts`
- All web paths are under `tattoo-platform-web/apps/web/src/` unless they start with `e2e/` or `messages/`.

**Interfaces:**
- Consumes `listStyleGroups`, the group writes, and `createStyle`/`updateStyle` with `groupId` (Task 2).
- Produces:
  - `styleGroupsQuery(studioSlug: string)` in `groupsQueries.ts`: TanStack Query on `GET /style-groups?archived=true`, with the key `["style-groups", studioSlug]`.
  - `useRefreshStyles` also invalidates that key. Task 7 reads the same query.
- The screen:
  - It is one section per active group, in position order, then "Sem grupo" when it has values.
  - Each section has its values (rename, up and down, archive, and "Mover para" a `Select` of the other post groups) and "Adicionar valor".
  - Each post group has rename, up and down, and archive.
  - The photo group has rename only, plus the hint, and its values show no "Mover para".
  - "Adicionar grupo" sits below the sections.
  - Archived groups and values are listed below that, each with "Repor" (`restoreStyle`, `restoreStyleGroup`).
  - A non-owner sees the read-only list, as today.
- Copy (pt-PT; en and es in the same change):

  | Key | pt-PT | en | es |
  |---|---|---|---|
  | `nav_styles`, `styles_title` (changed) | Etiquetas | Tags | Etiquetas |
  | `styles_lead` (changed) | Os grupos e valores com que marcas os trabalhos. Os visitantes filtram a galeria por eles. | The groups and values you tag work with. Visitors filter the gallery by them. | Los grupos y valores con los que etiquetas los trabajos. Los visitantes filtran la galería con ellos. |
  | `styles_group_add` | Adicionar grupo | Add group | Añadir grupo |
  | `styles_group_rename` | Mudar o nome do grupo | Rename group | Cambiar el nombre del grupo |
  | `styles_group_archive` | Arquivar grupo | Archive group | Archivar grupo |
  | `styles_group_archive_body` | Os valores deixam de aparecer na galeria. Os trabalhos mantêm-nos e voltam a mostrá-los se o repuseres. | Its values leave the gallery. Posts keep them and show them again if you restore it. | Sus valores salen de la galería. Los trabajos los conservan y los vuelven a mostrar si lo restableces. |
  | `styles_group_restore` | Repor {name} | Restore {name} | Restablecer {name} |
  | `styles_group_up`, `styles_group_down` | Subir {name} / Descer {name} | Move {name} up / Move {name} down | Subir {name} / Bajar {name} |
  | `styles_group_name_label` | Nome do grupo | Group name | Nombre del grupo |
  | `styles_group_photo_hint` | Este grupo marca cada foto, por exemplo cicatrizada ou fresca. Não pode ser arquivado. | This group labels each photo, healed or fresh for example. It cannot be archived. | Este grupo marca cada foto, por ejemplo cicatrizada o reciente. No se puede archivar. |
  | `styles_ungrouped` | Sem grupo | No group | Sin grupo |
  | `styles_move_to` | Mover para | Move to | Mover a |
  | `styles_error_group_taken` | Já existe um grupo com este nome. | There is already a group with this name. | Ya existe un grupo con este nombre. |
  | `styles_error_too_many_groups` | Chegaste aos 10 grupos ativos. Arquiva um para criar outro. | You have 10 active groups. Archive one to add another. | Tienes 10 grupos activos. Archiva uno para crear otro. |
  | `styles_error_photo_locked` | Os valores do grupo das fotos não mudam de grupo. | Photo group values cannot change group. | Los valores del grupo de fotos no cambian de grupo. |
  | `styles_error_too_many` (changed) | Este grupo já tem 40 valores ativos. | This group already has 40 active values. | Este grupo ya tiene 40 valores activos. |

- [ ] **Step 1: Write the failing tests.**
  - `GroupSection.test.tsx`:
    - the photo group shows no archive control and no "Mover para";
    - a post group's "Mover para" lists the other post groups only;
    - up is disabled on the first group.
  - `StylesPage.test.tsx`:
    - "Sem grupo" is shown only with ungrouped values;
    - a 409 `photo_group_locked` shows `styles_error_photo_locked`;
    - restore puts a value back in its group.
  - `e2e/styles.spec.ts`:
    - the owner adds a group "Animais marinhos", adds "Polvo" to it, moves "Romano" into it, and archives and restores it;
    - a guest has no Etiquetas entry;
    - axe passes in light and dark.
- [ ] **Step 2: Run** `vp test src/features/styles`. Expected: FAIL.
- [ ] **Step 3: Implement** with the `@/ui/*` primitives only. Reorder uses the existing up and down pattern of `useReorder` (no drag).
- [ ] **Step 4: Run** `vp run ready` in `tattoo-platform-web/`, then `vp run web#e2e -- styles.spec.ts` with the API and seed running. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): the Etiquetas screen with tag groups`.

### Task 7: The editor's tag pickers and per-photo Tipo

**Files:**
- Create: `features/portfolio/{TagPicker.tsx,TagPicker.test.tsx,usePostTags.ts,PhotoTipo.tsx}`
- Modify: `features/portfolio/{PostEditor.tsx,PostImages.tsx,postForm.ts,portfolioQueries.ts,usePostSave.ts,PostEditor.test.tsx}`, `messages/*.json`. Delete `StylePicker.tsx`, `usePostStyles.ts`, and the keys `post_styles_label`, `post_styles_hint` and `post_styles_full`.

**Interfaces:**
- Consumes `styleGroupsQuery` (Task 6) and `PostMedia.photoStyleId` (Task 4).
- Produces:
  - `MAX_POST_TAGS = 10` in `portfolioQueries.ts`, which replaces `MAX_POST_STYLES`.
  - `usePostTags(studioSlug: string, post: Post | undefined): PostTags`, with `{ groups: StyleGroup[] | undefined; ungrouped: Style[]; failed: boolean; chosen: string[]; choose: (ids: string[]) => void; toSend: string[] | undefined }`. An archived tag the post has stays in `toSend` until removed (ruling 5).
  - `tagIdsToSend(chosen, catalogue)` and `fieldsOf(text, items, alts, tipos)` in `postForm.ts`. Each `media` item carries `photoStyleId`.
  - `<TagPicker tags={PostTags} error?>`:
    - one `ToggleGroup type="multiple"` per active post group, labelled with the group's name, plus "Sem grupo" for ungrouped values;
    - at 10 chosen, the rest are disabled;
    - an archived chosen tag shows as a `Badge` "{name} (arquivada)" with a 44 px "Tirar {name}" button.
  - `<PhotoTipo value onChange values archivedName?>`: a `Select` under each image in `PostImages`, offering "Sem tipo" and the photo group's active values, plus the current archived value labelled as archived. It is hidden when the studio has no photo group.
- Copy:

  | Key | pt-PT | en | es |
  |---|---|---|---|
  | `post_tags_hint` | Até 10 etiquetas no total. | Up to 10 tags in all. | Hasta 10 etiquetas en total. |
  | `post_tags_full` | Já tens 10 etiquetas. Tira uma para escolher outra. | You have 10 tags. Remove one to pick another. | Ya tienes 10 etiquetas. Quita una para elegir otra. |
  | `post_tags_archived` | {name} (arquivada) | {name} (archived) | {name} (archivada) |
  | `post_tags_remove` | Tirar {name} | Remove {name} | Quitar {name} |
  | `post_image_type_label` | Tipo da foto {number} | Type of photo {number} | Tipo de la foto {number} |
  | `post_image_type_none` | Sem tipo | No type | Sin tipo |
  | `post_error_too_many_tags` | Um trabalho tem no máximo 10 etiquetas. | A post has at most 10 tags. | Un trabajo tiene como máximo 10 etiquetas. |
  | `post_error_photo_style` | Esse tipo já não existe. Escolhe outro. | That type no longer exists. Pick another. | Ese tipo ya no existe. Elige otro. |

- [ ] **Step 1: Write the failing tests.**
  - `TagPicker.test.tsx`:
    - two groups render two labelled groups;
    - the 11th toggle is disabled, and `post_tags_full` shows;
    - an archived tag shows its badge, and "Tirar" removes it from `toSend`.
  - `PostEditor.test.tsx`:
    - a Tipo chosen for image 2 is in the save body's `media[1].photoStyleId`;
    - moving the image keeps its Tipo;
    - a 422 `too_many_tags` shows `post_error_too_many_tags` under the picker.
  - `postForm.test.ts`: `tagIdsToSend` keeps an archived tag the post had, and drops an unknown one.
- [ ] **Step 2: Run** `vp test src/features/portfolio`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `vp run ready`. Expected: PASS. Then extend `e2e/portfolio.spec.ts`: an owner tags a post with Estilo and Assunto values, sets a Tipo, saves and reloads, and sees both. Axe passes in light and dark.
- [ ] **Step 5: Commit** `feat(web): tag pickers per group and a Tipo per photo in the post editor`.

### Task 8: The public filter, the post page's tags and badges, and slice 1 docs

**Files:**
- Create: `searchParams.ts` (+ test), `features/studio/{gallerySearch.ts,gallerySearch.test.ts,ActiveFilters.tsx,FilterSheet.tsx,FilterSheet.test.tsx}`, `e2e/gallery-tags.spec.ts`
- Modify: `router.tsx`, `testing/renderRoutes.tsx`, `routes/$slug.index.tsx`, `features/studio/{loadStudio.ts,Gallery.tsx,Gallery.test.tsx,PostPage.tsx,PostPage.test.tsx,StudioPage.tsx}`, `messages/*.json`; `ARCHITECTURE.md` (Data model: `style_groups`, the `styles` stance, `media.photo_style_id`, `post_styles` at 10), `MVP.md`. Delete `features/studio/StyleChips.tsx` and the keys `studio_gallery_styles` and `studio_gallery_style_all`.

**Interfaces:**
- Consumes `listPublicPosts` with `tag`, `sort`, `applied` and `cover`, and `listPublicTags` (Task 5).
- Produces:
  - `stringifySearch(search: Record<string, unknown>): string` in `src/searchParams.ts` (ruling 12).
  - `type GallerySearch = { tag?: string[]; sort?: "recent" }` and `validateGallerySearch(raw: Record<string, unknown>): GallerySearch` in `gallerySearch.ts`:
    - a string becomes a one-element array;
    - non-UUIDs and duplicates are dropped, and at most 20 are kept;
    - an unknown `sort` is dropped.
    - It has no imports, because it is in the first load.
  - `$slug.index.tsx`:
    - `validateSearch: validateGallerySearch`;
    - `loaderDeps: ({ search }) => search`;
    - `loader: ({ params, deps }) => loadStudioPage(params.slug, deps)`.
  - `loadPosts(slug: string, query: { cursor?: string; tag?: string[]; sort?: string })` and `loadTags(slug: string): Promise<PublicTagGroup[]>`.
  - The gallery:
    - Above the grid: a "Filtrar" `Button` with the active count, then `<ActiveFilters applied onRemove onClear>`, which renders a removable `Button` per tag plus "Limpar".
    - The URL is the state. Every change is `navigate({ to: "/$slug", search })`, so the loader refetches page 1 and "Ver mais" keeps its in-place paging.
    - `FilterSheet` is `lazy(() => import("./FilterSheet.tsx"))` and is mounted only once "Filtrar" has been pressed.
    - The sheet is a shadcn `Sheet`, with one `ToggleGroup type="multiple"` per facet group (`loadTags` through TanStack Query) and "Ver trabalhos", which applies.
    - Turning a post-group value on sends `beacon(slug, { kind: "style_view", styleId })`. A Tipo value sends nothing.
    - With filters and no posts, the gallery shows `studio_gallery_empty` and a "Limpar filtros" `Button`.
    - A tile uses `post.images[post.cover]`.
  - The post page:
    - The tags are `<Link to="/$slug" search={{ tag: [id] }}>` items in the existing list.
    - Each image with a `tag` shows a `Badge` (`@/ui/Badge`) with its name, under the image.
- Copy:

  | Key | pt-PT | en | es |
  |---|---|---|---|
  | `studio_gallery_filter` | Filtrar | Filter | Filtrar |
  | `studio_gallery_filter_count` | Filtrar ({count}) | Filter ({count}) | Filtrar ({count}) |
  | `studio_gallery_filter_title` | Filtrar trabalhos | Filter work | Filtrar trabajos |
  | `studio_gallery_filter_apply` | Ver trabalhos | Show work | Ver trabajos |
  | `studio_gallery_filter_close` (the Sheet's `closeLabel`) | Fechar filtros | Close filters | Cerrar filtros |
  | `studio_gallery_clear` | Limpar | Clear | Borrar |
  | `studio_gallery_remove_tag` | Tirar o filtro {name} | Remove the {name} filter | Quitar el filtro {name} |
  | `studio_gallery_empty` | Nenhum trabalho com estes filtros | No work matches these filters | Ningún trabajo con estos filtros |
  | `studio_gallery_clear_filters` | Limpar filtros | Clear filters | Borrar filtros |
  | `studio_gallery_other_group` | Outros | Other | Otros |
  | `studio_gallery_tags_failed` | Não foi possível carregar os filtros. Tenta outra vez. | Couldn't load the filters. Try again. | No se pudieron cargar los filtros. Inténtalo de nuevo. |

  The existing `studio_gallery_filter_failed` is kept for a failed page load.

- [ ] **Step 1: Write the failing tests.**
  - `searchParams.test.ts`:
    - `{ tag: ["a", "b"], sort: "recent" }` → `tag=a&tag=b&sort=recent`;
    - `{ q: "ana" }` → as the default does.
  - `gallerySearch.test.ts`:
    - a single string, 25 ids, a duplicate, `"x"` and `sort=popular` in slice 1 → the cleaned result.
  - `Gallery.test.tsx`:
    - the applied chips render, and removing one navigates without it;
    - "Limpar" navigates to no search;
    - the empty state shows only with filters;
    - the cover tile is the `cover` image;
    - `FilterSheet` is not imported before "Filtrar" is pressed (mock the module and assert it is not called).
  - `FilterSheet.test.tsx`:
    - the groups and the "Outros" label;
    - a post-group toggle beacons `style_view`, and a Tipo toggle does not;
    - "Ver trabalhos" navigates with the chosen tags.
  - `PostPage.test.tsx`:
    - a tag links to `/$slug?tag=<id>`;
    - a photo with a Tipo shows its badge.
  - `e2e/gallery-tags.spec.ts` (phone viewport, light and dark with axe):
    - setup, as `studio-page.spec.ts` does, through the API as the demo owner: post A is tagged Mitologia grega with photo 2 Cicatrizada, post B is Mitologia grega with Fresca, and post C has no tags;
    - open `/demo`, Filtrar, Mitologia grega and Cicatrizada, Ver trabalhos;
    - only A shows, with photo 2 as its cover;
    - the URL has both `tag`s;
    - reload keeps the filter;
    - an archived tag id added by hand to the URL still opens the page;
    - "Limpar filtros" from an empty combination brings the whole gallery back.
- [ ] **Step 2: Run** `vp test src/features/studio src/searchParams.test.ts`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - Update `ARCHITECTURE.md`'s data model rows.
  - In `MVP.md`, Feature 5, add and tick (with the PR) `[x] *(feedback)* Tag groups per studio (Estilo, Assunto), a Tipo per photo, and a combinable, shareable gallery filter`.
  - Reword the existing line `Posts tagged with styles; style filter on the public gallery` to `Posts tagged with styles (superseded by tag groups)`.
- [ ] **Step 4: Measure, then verify.**
  - Run `vp run -r build && node tools/check-bundle.ts`, and record `/$slug` and `/$slug/p/$postId` in the PR body against 113.8 and 113.4.
  - Over 115: first move the cause out of the first load. For example, move `validateGallerySearch`'s UUID check behind the loader, or move the post page's `Badge` into a lazy part.
  - Raise a gate only on the owner's yes, in its own commit `build(web): raise the /$slug gate to 120 KiB`, never with this task's commit.
  - Then run `vp run ready` and `vp run web#e2e`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): a combinable tag filter on the studio page, with tags and Tipo badges on posts`.

### Task 9: Poll options take post-group values only (after `fix/polls-vote-one-connection` merges)

**Files:**
- Create: `internal/features/polls/tags_test.go`
- Modify: `internal/features/polls/service.go` (`writeOptions` only)

**Interfaces:**
- Consumes `GetActivePostStyle` (Task 2).
- `writeOptions` calls `q.GetActivePostStyle` instead of `q.GetStyle`, and `ErrStyleNotFound` → 422 `invalid_style` is unchanged.

- [ ] **Step 0: Wait.** Start only once `fix/polls-vote-one-connection` is on `main`, then rebase. Until then this task stays open, and slice 1 can merge without it: the polls editor offers post-group values only (`listStyles`, Task 2), so only a hand-made request can store a Tipo option.
- [ ] **Step 1: Write the failing test** `TestPollOptionTipoRefused`:
  - an option with a Tipo id → 422 `invalid_style`;
  - with a value of an archived group → 422;
  - with an ungrouped value → 201.
- [ ] **Step 2: Run** `go test ./internal/features/polls/ -run TestPollOptionTipoRefused`. Expected: FAIL.
- [ ] **Step 3: Implement** the one-line change.
- [ ] **Step 4: Run** `task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `fix(api): poll options take post-group styles only`.

## Slice 2: pins, `featured` and `popular`

`post_view`, `post_view_daily`, `topPosts` and the insights `TopPosts` card (`features/insights/screen/TopViews.tsx`) are on `main` and stay as they are. This slice adds the two sorts that read them, and the pins.

### Task 10: Pins and the `featured` and `popular` sorts (API)

**Files:**
- Create: `internal/features/portfolio/pins.go`, `internal/features/portfolio/pins_test.go`
- Modify: `internal/features/portfolio/{posts.go,public.go,cursor.go,handler.go,gallery_test.go,cursor_test.go}`, `db/queries/posts.sql`, `api/openapi.yaml`, `internal/platform/httpx/access.go`, generated code

**Interfaces:**
- Queries:
  - `LockPins :exec` = `SELECT pg_advisory_xact_lock(hashtextextended('pins:' || @tenant_id::text, 0))`. It serialises pin writes per studio, even when no post is pinned yet.
  - `ListPinned :many`.
  - `PinPost :one`: sets `pin_position` to the lowest free one, `WHERE id = @id AND state = 'published'` (ruling 15).
  - `UnpinPost :one`.
  - `SetPinPositions :exec` (`post_ids uuid[]`): one statement, positions 0…n−1 by array order. Only `ReorderPins` compacts.
  - `SetPostState` sets `pin_position = NULL` unless the new state is `published`.
  - `ListPinnedVisiblePosts :many` (`tag_ids`, `after_pin` narg, `row_limit`).
  - `ListVisiblePosts` gains `unpinned_only bool`.
  - `ListPopularPosts :many` (`tag_ids`, `today date`, `row_offset`, `row_limit`): the `TopPosts` 90-day count per visible post, which can be 0. Ties by `published_at DESC`, then `id DESC`.
- In Go:
  - `const MaxPins = 12` and `const popularCap = 240`.
  - `ErrTooManyPins` → 409 `too_many_pins`. `ErrPostNotPublished` → 409 `post_not_published`. `ErrBadPins` → 422 `invalid_pins`. `ErrPinRole` → 403 `owner_or_artist_only` (an assistant; ruling 14).
  - `func (s *Service) PinPost(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Post, error)` and `UnpinPost` (same signature).
  - `func (s *Service) ReorderPins(ctx context.Context, p tenancy.Principal, ids []uuid.UUID) ([]Post, error)`: `ids` must be exactly the pinned set, else `ErrBadPins`.
  - `UnpublishPost` clears the pin (`SetPostState`). A deleted post's pin goes with its row. Neither renumbers the others.
  - `Post` gains `PinPosition *int`.
  - `ListPublicPosts`:
    - `featured`: the visible pinned posts in pin order, then the rest by the `recent` keyset, with the cursor naming the part;
    - `popular`: offset paging, with no next cursor once `offset + limit ≥ 240`;
    - the filter applies to both.
- Contract:
  - `Post.pinPosition?: integer`.
  - `PUT /posts/{postId}/pin`, `pinPost` → `Post`, and `DELETE /posts/{postId}/pin`, `unpinPost` → `Post`.
  - `PUT /pins`, `reorderPins` (`{postIds: uuid[]}`) → `PostList`.
  - All three are `accessStaff`, with the assistant 403 of ruling 14, and need `X-Tp-Tenant`.
  - `sort` becomes `enum: [featured, recent, popular]`, default `featured`.

- [ ] **Step 1: Write the failing tests.**
  - `TestPins`:
    - pinning 12 published posts → positions 0–11;
    - the 13th → 409 `too_many_pins`;
    - a draft or unpublished post → 409 `post_not_published`;
    - unpublishing pin 3 → its `pinPosition` is absent, 11 pins remain, and the next pin takes position 3;
    - a guest unpublishes their own pinned post → its pin is cleared, and staff can still pin up to 12;
    - deleting a pinned post frees its position;
    - `reorderPins` with a missing or extra id → 422 `invalid_pins`, and with a permutation → that order.
  - `TestPinsAccess`:
    - an active guest → 403 `forbidden_for_guest` on all three operations;
    - an assistant → 403 `owner_or_artist_only`;
    - an artist pins another artist's post → 200.
  - `TestFeaturedSort`:
    - 3 pinned posts (pin order differs from date order) and 20 others, `limit=12`: page 1 is the 3 pins in pin order, then 9 by date;
    - page 2 continues by date with no repeat;
    - with a tag filter, an unmatched pin is left out;
    - a pinned post with no ready image is left out.
  - `TestPopularSort`:
    - views from `post_view_daily` and attributed signals rank the posts;
    - a view 90 days ago does not count;
    - ties go by `published_at`;
    - the page after offset 228 has no `nextCursor`.
  - `TestCursorRoundTrip` gains `f.p.`, `f.r.` and `p.`, and the cross-sort refusals.
- [ ] **Step 2: Run** `go test ./internal/features/portfolio/`. Expected: FAIL.
- [ ] **Step 3: Implement.** Write the contract first, then run `task gen`.
- [ ] **Step 4: Run** `task gen && task test && task lint`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): studio pins, and featured and popular sorts for the gallery`.

### Task 11: "Destaques" in the console, the sort in the filter, and slice 2 docs

**Files:**
- Create: `features/portfolio/{PinnedPosts.tsx,PinnedPosts.test.tsx,PinToggle.tsx}`
- Modify: `features/portfolio/{PortfolioPage.tsx,PostRow.tsx,portfolioQueries.ts}`, `features/studio/{gallerySearch.ts,FilterSheet.tsx,ActiveFilters.tsx,loadStudio.ts}` and their tests, `messages/*.json`, `e2e/gallery-tags.spec.ts`, `e2e/portfolio.spec.ts`, `ARCHITECTURE.md` (`posts.pin_position`, the trigger), `MVP.md`

**Interfaces:**
- Consumes `pinPost`, `unpinPost`, `reorderPins`, `Post.pinPosition` and `sort` (Task 10).
- Produces:
  - `MAX_PINS = 12` in `portfolioQueries.ts`.
  - `<PinToggle post>`: in `PostRow`, for a published post and an owner or artist only, a 44 px toggle button labelled "Destacar" or "Tirar dos destaques". A 409 `too_many_pins` shows `portfolio_pins_full`.
  - `<PinnedPosts studioSlug>` on `PortfolioPage`, above the list:
    - the pinned posts in order, each with up and down (`reorderPins`, with focus kept as in `useReorder`) and "Tirar";
    - it is hidden when nothing is pinned.
  - `GallerySearch.sort` becomes `"recent" | "popular"`, and `featured` is never written to the URL.
  - `FilterSheet` gains a `RadioGroup` "Ordenar" with Destaques, Mais recentes and Mais vistas. A non-default sort shows as one more removable chip in `ActiveFilters`.
- Copy:

  | Key | pt-PT | en | es |
  |---|---|---|---|
  | `post_pin` | Destacar | Feature | Destacar |
  | `post_unpin` | Tirar dos destaques | Unfeature | Quitar de destacados |
  | `portfolio_pins_title` | Destaques | Featured | Destacados |
  | `portfolio_pins_lead` | Aparecem primeiro na tua página, por esta ordem. | They come first on your page, in this order. | Aparecen primero en tu página, en este orden. |
  | `portfolio_pins_full` | Já tens 12 destaques. Tira um para destacar este. | You have 12 featured posts. Unfeature one to feature this. | Ya tienes 12 destacados. Quita uno para destacar este. |
  | `portfolio_pins_up`, `portfolio_pins_down` | Subir {title} / Descer {title} | Move {title} up / Move {title} down | Subir {title} / Bajar {title} |
  | `studio_gallery_sort` | Ordenar | Sort | Ordenar |
  | `studio_gallery_sort_featured` | Destaques | Featured | Destacados |
  | `studio_gallery_sort_recent` | Mais recentes | Newest | Más recientes |
  | `studio_gallery_sort_popular` | Mais vistas | Most viewed | Más vistos |

- [ ] **Step 1: Write the failing tests.**
  - `PinnedPosts.test.tsx`:
    - the order follows `pinPosition`;
    - up on the first is disabled;
    - a move sends the permuted ids;
    - the list is hidden with no pins.
  - `PostRow` (in `PinnedPosts.test.tsx` or its own file):
    - no toggle on a draft;
    - a guest or an assistant sees no `PinToggle` and no `PinnedPosts`;
    - a 409 shows `portfolio_pins_full`.
  - `FilterSheet.test.tsx`: choosing Mais vistas navigates with `sort=popular`, and Destaques removes `sort`.
  - `gallerySearch.test.ts`: `sort=popular` is kept, and `sort=featured` is dropped.
  - e2e:
    - `portfolio.spec.ts`: the owner pins two posts and moves the second up;
    - `gallery-tags.spec.ts`: `/demo` shows that post first, Mais vistas changes the order, and reload keeps `sort=popular`;
    - both in light and dark, with axe.
- [ ] **Step 2: Run** `vp test src/features/portfolio src/features/studio`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - Update `ARCHITECTURE.md`.
  - In `MVP.md`, Feature 5, add and tick `[x] *(feedback)* Studio pins (up to 12) and visitor sort: featured, newest, most viewed`.
- [ ] **Step 4: Measure and verify.** Run the bundle check exactly as in Task 8, Step 4, under the same rule. Then run `vp run ready`, `task lint && task test`, and `vp run web#e2e`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(web): Destaques in the console and the gallery sort`.

---

## Rollout

1. **Migration order.** `00019_gallery_tags.sql` must reach `main` before any 2b migration. Goose runs here without allow-missing, so a lower number merged after a higher one stops every later migrate. 2b renumbers its own migrations to `00020_intake.sql` and `00021_llm_usage.sql` before they merge. A migration that is already deployed is never renumbered.
2. **Promotion is by hand.** `INFRA_TOKEN` is unset, so the Image workflow builds the image but opens no promote PR.
   - After slice 1 merges, open a promote PR in `platform/infra` that sets `apps/tattoo/api/values-production.yaml` `image.tag` to the merge SHA.
   - It needs the owner's yes, because merging it deploys.
   - `00018` is already deployed (production runs `7d1dd38`), so `00019` is the only migration the PreSync hook runs.
   - Slice 2 gets its own promote PR the same way.
3. **In the same sitting as the slice 1 promotion,** right after it, run `create-studio` for `loulopesbeta`, exactly as on 2026-12-19 (MVP.md, "After promoting the styles release"): `task studio -- -slug loulopesbeta -name … -owner …`.
   - Check its output for `skipped (name taken)`.
   - Until it runs, the live studio's styles are ungrouped: they are filterable as "Outros", and there is no Tipo.
   - **A rollback to `7d1dd38` is clean only before this re-run.** That image knows no groups: it treats the four Tipo values as ordinary styles, counts them in its cap of 40, and refuses to save again a post with more than 3 tags.
4. **MVP.md lines:**
   - Feature 5: add and tick the tag-groups line (Task 8) and the pins and sort line (Task 11), and reword the superseded style line.
   - "Before the pilot": add `[ ] After promoting the gallery tags release: run task studio for each live studio (loulopesbeta)`, and tick it when step 3 is done.

## Coordination

- **Session A** (`.superpowers/handoffs/A-phase-2d-screens.md`).
  - Its branch merged as PR #17, including the parts its ON HOLD section held: `00018_post_styles`, the style chips and the styles screen with `restoreStyle`.
  - This plan builds on that code, so nothing of 2d Tasks 10–11 is waiting on this plan.
  - The handoff's ON HOLD section is stale. Point it at this plan and mark it done (owner or coordinator).
- **Session B (Phase 2b).**
  - Files both plans touch:
    - `api/openapi.yaml` and every generated file;
    - `internal/platform/httpx/access.go`;
    - `internal/rlstest/isolation_test.go`;
    - `internal/platform/i18n/messages/*.json`;
    - `apps/web/messages/*.json`;
    - `features/studio/loadStudio.ts` and `StudioImage.tsx` (2b's style step imports them);
    - `ARCHITECTURE.md` and `MVP.md`.
  - Whoever merges second rebases. A generated file is resolved by running `task gen` again, never by hand.
  - 2b's `fetchStyleWork` calls `listPublicPosts?tag=<styleId>&limit=6` once Task 5 is on `main`. 2b's `excluded_style_ids` must be post-group values (`styles.Service.ListActive` already returns only those after Task 2).
- **The polls branch** `fix/polls-vote-one-connection` (`.worktrees/polls-vote-fix`, merging about 2026-12-21).
  - It owns `internal/features/polls/service.go`, `polls_test.go` and `internal/platform/testdb/testdb.go`.
  - Tasks 1–8, 10 and 11 do not edit them. Task 9 waits for the merge and writes its test in a new file.
  - Expect a small `ARCHITECTURE.md` conflict in Tasks 3 and 8.

## Self-review

- **Spec coverage:**
  - groups and limits: Tasks 1–2;
  - the guest read stance: Task 1;
  - `create-studio`: Task 3;
  - post tags and Tipo: Task 4;
  - "who sees which groups": `/styles` and `listStyles` in Task 2, `styleIds`, `style_view`, `topStyles` and `post_view` in Task 4, polls in Task 9, the public views in Task 5;
  - archiving: Tasks 2, 4 and 5;
  - the API filter, facets, cover and predicate: Task 5;
  - the web filter and the post page: Task 8;
  - the console: Tasks 6, 7 and 11;
  - pins and the sorts: Task 10;
  - signals: Task 4 (`post_view`) and Task 8 (chip taps);
  - the bundle: Tasks 8 and 11;
  - the migration order: Rollout.
  - "A manual order for the whole gallery", boards and hashtags are non-goals, and no task builds them.
- **Names:**
  - `GetActivePostStyle` (Tasks 2, 4, 9);
  - `styleGroupsQuery` (Tasks 6, 7);
  - `ListVisiblePosts` and the cursor (Tasks 5, 10);
  - `PublicPage` and `PublicQuery` (Tasks 5, 10);
  - `MAX_POST_TAGS` and `MAX_PINS` (Tasks 7, 11).

  Each is defined once and used under the same name.
- **Proportion:** 11 tasks, and signatures and assertions rather than bodies. The only SQL given is the predicate, because the spec makes it one shared rule.
