import { Outlet } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { SpotStatus } from "@/features/guests/SpotStatus.tsx";

import { standing } from "./activeSession.ts";
import type { ActiveSession } from "./RequireSession.tsx";
import { StudioChangedNotice } from "./StudioChangedNotice.tsx";

/**
 * The console's content column. The notice comes first: it also sets `X-Tp-Tenant` for every request
 * below it, the spot's "Aceitar" included. Then the page, or for a guest outside their window their
 * spot's status: no route mounts, so no studio data is asked for.
 */
function ConsolePage({ session }: { session: ActiveSession }): ReactElement {
  const { gated, spot } = standing(session);
  // Keyed by studio: when it is switched, here or in another tab, the page remounts, and a half-filled
  // form goes with it rather than being saved into the other studio. The notice stays outside the key.
  const studioKey = session.me.activeTenantId ?? undefined;
  return (
    <>
      <StudioChangedNotice session={session} />
      {gated ? <SpotStatus key={studioKey} studioName={session.studio.name} spot={spot} /> : <Outlet key={studioKey} />}
    </>
  );
}

export { ConsolePage };
