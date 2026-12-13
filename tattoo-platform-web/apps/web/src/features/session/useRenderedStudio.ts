import { useNavigate } from "@tanstack/react-router";
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import { setActiveTenantId } from "@/lib/api.ts";

import type { ActiveSession } from "./RequireSession.tsx";
import { clearIntendedSwitch, isIntendedSwitch } from "./switchIntent.ts";

/**
 * The studio id every request names comes from the session this console rendered, not from the latest
 * `/me`. A background `/me` that answers another studio (it was switched in another tab) is a change:
 * until the console has re-rendered for it, requests still carry the old id and the server answers 409.
 * A switch this tab asked for (the studio switcher, or the chooser before the console opened) is taken
 * in the same way, but is not reported, and it lands on `/app`: the page it was on belonged to the studio
 * it left. The move happens once the new studio is rendered, so no request goes out under the old id
 * after the server has already switched. Returns whether to report a switch from another tab.
 */
function useRenderedStudio(session: ActiveSession): boolean {
  const navigate = useNavigate();
  const current = session.me.activeTenantId ?? undefined;
  const [rendered, setRendered] = useState(current);
  const [switched, setSwitched] = useState(false);
  // How many of this tab's own switches have been taken in; each one lands on /app once.
  const [landings, setLandings] = useState(() => (isIntendedSwitch(session.studio.slug) ? 1 : 0));
  useLayoutEffect(() => {
    setActiveTenantId(rendered);
    clearIntendedSwitch();
    return () => {
      setActiveTenantId(undefined);
    };
  }, [rendered]);
  // Each landing moves once, even if the effect runs again for another reason (a new `navigate`).
  const landed = useRef(0);
  useEffect(() => {
    if (landings > landed.current) {
      landed.current = landings;
      void navigate({ to: "/app" });
    }
  }, [landings, navigate]);
  if (current !== rendered) {
    // Adjusting state while rendering: React re-renders at once, and the layout effect above moves the header.
    const intended = isIntendedSwitch(session.studio.slug);
    setSwitched(!intended);
    if (intended) {
      setLandings(landings + 1);
    }
    setRendered(current);
  }
  return switched;
}

export { useRenderedStudio };
