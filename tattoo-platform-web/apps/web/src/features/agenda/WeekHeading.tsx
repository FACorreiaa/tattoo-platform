import type { ReactElement } from "react";

import { addDays } from "@/lib/studioTime.ts";

import type { AgendaDays } from "./agendaDays.ts";
import { browserToday, DAYS_IN_WEEK, mondayOf } from "./agendaDays.ts";
import { weekTitle } from "./agendaText.ts";
import { WeekNav } from "./WeekNav.tsx";

interface WeekHeadingProps {
  /** Undefined until it is here. The week is named before: from the address, or from the day it is on the device. */
  agenda: AgendaDays | undefined;
  week: string | undefined;
  artist: string | undefined;
}

/** Which week is shown, and the ways to the others. */
function WeekHeading({ agenda, week, artist }: WeekHeadingProps): ReactElement {
  const today = agenda?.today ?? browserToday();
  const monday = agenda?.days[0] ?? mondayOf(week ?? today);
  return (
    <div className="flex flex-wrap items-center justify-between gap-4">
      <h2 aria-live="polite" className="text-xl font-semibold">
        {weekTitle(monday, addDays(monday, DAYS_IN_WEEK - 1), today)}
      </h2>
      <WeekNav monday={monday} isPresent={monday === mondayOf(today)} artist={artist} />
    </div>
  );
}

export { WeekHeading };
