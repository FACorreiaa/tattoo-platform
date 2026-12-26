import { useQuery } from "@tanstack/react-query";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { failureMessage } from "@/features/clients/clientQueries.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { InstagramConnection } from "./instagramQueries.ts";
import { instagramQuery } from "./instagramQueries.ts";
import { useLastError } from "./useLastError.ts";

interface InstagramRead {
  /** What was last known: a read that fails later does not take it away. */
  data: InstagramConnection | undefined;
  /** Why it was last not read, and the same in words. */
  lastError: unknown;
  why: string;
  /** A read has failed, for a reason that is the card's to say. */
  hasFailed: boolean;
  refetch: () => Promise<{ isSuccess: boolean }>;
}

/** The studio's connection. A session that is gone, found by any read of it, rechecks `/me`. */
function useInstagram(studioSlug: string): InstagramRead {
  const { data, error, refetch } = useQuery(instagramQuery(studioSlug));
  useRecheckWhenLost(error);
  const lastError = useLastError(error);
  const why = failureMessage(lastError, () => m.instagram_failed());
  return { data, lastError, why, hasFailed: lastError !== null && !isStudioSwitch(lastError), refetch };
}

export { useInstagram };
