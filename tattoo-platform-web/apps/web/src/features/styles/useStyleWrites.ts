import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { styleGroupsKey } from "./groupsQueries.ts";
import { stylesKey } from "./stylesQueries.ts";

/**
 * After any style or group write: read the studio's groups again (the post editor reads them too), and
 * the poll editor's list of the same values (`GET /styles`).
 */
function useRefreshStyles(studioSlug: string): () => Promise<void> {
  const queryClient = useQueryClient();
  return useCallback(async () => {
    void queryClient.invalidateQueries({ queryKey: stylesKey(studioSlug) });
    await queryClient.invalidateQueries({ queryKey: styleGroupsKey(studioSlug) });
  }, [queryClient, studioSlug]);
}

export { useRefreshStyles };
