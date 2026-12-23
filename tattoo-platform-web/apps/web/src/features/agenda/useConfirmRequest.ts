import { useMutation } from "@tanstack/react-query";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";

import type { Appointment } from "./agendaQueries.ts";
import { confirmedNote } from "./answerNotes.ts";
import { confirmRequest } from "./requestQueries.ts";
import type { Note } from "./useSaid.ts";

interface Confirming {
  /** The session it became, and what to say of it. */
  onConfirmed: (session: Appointment, note: Note) => void;
  onFailed: (error: Error) => void;
}

/** Confirms a request with one press, once at a time. */
function useConfirmRequest(
  requestId: string,
  { onConfirmed, onFailed }: Confirming,
): { confirm: () => void; isPending: boolean } {
  const flight = useSingleFlight();
  const { mutate, isPending, error } = useMutation({
    mutationFn: () => confirmRequest(requestId),
    onSuccess: (answer) => {
      onConfirmed(answer.appointment, confirmedNote(answer));
    },
    onError: onFailed,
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

export { useConfirmRequest };
