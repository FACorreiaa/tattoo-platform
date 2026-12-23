import { useMutation } from "@tanstack/react-query";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { cancelSession, saveOutcome } from "./sessionQueries.ts";
import type { SessionDesk } from "./useSessionDesk.ts";

type Write = "cancel" | "miss";

const SEND: Readonly<Record<Write, (appointmentId: string) => Promise<Appointment>>> = {
  cancel: cancelSession,
  miss: (appointmentId) => saveOutcome(appointmentId, { outcome: "no_show" }),
};

interface SessionWrites {
  cancel: () => void;
  miss: () => void;
  /** The one on its way, while it is. */
  pending: Write | undefined;
}

/** The changes that take one press: calling the session off, and saying that nobody came. One at a time. */
function useSessionWrites({ id, status }: Appointment, desk: SessionDesk): SessionWrites {
  const flight = useSingleFlight();
  const { mutate, isPending, variables, error } = useMutation({
    mutationFn: (write: Write) => SEND[write](id),
    onSuccess: (session, write) => {
      desk.store(session);
      const missed = status === "completed" ? m.session_missed_undone() : m.session_missed();
      desk.finish(write === "cancel" ? m.session_cancelled() : missed);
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
  const cancel = useCallback(() => {
    send("cancel");
  }, [send]);
  const miss = useCallback(() => {
    send("miss");
  }, [send]);
  return { cancel, miss, pending: isPending ? variables : undefined };
}

export type { SessionWrites };
export { useSessionWrites };
