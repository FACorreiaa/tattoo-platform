import { useCallback, useEffect, useRef } from "react";

import type { StyleGroupList } from "./groupsQueries.ts";
import { renameButtonId } from "./useReorder.ts";

/**
 * Gives focus to a value that moved to another group, once it is drawn there: its row, and the control
 * that had focus, left the old group.
 */
function useFocusMoved(catalogue: StyleGroupList | undefined): (styleId: string) => void {
  const arrived = useRef<string>(undefined);
  useEffect(() => {
    const id = arrived.current;
    // Only once the lists have been read again and drawn.
    if (id === undefined || catalogue === undefined) {
      return;
    }
    arrived.current = undefined;
    const focused = document.activeElement;
    if (focused === null || focused === document.body) {
      document.querySelector<HTMLButtonElement>(`#${renameButtonId(id)}`)?.focus();
    }
  }, [catalogue]);
  return useCallback((styleId: string) => {
    arrived.current = styleId;
  }, []);
}

export { useFocusMoved };
