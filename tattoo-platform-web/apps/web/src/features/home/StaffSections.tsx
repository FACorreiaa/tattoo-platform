import type { ReactElement } from "react";

import { TodaySessions } from "@/features/agenda/TodaySessions.tsx";
import { NewIntakes } from "@/features/intakes/NewIntakes.tsx";

/** What the home shows the staff and never a guest: today's sessions, then the new tattoo requests. */
function StaffSections({ studioSlug }: { studioSlug: string }): ReactElement {
  return (
    <>
      <TodaySessions studioSlug={studioSlug} />
      <NewIntakes studioSlug={studioSlug} />
    </>
  );
}

export { StaffSections };
