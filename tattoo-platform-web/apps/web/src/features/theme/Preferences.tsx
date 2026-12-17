import type { ReactElement } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";

import { ModeSwitcher } from "./ModeSwitcher.tsx";

/** The visitor's own settings, side by side: the language, then light or dark. */
function Preferences(): ReactElement {
  return (
    <div className="flex flex-wrap gap-2">
      <LocaleSwitcher />
      <ModeSwitcher />
    </div>
  );
}

export { Preferences };
