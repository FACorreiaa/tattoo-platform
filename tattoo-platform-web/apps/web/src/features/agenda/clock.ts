const CHECK_MS = 15_000;

/**
 * Has `onChange` look at the time now and then, for `useSyncExternalStore`. Asked, not timed: a phone that slept
 * through the hour would be late, and a far one would overflow.
 */
function watchClock(onChange: () => void): () => void {
  const timer = setInterval(onChange, CHECK_MS);
  return () => {
    clearInterval(timer);
  };
}

export { watchClock };
