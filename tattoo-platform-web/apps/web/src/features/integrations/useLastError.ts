import { useState } from "react";

/**
 * Why a query with no data failed last. Its own `error` is null again while it is asked again, which would take the
 * reason, and the button that asked, away. Null until something failed.
 */
function useLastError(error: unknown): unknown {
  const [last, setLast] = useState(error);
  if (error !== null && error !== last) {
    setLast(error);
  }
  return last;
}

export { useLastError };
