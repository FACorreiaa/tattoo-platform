import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { UnsubscribePage } from "@/features/unsubscribe/UnsubscribePage.tsx";

const unsubscribeRoute = getRouteApi("/u/$token");

function Unsubscribe(): ReactElement {
  const { token } = unsubscribeRoute.useParams();
  return <UnsubscribePage token={token} />;
}

// Public and component only: no loader, so nothing of it lands in the chunk every public page loads.
export const Route = createFileRoute("/u/$token")({ component: Unsubscribe });
