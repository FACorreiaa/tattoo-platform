import { createFileRoute } from "@tanstack/react-router";

import { validateClientSearch } from "@/features/clients/clientSearch.ts";
import { ClientsPage } from "@/features/clients/ClientsPage.tsx";

export const Route = createFileRoute("/app/clients/")({ validateSearch: validateClientSearch, component: ClientsPage });
