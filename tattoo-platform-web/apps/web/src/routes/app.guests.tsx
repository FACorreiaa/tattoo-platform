import { createFileRoute } from "@tanstack/react-router";

import { GuestsPage } from "@/features/guests/GuestsPage.tsx";

// Component only: anything else on a route (a loader, `beforeLoad`, `validateSearch`) stays in the
// shared chunk every public page loads. The owner check lives in the component, split away with it.
export const Route = createFileRoute("/app/guests")({ component: GuestsPage });
