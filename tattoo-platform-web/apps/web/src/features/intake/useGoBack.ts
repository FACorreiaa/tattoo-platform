import type { RouterHistory } from "@tanstack/react-router";
import { useCallback, useRef } from "react";

/** Longer than a browser takes to go back; after it, the visitor may ask again. */
const LANDS_WITHIN_MS = 1000;

/**
 * The browser's own back, `entries` at a time. It lands some time after it is asked for, so until the entry
 * changes a second tap is the same one.
 */
function useGoBack(history: RouterHistory): (entries: number) => void {
  const asked = useRef<{ from: RouterHistory["location"]; at: number }>(undefined);
  return useCallback(
    (entries: number) => {
      const from = history.location;
      const now = Date.now();
      if (asked.current?.from === from && now - asked.current.at < LANDS_WITHIN_MS) {
        return;
      }
      asked.current = { from, at: now };
      history.go(-entries);
    },
    [history],
  );
}

export { useGoBack };
