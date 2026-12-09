import { createFileRoute } from "@tanstack/react-router";

import { ConsoleLayout } from "@/features/session/ConsoleLayout.tsx";

// The component is split into its own chunk (autoCodeSplitting), and with it TanStack Query and the
// Shell: public routes never load them.
export const Route = createFileRoute("/app")({ component: ConsoleLayout });
