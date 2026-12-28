import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { IntakePage } from "@/features/intake/IntakePage.tsx";

const intakeRoute = getRouteApi("/$slug/intake");

function Intake(): ReactElement {
  const { slug } = intakeRoute.useParams();
  return <IntakePage key={slug} slug={slug} />;
}

// Public and component only: no loader, so nothing of it lands in the chunk every public page loads.
export const Route = createFileRoute("/$slug/intake")({
  // Who it is for, when not the studio; `useIntakeForm` looks at it.
  validateSearch: (search: { artist?: string }) => search,
  component: Intake,
});
