import { createContext } from "react";

import type { StyleGroupList } from "./groupsQueries.ts";

/** The page's heading, where focus goes when what it was asked to go to is gone. */
const PAGE_HEADING_ID = "styles-title";
/** The heading of "Sem grupo". */
const UNGROUPED_HEADING_ID = "styles-ungrouped";

/** The id of a group's heading. */
function groupHeadingId(groupId: string): string {
  return `group-${groupId}`;
}

/** The id of a value's actions button. */
function actionsButtonId(styleId: string): string {
  return `style-${styleId}-actions`;
}

/**
 * Where focus goes once a write has taken away what had it: the element `elementId`, as soon as the
 * lists read again show the write (`isShown`).
 */
interface FocusRequest {
  elementId: string;
  isShown: (catalogue: StyleGroupList) => boolean;
}

/** Asks for focus after a write. Set it before reading the lists again. */
const FocusAfter = createContext<(request: FocusRequest) => void>(() => undefined);

/** The value `styleId` as the lists have it. */
function valueIn(
  { items, ungrouped }: StyleGroupList,
  styleId: string,
): { archived: boolean; groupId?: string } | undefined {
  return [...items.flatMap(({ values }) => values), ...ungrouped].find(({ id }) => id === styleId);
}

export type { FocusRequest };
export { actionsButtonId, FocusAfter, groupHeadingId, PAGE_HEADING_ID, UNGROUPED_HEADING_ID, valueIn };
