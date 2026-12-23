import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { SessionPage } from "@/features/agenda/SessionPage.tsx";

const sessionRoute = getRouteApi("/app/agenda/$appointmentId");

function Session(): ReactElement {
  const { appointmentId } = sessionRoute.useParams();
  return <SessionPage appointmentId={appointmentId} />;
}

// Component only: the guest check and the session itself live in the component, split away with it.
export const Route = createFileRoute("/app/agenda/$appointmentId")({ component: Session });
