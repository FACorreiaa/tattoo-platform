import { createRootRouteWithContext, Outlet } from "@tanstack/react-router";
import type { ReactElement } from "react";

import type { RouterContext } from "@/router.tsx";

function RootLayout(): ReactElement {
  return <Outlet />;
}

export const Route = createRootRouteWithContext<RouterContext>()({ component: RootLayout });
