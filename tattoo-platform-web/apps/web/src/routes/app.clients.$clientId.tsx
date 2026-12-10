import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { ClientPage } from "@/features/clients/ClientPage.tsx";

const clientRoute = getRouteApi("/app/clients/$clientId");

function Client(): ReactElement {
  const { clientId } = clientRoute.useParams();
  return <ClientPage clientId={clientId} />;
}

// The page has a view mode and an edit mode; both live in the component, split into its own chunk.
export const Route = createFileRoute("/app/clients/$clientId")({ component: Client });
