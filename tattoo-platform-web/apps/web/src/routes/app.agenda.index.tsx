import { createFileRoute } from "@tanstack/react-router";

import { AgendaPage } from "@/features/agenda/AgendaPage.tsx";

// Component only, as for the other console pages: anything else on a route stays in the shared chunk every
// public page loads. The guest check and the `?week=` and `?artist=` search live in the component, split away with it.
export const Route = createFileRoute("/app/agenda/")({ component: AgendaPage });
