import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { intakeQuery, refreshLists } from "@/features/intakes/intakeQueries.ts";
import { useRefreshAfterWrite } from "@/features/vip/vipQueries.ts";

import { agendaKey } from "./agendaQueries.ts";

/**
 * Reads again what a change to a session leaves out of date: the agenda, the clients (a new contact is one, and a
 * completed session is on its client's record), the VIP ranking, and the lead.
 */
function useRefreshSessions(studioSlug: string, intakeId: string | undefined): () => void {
  const queryClient = useQueryClient();
  const refreshClients = useRefreshAfterWrite(studioSlug);
  return useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: agendaKey(studioSlug) });
    refreshClients();
    if (intakeId !== undefined) {
      void refreshLists(queryClient, studioSlug);
      // When its card is opened and not now: the form would say that the lead has a session already.
      void queryClient.invalidateQueries({ queryKey: intakeQuery(studioSlug, intakeId).queryKey, refetchType: "none" });
    }
  }, [intakeId, queryClient, refreshClients, studioSlug]);
}

export { useRefreshSessions };
