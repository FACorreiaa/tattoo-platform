import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { publicStylesQuery } from "@/features/portfolio/portfolioQueries.ts";

import { styleGroupsKey } from "./groupsQueries.ts";
import { stylesKey } from "./stylesQueries.ts";

/**
 * After any style or group write: read the studio's groups again, and the two other lists of the same
 * values, the poll editor's (`GET /styles`) and the post editor's (the public endpoint).
 */
function useRefreshStyles(studioSlug: string): () => Promise<void> {
  const queryClient = useQueryClient();
  return useCallback(async () => {
    void queryClient.invalidateQueries({ queryKey: publicStylesQuery(studioSlug).queryKey });
    void queryClient.invalidateQueries({ queryKey: stylesKey(studioSlug) });
    await queryClient.invalidateQueries({ queryKey: styleGroupsKey(studioSlug) });
  }, [queryClient, studioSlug]);
}

export { useRefreshStyles };
