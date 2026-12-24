import { QueryClientProvider } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { ActiveSessionContext } from "./activeSession.ts";
import { ConsoleFrame } from "./ConsoleFrame.tsx";
import { ConsolePage } from "./ConsolePage.tsx";
import { queryClient } from "./queryClient.ts";
import type { ActiveSession } from "./RequireSession.tsx";
import { RequireSession } from "./RequireSession.tsx";

function renderConsole(session: ActiveSession): ReactElement {
  return (
    <ActiveSessionContext value={session}>
      <ConsoleFrame session={session}>
        <ConsolePage session={session} />
      </ConsoleFrame>
    </ActiveSessionContext>
  );
}

/** `/app`: TanStack Query, the session gate and the Shell. Only this lazy chunk loads them. */
function ConsoleLayout(): ReactElement {
  return (
    <QueryClientProvider client={queryClient}>
      <RequireSession>{renderConsole}</RequireSession>
    </QueryClientProvider>
  );
}

export { ConsoleLayout };
