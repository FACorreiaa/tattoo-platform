import { useNavigate, useRouterState } from "@tanstack/react-router";
import { useCallback, useMemo } from "react";

import { validateGallerySearch } from "./gallerySearch.ts";

interface GalleryUrl {
  /** The tags of the newest URL, one still loading included. */
  tags: readonly string[];
  /** The gallery's URL changed, or is being loaded again, and the answer is not here yet. */
  loading: boolean;
  /** Navigates to the newest URL's tags as `next` changes them, so quick changes add up. */
  change: (next: (tags: string[]) => string[]) => void;
  /** Navigates to the gallery with no search at all. */
  clear: () => void;
}

/** The URL of `/{slug}` as the gallery reads and changes it. */
function useGalleryUrl(slug: string): GalleryUrl {
  const search = useRouterState({ select: (state) => state.location.search });
  // Opening a post loads too, but that is not the gallery's.
  const loading = useRouterState({
    select: (state) => state.isLoading && state.location.pathname === state.resolvedLocation?.pathname,
  });
  const tags = useMemo(() => validateGallerySearch(search).tag ?? [], [search]);
  const navigate = useNavigate();
  const change = useCallback(
    (next: (tags: string[]) => string[]) => {
      void navigate({
        to: "/$slug",
        params: { slug },
        resetScroll: false,
        // Given the newest location's search, a navigation still loading included.
        search: (previous) => {
          const newest = validateGallerySearch(previous);
          const tag = next(newest.tag ?? []);
          return { tag: tag.length > 0 ? tag : undefined, sort: newest.sort };
        },
      });
    },
    [navigate, slug],
  );
  const clear = useCallback(() => {
    void navigate({ to: "/$slug", params: { slug }, search: {}, resetScroll: false });
  }, [navigate, slug]);
  return { tags, loading, change, clear };
}

export type { GalleryUrl };
export { useGalleryUrl };
