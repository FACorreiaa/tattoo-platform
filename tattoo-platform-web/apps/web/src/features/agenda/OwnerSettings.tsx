import type { ReactElement } from "react";

import { BookingSettings } from "./BookingSettings.tsx";
import { PolicySettings } from "./PolicySettings.tsx";

/** What only the owner sets, for the whole studio. */
function OwnerSettings({ studioSlug }: { studioSlug: string }): ReactElement {
  return (
    <>
      <BookingSettings studioSlug={studioSlug} />
      <PolicySettings studioSlug={studioSlug} />
    </>
  );
}

export { OwnerSettings };
