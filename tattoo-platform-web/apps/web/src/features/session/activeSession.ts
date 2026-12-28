import type { components } from "@tp/api-client";
import { createContext, use } from "react";

import type { MemberRole } from "@/lib/members.ts";

import type { ActiveSession } from "./RequireSession.tsx";

/** The signed-in user and active studio, for the pages inside the console. Set by `ConsoleLayout`. */
const ActiveSessionContext = createContext<ActiveSession | undefined>(undefined);

function useActiveSession(): ActiveSession {
  const session = use(ActiveSessionContext);
  if (session === undefined) {
    throw new Error("useActiveSession is for pages inside the console layout");
  }
  return session;
}

/** Where the user stands in the active studio. */
interface Standing {
  role: MemberRole | undefined;
  /** A guest's spot there, as `/me` gives it. */
  spot: components["schemas"]["GuestSpotSummary"] | undefined;
  /**
   * A guest outside their access window, or with no spot: the console shows the spot's status instead
   * of its pages. Read from the API's `access`; the window is never worked out here.
   */
  gated: boolean;
}

function standing({ me, studio }: ActiveSession): Standing {
  const membership = me.memberships.find(({ tenant }) => tenant.slug === studio.slug);
  const spot = membership?.guestSpot;
  const role = membership?.role;
  return { role, spot, gated: role === "guest" && spot?.access !== "active" };
}

/** Whether the user is a guest artist here: what only staff may do is then left out. */
function useIsGuest(): boolean {
  return standing(useActiveSession()).role === "guest";
}

/**
 * Whether the server can take uploads (`Me.uploadsAvailable`, ruling T26). While it cannot, the console
 * looks as it did before the portfolio: no Portfólio, a home that is the client list, and no image picker.
 */
function useUploadsAvailable(): boolean {
  return useActiveSession().me.uploadsAvailable;
}

export type { Standing };
export { ActiveSessionContext, standing, useActiveSession, useIsGuest, useUploadsAvailable };
