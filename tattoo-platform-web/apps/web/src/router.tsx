import { createRouter, lazyRouteComponent } from "@tanstack/react-router";
import type { RouterHistory } from "@tanstack/react-router";

import { NotFoundPage } from "./features/public/NotFoundPage.tsx";
import { routeTree } from "./routeTree.gen.ts";
import { stringifySearch } from "./searchParams.ts";

// The router's type is inferred from the route tree. Spelling it as the `Router` class instead trips
// typescript/no-unsafe-class-instance-assignment, because `createRouter` is not its constructor.
// oxlint-disable-next-line typescript/explicit-function-return-type, typescript/explicit-module-boundary-types
function createAppRouter(history?: RouterHistory) {
  // Filled once the router exists: its own options cannot read it.
  const shown: { path?: () => string | undefined } = {};
  const router = createRouter({
    routeTree,
    context: { shownPath: () => shown.path?.() },
    // Only tests give one; the app takes the browser's.
    ...(history && { history }),
    stringifySearch,
    defaultPreload: "intent",
    defaultNotFoundComponent: NotFoundPage,
    // Lazy: its retry is a React Aria button, which public pages should not pay for up front.
    defaultErrorComponent: lazyRouteComponent(() => import("./features/public/ErrorPage.tsx"), "ErrorPage"),
  });
  // Still the page being left while a loader runs: the router moves it on once the next one shows.
  shown.path = () => router.state.resolvedLocation?.pathname;
  return router;
}

type AppRouter = ReturnType<typeof createAppRouter>;

declare module "@tanstack/react-router" {
  interface Register {
    router: AppRouter;
  }
}

export type { AppRouter };
export { createAppRouter };
