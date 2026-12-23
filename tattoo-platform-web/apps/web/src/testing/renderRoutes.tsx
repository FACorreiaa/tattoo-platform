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

import { stringifySearch } from "@/searchParams.ts";

/** A page that waits for `loader` before it shows, as the ones that load their data do. */
interface LoadedPage {
  component: RouteComponent;
  loader: () => Promise<unknown>;
}

/** Path to the component shown there. */
type Pages = Readonly<Record<string, LoadedPage | RouteComponent>>;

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
  const children = Object.entries(pages).map(([path, page]) =>
    createRoute({ getParentRoute: () => root, path, ...("loader" in page ? page : { component: page }) }),
  );
  if (mode === "browser") {
    globalThis.history.replaceState(undefined, "", initial);
  }
  const history = mode === "browser" ? createBrowserHistory() : createMemoryHistory({ initialEntries: [initial] });
  const router = createRouter({ routeTree: root.addChildren(children), history, stringifySearch });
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

/** More pages under `/app` (`{ "/guests": Page }`), and the path to open at (`/app` by default). */
interface NestedOptions {
  more?: Readonly<Record<string, RouteComponent>>;
  initial?: string;
}

/**
 * Mounts `page` as the index of `layout` at `/app`, nested as the real route tree nests the console and
 * its pages, with memory history. The layout brings its own QueryClient (the console's does). Returns
 * the current path.
 */
function renderNested(
  layout: RouteComponent,
  page: RouteComponent,
  { more = {}, initial = "/app" }: NestedOptions = {},
): () => string {
  const root = createRootRoute({ component: Outlet });
  const parent = createRoute({ getParentRoute: () => root, path: "/app", component: layout });
  const index = createRoute({ getParentRoute: () => parent, path: "/", component: page });
  const others = Object.entries(more).map(([path, component]) =>
    createRoute({ getParentRoute: () => parent, path, component }),
  );
  const router = createRouter({
    routeTree: root.addChildren([parent.addChildren([index, ...others])]),
    history: createMemoryHistory({ initialEntries: [initial] }),
  });
  render(<RouterProvider router={router} />);
  return () => router.state.location.pathname;
}

export type { NestedOptions, Pages, RenderedRoutes };
export { renderNested, renderRoutes };
