import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import type { StyleGroup } from "./groupsQueries.ts";
import { styleGroupsQuery, updateStyleGroup } from "./groupsQueries.ts";
import type { Reorder } from "./useReorder.ts";
import { useReorder } from "./useReorder.ts";

/** How to move the active groups up and down; the archived ones keep their places in the cache. */
function useGroupOrder(studioSlug: string, active: readonly StyleGroup[], archived: readonly StyleGroup[]): Reorder {
  const queryClient = useQueryClient();
  const show = useCallback(
    (next: StyleGroup[]) => {
      queryClient.setQueryData(styleGroupsQuery(studioSlug).queryKey, (cached) =>
        cached === undefined ? cached : { ...cached, items: [...next, ...archived] },
      );
    },
    [archived, queryClient, studioSlug],
  );
  const save = useCallback(({ id, position }: StyleGroup) => updateStyleGroup(id, { position }), []);
  return useReorder({ studioSlug, kind: "group", active, show, save });
}

export { useGroupOrder };
