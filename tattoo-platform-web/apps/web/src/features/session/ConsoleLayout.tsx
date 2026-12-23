import { QueryClientProvider } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { isLocaleChangePending } from "@/features/i18n/refocus.ts";
import { Shell } from "@/ui/Shell.tsx";

import { ActiveSessionContext, standing } from "./activeSession.ts";
import { ConsoleNav, ConsoleUtilities } from "./ConsoleNav.tsx";
import { ConsolePage } from "./ConsolePage.tsx";
import { queryClient } from "./queryClient.ts";
import type { ActiveSession } from "./RequireSession.tsx";
import { RequireSession } from "./RequireSession.tsx";
import { StudioBrand } from "./StudioSwitcher.tsx";

const UTILITIES = <ConsoleUtilities />;

function Console({ session }: { session: ActiveSession }): ReactElement {
  const { role, gated } = standing(session);
  const brand = useMemo(() => <StudioBrand session={session} />, [session]);
  const uploads = session.me.uploadsAvailable;
  const { slug } = session.studio;
  const nav = useMemo(
    () => <ConsoleNav studioSlug={slug} role={role} gated={gated} uploads={uploads} />,
    [slug, role, gated, uploads],
  );
  return (
    <ActiveSessionContext value={session}>
      {/* A locale change remounts the tree; on a phone the switcher lives in the menu sheet, which
          reopens so the new switcher can take focus back. */}
      <Shell brand={brand} nav={nav} utilities={UTILITIES} menuOpenOnMount={isLocaleChangePending()}>
        <ConsolePage session={session} />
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
