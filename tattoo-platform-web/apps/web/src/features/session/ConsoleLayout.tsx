import { QueryClientProvider } from "@tanstack/react-query";
import { Outlet } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { isLocaleChangePending } from "@/features/i18n/refocus.ts";
import { Shell } from "@/ui/Shell.tsx";

import { ActiveSessionContext } from "./activeSession.ts";
import { ConsoleNav, ConsoleUtilities } from "./ConsoleNav.tsx";
import { queryClient } from "./queryClient.ts";
import type { ActiveSession } from "./RequireSession.tsx";
import { RequireSession } from "./RequireSession.tsx";
import { StudioChangedNotice } from "./StudioChangedNotice.tsx";

const NAV = <ConsoleNav />;
const UTILITIES = <ConsoleUtilities />;

function Console({ session }: { session: ActiveSession }): ReactElement {
  const brand = useMemo(
    () => <p className="text-base font-semibold break-words text-fg lg:text-lg">{session.studio.name}</p>,
    [session.studio.name],
  );
  return (
    <ActiveSessionContext value={session}>
      {/* A locale change remounts the tree; on a phone the switcher lives in the menu sheet, which
          reopens so the new switcher can take focus back. */}
      <Shell brand={brand} nav={NAV} utilities={UTILITIES} menuOpenOnMount={isLocaleChangePending()}>
        <StudioChangedNotice session={session} />
        {/* Keyed by studio: when it was switched in another tab, the page remounts, and a half-filled
            form goes with it rather than being saved into the other studio. The notice stays outside. */}
        <Outlet key={session.me.activeTenantId ?? undefined} />
      </Shell>
    </ActiveSessionContext>
  );
}

function renderConsole(session: ActiveSession): ReactElement {
  return <Console session={session} />;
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
