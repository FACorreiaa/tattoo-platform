import type { ReactElement } from "react";

import { LocaleBoundary } from "@/features/i18n/LocaleBoundary.tsx";

import { IntakePage } from "./IntakePage.tsx";

/** The page as the app shows it to the tests: remounted when the language changes. */
function HarnessPage(): ReactElement {
  return (
    <LocaleBoundary>
      <IntakePage slug="demo" />
    </LocaleBoundary>
  );
}

export { HarnessPage };
