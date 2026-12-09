/**
 * Compiler options shared by the Vite plugin (`vite.config.ts`) and `tools/compile-i18n.ts`, which
 * regenerates `src/paraglide` after `vp install` so typecheck and lint work before any build.
 *
 * The locale strategy is a single custom one, `custom-tp`, defined in `src/features/i18n/locale.ts`:
 * it reads `localStorage["tp.locale"]` and the browser languages through `resolveInitialLocale`.
 */
const paraglideOptions = {
  project: "./project.inlang",
  outdir: "./src/paraglide",
  strategy: ["custom-tp", "baseLocale"],
  localStorageKey: "tp.locale",
} as const;

export { paraglideOptions };
