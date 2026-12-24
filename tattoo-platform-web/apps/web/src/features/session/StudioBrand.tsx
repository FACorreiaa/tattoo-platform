import type { ReactElement } from "react";

import type { ActiveSession } from "./RequireSession.tsx";
import { StudioMark } from "./StudioMark.tsx";
import { StudioSwitcher } from "./StudioSwitcher.tsx";

/** Where a brand would go: the studio's logo and name, or for someone in several studios, the menu to switch. */
function StudioBrand({ session }: { session: ActiveSession }): ReactElement {
  const { me, studio } = session;
  return me.memberships.length > 1 ? (
    <StudioSwitcher session={session} />
  ) : (
    <div className="flex min-h-11 items-center gap-3 lg:px-2">
      <StudioMark session={session} />
      <p className="min-w-0 text-base font-semibold break-words text-foreground">{studio.name}</p>
    </div>
  );
}

export { StudioBrand };
