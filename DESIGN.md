# Tattoo Platform — Design

What the product looks and feels like. The [token table](#13-tokens) at the end is
normative: `tattoo-platform-web/packages/ui-tokens/theme.css` copies it exactly, and
components use token names only. The prose explains how to apply the tokens.
"Tattoo Platform" is a placeholder name; there is no logo or wordmark yet, so set the
studio's own name wherever a brand would go.

## 1. Direction

**A printed portfolio in a dark studio.** The artist's work is the only loud thing on the
screen. The interface is the wall it hangs on: warm near-black, bone-white type, one
vermilion ink used like a stamp. It should feel closer to an art monograph than to
software.

1. **The work leads.** On public pages the first thing in the viewport is a tattoo, not a
   headline about tattoos. Chrome recedes.
2. **One ink.** Vermilion fills one thing per screen: the primary action. As text it
   marks links and the current selection. It is never decoration.
3. **Two voices in type.** A high-contrast serif speaks for the studio (names, titles,
   prices on public pages). A grotesque does the work (labels, tables, forms, buttons).
4. **Warm, never blue.** Every neutral leans toward brown. No cool greys, no pure black,
   no pure white.
5. **Quiet tool, proud showcase.** The same tokens serve two registers:

| Register | Where | What matters |
|---|---|---|
| Showcase | `/{slug}` and everything under it | Imagery, serif display, generous space. Phone first: visitors arrive from an Instagram bio link. |
| Console | `/app/...`, `/login` | Scanning and finishing a task. Grotesque throughout, dense rows, serif only for the page title. |

There is one theme, and it is dark. `color-scheme: dark` is set on the root. Phase 0
ships dark only.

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

Contrast ratios are WCAG 2.x, computed from the hex values. Text must reach 4.5:1 and
component boundaries 3:1 on the surface they sit on.

### Surfaces

| Token | Hex | Job |
|---|---|---|
| `canvas` | `#0F0D0B` | Page background |
| `surface` | `#181512` | Cards, the console sidebar, table rows on hover |
| `surface-raised` | `#211D19` | Inputs, selected rows, cards on a `surface` |
| `surface-overlay` | `#2B2621` | Menus, popovers, dialogs, toasts |

Surfaces differ by lightness only. Go up one step per level of nesting and never skip.

### Text and lines

| Token | Hex | on `canvas` | on `surface` | on `surface-raised` | on `surface-overlay` | Job |
|---|---|---|---|---|---|---|
| `fg` | `#F2ECE2` | 16.51 | 15.48 | 14.25 | 12.75 | Body and headings |
| `fg-muted` | `#B8AD9E` | 8.78 | 8.23 | 7.58 | 6.78 | Secondary text, labels |
| `fg-subtle` | `#978C7D` | 5.88 | 5.51 | 5.07 | 4.54 | Placeholders, timestamps, captions |
| `line-strong` | `#7A7063` | 3.99 | 3.75 | 3.45 | 3.09 | Input and control borders (3:1 required) |
| `line` | `#322C26` | 1.41 | 1.32 | 1.21 | 1.09 | Decorative dividers only. Never the only boundary of a control. |

### The ink

| Token | Hex | Contrast | Job |
|---|---|---|---|
| `accent` | `#EC5A33` | 5.61 on `canvas`; `on-accent` text on it 5.61 | Primary button fill, selected marker |
| `accent-hover` | `#F27550` | `on-accent` text on it 6.87 | Primary button, hovered |
| `accent-pressed` | `#DC5230` | `on-accent` text on it 4.89 | Primary button, pressed |
| `accent-text` | `#F27550` | 6.87 / 6.44 / 5.93 / 5.30 on the four surfaces | Vermilion used as text: links, the active nav item |
| `on-accent` | `#0F0D0B` | see above | Text and icons on any accent or tier fill |

Text on vermilion is always `on-accent`. Bone on vermilion is 2.94:1 and fails. Use
`accent-text`, not `accent`, for text: `accent` drops to 4.33:1 on `surface-overlay`.

### Status

Status colours appear with an icon and words, never alone.

| Token | Hex | on `canvas` | on `surface` | on `surface-raised` | on `surface-overlay` |
|---|---|---|---|---|---|
| `success` | `#86BC91` | 8.88 | 8.33 | 7.67 | 6.86 |
| `warning` | `#E5A54B` | 9.07 | 8.50 | 7.82 | 7.00 |
| `danger` | `#F58A93` | 8.26 | 7.74 | 7.13 | 6.38 |

`danger` is a cool rose so it cannot be mistaken for the vermilion ink. An error is a
`danger` icon, `danger` text and a `danger` border on the field; it is never a red fill.

### VIP tiers

The `Badge` component takes `tier: "bronze" | "silver" | "gold" | "black"`.

| Token | Hex | Label colour | Contrast of label |
|---|---|---|---|
| `tier-bronze` | `#C58F62` | `on-accent` | 6.91 |
| `tier-silver` | `#BCC0C4` | `on-accent` | 10.60 |
| `tier-gold` | `#DDB95E` | `on-accent` | 10.32 |
| `tier-black` | `#050403` | `fg`, plus a 1 px `line-strong` border | 17.43 |

Tier colours are for tier badges and the tier distribution chart. Nothing else uses them.
The badge always prints the tier name, so the colour is never the only signal.

## 4. Typography

Both families are under the SIL Open Font License and are self-hosted as WOFF2 from the
web app. No font CDN, no paid licence. Subset to Latin and Latin Extended, and check
before shipping that every glyph for pt-PT and Spanish renders from the web font, not a
fallback: `ã õ á à â é ê í ó ô ú ç ñ ü ¿ ¡ € º ª`.

| Role | Token | Stack |
|---|---|---|
| Display | `font-display` | `"Bodoni Moda", "Bodoni 72", Didot, "Bodoni MT", Georgia, "Times New Roman", serif` |
| UI | `font-ui` | `"Hanken Grotesk", "Helvetica Neue", Helvetica, Arial, system-ui, sans-serif` |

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
| `text-2xl` | 1.75rem | 2.125rem | Console page title; smallest size for the display face |
| `text-3xl` | 2.25rem | 2.5rem | Public section titles |
| `text-4xl` | 3rem | 3.25rem | Studio name on a phone |
| `text-5xl` | 4rem | 4.125rem | Studio name from the `md` breakpoint up |

### Rules

- **The display face starts at `text-2xl`.** Below that its hairlines break up on a dark
  background. Use weight 500 at `2xl` and `3xl`, weight 400 at `4xl` and `5xl`, with
  `tracking-display`.
- The UI face uses weights 400 (body), 500 (labels, buttons) and 600 (titles, emphasis).
- Display italic may carry one emphasised word in a title. Never a whole paragraph.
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
  `container-page`. Below `lg`: a top bar, with navigation in a bottom sheet. Lists are
  rows with a `line` divider, not a grid of cards.
- Breakpoints are Tailwind's defaults (`sm` 40rem, `md` 48rem, `lg` 64rem, `xl` 80rem).
  Design the 390 px phone layout first.
- Every interactive target is at least 44 by 44 px: `min-h-11` (11 × 0.25rem) on
  controls, and at least 8 px between adjacent targets.

## 6. Elevation

Depth comes from the surface steps, not from shadows. Borders separate; shadows do not.

- Cards and rows have no shadow. They use a surface step or a `line` divider, not both.
- Only things that float above the page (menus, popovers, dialogs, toasts) use
  `surface-overlay`, a 1 px `line-strong` border and `shadow-overlay`.
- A dialog dims the page with `scrim`. No blur, no glass.
- No gradients, with one exception: a `canvas`-to-transparent fade at the bottom of a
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

Primitives live in `tattoo-platform-web/apps/web/src/ui/` and are built on React Aria
Components. State styling uses React Aria's data attributes (`data-hovered`,
`data-pressed`, `data-focus-visible`, `data-disabled`, `data-invalid`).

### Button

| Variant | Rest | Hover | Pressed |
|---|---|---|---|
| `primary` | `accent` fill, `on-accent` label | `accent-hover` | `accent-pressed` |
| `ghost` | transparent, `fg` label, 1 px `line-strong` border | `surface-raised` fill | `surface-overlay` fill |

`min-h-11`, horizontal padding step 4, `radius-md`, UI face weight 500 at `text-base`.
One primary button per view. Disabled: `fg-subtle` label on `surface-raised`, no border,
`cursor: not-allowed`. A pending button keeps its width, shows a spinner and sets
`aria-busy`; the label does not change to "Loading".

### TextField

Label above the field in `fg-muted` at `text-sm`, weight 500. Field: `surface-raised`
fill, 1 px `line-strong` border, `radius-md`, `min-h-11`, `text-base` (16 px also stops
iOS zooming on focus). Placeholder in `fg-subtle`, and never a replacement for the label.
Invalid: `danger` border, and below the field a `danger` icon with the message in
`danger` at `text-sm`, linked with `aria-describedby`. Help text sits in the same place
in `fg-muted`.

### Badge

`text-xs`, weight 600, `tracking-caps`, uppercase, `radius-sm`, padding 2 px by 8 px.
With a `tier`, colours come from the tier table. Without one: `surface-overlay` fill and
`fg-muted` label. Badges are not interactive.

### Shell

The console frame: `nav` and `children`. Shows the studio name, the navigation, the
locale switcher and sign-out. The active nav item has an `accent-text` label at weight 600 on a
`surface-raised` fill, and `aria-current="page"`. The first focusable element is a "skip to content" link.
Landmarks: `header`, `nav`, `main`.

### Lists, loading and empty states

- Rows are at least 56 px tall, with name in `fg`, secondary facts in `fg-muted`, and the
  tier badge at the trailing edge.
- Loading shows skeleton rows in `surface-raised` shaped like the real rows. No spinner
  for page content.
- An empty state is one sentence saying what will appear here and one button to make it
  happen. No illustration.
- "No studio yet" (a user with no membership) is a full-page empty state, not an error.

## 9. Imagery

- Tattoo photographs are the content. Show them large, uncropped where possible, in the
  aspect ratio the artist uploaded.
- Never tint, duotone or overlay text on a tattoo, apart from the hero fade in section 6.
- Give every image `width` and `height` so the page does not shift, a `surface`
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

- **Contrast.** The pairs in section 3 are the allowed pairs. A new pair needs its ratio
  added there first.
- **Focus.** Every focusable element shows, on `:focus-visible`, a 2 px `focus` outline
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
  scrolling.
- **Motion.** See section 10.

## 12. Do and don't

**Do**

- Let one tattoo fill the first viewport of a studio page.
- Keep to one vermilion button per screen.
- Use the serif for the studio's voice and the grotesque for the tool.
- Separate with space first, a `line` second, a surface step third.
- Add a token before you need a new value.

**Don't**

- Put hex values, `rgb()` or arbitrary Tailwind values (`p-[13px]`) in components.
- Use pure black, pure white or a cool grey.
- Add a second accent colour, or use a tier or status colour as decoration.
- Use gradients on text, glass or blur effects, glows, or coloured side-stripe borders
  on cards.
- Build the console as a grid of identical cards, or lead a page with big-number metric
  tiles.
- Put cards inside cards.
- Set the display face below `text-2xl`, or body text in the display face.
- Put a small uppercase label above a heading.
- Use a modal where the page could change in place.
- Use skull, flash-sheet or "ink splatter" clip art. The artists supply the tattoo
  culture; the interface does not imitate it.
- Show sample data without saying it is the demo studio.

## 13. Tokens

Copy this block into `tattoo-platform-web/packages/ui-tokens/theme.css` as the Tailwind
v4 `@theme`. Names are the CSS custom properties; a name in the prose above without the
prefix refers to the row here (`canvas` is `--color-canvas`, `text-sm` is `--text-sm`).

### Colour

| Token | Value |
|---|---|
| `--color-canvas` | `#0F0D0B` |
| `--color-surface` | `#181512` |
| `--color-surface-raised` | `#211D19` |
| `--color-surface-overlay` | `#2B2621` |
| `--color-line` | `#322C26` |
| `--color-line-strong` | `#7A7063` |
| `--color-fg` | `#F2ECE2` |
| `--color-fg-muted` | `#B8AD9E` |
| `--color-fg-subtle` | `#978C7D` |
| `--color-accent` | `#EC5A33` |
| `--color-accent-hover` | `#F27550` |
| `--color-accent-pressed` | `#DC5230` |
| `--color-accent-text` | `#F27550` |
| `--color-on-accent` | `#0F0D0B` |
| `--color-focus` | `#F2ECE2` |
| `--color-success` | `#86BC91` |
| `--color-warning` | `#E5A54B` |
| `--color-danger` | `#F58A93` |
| `--color-tier-bronze` | `#C58F62` |
| `--color-tier-silver` | `#BCC0C4` |
| `--color-tier-gold` | `#DDB95E` |
| `--color-tier-black` | `#050403` |
| `--color-scrim` | `rgb(15 13 11 / 0.72)` |

### Type

| Token | Value |
|---|---|
| `--font-display` | `"Bodoni Moda", "Bodoni 72", Didot, "Bodoni MT", Georgia, "Times New Roman", serif` |
| `--font-ui` | `"Hanken Grotesk", "Helvetica Neue", Helvetica, Arial, system-ui, sans-serif` |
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
| `--font-weight-normal` | `400` |
| `--font-weight-medium` | `500` |
| `--font-weight-semibold` | `600` |
| `--tracking-display` | `-0.01em` |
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
| `--radius-sm` | `0.125rem` |
| `--radius-md` | `0.25rem` |
| `--radius-lg` | `0.5rem` |
| `--radius-full` | `9999px` |
| `--shadow-overlay` | `0 16px 48px rgb(0 0 0 / 0.5)` |

### Motion

| Token | Value |
|---|---|
| `--duration-fast` | `120ms` |
| `--duration-base` | `200ms` |
| `--duration-slow` | `320ms` |
| `--ease-out` | `cubic-bezier(0.22, 1, 0.36, 1)` |
| `--ease-in-out` | `cubic-bezier(0.65, 0, 0.35, 1)` |

Under `@media (prefers-reduced-motion: reduce)`, `theme.css` sets the three
`--duration-*` tokens to `0ms`.

### Focus ring (not a theme token; one shared rule)

```css
:focus-visible {
  outline: 2px solid var(--color-focus);
  outline-offset: 2px;
}
```
