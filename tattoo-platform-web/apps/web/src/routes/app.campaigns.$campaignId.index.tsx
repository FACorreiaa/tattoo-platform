import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { CampaignPage } from "@/features/campaigns/CampaignPage.tsx";

const campaignRoute = getRouteApi("/app/campaigns/$campaignId/");

function Campaign(): ReactElement {
  const { campaignId } = campaignRoute.useParams();
  return <CampaignPage campaignId={campaignId} />;
}

// An index route, so the queue beside it (`…/$campaignId/queue`) is a sibling, not nested in the summary.
export const Route = createFileRoute("/app/campaigns/$campaignId/")({ component: Campaign });
