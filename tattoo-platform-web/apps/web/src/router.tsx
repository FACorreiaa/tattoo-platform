import { createRouter, lazyRouteComponent } from "@tanstack/react-router";
import type { ParsedLocation, RouterHistory } from "@tanstack/react-router";

import { NotFoundPage } from "./features/public/NotFoundPage.tsx";
import { routeTree } from "./routeTree.gen.ts";
import { stringifySearch } from "./searchParams.ts";

/** The console and its pages: `/app` is a reserved slug, so no studio has it. */
const CONSOLE = /^\/app(?:\/|$)/iu;

/** Whether a navigation goes from the console to anywhere else. */
function leavesConsole({
  fromLocation,
  toLocation,
}: {
  fromLocation?: ParsedLocation;
  toLocation: ParsedLocation;
}): boolean {
  return fromLocation !== undefined && CONSOLE.test(fromLocation.pathname) && !CONSOLE.test(toLocation.pathname);
}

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
  // `/{slug}` keeps its answers for the way back from a post. The console is where they go out of date,
  // so leaving it drops them all, those its links preloaded included: before the next page loads, so it
  // cannot join a preload under way, and again as it shows, for one started in the meantime. Neither
  // touches the page being opened: it is not in the cache, and at the first its load has not begun.
  const forgetGalleries = (change: Parameters<typeof leavesConsole>[0]): void => {
    if (leavesConsole(change)) {
      router.clearCache({ filter: ({ routeId }) => routeId === "/$slug/" });
    }
  };
  router.subscribe("onBeforeLoad", forgetGalleries);
  router.subscribe("onLoad", forgetGalleries);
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
