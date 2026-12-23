import { useQuery } from "@tanstack/react-query";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";

import type { Intake } from "./intakeQueries.ts";
import { intakeQuery } from "./intakeQueries.ts";

/** One request, why it could not be read, and asking again. A lost session rechecks `/me`. */
function useIntake(
  studioSlug: string,
  intakeId: string,
): { intake: Intake | undefined; error: unknown; retry: () => void } {
  const { data, error, refetch } = useQuery(intakeQuery(studioSlug, intakeId));
  useRecheckWhenLost(error);
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  return { intake: data, error: error ?? undefined, retry };
}

export { useIntake };
