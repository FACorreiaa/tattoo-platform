import { useLayoutEffect, useState } from "react";

import { setActiveTenantId } from "@/lib/api.ts";

import type { ActiveSession } from "./RequireSession.tsx";
import { clearIntendedSwitch, isIntendedSwitch } from "./switchIntent.ts";

/**
 * The studio id every request names comes from the session this console rendered, not from the latest
 * `/me`. A background `/me` that answers another studio (it was switched in another tab) is a change:
 * until the console has re-rendered for it, requests still carry the old id and the server answers 409.
 * A switch this tab asked for (the studio switcher) is taken in the same way, but is not reported.
 */
function useRenderedStudio(session: ActiveSession): boolean {
  const current = session.me.activeTenantId ?? undefined;
  const [rendered, setRendered] = useState(current);
  const [switched, setSwitched] = useState(false);
  useLayoutEffect(() => {
    setActiveTenantId(rendered);
    clearIntendedSwitch();
    return () => {
      setActiveTenantId(undefined);
    };
  }, [rendered]);
  if (current !== rendered) {
    // Adjusting state while rendering: React re-renders at once, and the layout effect above moves the header.
    setSwitched(!isIntendedSwitch(session.studio.slug));
    setRendered(current);
  }
  return switched;
}

export { useRenderedStudio };
