import { createRootRouteWithContext, Outlet } from "@tanstack/react-router";
import type { ReactElement } from "react";

function RootLayout(): ReactElement {
  return <Outlet />;
}

/** What loaders may ask the router that runs them. */
interface RouterContext {
  /** The path of the page on screen while the next one loads: where a navigation comes from. */
  shownPath?: () => string | undefined;
}

export const Route = createRootRouteWithContext<RouterContext>()({ component: RootLayout });
