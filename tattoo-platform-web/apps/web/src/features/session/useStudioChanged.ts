import { useEffect, useState } from "react";

import { onStudioChanged } from "@/lib/api.ts";

import { useRecheckSession } from "./useMe.ts";

/**
 * True once a write was refused because the studio was switched in another tab. Each such answer also
 * reloads `/me`, so the console falls into the studio the session is really in.
 */
function useStudioChanged(): boolean {
  const [changed, setChanged] = useState(false);
  const recheck = useRecheckSession();
  useEffect(
    () =>
      onStudioChanged(() => {
        setChanged(true);
        recheck();
      }),
    [recheck],
  );
  return changed;
}

export { useStudioChanged };
