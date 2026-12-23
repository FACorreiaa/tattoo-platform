import { useMemo } from "react";

import type { Appointment } from "./agendaQueries.ts";
import { useMinutesLeft } from "./useMinutesLeft.ts";

interface Shown {
  session: Appointment;
  /** It ran out on this page, and was not read since. */
  isLapsed: boolean;
}

/** The session as it stands: a request that ran out while the page was open is over, whatever was read. */
function useShown(session: Appointment): Shown {
  const isLapsed = useMinutesLeft(session) === 0;
  return useMemo(
    () => ({ session: isLapsed ? { ...session, status: "expired" } : session, isLapsed }),
    [isLapsed, session],
  );
}

export { useShown };
