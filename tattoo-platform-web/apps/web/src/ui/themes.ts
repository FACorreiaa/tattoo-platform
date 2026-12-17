/**
 * The themes in packages/ui-tokens/themes, by the name `data-theme` carries. The first is the default,
 * also on `:root`, so an unknown name still renders it. Chosen per deployment today (VITE_THEME,
 * WEB_THEME); per studio later, by setting `document.documentElement.dataset.theme`.
 */
const THEMES = ["studio-ink", "cyberpunk"] as const;

type Theme = (typeof THEMES)[number];

export type { Theme };
export { THEMES };
