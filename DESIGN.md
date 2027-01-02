# Tattoo Platform — Design

What the product looks and feels like. Colours come from a **theme**: a set of values for the
[theme contract](#3-colour), in `tattoo-platform-web/packages/ui-tokens/themes/*.css`. Everything
else (type scale, spacing, motion, focus) is in `packages/ui-tokens/base.css` and the
[token tables](#13-tokens). Components use contract and token names only, never raw values, and
they are shadcn/ui components ([section 8](#8-components)). Studio Ink is the default theme; the
direction below is written for it, and its rules marked **(Studio Ink)** may differ in another theme.
"Tattoo Platform" is a placeholder name; there is no logo or wordmark yet, so set the
studio's own name wherever a brand would go.

## 1. Direction

**A printed portfolio in a dark studio** (Studio Ink). The artist's work is the only loud thing on
the screen. The interface is the wall it hangs on: warm near-black or warm paper, bone or ink-black
type, one vermilion ink used like a stamp. It should feel closer to an art monograph than to
software.

1. **The work leads.** On public pages the first thing in the viewport is a tattoo, not a
   headline about tattoos. Chrome recedes. Every theme keeps this.
2. **One ink.** The theme's `primary` fills one thing per screen: the primary action. As text
   (`primary-text`) it marks links and the current selection. It is never decoration. Every theme
   keeps this.
3. **Two voices in type.** A high-contrast serif (`font-serif`) speaks for the studio (names,
   titles, prices on public pages). A grotesque (`font-sans`) does the work (labels, tables, forms,
   buttons).
4. **Warm, never blue (Studio Ink).** Every neutral leans toward brown. No cool greys, no pure
   black, no pure white.
5. **Quiet tool, proud showcase.** The same tokens serve two registers:

| Register | Where | What matters |
|---|---|---|
| Showcase | `/{slug}` and everything under it | Imagery, serif display, generous space. Phone first: visitors arrive from an Instagram bio link. |
| Console | `/app/...`, `/login` | Scanning and finishing a task. Grotesque throughout, dense rows, serif only for the page title. |

Every theme has a light and a dark mode. The page follows the visitor's system setting until they
choose Light, Dark or System in the appearance picker (beside the language picker); the choice is kept in the browser
([section 3](#light-and-dark)).

## 2. Voice

- Speak like a good studio manager: direct, warm, short. pt-PT is written first and uses
  "tu" ("O teu link de acesso", "Os teus clientes"). English and Spanish (also "tú")
  are translated from it, not the other way round.
- Say what happened and what to do next. "O link expirou ou já foi usado. Pede um novo."
- No exclamation marks, no emoji, no "Oops", no marketing adjectives.
- Buttons are verbs: "Enviar link", "Marcar como enviada", "Reservar".
- Numbers and dates go through `Intl` in the active locale: `1 250,00 €`, `12 de março`.
- Tier names are proper nouns and are not translated: Bronze, Silver, Gold, Black.
- AI is always disclosed where a visitor talks to it.

## 3. Colour

Contrast ratios are WCAG 2.x, computed from the values. Text must reach 4.5:1 and component
boundaries 3:1 on the surface they sit on. `node tools/check-contrast.ts` checks every pair below
for every theme in both modes and fails CI otherwise; `--table` prints the ratios.

### The theme contract

A theme is the shadcn/ui variable set plus our extensions. Utilities carry the same names
(`--muted-foreground` is `text-muted-foreground`). **Trap:** shadcn's `accent` is a quiet hover
surface, not a brand colour; the ink is `primary`.

| Variable | Job | Must reach |
|---|---|---|
| `background` | Page background | |
| `card` | Cards, the console sidebar, table rows on hover | |
| `muted`, `secondary`, `accent` | Inputs, selected rows, hovered items, cards on a `card` (one value in Studio Ink) | |
| `popover` | Menus, popovers, dialogs, toasts | |
| `foreground` (and each `*-foreground` of a surface) | Body and headings | 4.5 on the four surfaces |
| `muted-foreground` | Secondary text, labels | 4.5 on the four surfaces |
| `border` | Decorative dividers only. Never the only boundary of a control. | |
| `input` | Input and control borders | 3 on the four surfaces |
| `ring` | The focus ring | 3 on the four surfaces |
| `primary` / `primary-foreground` | Primary button fill and its label, selected marker | label 4.5 on the fill |
| `destructive` | Error text, icon and field border | 4.5 on the four surfaces |
| `chart-1`…`chart-5` | Series of a chart, never the ink or a tier colour | |
| `sidebar-*` | shadcn's sidebar set | |
| `radius`, `font-sans`, `font-serif`, `font-mono`, `shadow-*` | Shape, type and elevation | |

**Extensions** (shadcn lacks them). Each falls back to a shadcn variable, so a theme pasted from
tweakcn renders before it sets them; the contrast check uses the same fallbacks.

| Variable | Falls back to | Job | Must reach |
|---|---|---|---|
| `primary-hover`, `primary-pressed` | `primary` | Primary button states | `primary-foreground` 4.5 on each |
| `primary-text` | `primary` | The ink as text: links, the active nav item | 4.5 on the four surfaces |
| `destructive-foreground` | `primary-foreground` | Text on a `destructive` fill | 4.5 |
| `subtle-foreground` | `muted-foreground` | Placeholders, timestamps, captions | 4.5 on the four surfaces |
| `field` | `muted` | Fill of inputs, selects and checks; must not read as a disabled (`muted`) button | `foreground` and `subtle-foreground` 4.5 on it |
| `success`, `warning` | `foreground` | Status text and icons | 4.5 on the four surfaces |
| `tier-bronze`, `tier-silver`, `tier-gold`, `tier-black` | `muted` | VIP tier fills | |
| `tier-foreground`, `tier-black-foreground` | `primary-foreground`, `foreground` | Tier labels | 4.5 on their fills |
| `scrim` | black at 60% | The dim behind a dialog | |
| `inverse` / `inverse-foreground` | `foreground` / `background` | A full-width band in ink with bone text, in both modes: a hero without a photo, the sign-in panel | text 4.5; `primary` 3 on it |

Surfaces differ by lightness only. Go one step per level of nesting and never skip: in dark mode
each level is lighter (`background`, `card`, `muted`, `popover`); in light mode nested surfaces are
darker (`background`, `card`, `muted`) and floating layers (`popover`) are the lightest, set off by
their border and shadow.

An `inverse` band carries only `inverse-foreground` text and one primary button; `bg-inverse` also turns
the focus ring to `inverse-foreground`. At most one band per page, and none inside a card.

Text on the ink is always `primary-foreground`. Use `primary-text`, not `primary`, for text.

### Light and dark

- `.dark` on `<html>` switches every variable to the theme's dark values; utilities need no
  `dark:` variant for colour. `public/color-mode.js`, a blocking script in `index.html`, sets it before
  first paint from the stored choice (`localStorage` key `tp.mode`: `light`, `dark` or `system`) or the system;
  `src/features/theme/colorMode.ts` applies the same rule afterwards. Keep the two in step. Never make
  it inline: production's Content-Security-Policy is `script-src 'self'`.
- `color-scheme` follows the mode, and `theme-color` is read from the theme's `background`.
- Both modes are release requirements: the axe e2e suite runs in each.

### Status

Status colours appear with an icon and words, never alone. `destructive` is, in Studio Ink, a rose
that cannot be mistaken for the vermilion ink. An error is a `destructive` icon, `destructive`
text and a `destructive` border on the field; it is never a red fill.

### VIP tiers

The `Badge` component takes `tier: "bronze" | "silver" | "gold" | "black"`. Tier colours are for
tier badges and the tier distribution chart. Nothing else uses them. The badge always prints the
tier name, so the colour is never the only signal. Black carries a 1 px `input` border.

### Charts

Series that follow an order, such as a client's status from new to lost, are one hue from strongest to
faintest; the faintest still reaches 2:1 on `background`. A legend, a tooltip and a table say the same in words.

### Studio Ink, the default theme

`packages/ui-tokens/themes/studio-ink.css`. Dark is the original Phase 0 palette, unchanged. Light
is the same studio on warm paper. Ratios are against `background` / `card` / `muted` / `popover`.

| Variable | Light | Ratios (light) | Dark | Ratios (dark) |
|---|---|---|---|---|
| `background` | `#F5F0E8` | | `#0F0D0B` | |
| `card` | `#EDE6DB` | | `#181512` | |
| `muted`, `secondary`, `accent` | `#E4DCCF` | | `#211D19` | |
| `popover` | `#FBF8F3` | | `#2B2621` | |
| `foreground` | `#1A1612` | 15.86 / 14.51 / 13.22 / 16.98 | `#F2ECE2` | 16.51 / 15.48 / 14.25 / 12.75 |
| `muted-foreground` | `#554B40` | 7.50 / 6.87 / 6.26 / 8.04 | `#B8AD9E` | 8.78 / 8.23 / 7.58 / 6.78 |
| `subtle-foreground` | `#6B6053` | 5.41 / 4.95 / 4.51 / 5.79 | `#978C7D` | 5.88 / 5.51 / 5.07 / 4.54 |
| `field` | `#FBF8F3` | text 16.98, placeholder 5.79 | `#211D19` | text 14.25, placeholder 5.07 |
| `input` | `#857A6B` | 3.71 / 3.39 / 3.09 / 3.97 | `#7A7063` | 3.99 / 3.75 / 3.45 / 3.09 |
| `border` | `#D8CEBF` | decorative | `#322C26` | decorative |
| `ring` | `#1A1612` | as `foreground` | `#F2ECE2` | as `foreground` |
| `primary` | `#EC5A33` | label 5.61 | `#EC5A33` | label 5.61 |
| `primary-hover` | `#F27550` | label 6.87 | `#F27550` | label 6.87 |
| `primary-pressed` | `#DC5230` | label 4.89 | `#DC5230` | label 4.89 |
| `primary-foreground` | `#0F0D0B` | | `#0F0D0B` | |
| `primary-text` | `#A83A17` | 5.64 / 5.16 / 4.70 / 6.04 | `#F27550` | 6.87 / 6.44 / 5.93 / 5.30 |
| `destructive` | `#A8243B` | 6.21 / 5.68 / 5.18 / 6.65 | `#F58A93` | 8.26 / 7.74 / 7.13 / 6.38 |
| `destructive-foreground` | `#FBF8F3` | 6.65 | `#0F0D0B` | 8.26 |
| `success` | `#2E6B3D` | 5.63 / 5.15 / 4.70 / 6.03 | `#86BC91` | 8.88 / 8.33 / 7.67 / 6.86 |
| `warning` | `#85560A` | 5.55 / 5.08 / 4.63 / 5.95 | `#E5A54B` | 9.07 / 8.50 / 7.82 / 7.00 |
| `chart-4` / `-1` / `-3` / `-2` | `#0B425C` / `#20688C` / `#4C8BAF` / `#83AEC8` | faintest 2.09 on `background` | `#AFD8F0` / `#69AED5` / `#3A80A5` / `#235671` | faintest 2.44 on `background` |
| `tier-bronze` / `-silver` / `-gold` | `#C58F62` / `#BCC0C4` / `#DDB95E` | label 6.91 / 10.60 / 10.32 | same | same |
| `tier-black` | `#050403` | label 17.43 | same | same |
| `tier-foreground` | `#0F0D0B` | | same | |
| `tier-black-foreground` | `#F2ECE2` | | same | |
| `scrim` | `rgb(26 22 18 / 0.48)` | | `rgb(15 13 11 / 0.72)` | |
| `inverse` | `#1A1612` | `primary` 5.21 | `#211D19` | `primary` 4.84 |
| `inverse-foreground` | `#F2ECE2` | 15.31 on `inverse` | `#F2ECE2` | 14.25 on `inverse` |

Bone on vermilion is 2.94:1 and fails, so the label on the ink is near-black in both modes.

### Choosing a theme, and the cyberpunk preset

`<html data-theme>` picks the theme. The build writes `VITE_THEME` (default `studio-ink`; try one
with `VITE_THEME=cyberpunk vp run web#dev`), and in production `WEB_THEME` on `cmd/server` writes
over it once at boot, so one image serves every look. `src/ui/themes.ts` lists the names; a later
per-studio theme sets the same attribute from studio data, with no CSS change.

**Cyberpunk** (`themes/cyberpunk.css`) is a preset, not the default: tweakcn's cyberpunk with its AA
failures fixed. Labels on magenta and on red are the dark background (white on magenta was 3.45:1),
`input` is far stronger than `border`, mint is only the dark focus ring and a chart colour, and in
light mode magenta reaches text only as the darker `primary-text`. Type stays Hanken Grotesk. It
sets every variable in both blocks, because `:root` carries Studio Ink and anything left out would
show through. A mistyped theme name renders Studio Ink.

### Adding a theme

1. Build it in tweakcn (or by hand) and copy its CSS variables into
   `packages/ui-tokens/themes/<name>.css`, scoped `[data-theme="<name>"]` for light and
   `[data-theme="<name>"].dark` for dark. Never under bare `:root`: that belongs to Studio Ink.
2. Import it in `apps/web/src/styles/app.css`, outside any `@layer` and after Studio Ink.
3. Add the extensions where the fallbacks are not good enough (usually `primary-text`,
   `subtle-foreground`, `success`, `warning`, the tier set).
4. Self-host its fonts (section 4): no font CDN.
5. Run `node tools/check-contrast.ts --table` and fix every failure. A tweakcn theme usually needs a
   darker `primary-foreground`, an `input` far stronger than its `border`, and a lighter
   `muted-foreground`.
6. Set every variable Studio Ink sets, in both blocks, not only the ones tweakcn exports: Studio
   Ink is also on `:root` and `:root.dark`, and `:root.dark` outranks a preset's light block, so
   anything left out shows Studio Ink through. `check-contrast` fails on a missing one.
7. Add the name to `src/ui/themes.ts` (a unit test fails until it matches the theme files). The axe
   e2e suite then checks it in light and dark on every page it covers.

## 4. Typography

Both families are under the SIL Open Font License and are self-hosted as WOFF2 from the
web app. No font CDN, no paid licence. Subset to Latin and Latin Extended, and check
before shipping that every glyph for pt-PT and Spanish renders from the web font, not a
fallback: `ã õ á à â é ê í ó ô ú ç ñ ü ¿ ¡ € º ª`.

The families are theme variables. Studio Ink's:

| Role | Token | Stack |
|---|---|---|
| Display | `font-serif` | `"Bodoni Moda", "Bodoni 72", Didot, "Bodoni MT", Georgia, "Times New Roman", serif` |
| UI | `font-sans` | `"Hanken Grotesk", "Helvetica Neue", Helvetica, Arial, system-ui, sans-serif` |

Load with `font-display: swap`. Preload the UI regular weight and, on public pages, the
display weight used by the hero. Console routes do not preload the display face.

### Scale

Sizes are in rem so they follow the visitor's browser setting. Body is never below `sm`.

| Token | Size | Line height | Use |
|---|---|---|---|
| `text-xs` | 0.75rem | 1rem | Badges, table column headers |
| `text-sm` | 0.875rem | 1.25rem | Secondary text, dense console rows, captions |
| `text-base` | 1rem | 1.5rem | Body, inputs, buttons |
| `text-lg` | 1.125rem | 1.75rem | Lead paragraph, card titles |
| `text-xl` | 1.375rem | 1.75rem | Section titles in the console (UI face, weight 600) |
| `text-2xl` | 1.75rem | 2.125rem | Smallest size for the display face |
| `text-3xl` | 2.25rem | 2.5rem | Console page titles, public section titles |
| `text-4xl` | 3rem | 3.25rem | A long studio name on a phone |
| `text-5xl` | 4rem | 4.125rem | Studio name |
| `text-6xl` | 5.5rem | 5.625rem | Studio name on a wide screen |

### Rules

- **The display face starts at `text-2xl`.** Below that its hairlines break up on a dark
  background. Use weight 500 at every size, with `tracking-display`.
- The UI face uses weights 400 (body), 500 (labels, buttons) and 600 (titles, emphasis).
- No italic in titles: the display face is upright everywhere (owner, 2027-01-02: the UI rules in `AGENTS.md`).
- Light text on dark looks heavier and tighter than the reverse: keep body at weight 400,
  and never go below the line heights in the table.
- Prose measure is at most `container-prose` (about 65 to 75 characters).
- Figures that are compared in a column (money, scores, dates) use
  `font-variant-numeric: tabular-nums`.
- Uppercase is allowed only at `text-xs` with `tracking-caps`, for badges and table
  column headers. Do not put a small uppercase label above a heading.
- Text must survive 200% zoom and translation: no fixed heights on text containers, no
  truncation of names or prices. Portuguese and Spanish strings are often longer than
  the English ones.

## 5. Layout

- Spacing is a 4 px grid: `--spacing: 0.25rem`. Use the steps 1, 2, 3, 4, 6, 8, 12, 16
  and 24 (4 px to 96 px). Vary them: tight inside a group, wide between groups.
- **Showcase.** One column on phones with 16 px gutters (step 4). Images run edge to
  edge. Text sits in `container-prose`; galleries in `container-page`. Sections are
  separated by space (steps 16 to 24), not by lines or boxes.
- **Console.** From `lg` up: a fixed sidebar and a content column capped at
  `container-page`. Below `lg`: a top bar with the studio and the account, and a tab bar at the
  foot of the screen, under the thumb. Lists are rows with a `border` divider, not a grid of cards.
  The home is the one page with a line of figures and a panel (section 8, Console home).
- Breakpoints are Tailwind's defaults (`sm` 40rem, `md` 48rem, `lg` 64rem, `xl` 80rem).
  Design the 390 px phone layout first.
- Every interactive target is at least 44 by 44 px: `min-h-11` (11 × 0.25rem) on
  controls, and at least 8 px between adjacent targets.

## 6. Elevation

Depth comes from the surface steps, not from shadows. Borders separate; shadows do not.

- Cards and rows have no shadow. They use a surface step or a `border` divider, not both.
- Only things that float above the page (menus, popovers, dialogs, toasts) use
  `popover`, a 1 px `input` border and `shadow-lg`. Shadows are theme variables: Studio Ink sets
  every step below `shadow-lg` to `none`, so a stray shadcn `shadow-xs` draws nothing.
- A dialog dims the page with `scrim`. No blur, no glass.
- No gradients, with one exception: a `background`-to-transparent fade at the bottom of a
  hero image so the studio name stays readable.

## 7. Shape

- `radius-sm` (2 px): badges, checkboxes, image corners.
- `radius-md` (4 px): buttons, inputs, menu items.
- `radius-lg` (8 px): dialogs, popovers, toasts. Nothing is rounder.
- `radius-full`: avatars only. No pill buttons, no pill cards.
- Images on public pages are square-cornered when they bleed to the edge.
- Icons are 1.5 px stroke outlines at 20 px, in `currentColor`. An icon-only button has
  an accessible name and a tooltip.

## 8. Components

Every control is a shadcn/ui component (Radix underneath), added with the shadcn CLI into
`tattoo-platform-web/apps/web/src/components/ui/`. The primitives in `src/ui/` (Button,
TextField, Badge, Shell…) wrap them and keep their names and props, so feature code imports from
`@/ui/*` only. What we keep on top of shadcn: every control at least 44 px tall (`min-h-11`),
the shared focus ring, the pending button below, error text linked with `aria-describedby`, and
labels and screen-reader text from Paraglide, never shadcn's built-in English. If shadcn has no
component for a job, compose shadcn components in `src/ui/`; never build a control from scratch.

Where we chose a native element over a shadcn widget: **Select** and the public pages' language and
appearance pickers are shadcn's `native-select`, and **DateField** is a native `type="date"` on shadcn's Input.
Phones then open their own picker, and no menu or calendar code ships. The date's parts and picker
follow the browser's locale, not the page's. There is no shadcn sidebar: the Shell is our own frame
with a shadcn Sheet for "Mais" on phones, and a shadcn DropdownMenu for the account, where the language and
the appearance are menu items.

### Button

| Variant | Rest | Hover | Pressed |
|---|---|---|---|
| `primary` | `primary` fill, `primary-foreground` label | `primary-hover` | `primary-pressed` |
| `secondary` | `secondary` fill, `secondary-foreground` label | 1 px `input` border | `popover` fill |
| `ghost` | transparent, `foreground` label, 1 px `input` border | `muted` fill | `popover` fill |
| `quiet` | transparent, `foreground` icon, no border | `muted` fill | `popover` fill |
| `link` | `primary-text` label, no fill or padding | underline | |

`min-h-11`, horizontal padding step 4, `radius-md`, UI face weight 500 at `text-base`.
One primary button per view. `secondary` is a section's own action (add, assign, record); `ghost` is
cancel, back and retry; `quiet` is for icon-only buttons that repeat on every row, and keeps no fill when
disabled; `link` is a quiet action beside text. A press shrinks the button to 98%, not under
reduced motion. Disabled: `subtle-foreground` label on `muted`, no border,
`cursor: not-allowed`. A pending button keeps its width, shows a spinner and sets
`aria-busy`; the label does not change to "Loading".

### TextField

Label above the field in `muted-foreground` at `text-sm`, weight 500. Field: `field`
fill (selects and checks too), 1 px `input` border, `radius-md`, `min-h-11`, `text-base` (16 px also stops
iOS zooming on focus). Placeholder in `subtle-foreground`, and never a replacement for the label.
Invalid: `destructive` border, and below the field a `destructive` icon with the message in
`destructive` at `text-sm`, linked with `aria-describedby`. Help text sits in the same place
in `muted-foreground`.

### Badge

`text-xs`, weight 600, `tracking-caps`, uppercase, `radius-sm`, padding 2 px by 8 px.
With a `tier`, colours come from the tier variables. Without one: `muted` fill and
`muted-foreground` label (`popover` is lighter than the page in light mode, and the badge vanished). Badges are not interactive.

A status in the console is a `StatusBadge`: `good` (`success`, check icon) for settled or live, `waiting`
(`warning`, clock icon) when someone should act, `plain` for the rest. A tone never appears without its icon
and words.

### Shell

The console frame. Landmarks: `header`, `nav`, `main`; the first focusable element is a "skip to
content" link.

- **Studio.** Its logo at 36 px, or its initials (`background` on `foreground`), beside its name. For
  someone in several studios this is the menu that switches.
- **Navigation.** An icon and a word for each screen, in three groups: the day's work, which has no
  title, then "Crescer" and "Montra". A guest has one short list. The current item has a
  `primary-text` label at weight 600 on a `muted` fill, and `aria-current="page"`. New requests are
  counted on "Pedidos" in `primary`, the one count in the navigation.
- **Tab bar, below `lg`.** The first group as tabs of at least 56 px, and "Mais" for the other groups,
  in a bottom sheet; "Mais" is current while one of its screens is. The bar takes its own room
  (`sticky`), keeps clear of the home indicator, and what has focus is never under it.
- **Account.** One menu for the language, the appearance and signing out: at the foot of the sidebar
  under the person's email, and an icon in a phone's top bar.
- **Icons.** `lucide-react`, 20 px at a 1.5 stroke, never without a word beside them or, for the
  account, an accessible name.

### Console home

What waits for the studio today, before anything else. In order, `gap-12` apart:

- **Figures, for staff.** One line between hairlines, not tiles: today's sessions, new requests, bookings to
  confirm and sessions to close, each a link to where it is dealt with. Two columns on a phone, four from
  `sm`. The label in `muted-foreground` at `text-sm`, the number at `text-2xl` weight 600 in the UI face,
  muted when it is 0. A number that could not be read is "—", with words for a screen reader, never 0.
- **Setup, for the owner.** A `card` panel with only the steps still to do, each a 56 px row that opens its
  screen: cover, logo, introduction, six posts, a service, the requests' privacy text. It is not there while
  it loads, when a read fails, or once all six are done.
- **Today's sessions and new requests**, side by side from `lg`. Either one empty is one line.
- **Recent posts**, with the page's primary, "Nova publicação". A guest has these, then their own few clients;
  for staff the client list is only on its own page.

### Lists, loading and empty states

- Rows are at least 56 px tall, with name in `foreground`, secondary facts in `muted-foreground`, and the
  tier badge at the trailing edge.
- Loading shows skeleton rows in `muted` shaped like the real rows. No spinner
  for page content.
- An empty state is one sentence saying what will appear here and one button to make it
  happen. No illustration.
- "No studio yet" (a user with no membership) is a full-page empty state, not an error.

### Agenda rows

A day's sessions and time off are one list under the day's heading, by start; a day with nothing is
left out, and today's heading carries a `Badge`. Sessions that are over and have no outcome are
above the week instead, each row with its day. Cancelled, declined and expired ones are in neither.

- **Time column.** First, at a fixed width, so the hours of a day line up: the start at `text-base`
  weight 500, the end below it in `muted-foreground` at `text-sm`, both `tabular-nums` and in the
  studio's time zone.
- **Session.** The client's name at weight 600; below it, in `muted-foreground`, the service, and the
  artist when several are shown. The whole row opens the session. On a narrow phone the
  badges go under the name, and at large text all of it goes under the hours.
- **Badges.** At the trailing edge, plain `Badge`s: how the session stands ("Por confirmar",
  "Confirmada", "Feita", "Faltou") and, below it, "Conflito" when it falls on the artist's time off or on
  a busy time from their own calendar.
  For up to 15 minutes, a request that has just run out is still in its day, as "Expirado".
- **Time off.** Muted throughout, no link and no badge: its hours, or "Todo o dia", then "Folga" and
  the note. A busy time read from the artist's Google Calendar is the same row, as "Ocupado (Google
  Calendar)", with no note: it is not time off, so the list of time off in the settings leaves it out.
- **What a guest artist sees of the others.** The same muted row, "Ocupado" and the artist's name, with no link.
  Their own sessions are as above, without "Nova sessão", the reminders and the calendar's line.
- **Requests.** Above everything else, whatever week is open: the name opens the request, then the day
  and hours, the service, the contact (or a link to the client's record), the client's note and the
  time left. "Confirmar" and "Recusar" are both ghost `Button`s, because "Nova sessão" is the screen's
  primary; on the request's own page "Confirmar" is. Only the API ends a request: at zero the time left
  goes and the buttons stay. What an answer did, and any message still to send by hand, stays above the
  list.
- **Message by hand.** A session's page offers "Preparar mensagem" for as long as a client without an
  email has something to be told; once prepared, "Enviar por WhatsApp" is the page's primary and the
  plain "Abrir WhatsApp" is ghost.
- **Messages to send by hand.** The reminders, and word of a request that expired, for a client with no email. A
  card says which it is and shows the phone and the Instagram handle. A line under the requests counts them and opens the queue in place, one
  card at a time with "{i} de {n}"; no button in it is primary, "Enviar por WhatsApp" included. The focus
  goes to the next card's name, and a card that takes another's place ignores presses for 500 ms, so that
  the second of a quick two does not act on a client nobody has read.
- **A calendar to connect again.** When Google has ended the access, the artist whose calendar it is, and
  nobody else, gets one line over the requests, with the warning icon and the link "Ligar de novo" to the card
  below. While that is not known, nothing.

### Google Calendar

On the agenda's settings, between the artist's own hours and their time off, for that artist alone. A
studio that cannot connect one sees nothing, not even the heading, and neither does an artist whose
connection could not be read: nobody knows yet whether there is one. Only who came for the card, from Google
or by the banner's link, is told that it failed. Its buttons are secondary and ghost,
because "Guardar horário" for the hours is the page's primary. (Buttons name what they save. The labels in this
section and in the Instagram one are drafts; the screens say "Guardar" until UIX-001 in `docs/BACKLOG.md` is done.)

- **Not connected.** Three short lines in `muted-foreground` (where the sessions go, what stops being offered
  online, that Google will ask) and a secondary "Ligar Google Calendar".
- **Connected.** The account, then "Última leitura" in the studio's time zone; the calendars as checkboxes
  under "Bloqueiam a tua agenda" with a ghost "Guardar calendários"; a ghost "Desligar Google Calendar" last. The calendars come from
  Google, so they load, fail and are asked for again by themselves, with the rest in place.
- **On its way.** A calendar still being made, or not read yet, is a plain line in `muted-foreground`. It is
  never an error, and the line goes by itself: the card looks again for a minute after connecting and after
  "Guardar calendários", without touching what is being ticked, the focus or what was announced.
- **Asked for again.** What could not be read keeps its reason and "Tentar outra vez", pending, until the
  answer; then the heading has the focus.
- **Something to put right.** The warning icon, what does not work and what it means online, then what to do:
  a permission left out and a calendar that cannot be read, one note each. An access that ended takes the
  whole card, on a `card` surface, and says that the last busy times still count. "Ligar de novo" is
  secondary.
- **What just happened.** Back from Google, or once disconnected, one line under the heading, which has the
  focus and is at the top of the screen. Only a connection that failed has the error icon and
  `destructive`. The address is cleaned, so a reload does not say it again.
- **Disconnecting** asks in a `ModalDialog` that says what stops counting, what stays in Google, that
  connecting again makes a second calendar there, and that the same account in another studio goes too.

### Instagram

For the owner alone, and nothing at all where the studio cannot have one.

- **The card,** last on `/app/studio`, follows Google Calendar's: not connected, connected, an access that ended,
  what just happened, disconnecting. Its buttons are secondary and ghost: the page's primary is "Guardar estúdio".
- **The panel,** last on a post that is published. "Publicar no Instagram" (secondary) opens the form in place:
  every photo in the shape Instagram gives it, a caption of its own with its count, the account it goes to, and
  "Publicar agora" (secondary, as "Guardar alterações" is the primary) with a ghost "Cancelar". Each time
  something takes the pressed button away, the heading has the focus.
- **On its way,** one plain line, and that the page can be left. **Published,** the link to it, and no button any more.
- **A photo that does not fit** is named by its number with what to do, in place of the button. **What failed**
  has the warning icon and the reason above it. When nobody knows whether it was published, the button is
  "Verificar outra vez", and the words say that it never publishes twice.

### Public booking

- **Offer.** After the gallery on `/{slug}`, a lazy chunk: "Serviços" in the display face at `text-3xl`,
  then a row per service between hairlines (name at weight 600, price, duration and deposit in
  `muted-foreground`, the description) with one ghost link, "Marcar" or "Pedir orçamento": the hero has
  the page's primary. Policies come after, in a `Collapsible` that starts closed. Nothing to show, or no
  answer: nothing at all.
- **Form.** `/{slug}/book` is one page and one form, in the order of the choices: artist (a line of text
  when there is only one), day, hour, contact, note, summary. Days and hours are `ChipGroup`s, 12 days at
  first, then "Ver mais dias", which shows a new day or says that there are no more; the hours come with the
  day. Only free ones are there: a taken hour is left out, never shown disabled. The summary has the
  deposit and the policies, in full and with nothing to fold them, right before the primary "Enviar pedido". With no time at all, a primary "Pedir orçamento" takes the place of contact, note and summary.
- **What went wrong** is said beside what it is about, with every answer kept: a taken hour in a note
  over the days, which keeps the focus while they are read again, a contact on its field, the rest above the
  button. A request without an answer is never called failed.
- **Time zone.** Hours are always the studio's. One line in `muted-foreground` says so when the device is in
  another zone.
- **Private link.** `/{slug}/booking/{token}` is the status as the title, one sentence on what it means, the
  session's facts, the policies in a closed `Collapsible` (a lazy chunk) while it still stands and, while it can be, a
  ghost "Cancelar" that asks in a `ModalDialog`. What happened to the session takes the focus.
  While the session is ahead, "Ficha antes da sessão" sits between the policies and "Cancelar": a primary button opens the form in place (a
  lazy chunk), ghost once it was sent. It asks whether they are 18 first; a "Não" says that the form is
  for adults and that nothing was sent, or that the studio still has what they sent before, and shows no more. The rest can be left blank, and the policies are in full, over the box that accepts them. A part that did not load says so, with a link that opens the page again. Any link that opens nothing gets one page, with the same words.

### Gallery and post page

The showcase pages (`/{slug}` and `/{slug}/p/{postId}`) are plain markup on the tokens. Their
controls are the gallery's filter and its "Ver mais", a ghost `Button`.

- **Header.** `/{slug}` from `sm` up, `sticky` on `background` over a `border` line: the studio's name in the
  display face, "Trabalhos" and "Serviços" while the page has them, and "Pedir orçamento". That button is
  `ghost` while the hero's is on the screen and `primary` once it is not, so there is one at a time. A phone has
  the bar at its foot instead. `data-head-bar` keeps what has focus, or was jumped to, clear of it.
- **Hero.** The studio's cover, else its newest published photo (the API decides, so a filter never changes
  it). Below `lg` it runs edge to edge, cropped to `aspect-4/5` on a phone and `aspect-video` from `sm`, and
  the section 6 fade carries the logo (64 px tall, the API's alt text) and the name. From `lg` it is
  uncropped at the left edge, at most 7/12 of the width and 85% of the height, with everything else beside it.
  It is the only image preloaded, and it loads first (`fetchpriority="high"`, never lazy).
- **No photo at all.** An `inverse` band at least `--hero-band-height` tall carries the same words, and
  "Como funciona" (three numbered steps, a lazy chunk) follows. No stand-in image, and never a blank page.
- **Name.** `text-5xl`, and `text-6xl` from `xl` beside a photo or from `lg` on the band. A name over
  32 characters, or with a word over 10, is `text-name` on a phone (12% of the width, from `text-3xl` to
  `text-4xl`) and `text-5xl` above.
- **"Pedir orçamento"** is the page's one primary. On a phone it is a bar fixed to the foot of the screen
  (`data-foot-bar`: the page scrolls what has focus clear of it, and the footer leaves room). The consent
  notice covers it until it is answered.
- **Bio and links.** The bio in `container-prose`, at `text-lg`, line breaks kept. Links are underlined, each
  on its own 44 px line after a plain icon (never a network's mark), `primary-text`, or `inverse-foreground`
  on the band: Instagram and TikTok as `@handle` (the network is said to screen readers), a website as its
  host, an email as the address.
- **Guest spots.** One `card` panel each: the days in the display face at `text-2xl`, then "Guest: {name}", then
  one ghost link, "Marcar" when they take bookings online and "Pedir orçamento" when not, whose accessible name says
  with whom, because the page's own "Pedir orçamento" is another.
  The days come from `Intl` in the page's locale and are read in UTC, so they never move with the visitor's
  time zone.
- **Gallery.** Each post's cover image (the photo of the chosen Tipo, else the first), uncropped
  at its own shape, in two columns on a phone, three from `md` and four from `xl`, gaps step 2 and step 4.
  Below it, never over it, the post's title and its styles; the whole tile opens the post. A post
  goes to the shortest column, so a later page only adds to the columns' feet. No visible heading
  (the section is named for screen readers), `radius-sm` corners, a `card` fill while an image
  loads, `loading="lazy"`. "Ver mais" adds the next 12 in place and moves focus to the first new
  tile. Nothing published: no gallery at all. It is a lazy chunk, loaded after the hero; when it does not
  load, one line says so over a `primary-text` link, "Recarregar a página", and the rest of the page stays.
- **Filter.** Above the grid, a ghost "Filtrar" with the number of applied tags, one removable
  ghost button per tag and "Limpar". "Filtrar" shows only when there is a tag to filter by, and
  opens a bottom `Sheet` (its own lazy chunk) with one group of toggles per tag group and "Ver
  trabalhos", the sheet's one `primary`. The URL holds the filter; while it loads, "Filtrar" and
  "Ver mais" are pending. Nothing matching: one sentence and "Limpar filtros". A load that fails
  keeps what was shown, says so and offers to try again.
- **Footer.** On every public page: the language and appearance pickers, without boxes. On `/{slug}` and a
  post, over them and under a `border` line, the studio's name, its links and a `ghost` "Pedir orçamento" (not
  on a phone's `/{slug}`, whose foot has it), in a lazy chunk. The forms leave that out: nothing leads away.
- **Post page.** Every image in the artist's order, full width on a phone (square corners) and
  in `container-prose` from `sm` (`radius-sm`); then the title in the display face at `text-3xl`
  (an untitled post gets a screen-reader-only heading), the caption with its line breaks, the
  credit in `muted-foreground` at `text-sm`, and a `primary-text` link back to the studio. A
  photo's Tipo is a `Badge` under it; the post's tags are `primary-text` links, 44 px tall, to the
  gallery filtered by each.

## 9. Imagery

- Tattoo photographs are the content. Show them large, uncropped where possible, in the
  aspect ratio the artist uploaded.
- Never tint, duotone or overlay text on a tattoo, apart from the hero fade in section 6.
- Give every image `width` and `height` so the page does not shift, a `card`
  placeholder while it loads, and lazy loading below the fold. The hero image is the LCP
  element: preload it, and do not lazy-load it.
- `alt` text is written by the artist. Missing alt falls back to the post title, never to
  a filename.
- No stock photography and no decorative illustration anywhere in the product.
- Shop previews carry the watermark the server generated. The interface never draws its
  own.

## 10. Motion

Motion explains a change. It never decorates.

| Token | Value | Use |
|---|---|---|
| `duration-fast` | 120ms | Hover, press, focus ring |
| `duration-base` | 200ms | Menus, popovers, tabs, toasts |
| `duration-slow` | 320ms | Dialogs, sheets, route content fade |
| `ease-out` | `cubic-bezier(0.22, 1, 0.36, 1)` | Anything entering or responding to input |
| `ease-in-out` | `cubic-bezier(0.65, 0, 0.35, 1)` | Anything moving from one place to another |

- Movement (entrances, exits, anything that changes place or visibility) animates `opacity`
  and `transform` only. Colour changes on hover, press and focus may transition at
  `duration-fast`. No bounce, no parallax, no scroll-triggered reveals, no looping
  animation apart from the skeleton and the spinner.
- Exits are faster than entrances: use `duration-fast` to leave.
- Under `prefers-reduced-motion: reduce` every duration token becomes `0ms`. Skeletons
  stop pulsing and the spinner becomes a static "A carregar…" label.

## 11. Accessibility

The target is WCAG 2.2 AA. It is a release requirement, checked by axe in the Playwright
suite with zero serious or critical violations.

- **Contrast.** The pairs in section 3 are the allowed pairs, in both modes of every theme. A
  new pair needs its ratio added there, and to `tools/check-contrast.ts`, first.
- **Focus.** Every focusable element shows, on `:focus-visible`, a 2 px `ring` outline
  with a 2 px offset. The offset gap is required: it is what keeps the ring visible
  around a vermilion button. Never remove an outline without replacing it. Focus is never
  hidden behind a sticky header or a sheet.
- **Targets.** 44 by 44 px minimum (above the 24 px that AA requires), because the
  product is used one-handed on a phone.
- **Keyboard.** Everything works without a pointer. Dialogs trap focus and return it on
  close. Anything that can be dragged (the croqui placement) also has buttons.
- **Colour is never the only signal.** Status has an icon and text; tiers print their name.
- **Forms.** Visible labels, errors in text next to the field, `autocomplete` set, and no
  re-typing of something already entered.
- **Language.** `<html lang>` follows the active locale, and it updates when the locale
  switcher changes.
- **Zoom and reflow.** Usable at 320 px wide and at 200% text size, with no horizontal
  scrolling. So a label, a badge and a button's text wrap; nothing is `whitespace-nowrap` outside a strip that
  scrolls on its own.
- **Checked on every screen.** `e2e/every-screen.spec.ts` opens each route: axe in every theme and mode, reflow,
  every control reached with Tab, in sight and with its ring, and nothing moving under reduced motion. A new route
  fails it until it is listed. It does not hear a screen reader, or hold a real phone.
- **Motion.** See section 10.

## 12. Do and don't

**Do**

- Let one tattoo fill the first viewport of a studio page.
- Keep to one vermilion button per screen.
- Use the serif for the studio's voice and the grotesque for the tool.
- Separate with space first, a `border` second, a surface step third.
- Add a token before you need a new value.

**Don't**

- Put hex values, `rgb()`, `oklch()` or arbitrary Tailwind values (`p-[13px]`) in components.
  Raw colours live only in `packages/ui-tokens/themes/*.css`.
- Use a `dark:` variant for colour: the theme switches the variables.
- Use `accent` for the ink. It is shadcn's hover surface; the ink is `primary`.
- Use pure black, pure white or a cool grey (Studio Ink).
- Add a second accent colour, or use a tier or status colour as decoration.
- Use gradients on text, glass or blur effects, glows, or coloured side-stripe borders
  on cards.
- Build the console as a grid of identical cards, or lead a page with big-number metric
  tiles. The console home's one line of figures is the only exception.
- Put cards inside cards.
- Set the display face below `text-2xl`, or body text in the display face.
- Put a small uppercase label above a heading.
- Use a modal where the page could change in place.
- Use skull, flash-sheet or "ink splatter" clip art. The artists supply the tattoo
  culture; the interface does not imitate it.
- Show sample data without saying it is the demo studio.

## 13. Tokens

Colours are theme variables (section 3): `packages/ui-tokens/themes/*.css` sets them and
`packages/ui-tokens/base.css` maps them to utilities. The tables below are in `base.css`, the same
for every theme. A name in the prose without the prefix refers to the row here (`text-sm` is
`--text-sm`).

### Type

| Token | Value |
|---|---|
| `--font-serif`, `--font-sans`, `--font-mono` | from the theme |
| `--text-xs` | `0.75rem` |
| `--text-xs--line-height` | `1rem` |
| `--text-sm` | `0.875rem` |
| `--text-sm--line-height` | `1.25rem` |
| `--text-base` | `1rem` |
| `--text-base--line-height` | `1.5rem` |
| `--text-lg` | `1.125rem` |
| `--text-lg--line-height` | `1.75rem` |
| `--text-xl` | `1.375rem` |
| `--text-xl--line-height` | `1.75rem` |
| `--text-2xl` | `1.75rem` |
| `--text-2xl--line-height` | `2.125rem` |
| `--text-3xl` | `2.25rem` |
| `--text-3xl--line-height` | `2.5rem` |
| `--text-4xl` | `3rem` |
| `--text-4xl--line-height` | `3.25rem` |
| `--text-5xl` | `4rem` |
| `--text-5xl--line-height` | `4.125rem` |
| `--text-6xl` | `5.5rem` |
| `--text-6xl--line-height` | `5.625rem` |
| `--font-weight-normal` | `400` |
| `--font-weight-medium` | `500` |
| `--font-weight-semibold` | `600` |
| `--tracking-display` | `-0.02em` |
| `--tracking-caps` | `0.08em` |

### Space and size

| Token | Value |
|---|---|
| `--spacing` | `0.25rem` |
| `--container-prose` | `42rem` |
| `--container-page` | `72rem` |

Allowed spacing steps: 1, 2, 3, 4, 6, 8, 12, 16, 24. The minimum target is step 11
(`2.75rem`, 44 px).

### Radius and shadow

| Token | Value |
|---|---|
| `--radius` | from the theme (Studio Ink: `0.5rem`) |
| `--radius-sm` | `calc(var(--radius) * 0.25)` (2 px in Studio Ink) |
| `--radius-md` | `calc(var(--radius) * 0.5)` (4 px) |
| `--radius-lg` | `var(--radius)` (8 px) |
| `--radius-full` | `9999px` |
| `--shadow-2xs` … `--shadow-2xl` | from the theme (Studio Ink: `none` below `lg`; `lg` and up `0 16px 48px`, black at 50% in dark, warm ink at 18% in light) |

### Motion

| Token | Value |
|---|---|
| `--duration-fast` | `120ms` |
| `--duration-base` | `200ms` |
| `--duration-slow` | `320ms` |
| `--ease-out` | `cubic-bezier(0.22, 1, 0.36, 1)` |
| `--ease-in-out` | `cubic-bezier(0.65, 0, 0.35, 1)` |

Under `@media (prefers-reduced-motion: reduce)`, `base.css` sets the three
`--duration-*` tokens to `0ms`.

### Focus ring (not a theme token; one shared rule)

```css
:focus-visible {
  outline: 2px solid var(--ring);
  outline-offset: 2px;
}
```
