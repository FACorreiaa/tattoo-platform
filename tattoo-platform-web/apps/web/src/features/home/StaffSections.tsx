import type { ReactElement } from "react";

import { TodaySessions } from "@/features/agenda/TodaySessions.tsx";
import { NewIntakes } from "@/features/intakes/NewIntakes.tsx";

import { LateSetupChecklist } from "./LateSetupChecklist.tsx";
import { TodayStrip } from "./TodayStrip.tsx";

interface StaffSectionsProps {
  studioSlug: string;
  isOwner: boolean;
}

/**
 * What the home shows the staff and never a guest: the day in figures, what is left to set up (the owner's), then
 * today's sessions and the new tattoo requests, side by side from `lg`.
 */
function StaffSections({ studioSlug, isOwner }: StaffSectionsProps): ReactElement {
  return (
    <>
      <TodayStrip studioSlug={studioSlug} />
      {isOwner ? <LateSetupChecklist studioSlug={studioSlug} /> : undefined}
      <div className="grid gap-12 *:min-w-0 lg:grid-cols-2">
        <TodaySessions studioSlug={studioSlug} />
        <NewIntakes studioSlug={studioSlug} />
      </div>
    </>
  );
}

export { StaffSections };
