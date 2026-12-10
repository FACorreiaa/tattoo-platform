import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { loadStudio } from "@/features/studio/loadStudio.ts";
import { StudioRoute } from "@/features/studio/StudioPage.tsx";

const studioRoute = getRouteApi("/$slug/");

function Studio(): ReactElement {
  return <StudioRoute lookup={studioRoute.useLoaderData()} />;
}

// Static routes (`/login`, `/app`, `/auth/verify`) rank above this one; `routing.test.ts` proves it.
export const Route = createFileRoute("/$slug/")({
  loader: ({ params }) => loadStudio(params.slug),
  component: Studio,
});
