import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { ManagePage } from "@/features/booking/ManagePage.tsx";

const bookingRoute = getRouteApi("/$slug/booking/$token/");

function Manage(): ReactElement {
  const { slug, token } = bookingRoute.useParams();
  return <ManagePage key={`${slug}/${token}`} slug={slug} token={token} />;
}

// Public and component only, as the other pages under `/$slug`.
export const Route = createFileRoute("/$slug/booking/$token/")({ component: Manage });
