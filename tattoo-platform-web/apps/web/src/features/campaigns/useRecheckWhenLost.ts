import { useEffect } from "react";

import { useRecheckSession } from "@/features/session/useMe.ts";
import { isSessionLost } from "@/lib/apiFailure.ts";

/** Rechecks `/me` once when `error` says the session, its studio or a guest's access went away. */
function useRecheckWhenLost(error: unknown): void {
  const recheck = useRecheckSession();
  const lost = isSessionLost(error);
  useEffect(() => {
    if (lost) {
      recheck();
    }
  }, [lost, recheck]);
}

export { useRecheckWhenLost };
