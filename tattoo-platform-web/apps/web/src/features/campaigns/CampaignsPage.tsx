import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { CampaignGate } from "./CampaignGate.tsx";
import { CampaignList } from "./CampaignList.tsx";

function renderList(studio: { slug: string }): ReactElement {
  return (
    <section aria-labelledby="campaigns-title" className="flex flex-col gap-8">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 id="campaigns-title" className={CONSOLE_TITLE}>
          {m.campaigns_title()}
        </h1>
        <Link to="/app/campaigns/new" className={linkButtonStyles("primary")}>
          {m.campaigns_new()}
        </Link>
      </div>
      <CampaignList studioSlug={studio.slug} />
    </section>
  );
}

/** `/app/campaigns`, for staff: the campaigns and "Nova campanha". */
function CampaignsPage(): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.campaigns_title()} · ${studio.name}`);
  return <CampaignGate>{renderList}</CampaignGate>;
}

export { CampaignsPage };
