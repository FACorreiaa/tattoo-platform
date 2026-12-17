import type { ReactElement } from "react";

import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import { useRecheckSession } from "@/features/session/useMe.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { Ranking } from "./Ranking.tsx";
import { TierDistribution } from "./TierDistribution.tsx";
import { TierEditor } from "./TierEditor.tsx";

const SECTION_TITLE = "text-xl font-semibold";

/**
 * `/app/vip`, for staff: the ranking with its two views, the tier distribution, and for the owner the
 * tier editor. A guest who opens it directly (the nav never offers it) is told it is not theirs, in the
 * words of the API's `forbidden_for_guest`, and nothing is asked of the API.
 */
function VipPage(): ReactElement {
  const session = useActiveSession();
  const { studio } = session;
  const { role } = standing(session);
  const recheck = useRecheckSession();
  useDocumentTitle(`${m.vip_title()} · ${studio.name}`);
  return (
    <div className="flex flex-col gap-16">
      <section aria-labelledby="vip-title" className="flex flex-col gap-8">
        <h1 id="vip-title" className={CONSOLE_TITLE}>
          {m.vip_title()}
        </h1>
        {role === "guest" ? (
          <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.forbidden_for_guest()}</p>
        ) : (
          <div className="flex flex-col gap-6">
            <h2 className={SECTION_TITLE}>{m.vip_ranking_title()}</h2>
            <Ranking studioSlug={studio.slug} onSessionLost={recheck} />
          </div>
        )}
      </section>
      {role === "guest" ? undefined : (
        <section aria-labelledby="distribution-title" className="flex flex-col gap-6">
          <h2 id="distribution-title" className={SECTION_TITLE}>
            {m.distribution_title()}
          </h2>
          <TierDistribution studioSlug={studio.slug} />
        </section>
      )}
      {role === "owner" ? (
        <section aria-labelledby="tiers-title" className="flex flex-col gap-6">
          <div className="flex max-w-(--container-prose) flex-col gap-2">
            <h2 id="tiers-title" className={SECTION_TITLE}>
              {m.tiers_title()}
            </h2>
            <p className="text-base text-muted-foreground">{m.tiers_lead()}</p>
          </div>
          <TierEditor studioSlug={studio.slug} />
        </section>
      ) : undefined}
    </div>
  );
}

export { VipPage };
