# Gallery tags: groups, per-photo Tipo, sort and pins (design)

Status: draft for the owner's approval, 2026-12-20.
It replaces the tag half of Phase 2d Task 9 (`post_styles`, 0–3 styles per post). The limit becomes 10 tags per post, so that task's `invalid_style` rule and `TestPostStylesValidate` are rewritten, not reused. It also replaces the style filter chips of Task 10 and the styles screen of Task 11.

## Why

The owner's words: visitors should filter an artist's work "by greek, roman, free style, animals, healed / fresh / flash / sketch etc. Types are submitted by the studio, the user can filter and arrange. More advanced than Instagram."

Instagram shows an artist's work as one flat, newest-first grid. A client who wants a healed Greek piece scrolls through everything. The studio page should let them ask for exactly that, and let the studio decide what to show first.

Success looks like this: a visitor taps "Mitologia grega" and "Cicatrizada" and sees only healed Greek work, each with a healed photo as its cover. They then share that URL.

## Goals

- **Studio-defined tag groups.** The studio names the groups and their values. The defaults are:

  | Group | Applies to | Values |
  |---|---|---|
  | Estilo | the post | Fineline, Blackwork, Realismo… |
  | Assunto | the post | Mitologia grega, Romano, Animais… |
  | Tipo | each photo | Cicatrizada, Fresca, Flash, Esboço |

- **Filters a visitor can combine.** OR within a group, AND across groups. The filter lives in the URL, so it can be shared.
- **Visitor sort:**
  - Destaques (the default): the studio's pinned posts first, then the newest;
  - Mais recentes;
  - Mais vistas, over the last 90 days.
- **Studio pins.** The studio pins up to 12 posts and orders them.
- **A photo-level cover.** When the filter includes a Tipo value, each post's cover becomes its first photo carrying that value.

## Non-goals (this design)

- Visitor boards or saved favourites. They come later, with the 2b intake.
- Free-text hashtags, nested groups, and automatic or AI tagging.
- A manual order for the whole gallery. Only pins are ordered; everything else is by date or views.
- Importing tags from Instagram.
- Readable slugs for tag values in the URL. Ids are enough for now.

## Anti-goals (a failure even if it works)

- A visitor sees a filter chip that matches no published post.
- A filter empties the gallery with no obvious way back.
- The public page's first load gets heavier. `/$slug` is at 113.8 of 115 KiB.
- "Cicatrizada" turns up where a style is meant: in the intake's style step, a poll option, the client card's style interest or the insights' top styles.
- A guest artist changes the studio's tag catalogue.

## Approaches considered

1. **Extend the styles catalogue with groups (chosen by the owner on 2026-12-20).** Add a `style_groups` table, put every style in a group, and tag posts and photos with style ids.
   - No rename, so it keeps the owner's rule of no re-architecture before 10 strangers.
   - Insights, polls and the intake's hard no's keep reading `style_id`.
2. **A new generic `tags` system replacing styles.** It is cleaner, but it renames a live table and its consumers. Rejected by the owner's rule.
3. **Styles plus free-text tags plus a fixed photo enum.** The studio could not define the photo types, and free text cannot be filtered reliably. Too weak for "more advanced than Instagram".

## The design

### Data (migration `00018_gallery_tags.sql`)

The migration only adds things, so the image that is still running keeps working.

- **`style_groups`** has these columns:
  - `tenant_id`, `id`;
  - `name`, 1–40 characters, unique per studio ignoring case;
  - `target`, either `post` or `photo`;
  - `position`, `archived_at`, `created_at`, `updated_at`.

  It has the RLS shape of `styles`, with this guest stance (my call): guests may `SELECT`, because they tag their own posts, and only staff may write.
  - The migration splits the guest policy into a `FOR SELECT` policy, `app_is_staff() OR app_current_role() = 'guest'`, and staff-only write policies.
  - It changes `styles_guest` the same way. Today `styles_guest` denies guests reads too (00015:52-56).
  - Isolation fixtures follow the new stance.

  Each studio has **exactly one active `photo` group**, enforced by a partial unique index on `(tenant_id) WHERE target = 'photo' AND archived_at IS NULL`. That group can be renamed but not archived.
- **`styles.group_id`** is a nullable foreign key to `style_groups (tenant_id, id)`.
  - Null means **ungrouped** (my call): a post-level value that sits in no group. It never means "the first group by position", because a reorder would then move values silently.
  - Null covers rows written by the old image during the rollout and studios whose `create-studio` has not been re-run.
  - Every consumer treats an ungrouped value as a post-group value, so the intake, polls and insights keep working as today.
  - The console lists ungrouped values under "Sem grupo" for the owner to place. Public facets show them under "Outros".
  - A later release makes the column `NOT NULL` once every row has a group.
- **Limits** (my call):
  - The 40-active cap (`styles.MaxActive`) becomes 40 active values **per group**, with ungrouped values counted as one group.
  - Value names stay unique per studio across all groups (the existing index), so a chip is never ambiguous.
- **`post_styles(tenant_id, post_id, style_id)`** links a post to post-group values.
  - The primary key is `(tenant_id, post_id, style_id)`, and deleting a post cascades to its links.
  - The guest stance is scoped like `post_media`: a guest touches only the links of their own posts.
  - A post has at most **10** tags in all, and each must be an active value of a `post` group.
- **`media.photo_style_id`** is a nullable foreign key to `styles`: the photo's one Tipo value.
  - It sits on the media row, so it follows the photo through any reorder.
  - A CHECK keeps it null unless `kind = 'post'`.
  - The value must belong to the studio's `photo` group, which the service checks.
  - There is one Tipo per photo: a photo is healed *or* fresh *or* flash *or* a sketch.
- **`posts.pin_position`** is a `smallint` from 0 to 11, null when the post is not pinned.
  - It has `UNIQUE (tenant_id, pin_position) DEFERRABLE INITIALLY IMMEDIATE`, like `post_media`'s position key. A reorder runs `SET CONSTRAINTS … DEFERRED` in its transaction, or swaps the pins in one statement, the way `post_media` reorders.
  - Only published posts can be pinned.
  - Unpublishing a post clears its pin.
  - Guests cannot pin. RLS cannot restrict a column, so a `SECURITY INVOKER` trigger refuses a guest's change to `pin_position` with SQLSTATE 42501 (the AGENTS.md §3 pattern, `00007_guest_write_guards.sql`).
- **`post_view_daily(tenant_id, post_id, day, views)`** stays as Phase 2d Task 9 described it, with the guest stance denied.

**Groups for existing studios** (my call). The migration creates no rows, because it cannot translate names. `create-studio`, re-run per studio, is already the documented way to "add what a release added".

On a re-run, it:
1. creates the three default groups in the studio's `default_locale`;
2. puts every ungrouped style into Estilo;
3. moves an ungrouped style into Assunto only when its name exactly equals the translated default name of `greek_mythology` or `roman` (a renamed style stays in Estilo, and the owner moves it in the console);
4. adds the missing defaults: "Animais" in Assunto, and the four Tipo values.

A new studio gets the same result directly. Run it for `loulopesbeta` after promotion, as was done for the styles.

### Who sees which groups

| Consumer | Sees |
|---|---|
| Public gallery filters, post tags on the post page | all groups |
| Photo label on the post page ("Cicatrizada") | the `photo` group |
| Public `/styles` (the intake's style step), 2b `excluded_style_ids` | `post` groups only |
| Poll options' `style_id` | `post` groups only |
| `style_view` signals, `topStyles`, the client card's style interest | `post` groups only |

A Tipo id where a post-group value is expected gets 422 `invalid_style`.

**Archiving** (my call):
- An archived value, or any value of an archived group, counts as archived everywhere. It is hidden from:
  - the pickers;
  - the intake's `/styles` step and new poll options;
  - the facets, the filters and the tags on the public post page;
  - `topStyles`.
- The links (`post_styles` rows, `media.photo_style_id`) are kept, so a restore brings everything back.
- In the console, an archived value still shows on its post or photo, marked as archived, and the owner can clear or change it. A filter tap on a Tipo chip records no signal: a photo's state is not a visitor's interest.

### Public gallery

**API.** `listPublicPosts` gains `tag` (repeatable, at most 20) and `sort` (`featured` by default, `recent` or `popular`). Its `cursor` becomes opaque.
- An unknown, archived or foreign tag id is ignored, so an old shared link still opens.
- The answer echoes the tags it applied, so the web can show what is active.

**Visible posts, one predicate** (my call). Today `ListPublicPosts` drops posts with no ready image after paging (`portfolio/public.go:104-107`). The new query moves that test into SQL as one predicate: published, with at least one ready image. The filter, the facet counts and the cursor all use it, so no page comes back short and no chip counts a post nobody can see. A photo-group match counts ready photos only.

**Matching.** The tags are grouped by their group: a post must match at least one value in every group that has a selected value.
- A post-group value matches through `post_styles`.
- A photo-group value matches when any of the post's photos carries it.

**Cover.**
- With a photo-group value in the filter, the cover is the post's lowest-position photo carrying one of the selected values.
- Otherwise it is position 0, as today.

**Paging per sort:**
- `recent`: the existing keyset `(published_at, id)`.
- `featured`: pinned posts in `pin_position` order, then the rest by the `recent` keyset. The cursor carries which of the two parts it is in. The filter applies to pins too.
- `popular`: views in the last 90 days, counting `post_view_daily` and attributed `post_view` signals, with ties broken by `published_at` then `id`.
  - It uses offset paging capped at 240 posts. Counts move between pages, and a studio gallery is small.
  - It is the builder's call whether to snapshot the counts per request.

**Facets.** A `listPublicTags(slug)` call, or a field on the first page, returns each group with its values that tag at least one published post, with a count.
- Only those values are shown, so no chip leads to nothing.
- Archived values and groups are never shown.

**Web (`/$slug`).**
- A "Filtrar" button and a row of the active filters as removable chips sit above the grid, followed by "Limpar".
- The button opens a shadcn `Sheet`, loaded with `import()`: one `ToggleGroup` per group, plus the sort as a `RadioGroup`.
- The URL is `/$slug?tag=<id>&tag=<id>&sort=recent`.
- An empty result says "Nenhum trabalho com estes filtros" and offers "Limpar filtros".
- Every control is at least 44 px, with Paraglide copy in pt-PT, en and es, and works in light and dark.

**Web (`/$slug/p/$postId`).** The post's tags show as links back to the filtered gallery. Each photo shows its Tipo as a small `Badge`.

**Bundle.** The gate stays at 115 KiB. The sheet and its controls load with `import()`, and the active-filter row uses only components already in the shared entry. If `/$slug` still goes over, the 2b rule applies (question 8): move code out of the first load first, and raise the gate to 120 only on the owner's yes, in its own commit.

### Console

**Tags screen ("Etiquetas", `/app/styles`).** It replaces Task 11's styles screen. The groups are listed with their values.
- **Owner:** adds, renames, reorders (up/down buttons) and archives values and post groups, restores archived ones (Task 11's `restoreStyle`), and moves a value to another post group.
- **The photo group:** it can be renamed and its values edited, but it cannot be archived and no value can move into or out of it.

**Post editor.**
- One chip picker per post group, with at most 10 tags in all.
- In the photo strip, one Tipo `Select` per photo.
- Guests tag their own posts and photos with existing values. They cannot create values.

**Pins.** A "Destaque" toggle on a published post. Pinned posts appear in a "Destaques" list on the portfolio home with up/down buttons, and a 13th pin is refused with a clear message. The owner and artists can pin; guests cannot (my call).

### Signals and insights

- `post_view`, `post_view_daily` and `topPosts` stay exactly as Phase 2d Task 9 specified. Its view also counts for each of the post's post-group tags.
- A post-group value records `style_view`, through the same limiter, when a filter with it is applied (since 2026-12-24; it was the chip's tap before).

## Order and slices

- **Migration order.** Goose here runs without allow-missing, so `00018` must reach `main` before any `00019`. If 2b's Task 1 is ready first, renumber its migrations before they merge. Never renumber a migration that is already deployed.
- **Slice 1, the smallest that answers the owner:**
  - groups, post tags and the photo Tipo;
  - the `create-studio` upgrade;
  - the filter with the `recent` sort and the photo cover;
  - the tags screen and the editor.
- **Slice 2:**
  - pins and the `featured` default;
  - `post_view` and `post_view_daily`;
  - `popular` and `topPosts`.

Both slices take Phase 2d Task 9's place. They are planned as one plan with two slices, and handoff A's held parts point to it.

## Left to the builder

- Query shapes and indexes, for example a covering index for the photo-cover lookup.
- The facet query: on the first page or as its own call.
- The cursor encoding.
- Whether `popular` snapshots its counts per request.
- The exact copy, which gets owner review with the screenshots.
- The test names. The Review Focus must include:
  - a Tipo id sent where a style is expected;
  - a filter combining two groups;
  - an archived tag in a shared URL;
  - a guest tagging another guest's post;
  - a pin on an unpublished post.
