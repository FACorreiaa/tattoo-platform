import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { ActivityLog } from "./ActivityLog.tsx";
import { RecordActivityForm } from "./RecordActivityForm.tsx";
import { ScoreBreakdown } from "./ScoreBreakdown.tsx";

const SECTION_TITLE = "text-xl font-semibold";

interface ClientActivityProps {
  studioSlug: string;
  clientId: string;
  /** Staff see the score; a guest never does, and never asks for it. */
  showScore: boolean;
}

/** The client page's VIP sections: the score for staff, then the activity and the form that records it. */
function ClientActivity({ studioSlug, clientId, showScore }: ClientActivityProps): ReactElement {
  return (
    <>
      {showScore ? (
        <section aria-labelledby="client-score" className="flex flex-col gap-4">
          <h2 id="client-score" className={SECTION_TITLE}>
            {m.score_title()}
          </h2>
          <ScoreBreakdown studioSlug={studioSlug} clientId={clientId} />
        </section>
      ) : undefined}
      <section aria-labelledby="client-activity" className="flex flex-col gap-6">
        <h2 id="client-activity" className={SECTION_TITLE}>
          {m.activity_title()}
        </h2>
        <ActivityLog studioSlug={studioSlug} clientId={clientId} />
        <div className="flex flex-col gap-4">
          <h3 className="text-lg font-semibold">{m.record_title()}</h3>
          <RecordActivityForm studioSlug={studioSlug} clientId={clientId} />
        </div>
      </section>
    </>
  );
}

export type { ClientActivityProps };
export { ClientActivity };
