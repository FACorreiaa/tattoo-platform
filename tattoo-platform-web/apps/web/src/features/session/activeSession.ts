import { createContext, use } from "react";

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

export { ActiveSessionContext, useActiveSession };
