import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useMemo } from "react";

import { styleGroupsQuery } from "./groupsQueries.ts";
import type { Style } from "./stylesQueries.ts";
import { updateStyle } from "./stylesQueries.ts";
import type { Reorder } from "./useReorder.ts";
import { useReorder } from "./useReorder.ts";

/**
 * A list's active values and how to move them up and down: those of the group `groupId`, or, when it
 * is undefined, those that belong to none.
 */
function useValueOrder(
  studioSlug: string,
  groupId: string | undefined,
  values: readonly Style[],
): { active: Style[]; reorder: Reorder } {
  const queryClient = useQueryClient();
  const active = useMemo(() => values.filter(({ archived }) => !archived), [values]);
  const show = useCallback(
    (next: Style[]) => {
      const list = [...next, ...values.filter(({ archived }) => archived)];
      queryClient.setQueryData(styleGroupsQuery(studioSlug).queryKey, (cached) => {
        if (cached === undefined) {
          return cached;
        }
        return groupId === undefined
          ? { ...cached, ungrouped: list }
          : {
              ...cached,
              items: cached.items.map((group) => (group.id === groupId ? { ...group, values: list } : group)),
            };
      });
    },
    [groupId, queryClient, studioSlug, values],
  );
  const save = useCallback(({ id, position }: Style) => updateStyle(id, { position }), []);
  const reorder = useReorder({ studioSlug, kind: "style", active, show, save });
  return { active, reorder };
}

export { useValueOrder };
