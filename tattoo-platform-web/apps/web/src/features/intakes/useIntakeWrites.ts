import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useCallback, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { clientsKey } from "@/features/clients/clientQueries.ts";
import { rememberMatched } from "@/features/clients/matchedNote.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";

import type { IntakeStatus } from "./intakeQueries.ts";
import { convertIntake, intakeQuery, refreshLists, setIntakeStatus } from "./intakeQueries.ts";
import type { IntakeErase } from "./useIntakeErase.ts";
import { useIntakeErase } from "./useIntakeErase.ts";
import type { Outcome } from "./writeOutcome.ts";
import { changedElsewhere, convertFailed, isOutdated, movedTo, moveFailed } from "./writeOutcome.ts";

interface IntakeWrites extends IntakeErase {
  move: (status: IntakeStatus) => void;
  /** The status on its way, while it is. */
  moving: IntakeStatus | undefined;
  convert: () => void;
  isConverting: boolean;
  outcome: Outcome | undefined;
}

/** Moves the request to another status, makes its client, or erases it: one at a time, so a double tap sends once. */
function useIntakeWrites(studioSlug: string, intakeId: string): IntakeWrites {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const flight = useSingleFlight();
  const [outcome, setOutcome] = useState<Outcome>();
  const { queryKey } = intakeQuery(studioSlug, intakeId);
  // A refusal means that the card is out of date: it is asked for again, and shows what there is now.
  const refused = async (error: Error, why: (error: Error) => Outcome | undefined): Promise<void> => {
    const readAgain = queryClient.invalidateQueries({ queryKey });
    if (isOutdated(error)) {
      await readAgain;
      setOutcome(changedElsewhere(queryClient.getQueryState(queryKey)?.isInvalidated === false));
      return;
    }
    setOutcome(why(error));
  };
  const erasure = useIntakeErase(studioSlug, intakeId, { flight, setOutcome, refused });
  // A read that was asked for before the change would put the old status back if it answered after it.
  const dropReads = (): Promise<void> => queryClient.cancelQueries({ queryKey });
  const status = useMutation({
    mutationFn: (next: IntakeStatus) => setIntakeStatus(intakeId, next),
    onMutate: dropReads,
    onSuccess: async (intake) => {
      // One that began meanwhile too: the card reads by itself while an image is being processed.
      await dropReads();
      queryClient.setQueryData(queryKey, intake);
      setOutcome(movedTo(intake.status));
    },
    onError: (error) => refused(error, moveFailed),
    onSettled: () => {
      flight.end();
      void refreshLists(queryClient, studioSlug);
    },
  });
  const {
    mutate: sendConvert,
    isPending: isConverting,
    error,
  } = useMutation({
    mutationFn: () => convertIntake(intakeId),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: clientsKey(studioSlug) });
      void queryClient.invalidateQueries({ queryKey });
    },
    onError: (why) => refused(why, convertFailed),
    onSettled: flight.end,
  });
  useRecheckWhenLost(status.error ?? error);
  const { mutate: sendStatus } = status;
  const move = useCallback(
    (next: IntakeStatus) => {
      if (flight.begin()) {
        setOutcome(undefined);
        sendStatus(next);
      }
    },
    [flight, sendStatus],
  );
  const convert = useCallback(() => {
    if (flight.begin()) {
      setOutcome(undefined);
      sendConvert(undefined, {
        // Told here and not in the mutation: this is not called once the user has left the card.
        onSuccess: ({ clientId, created }) => {
          if (!created) {
            rememberMatched(clientId);
          }
          void navigate({ to: "/app/clients/$clientId", params: { clientId } });
        },
      });
    }
  }, [flight, navigate, sendConvert]);
  return {
    move,
    moving: status.isPending ? status.variables : undefined,
    convert,
    isConverting,
    ...erasure,
    outcome,
  };
}

export type { IntakeWrites };
export { useIntakeWrites };
