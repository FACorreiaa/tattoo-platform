import type { ReactElement } from "react";
import { useSyncExternalStore } from "react";

import {
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu.tsx";
import { ENDONYMS, LOCALES } from "@/features/i18n/locale.ts";
import { chooseLocale } from "@/features/i18n/refocus.ts";
import { useLocale } from "@/features/i18n/useLocale.ts";
import { m } from "@/paraglide/messages.js";

import { COLOR_MODES, parseMode, readMode, setMode, subscribeMode } from "./colorMode.ts";
import { MODE_LABELS } from "./modeLabels.ts";

const SECTION = "px-3 text-muted-foreground";

function chooseMode(value: string): void {
  setMode(parseMode(value));
}

/**
 * `Preferences` as the items of a menu, for the console's account menu: the languages, each in its own name,
 * then light, dark or the system's choice. Whatever opens the menu calls `useRefocus`.
 */
function PreferenceItems(): ReactElement {
  const locale = useLocale();
  const mode = useSyncExternalStore(subscribeMode, readMode);
  return (
    <>
      <DropdownMenuLabel className={SECTION}>{m.locale_switcher_label()}</DropdownMenuLabel>
      <DropdownMenuRadioGroup aria-label={m.locale_switcher_label()} value={locale} onValueChange={chooseLocale}>
        {LOCALES.map((id) => (
          <DropdownMenuRadioItem key={id} value={id} lang={id}>
            {ENDONYMS[id]}
          </DropdownMenuRadioItem>
        ))}
      </DropdownMenuRadioGroup>
      <DropdownMenuSeparator />
      <DropdownMenuLabel className={SECTION}>{m.mode_switcher_label()}</DropdownMenuLabel>
      <DropdownMenuRadioGroup aria-label={m.mode_switcher_label()} value={mode} onValueChange={chooseMode}>
        {COLOR_MODES.map((option) => (
          <DropdownMenuRadioItem key={option} value={option}>
            {MODE_LABELS[option]()}
          </DropdownMenuRadioItem>
        ))}
      </DropdownMenuRadioGroup>
    </>
  );
}

export { PreferenceItems };
