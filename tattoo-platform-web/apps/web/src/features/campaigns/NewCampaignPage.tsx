import { useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { BackToCampaigns } from "./BackToCampaigns.tsx";
import { CampaignComposer } from "./CampaignComposer.tsx";
import { CampaignGate } from "./CampaignGate.tsx";
import type { Campaign } from "./campaignQueries.ts";

/** Once saved, the draft has its own address, so a reload keeps it and its preview. */
function NewCampaign({ studioSlug }: { studioSlug: string }): ReactElement {
  const navigate = useNavigate();
  const saved = useCallback(
    (campaign: Campaign) => {
      void navigate({ to: "/app/campaigns/$campaignId", params: { campaignId: campaign.id }, replace: true });
    },
    [navigate],
  );
  return (
    <section aria-labelledby="new-campaign-title" className="flex flex-col gap-8">
      <BackToCampaigns />
      <h1 id="new-campaign-title" className={CONSOLE_TITLE}>
        {m.campaign_new_title()}
      </h1>
      <CampaignComposer studioSlug={studioSlug} onSaved={saved} onSent={saved} />
    </section>
  );
}

function renderNew(studio: { slug: string }): ReactElement {
  return <NewCampaign studioSlug={studio.slug} />;
}

/** `/app/campaigns/new`, for staff. */
function NewCampaignPage(): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.campaign_new_title()} · ${studio.name}`);
  return <CampaignGate>{renderNew}</CampaignGate>;
}

export { NewCampaignPage };
