import { useCallback, useEffect, useRef } from "react";

import type { FocusRequest } from "./focusAfter.ts";
import { PAGE_HEADING_ID } from "./focusAfter.ts";
import type { StyleGroupList } from "./groupsQueries.ts";

/**
 * Keeps the last focus request until the lists show its write, then moves focus there, unless the
 * person has put it somewhere else meanwhile.
 */
function useFocusRequests(catalogue: StyleGroupList | undefined): (request: FocusRequest) => void {
  const pending = useRef<FocusRequest>(undefined);
  useEffect(() => {
    const request = pending.current;
    if (request === undefined || catalogue === undefined || !request.isShown(catalogue)) {
      return;
    }
    pending.current = undefined;
    const focused = document.activeElement;
    if (focused === null || focused === document.body || !focused.isConnected) {
      const target =
        document.querySelector<HTMLElement>(`#${request.elementId}`) ??
        document.querySelector<HTMLElement>(`#${PAGE_HEADING_ID}`);
      target?.focus();
    }
  }, [catalogue]);
  return useCallback((request: FocusRequest) => {
    pending.current = request;
  }, []);
}

export { useFocusRequests };
