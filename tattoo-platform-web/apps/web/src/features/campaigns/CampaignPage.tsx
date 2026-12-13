import type { ReactElement } from "react";
import { useCallback } from "react";

import { CampaignDetail } from "./CampaignDetail.tsx";
import { CampaignGate } from "./CampaignGate.tsx";

/** `/app/campaigns/$campaignId`, for staff: a draft in the composer, or a sent campaign's summary. */
function CampaignPage({ campaignId }: { campaignId: string }): ReactElement {
  const render = useCallback(
    (studio: { slug: string; name: string }) => <CampaignDetail studio={studio} campaignId={campaignId} />,
    [campaignId],
  );
  return <CampaignGate>{render}</CampaignGate>;
}

export { CampaignPage };
