import { useMemo, useRef } from "react";

interface SingleFlight {
  /** True, and now in flight, when nothing was; false while an earlier run is still on its way. */
  begin: () => boolean;
  /** The run settled: the next `begin` may start another. */
  end: () => void;
}

/**
 * One request at a time from a form or a pair of actions. A pending React Aria button turns into
 * `type="button"`, so Enter in a form's only text field still submits it; and a mutation's `isPending`
 * reaches the render a tick after `mutate`. This guard is set the moment a run starts.
 */
function useSingleFlight(): SingleFlight {
  const busy = useRef(false);
  return useMemo(
    () => ({
      begin: () => {
        if (busy.current) {
          return false;
        }
        busy.current = true;
        return true;
      },
      end: () => {
        busy.current = false;
      },
    }),
    [],
  );
}

export type { SingleFlight };
export { useSingleFlight };
