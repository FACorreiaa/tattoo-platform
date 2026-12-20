import { createFileRoute } from "@tanstack/react-router";

import { InsightsPage } from "@/features/insights/screen/InsightsPage.tsx";

// Component only, as for the other console pages: anything else on a route stays in the shared chunk
// every public page loads. The guest check lives in the component, split away with it, and so does
// Recharts: this route's lazy chunk is the only one that may carry it.
export const Route = createFileRoute("/app/insights")({ component: InsightsPage });
