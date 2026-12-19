import { createFileRoute } from "@tanstack/react-router";

import { validateClientSearch } from "@/features/clients/clientSearch.ts";
import { HomePage } from "@/features/home/HomePage.tsx";

// The home keeps the client list under its strip, so it keeps the list's `?q=` too.
export const Route = createFileRoute("/app/")({ validateSearch: validateClientSearch, component: HomePage });
