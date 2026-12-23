import { createFileRoute } from "@tanstack/react-router";

import { AgendaSettingsPage } from "@/features/agenda/AgendaSettingsPage.tsx";

// Component only, as for the other console pages: anything else on a route stays in the shared chunk every
// public page loads. The role checks live in the component, split away with it.
export const Route = createFileRoute("/app/agenda/settings")({ component: AgendaSettingsPage });
