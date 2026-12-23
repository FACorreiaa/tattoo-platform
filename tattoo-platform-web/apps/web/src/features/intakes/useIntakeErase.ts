import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import type { SingleFlight } from "@/lib/useSingleFlight.ts";

import { deleteIntake, intakeQuery, refreshLists } from "./intakeQueries.ts";
import { searchFor, useStatusFilter } from "./statusFilter.ts";
import type { Outcome } from "./writeOutcome.ts";
import { eraseFailed } from "./writeOutcome.ts";

interface IntakeErase {
  erase: () => void;
  isErasing: boolean;
}

interface EraseParts {
  /** The card's own: one write at a time. */
  flight: SingleFlight;
  /** What the card says about its last press: nothing, from now on. */
  setOutcome: (outcome: undefined) => void;
  /** Reads the card again after a refusal, and says `why`. */
  refused: (error: Error, why: (error: Error) => Outcome | undefined) => Promise<void>;
}

/** Erases the request for good, then goes back to the inbox, to the filter that the card was opened from. */
function useIntakeErase(
  studioSlug: string,
  intakeId: string,
  { flight, setOutcome, refused }: EraseParts,
): IntakeErase {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const filter = useStatusFilter();
  const { queryKey } = intakeQuery(studioSlug, intakeId);
  const { mutate, isPending, error } = useMutation({
    mutationFn: () => deleteIntake(intakeId),
    onMutate: () => queryClient.cancelQueries({ queryKey }),
    onSuccess: () => {
      // For a card that was left meanwhile; the one on screen would ask for the request again.
      queryClient.removeQueries({ queryKey, type: "inactive" });
    },
    onError: (why) => refused(why, eraseFailed),
    onSettled: () => {
      flight.end();
      void refreshLists(queryClient, studioSlug);
    },
  });
  useRecheckWhenLost(error);
  const erase = useCallback(() => {
    if (!flight.begin()) {
      return;
    }
    setOutcome(undefined);
    const leave = async (): Promise<void> => {
      // In the card's place, so that the browser's way back is not to a request that is gone.
      await navigate({ to: "/app/intakes", search: searchFor(filter), replace: true });
      queryClient.removeQueries({ queryKey: intakeQuery(studioSlug, intakeId).queryKey });
    };
    mutate(undefined, {
      // Told here and not in the mutation: this is not called once the user has left the card.
      onSuccess: () => {
        void leave();
      },
    });
  }, [filter, flight, intakeId, mutate, navigate, queryClient, setOutcome, studioSlug]);
  return { erase, isErasing: isPending };
}

export type { EraseParts, IntakeErase };
export { useIntakeErase };
