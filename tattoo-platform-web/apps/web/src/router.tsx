import type { QueryClient } from "@tanstack/react-query";
import { createRouter } from "@tanstack/react-router";

import { routeTree } from "./routeTree.gen.ts";

/** What every route's loader and component can reach through the router context. */
interface RouterContext {
  queryClient: QueryClient;
}

// The router's type is inferred from the route tree. Spelling it as the `Router` class instead trips
// typescript/no-unsafe-class-instance-assignment, because `createRouter` is not its constructor.
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types
function createAppRouter(queryClient: QueryClient) {
  return createRouter({ routeTree, context: { queryClient }, defaultPreload: "intent" });
}

type AppRouter = ReturnType<typeof createAppRouter>;

declare module "@tanstack/react-router" {
  interface Register {
    router: AppRouter;
  }
}

export type { AppRouter, RouterContext };
export { createAppRouter };
