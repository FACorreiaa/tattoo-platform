import { QueryClient } from "@tanstack/react-query";

const STALE_AFTER_MS = 30_000;

/**
 * The console's one cache. It lives at module scope in a module only `/app` imports, so it loads with
 * the console chunk, never on public pages, and survives `LocaleBoundary`'s remount on a locale change.
 */
const queryClient = new QueryClient({
  defaultOptions: { queries: { staleTime: STALE_AFTER_MS, retry: 1 }, mutations: { retry: false } },
});

export { queryClient };
