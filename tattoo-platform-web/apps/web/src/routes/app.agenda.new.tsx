import { createFileRoute } from "@tanstack/react-router";

import { NewSessionPage } from "@/features/agenda/NewSessionPage.tsx";

// Component only, as for the other agenda pages: the guest check and the `?lead=` search live in the component.
export const Route = createFileRoute("/app/agenda/new")({ component: NewSessionPage });
