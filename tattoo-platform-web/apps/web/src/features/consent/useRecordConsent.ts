import type { UseMutationResult } from "@tanstack/react-query";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { clientsKey } from "@/features/clients/clientQueries.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";

import type { ConsentInput, ConsentRecord } from "./consentQueries.ts";
import { recordConsent } from "./consentQueries.ts";

interface RecordConsent {
  record: UseMutationResult<ConsentRecord, Error, ConsentInput>;
  /** Records `input`, unless an earlier record is still on its way: a second Enter writes nothing. */
  send: (input: ConsentInput) => void;
}

/** The record of one client's consent; the client's data is read again, and `saved` runs, once it is in. */
function useRecordConsent(studioSlug: string, clientId: string, saved: () => void): RecordConsent {
  const queryClient = useQueryClient();
  const record = useMutation({
    mutationFn: (input: ConsentInput) => recordConsent(clientId, input),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: clientsKey(studioSlug) });
      saved();
    },
  });
  const { mutate } = record;
  const flight = useSingleFlight();
  const send = useCallback(
    (input: ConsentInput) => {
      if (flight.begin()) {
        mutate(input, { onSettled: flight.end });
      }
    },
    [flight, mutate],
  );
  return { record, send };
}

export type { RecordConsent };
export { useRecordConsent };
