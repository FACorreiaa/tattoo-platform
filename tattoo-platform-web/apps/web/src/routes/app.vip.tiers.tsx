import { createFileRoute } from "@tanstack/react-router";

import { TiersPage } from "@/features/vip/TiersPage.tsx";

// Component only, as for the other console pages: anything else on a route stays in the shared chunk
// every public page loads. The role check lives in the component, split away with it.
export const Route = createFileRoute("/app/vip/tiers")({ component: TiersPage });
