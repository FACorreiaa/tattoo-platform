import type { UseQueryResult } from "@tanstack/react-query";
import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";

import type { StyleGroup, StyleGroupList } from "./groupsQueries.ts";
import { styleGroupsQuery } from "./groupsQueries.ts";
import type { Style } from "./stylesQueries.ts";
import { useFocusMoved } from "./useFocusMoved.ts";
import { useGroupOrder } from "./useGroupOrder.ts";
import type { Reorder } from "./useReorder.ts";

const NONE: StyleGroupList = { items: [], ungrouped: [] };

interface Groups {
  catalogue: UseQueryResult<StyleGroupList, unknown>;
  /** The active groups in order, and those of them that tag a post. */
  active: StyleGroup[];
  postGroups: StyleGroup[];
  /** Every value that belongs to no group, archived ones included. */
  ungrouped: Style[];
  archivedGroups: StyleGroup[];
  /** Archived values of active groups and of none: one in an archived group comes back with its group. */
  archivedValues: Style[];
  reorder: Reorder;
  onMoved: (styleId: string) => void;
}

/** The studio's groups, read and split as the screen shows them. */
function useGroups(studioSlug: string): Groups {
  const catalogue = useQuery(styleGroupsQuery(studioSlug));
  const { items, ungrouped } = catalogue.data ?? NONE;
  const active = useMemo(() => items.filter(({ archived }) => !archived), [items]);
  const postGroups = useMemo(() => active.filter(({ target }) => target === "post"), [active]);
  const archivedGroups = useMemo(() => items.filter(({ archived }) => archived), [items]);
  const archivedValues = useMemo(
    () => [...active.flatMap(({ values }) => values), ...ungrouped].filter(({ archived }) => archived),
    [active, ungrouped],
  );
  const reorder = useGroupOrder(studioSlug, active, archivedGroups);
  const onMoved = useFocusMoved(catalogue.data);
  return { catalogue, active, postGroups, ungrouped, archivedGroups, archivedValues, reorder, onMoved };
}

export { useGroups };
