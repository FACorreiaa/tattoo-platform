import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { publicStylesQuery } from "@/features/portfolio/portfolioQueries.ts";

import { stylesKey } from "./stylesQueries.ts";

/**
 * After any style write: read the studio's styles again, and the post editor's picker with them, which
 * lists the same styles from the public endpoint.
 */
function useRefreshStyles(studioSlug: string): () => Promise<void> {
  const queryClient = useQueryClient();
  return useCallback(async () => {
    void queryClient.invalidateQueries({ queryKey: publicStylesQuery(studioSlug).queryKey });
    await queryClient.invalidateQueries({ queryKey: stylesKey(studioSlug) });
  }, [queryClient, studioSlug]);
}

export { useRefreshStyles };
