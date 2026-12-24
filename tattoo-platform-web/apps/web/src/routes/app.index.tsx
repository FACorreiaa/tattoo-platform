import { createFileRoute } from "@tanstack/react-router";

import { validateClientSearch } from "@/features/clients/clientSearch.ts";
import { HomePage } from "@/features/home/HomePage.tsx";

// The home is the client list while the server takes no uploads, and a guest's ends with it, so it keeps the list's
// `?q=` too.
export const Route = createFileRoute("/app/")({ validateSearch: validateClientSearch, component: HomePage });
