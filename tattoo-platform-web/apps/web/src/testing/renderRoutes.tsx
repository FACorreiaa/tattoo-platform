import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { RouteComponent, RouterHistory } from "@tanstack/react-router";
import {
  createBrowserHistory,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from "@tanstack/react-router";
import { render } from "@testing-library/react";
import { StrictMode } from "react";

/** Path to the component shown there. */
type Pages = Readonly<Record<string, RouteComponent>>;

interface RenderedRoutes {
  /** The current path, read from the router. */
  pathname: () => string;
  history: RouterHistory;
  queryClient: QueryClient;
}

/**
 * Mounts `pages` in a real TanStack router under StrictMode, with a fresh QueryClient that never
 * retries. `"browser"` history reads and writes `window.location`, as the app does; `"memory"` starts at
 * `initial`. Call `history.destroy()` afterwards: browser history patches `window.history`.
 */
function renderRoutes(pages: Pages, initial: string, mode: "browser" | "memory" = "memory"): RenderedRoutes {
  const root = createRootRoute({ component: Outlet });
  const children = Object.entries(pages).map(([path, component]) =>
    createRoute({ getParentRoute: () => root, path, component }),
  );
  if (mode === "browser") {
    globalThis.history.replaceState(undefined, "", initial);
  }
  const history = mode === "browser" ? createBrowserHistory() : createMemoryHistory({ initialEntries: [initial] });
  const router = createRouter({ routeTree: root.addChildren(children), history });
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </StrictMode>,
  );
  return { pathname: () => router.state.location.pathname, history, queryClient };
}

/**
 * Mounts `page` as the index of `layout` at `/app`, nested as the real route tree nests the console and
 * its pages, with memory history. The layout brings its own QueryClient (the console's does).
 */
function renderNested(layout: RouteComponent, page: RouteComponent): void {
  const root = createRootRoute({ component: Outlet });
  const parent = createRoute({ getParentRoute: () => root, path: "/app", component: layout });
  const index = createRoute({ getParentRoute: () => parent, path: "/", component: page });
  const router = createRouter({
    routeTree: root.addChildren([parent.addChildren([index])]),
    history: createMemoryHistory({ initialEntries: ["/app"] }),
  });
  render(<RouterProvider router={router} />);
}

export type { Pages, RenderedRoutes };
export { renderNested, renderRoutes };
