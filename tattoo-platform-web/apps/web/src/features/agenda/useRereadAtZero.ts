import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import type { Appointment } from "./agendaQueries.ts";
import { agendaKey } from "./agendaQueries.ts";
import { useMinutesLeft } from "./useMinutesLeft.ts";

/**
 * Reads the agenda again, once, when the time to answer `request` is up by this device's clock. That clock may be
 * wrong, so nothing else follows from it: only the API ends a request (ruling R45).
 */
function useRereadAtZero(studioSlug: string, request: Pick<Appointment, "expiresAt" | "status">): void {
  const queryClient = useQueryClient();
  const isOverHere = useMinutesLeft(request) === 0;
  useEffect(() => {
    if (isOverHere) {
      // Several requests can end together: they share one read.
      void queryClient.invalidateQueries({ queryKey: agendaKey(studioSlug) }, { cancelRefetch: false });
    }
  }, [isOverHere, queryClient, studioSlug]);
}

export { useRereadAtZero };
