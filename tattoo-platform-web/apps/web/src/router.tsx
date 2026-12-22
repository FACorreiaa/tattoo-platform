import { createRouter, lazyRouteComponent } from "@tanstack/react-router";

import { NotFoundPage } from "./features/public/NotFoundPage.tsx";
import { routeTree } from "./routeTree.gen.ts";
import { stringifySearch } from "./searchParams.ts";

// The router's type is inferred from the route tree. Spelling it as the `Router` class instead trips
// typescript/no-unsafe-class-instance-assignment, because `createRouter` is not its constructor.
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types
function createAppRouter() {
  return createRouter({
    routeTree,
    stringifySearch,
    defaultPreload: "intent",
    defaultNotFoundComponent: NotFoundPage,
    // Lazy: its retry is a React Aria button, which public pages should not pay for up front.
    defaultErrorComponent: lazyRouteComponent(() => import("./features/public/ErrorPage.tsx"), "ErrorPage"),
  });
}

type AppRouter = ReturnType<typeof createAppRouter>;

declare module "@tanstack/react-router" {
  interface Register {
    router: AppRouter;
  }
}

export type { AppRouter };
export { createAppRouter };
