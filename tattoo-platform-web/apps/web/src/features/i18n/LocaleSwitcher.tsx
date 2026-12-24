import type { ChangeEvent, ReactElement } from "react";
import { useEffect, useRef } from "react";

import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select.tsx";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { AppLocale } from "./locale.ts";
import { ENDONYMS, LOCALES, setLocale } from "./locale.ts";
import { refocus } from "./refocus.ts";
import { useLocale } from "./useLocale.ts";

const SWITCHER_ID = "locale-switcher";

function isAppLocale(value: string): value is AppLocale {
  return LOCALES.some((locale) => locale === value);
}

function choose(event: ChangeEvent<HTMLSelectElement>): void {
  const { value } = event.target;
  if (isAppLocale(value) && value !== getLocale()) {
    refocus.pending = true;
    setLocale(value);
  }
}

/**
 * The language picker: shadcn's native-select, styled as a TextField (`muted`, `input` border,
 * 44 px, the shared focus ring), so phones get their own picker and no menu code ships. Options are
 * endonyms, so each language names itself and is never translated; the label is.
 */
function LocaleSwitcher({ className }: { className?: string | undefined }): ReactElement {
  const locale = useLocale();
  const select = useRef<HTMLSelectElement>(null);
  useEffect(() => {
    if (refocus.pending) {
      refocus.pending = false;
      select.current?.focus();
    }
  }, []);
  return (
    <div>
      <label className="sr-only" htmlFor={SWITCHER_ID}>
        {m.locale_switcher_label()}
      </label>
      <NativeSelect id={SWITCHER_ID} className={className} onChange={choose} ref={select} value={locale}>
        {LOCALES.map((id) => (
          <NativeSelectOption key={id} value={id}>
            {ENDONYMS[id]}
          </NativeSelectOption>
        ))}
      </NativeSelect>
    </div>
  );
}

export { LocaleSwitcher };
