import type { ReactElement } from "react";
import { Button, Label, ListBox, ListBoxItem, Popover, Select, SelectValue } from "react-aria-components";

import { m } from "@/paraglide/messages.js";

import type { AppLocale } from "./locale.ts";
import { ENDONYMS, LOCALES, setLocale } from "./locale.ts";
import { useLocale } from "./useLocale.ts";

function isAppLocale(key: unknown): key is AppLocale {
  return LOCALES.some((locale) => locale === key);
}

function choose(key: unknown): void {
  if (isAppLocale(key)) {
    setLocale(key);
  }
}

/** A 20 px, 1.5 px-stroke chevron in `currentColor`, the same drawing language as the other icons. */
function Chevron(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5 shrink-0 text-fg-muted"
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
 * The language picker. A React Aria `Select` styled as a TextField (`surface-raised`, `line-strong`
 * border, 44 px) whose menu is a `surface-overlay` popover. Options are endonyms, so each language names
 * itself and is never translated; the label is.
 */
function LocaleSwitcher(): ReactElement {
  const locale = useLocale();
  return (
    <Select onChange={choose} value={locale}>
      <Label className="sr-only">{m.locale_switcher_label()}</Label>
      <Button className="inline-flex min-h-11 w-full items-center justify-between gap-2 rounded-md border border-line-strong bg-surface-raised px-3 text-base text-fg transition-colors duration-fast ease-out data-pressed:bg-surface-overlay">
        <SelectValue />
        <Chevron />
      </Button>
      <Popover className="min-w-(--trigger-width) rounded-lg border border-line-strong bg-surface-overlay p-1 shadow-overlay">
        <ListBox className="outline-none">
          {LOCALES.map((id) => (
            <ListBoxItem
              className="flex min-h-11 cursor-default items-center rounded-md px-3 text-base text-fg outline-none data-focused:bg-surface-raised data-selected:font-semibold data-selected:text-accent-text"
              id={id}
              key={id}
              textValue={ENDONYMS[id]}
            >
              {ENDONYMS[id]}
            </ListBoxItem>
          ))}
        </ListBox>
      </Popover>
    </Select>
  );
}

export { LocaleSwitcher };
