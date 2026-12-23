import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useCallback, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { clientsKey } from "@/features/clients/clientQueries.ts";
import { rememberMatched } from "@/features/clients/matchedNote.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";

import type { IntakeStatus } from "./intakeQueries.ts";
import { convertIntake, intakeQuery, refreshLists, setIntakeStatus } from "./intakeQueries.ts";
import type { Outcome } from "./writeOutcome.ts";
import { convertFailed, movedTo, moveFailed } from "./writeOutcome.ts";

interface IntakeWrites {
  move: (status: IntakeStatus) => void;
  /** The status on its way, while it is. */
  moving: IntakeStatus | undefined;
  convert: () => void;
  isConverting: boolean;
  outcome: Outcome | undefined;
}

/** Moves the request to another status, or makes its client: one at a time, so a double tap sends once. */
function useIntakeWrites(studioSlug: string, intakeId: string): IntakeWrites {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const flight = useSingleFlight();
  const [outcome, setOutcome] = useState<Outcome>();
  const detail = intakeQuery(studioSlug, intakeId);
  // A refusal means that the card is out of date: it is asked for again, and shows what there is now.
  const refused = (why: Outcome | undefined): void => {
    setOutcome(why);
    void queryClient.invalidateQueries({ queryKey: detail.queryKey });
  };
  const status = useMutation({
    mutationFn: (next: IntakeStatus) => setIntakeStatus(intakeId, next),
    onSuccess: (intake) => {
      queryClient.setQueryData(detail.queryKey, intake);
      setOutcome(movedTo(intake.status));
    },
    onError: (error) => {
      refused(moveFailed(error));
    },
    onSettled: () => {
      flight.end();
      void refreshLists(queryClient, studioSlug);
    },
  });
  const client = useMutation({
    mutationFn: () => convertIntake(intakeId),
    onSuccess: ({ clientId, created }) => {
      if (!created) {
        rememberMatched(clientId);
      }
      void queryClient.invalidateQueries({ queryKey: clientsKey(studioSlug) });
      void queryClient.invalidateQueries({ queryKey: detail.queryKey });
      void navigate({ to: "/app/clients/$clientId", params: { clientId } });
    },
    onError: (error) => {
      refused(convertFailed(error));
    },
    onSettled: flight.end,
  });
  useRecheckWhenLost(status.error ?? client.error);
  const { mutate: sendStatus } = status;
  const { mutate: sendConvert } = client;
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
      sendConvert();
    }
  }, [flight, sendConvert]);
  return {
    move,
    moving: status.isPending ? status.variables : undefined,
    convert,
    isConverting: client.isPending,
    outcome,
  };
}

export type { IntakeWrites };
export { useIntakeWrites };
