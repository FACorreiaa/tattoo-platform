import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";

import { onStudioChanged } from "@/lib/api.ts";

import { ME_QUERY_KEY, useMe, useRecheckSession } from "./useMe.ts";

/**
 * True from a request refused because the studio was switched in another tab (409 `studio_changed`,
 * a read or a write) until `/me` answers again. Each such answer also reloads `/me`, so the console
 * falls into the studio the session is really in. By the time `/me` has answered, the rendered studio
 * has caught up with it: if it moved, `useRenderedStudio` carries the notice on from there; if the tab
 * was in the active studio after all, there is nothing left to say and the notice goes.
 */
function useStudioChanged(): boolean {
  const queryClient = useQueryClient();
  const recheck = useRecheckSession();
  // When `/me` last answered. Reading it here re-renders this hook on every answer.
  const { dataUpdatedAt } = useMe();
  const [refusedAfter, setRefusedAfter] = useState<number | undefined>(undefined);
  useEffect(
    () =>
      onStudioChanged(() => {
        setRefusedAfter(queryClient.getQueryState(ME_QUERY_KEY)?.dataUpdatedAt ?? 0);
        recheck();
      }),
    [queryClient, recheck],
  );
  return refusedAfter === dataUpdatedAt;
}

export { useStudioChanged };
