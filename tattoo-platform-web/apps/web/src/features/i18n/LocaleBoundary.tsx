import { Fragment } from "react";
import type { ReactElement, ReactNode } from "react";

import { useLocale } from "./useLocale.ts";

/**
 * Message functions are plain calls, so nothing re-renders when the locale changes. Keying the tree on
 * the locale remounts it with the new strings, with no page reload. A locale change is rare and
 * deliberate; the cost is that unsaved local state, such as a half-typed email, does not survive it.
 */
function LocaleBoundary({ children }: { children: ReactNode }): ReactElement {
  return <Fragment key={useLocale()}>{children}</Fragment>;
}

export { LocaleBoundary };
