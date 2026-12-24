import type { ReactElement } from "react";

import { LocaleSwitcher } from "@/features/i18n/LocaleSwitcher.tsx";

import { ModeSwitcher } from "./ModeSwitcher.tsx";

/** No box: these sit at the foot of a public page and are not what the visitor came for. */
const QUIET = "border-transparent bg-transparent text-muted-foreground";

/** The visitor's own settings, side by side: the language, then light or dark. */
function Preferences(): ReactElement {
  return (
    <div className="flex flex-wrap gap-2">
      <LocaleSwitcher className={QUIET} />
      <ModeSwitcher className={QUIET} />
    </div>
  );
}

export { Preferences };
