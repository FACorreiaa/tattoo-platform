import { createFileRoute } from "@tanstack/react-router";

import { StudioProfilePage } from "@/features/profile/StudioProfilePage.tsx";

// Component only: the owner check lives in the component, split away with it.
export const Route = createFileRoute("/app/studio")({ component: StudioProfilePage });
