import { createFileRoute } from "@tanstack/react-router";

import { VipPage } from "@/features/vip/VipPage.tsx";

// Component only, as for the other console pages: anything else on a route stays in the shared chunk
// every public page loads. The guest check lives in the component, split away with it.
export const Route = createFileRoute("/app/vip/")({ component: VipPage });
