import type { RefObject } from "react";
import { useEffect } from "react";

import { getLocale } from "@/paraglide/runtime.js";

import { LOCALES, setLocale } from "./locale.ts";

/**
 * Set just before a real locale change and cleared by the next control to mount that the language is chosen
 * from, which takes focus back: `LocaleBoundary` remounts the tree on a change, so the one that had focus is
 * replaced. Choosing the locale already active remounts nothing and must not set it, or the next such control
 * to mount (on another page, much later) would steal focus.
 */
const refocus = { pending: false };

/** Makes `value` the locale, when it is one and is not already. */
function chooseLocale(value: string): void {
  const chosen = LOCALES.find((locale) => locale === value);
  if (chosen !== undefined && chosen !== getLocale()) {
    refocus.pending = true;
    setLocale(chosen);
  }
}

/** Focuses `control` on mount when it replaces the one a locale was just chosen from. */
function useRefocus(control: RefObject<HTMLElement | null>): void {
  useEffect(() => {
    if (refocus.pending) {
      refocus.pending = false;
      control.current?.focus();
    }
  }, [control]);
}

export { chooseLocale, useRefocus };
