import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { clientsKey } from "@/features/clients/clientQueries.ts";
import { intakeQuery, refreshLists } from "@/features/intakes/intakeQueries.ts";

import { agendaKey } from "./agendaQueries.ts";

/** Reads again what a booking leaves out of date: the agenda, the clients (a new contact is one) and the lead. */
function useRefreshSessions(studioSlug: string, intakeId: string | undefined): () => void {
  const queryClient = useQueryClient();
  return useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: agendaKey(studioSlug) });
    void queryClient.invalidateQueries({ queryKey: clientsKey(studioSlug) });
    if (intakeId !== undefined) {
      void refreshLists(queryClient, studioSlug);
      // When its card is opened and not now: the form would say that the lead has a session already.
      void queryClient.invalidateQueries({ queryKey: intakeQuery(studioSlug, intakeId).queryKey, refetchType: "none" });
    }
  }, [intakeId, queryClient, studioSlug]);
}

export { useRefreshSessions };
