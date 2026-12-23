import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { IntakePage } from "@/features/intakes/IntakePage.tsx";

const intakeRoute = getRouteApi("/app/intakes/$intakeId");

function Intake(): ReactElement {
  const { intakeId } = intakeRoute.useParams();
  return <IntakePage intakeId={intakeId} />;
}

// Component only: the guest check and the request itself live in the component, split away with it.
export const Route = createFileRoute("/app/intakes/$intakeId")({ component: Intake });
