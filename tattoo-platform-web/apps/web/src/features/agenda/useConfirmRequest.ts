import { useMutation } from "@tanstack/react-query";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";

import type { Appointment } from "./agendaQueries.ts";
import type { Zone } from "./answerNotes.ts";
import { confirmedNote } from "./answerNotes.ts";
import { confirmRequest } from "./requestQueries.ts";
import type { FateOf } from "./useRequestFate.ts";
import type { Fate, Note } from "./useSaid.ts";

interface Confirming {
  zone: Zone;
  fateOf: FateOf;
  /** The session it became, and what to say of it. */
  onConfirmed: (session: Appointment, note: Note) => void;
  /** It no longer waits for an answer, though this one failed. */
  onOver: (fate: Fate) => void;
  /** It failed, and the request still waits. */
  onFailed: (error: Error) => void;
}

/** Confirms a request with one press, once at a time. A failure is on its way until it is known what came of it. */
function useConfirmRequest(
  requestId: string,
  { zone, fateOf, onConfirmed, onOver, onFailed }: Confirming,
): { confirm: () => void; isPending: boolean } {
  const flight = useSingleFlight();
  const { mutate, isPending, error } = useMutation({
    mutationFn: () => confirmRequest(requestId),
    onSuccess: (answer) => {
      onConfirmed(answer.appointment, confirmedNote(answer, zone));
    },
    onError: async (failure) => {
      const fate = await fateOf(requestId, failure, { status: "confirmed" });
      if (fate === undefined) {
        onFailed(failure);
      } else {
        onOver(fate);
      }
    },
    onSettled: flight.end,
  });
  useRecheckWhenLost(error);
  const confirm = useCallback(() => {
    if (flight.begin()) {
      mutate();
    }
  }, [flight, mutate]);
  return { confirm, isPending };
}

export type { Confirming };
export { useConfirmRequest };
