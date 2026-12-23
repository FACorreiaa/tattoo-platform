import { useCallback, useSyncExternalStore } from "react";

const CHECK_MS = 15_000;

/** Whether `startsAt` has come. It turns true by itself, on a page that stays open. */
function useHasStarted(startsAt: string): boolean {
  const start = Date.parse(startsAt);
  // Asked now and then, not timed: a phone that slept through the hour would be late, and a far one would overflow.
  const subscribe = useCallback((onChange: () => void) => {
    const timer = setInterval(onChange, CHECK_MS);
    return () => {
      clearInterval(timer);
    };
  }, []);
  return useSyncExternalStore(subscribe, () => Date.now() >= start);
}

export { useHasStarted };
