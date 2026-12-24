import { useQuery } from "@tanstack/react-query";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";

import type { CalendarConnection } from "./calendarQueries.ts";
import { useConnectionQuery } from "./calendarQueries.ts";
import { useLastError } from "./useLastError.ts";

interface ConnectionRead {
  /** What was last known: a read that fails later does not take it away. */
  data: CalendarConnection | undefined;
  /** Why it was last not read. */
  lastError: unknown;
  /** A read has failed, for a reason that is the card's to say: the console says itself that the studio changed. */
  hasFailed: boolean;
  refetch: () => Promise<{ isSuccess: boolean }>;
}

/** The artist's connection. A session that is gone, found by any read of it, rechecks `/me`. */
function useConnection(studioSlug: string): ConnectionRead {
  const { data, error, refetch } = useQuery(useConnectionQuery(studioSlug));
  useRecheckWhenLost(error);
  const lastError = useLastError(error);
  return { data, lastError, hasFailed: lastError !== null && !isStudioSwitch(lastError), refetch };
}

export { useConnection };
