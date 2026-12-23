import { createFileRoute } from "@tanstack/react-router";

import { IntakesPage } from "@/features/intakes/IntakesPage.tsx";

// Component only, as for the other console pages: anything else on a route stays in the shared chunk
// every public page loads. The guest check and the `?status=` filter live in the component, split away with it.
export const Route = createFileRoute("/app/intakes/")({ component: IntakesPage });
