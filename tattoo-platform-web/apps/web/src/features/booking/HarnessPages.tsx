import type { ReactElement } from "react";

import { LocaleBoundary } from "@/features/i18n/LocaleBoundary.tsx";

import { ONLINE, TOKEN } from "./bookingFixtures.ts";
import { BookPage } from "./BookPage.tsx";
import { ManagePage } from "./ManagePage.tsx";

/** The pages as the app shows them to the tests: remounted when the language changes. */
function BookHarness(): ReactElement {
  const service = new URLSearchParams(globalThis.location.search).get("service") ?? ONLINE.id;
  return (
    <LocaleBoundary>
      <BookPage slug="demo" serviceId={service === "none" ? undefined : service} />
    </LocaleBoundary>
  );
}

function ManageHarness(): ReactElement {
  return (
    <LocaleBoundary>
      <ManagePage slug="demo" token={TOKEN} />
    </LocaleBoundary>
  );
}

export { BookHarness, ManageHarness };
