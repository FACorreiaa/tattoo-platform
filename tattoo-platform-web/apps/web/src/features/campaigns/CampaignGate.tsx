import type { ReactElement, ReactNode } from "react";

import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

interface CampaignGateProps {
  /** The page, for staff, given the active studio. */
  children: (studio: ActiveSession["studio"]) => ReactNode;
}

/**
 * Campaigns are staff only. A guest who opens a campaign page directly (the nav never offers it) is told
 * it is not theirs, in the words of the API's `forbidden_for_guest`, and nothing is asked of the API.
 */
function CampaignGate({ children }: CampaignGateProps): ReactElement {
  const session = useActiveSession();
  const { role } = standing(session);
  if (role === "guest") {
    return (
      <section aria-labelledby="campaigns-title" className="flex flex-col gap-8">
        <h1 id="campaigns-title" className={CONSOLE_TITLE}>
          {m.campaigns_title()}
        </h1>
        <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.forbidden_for_guest()}</p>
      </section>
    );
  }
  return <>{children(session.studio)}</>;
}

export type { CampaignGateProps };
export { CampaignGate };
