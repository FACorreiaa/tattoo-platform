import { useSyncExternalStore } from "react";

import { watchClock } from "./clock.ts";

/** Whether `startsAt` has come. It turns true by itself, on a page that stays open. */
function useHasStarted(startsAt: string): boolean {
  const start = Date.parse(startsAt);
  return useSyncExternalStore(watchClock, () => Date.now() >= start);
}

export { useHasStarted };
