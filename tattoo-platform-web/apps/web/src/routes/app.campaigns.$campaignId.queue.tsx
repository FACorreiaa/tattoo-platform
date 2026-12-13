import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { QueuePage } from "@/features/campaigns/QueuePage.tsx";

const queueRoute = getRouteApi("/app/campaigns/$campaignId/queue");

function Queue(): ReactElement {
  const { campaignId } = queueRoute.useParams();
  return <QueuePage campaignId={campaignId} />;
}

export const Route = createFileRoute("/app/campaigns/$campaignId/queue")({ component: Queue });
