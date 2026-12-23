import { useQuery } from "@tanstack/react-query";
import { useCallback } from "react";

import type { AgendaDays } from "./agendaDays.ts";
import { todayQuery } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import { isSessionGone, sessionQuery } from "./sessionQueries.ts";

/** A session, and the studio's zone, artists and today, which its times need. */
interface OneSession {
  session: Appointment;
  agenda: AgendaDays;
}

interface SessionRead {
  /** Both or neither. */
  read: OneSession | undefined;
  isGone: boolean;
  /** Why one of them could not be read, or null. */
  error: unknown;
  refetch: () => Promise<unknown>;
}

/** One session, with the studio's zone and its artists. */
function useSession(studioSlug: string, appointmentId: string): SessionRead {
  const { data: agenda, error: agendaError, refetch: readAgenda } = useQuery(todayQuery(studioSlug));
  const { data: session, error, refetch: readSession } = useQuery(sessionQuery(studioSlug, appointmentId));
  const refetch = useCallback(() => Promise.all([readAgenda(), readSession()]), [readAgenda, readSession]);
  return {
    read: session === undefined || agenda === undefined ? undefined : { session, agenda },
    isGone: isSessionGone(error),
    error: error ?? agendaError,
    refetch,
  };
}

export type { OneSession };
export { useSession };
