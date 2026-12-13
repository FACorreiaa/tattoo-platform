import { createFileRoute } from "@tanstack/react-router";

import { NewCampaignPage } from "@/features/campaigns/NewCampaignPage.tsx";

// Component only; the guest check lives in the component, split away with it.
export const Route = createFileRoute("/app/campaigns/new")({ component: NewCampaignPage });
