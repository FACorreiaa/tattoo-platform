import { createFileRoute } from "@tanstack/react-router";

import { NewClientPage } from "@/features/clients/NewClientPage.tsx";

export const Route = createFileRoute("/app/clients/new")({ component: NewClientPage });
