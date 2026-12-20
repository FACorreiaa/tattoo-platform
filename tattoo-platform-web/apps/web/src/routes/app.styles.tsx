import { createFileRoute } from "@tanstack/react-router";

import { StylesPage } from "@/features/styles/StylesPage.tsx";

// Component only: anything else on a route (a loader, `beforeLoad`, `validateSearch`) stays in the
// shared chunk every public page loads. The role checks live in the component, split away with it.
export const Route = createFileRoute("/app/styles")({ component: StylesPage });
