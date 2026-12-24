import type { ChangeEvent, ReactElement } from "react";
import { useSyncExternalStore } from "react";

import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select.tsx";
import { m } from "@/paraglide/messages.js";

import type { ColorMode } from "./colorMode.ts";
import { COLOR_MODES, parseMode, readMode, setMode, subscribeMode } from "./colorMode.ts";

const SWITCHER_ID = "mode-switcher";

const MODE_LABELS: Record<ColorMode, () => string> = {
  light: m.mode_light,
  dark: m.mode_dark,
  system: m.mode_system,
};

function choose(event: ChangeEvent<HTMLSelectElement>): void {
  setMode(parseMode(event.target.value));
}

/**
 * Light, dark or the system's choice (DESIGN.md section 3, "Light and dark"): shadcn's native-select,
 * beside the language picker and styled as it is, so phones get their own picker and no menu code ships.
 * It reads and writes the same saved mode as the inline script in index.html, and follows other tabs.
 */
function ModeSwitcher({ className }: { className?: string | undefined }): ReactElement {
  const mode = useSyncExternalStore(subscribeMode, readMode);
  return (
    <div>
      <label className="sr-only" htmlFor={SWITCHER_ID}>
        {m.mode_switcher_label()}
      </label>
      <NativeSelect id={SWITCHER_ID} className={className} value={mode} onChange={choose}>
        {COLOR_MODES.map((option) => (
          <NativeSelectOption key={option} value={option}>
            {MODE_LABELS[option]()}
          </NativeSelectOption>
        ))}
      </NativeSelect>
    </div>
  );
}

export { ModeSwitcher };
