import { createRootRoute, Outlet } from "@tanstack/react-router";
import type { ReactElement } from "react";

function RootLayout(): ReactElement {
  return <Outlet />;
}

export const Route = createRootRoute({ component: RootLayout });
