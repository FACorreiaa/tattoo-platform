import type { ChangeEvent, ReactElement } from "react";
import { useEffect, useRef } from "react";

import { m } from "@/paraglide/messages.js";

import type { AppLocale } from "./locale.ts";
import { ENDONYMS, LOCALES, setLocale } from "./locale.ts";
import { useLocale } from "./useLocale.ts";

const SWITCHER_ID = "locale-switcher";

// Set just before a change and read by the next mount: `LocaleBoundary` remounts the tree on a change,
// so the select that was focused is replaced and its successor must take focus back.
const refocus = { pending: false };

function isAppLocale(value: string): value is AppLocale {
  return LOCALES.some((locale) => locale === value);
}

function choose(event: ChangeEvent<HTMLSelectElement>): void {
  const { value } = event.target;
  if (isAppLocale(value)) {
    refocus.pending = true;
    setLocale(value);
  }
}

/** A 20 px, 1.5 px-stroke chevron in `currentColor`, the same drawing language as the other icons. */
function Chevron(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="pointer-events-none absolute top-1/2 right-3 size-5 -translate-y-1/2 text-fg-muted"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="m5.5 7.75 4.5 4.5 4.5-4.5" />
    </svg>
  );
}

/**
 * The language picker: a native `select` styled as a TextField (`surface-raised`, `line-strong` border,
 * 44 px, the shared focus ring), so phones get their own picker and no menu code ships. Options are
 * endonyms, so each language names itself and is never translated; the label is.
 */
function LocaleSwitcher(): ReactElement {
  const locale = useLocale();
  const select = useRef<HTMLSelectElement>(null);
  useEffect(() => {
    if (refocus.pending) {
      refocus.pending = false;
      select.current?.focus();
    }
  }, []);
  return (
    <div className="relative">
      <label className="sr-only" htmlFor={SWITCHER_ID}>
        {m.locale_switcher_label()}
      </label>
      <select
        className="min-h-11 w-full appearance-none rounded-md border border-line-strong bg-surface-raised py-0 pr-10 pl-3 text-base text-fg transition-colors duration-fast ease-out"
        id={SWITCHER_ID}
        onChange={choose}
        ref={select}
        value={locale}
      >
        {LOCALES.map((id) => (
          <option key={id} value={id}>
            {ENDONYMS[id]}
          </option>
        ))}
      </select>
      <Chevron />
    </div>
  );
}

export { LocaleSwitcher };
