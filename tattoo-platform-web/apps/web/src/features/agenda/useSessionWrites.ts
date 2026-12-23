import { useMutation } from "@tanstack/react-query";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { newsByHand } from "./clientNews.ts";
import { cancelSession, saveOutcome } from "./sessionQueries.ts";
import type { SessionDesk } from "./useSessionDesk.ts";

/** Calling the session off, telling the client or not where staff could choose, or saying that nobody came. */
type Write = { kind: "cancel"; notifyClient: boolean | undefined } | { kind: "miss" };

function sendWrite(appointmentId: string, write: Write): Promise<Appointment> {
  return write.kind === "cancel"
    ? cancelSession(appointmentId, write.notifyClient)
    : saveOutcome(appointmentId, { outcome: "no_show" });
}

interface SessionWrites {
  /** Undefined where there was no choice. */
  cancel: (notifyClient: boolean | undefined) => void;
  miss: () => void;
  /** The one on its way, while it is. */
  pending: Write["kind"] | undefined;
}

/** The changes that take one press: calling the session off, and saying that nobody came. One at a time. */
function useSessionWrites({ id, status }: Appointment, desk: SessionDesk): SessionWrites {
  const flight = useSingleFlight();
  const { mutate, isPending, variables, error } = useMutation({
    mutationFn: (write: Write) => sendWrite(id, write),
    onSuccess: (session, write) => {
      desk.store(session);
      if (write.kind === "cancel") {
        desk.finish({ text: m.session_cancelled(), news: newsByHand(session, "cancelled_by_studio") });
        return;
      }
      desk.finish({ text: status === "completed" ? m.session_missed_undone() : m.session_missed() });
    },
    onError: desk.fail,
    onSettled: flight.end,
  });
  useRecheckWhenLost(error);
  const send = useCallback(
    (write: Write) => {
      if (flight.begin()) {
        mutate(write);
      }
    },
    [flight, mutate],
  );
  const cancel = useCallback(
    (notifyClient: boolean | undefined) => {
      send({ kind: "cancel", notifyClient });
    },
    [send],
  );
  const miss = useCallback(() => {
    send({ kind: "miss" });
  }, [send]);
  return { cancel, miss, pending: isPending ? variables.kind : undefined };
}

export type { SessionWrites };
export { useSessionWrites };
