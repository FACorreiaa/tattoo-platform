import { useMutation } from "@tanstack/react-query";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";

import type { BookingConfirmed } from "./requestQueries.ts";
import { confirmRequest } from "./requestQueries.ts";

interface Confirming {
  onConfirmed: (answer: BookingConfirmed) => void;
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
    onSuccess: onConfirmed,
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
