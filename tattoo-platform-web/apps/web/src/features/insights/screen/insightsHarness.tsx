import type { ReactElement } from "react";

import { ActiveSessionContext } from "@/features/session/activeSession.ts";
import { sessionAs } from "@/features/styles/stylesFixtures.ts";
import type { MemberRole } from "@/lib/members.ts";

import { InsightsPage } from "./InsightsPage.tsx";

/** The insights page as a member of the demo studio in `role` sees it: a route component for a test. */
function insightsPageAs(role: MemberRole): () => ReactElement {
  const session = sessionAs(role);
  return function Page(): ReactElement {
    return (
      <ActiveSessionContext value={session}>
        <InsightsPage />
      </ActiveSessionContext>
    );
  };
}

export { insightsPageAs };
