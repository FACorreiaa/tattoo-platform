import { createFileRoute } from "@tanstack/react-router";

import { PortfolioPage } from "@/features/portfolio/PortfolioPage.tsx";

// Component only, as for the other console pages: anything else on a route stays in the shared chunk
// every public page loads.
export const Route = createFileRoute("/app/portfolio/")({ component: PortfolioPage });
