import { useCallback, useState } from "react";

import type { GallerySearch } from "./gallerySearch.ts";
import type { PublicPost, PublicPostList, PublicStyle } from "./loadStudio.ts";
import { loadPosts } from "./loadStudio.ts";

interface View {
  /** The loader's answer this view was last brought up to date with. */
  initial: PublicPostList | undefined;
  /** Changes with `initial`, so an answer that arrives for an earlier page is dropped. */
  version: number;
  posts: PublicPost[];
  /** Absent once the last page is shown. */
  cursor: string | undefined;
  /** The tags the posts shown are filtered by, as the API applied them. */
  applied: PublicStyle[];
  sort: GallerySearch["sort"];
  pending: boolean;
  moreFailed: boolean;
  /** The first post of the page just added, until it has taken focus. */
  focusId: string | undefined;
}

/**
 * `previous` with the loader's new answer. A failed one (`undefined`) keeps what was shown; a new first
 * page replaces it.
 */
function viewOf(initial: PublicPostList | undefined, sort: GallerySearch["sort"], previous?: View): View {
  const rest = {
    initial,
    version: (previous?.version ?? 0) + 1,
    pending: false,
    moreFailed: false,
    focusId: undefined,
  };
  if (initial === undefined) {
    return { posts: [], cursor: undefined, applied: [], sort, ...previous, ...rest };
  }
  return { posts: initial.items, cursor: initial.nextCursor, applied: initial.applied, sort, ...rest };
}

/** A page, or undefined when asking failed. The page is itself undefined for an unknown slug. */
async function tryLoad(slug: string, view: View): Promise<{ page: PublicPostList | undefined } | undefined> {
  const tag = view.applied.map(({ id }) => id);
  try {
    return {
      page: await loadPosts(slug, { cursor: view.cursor, tag: tag.length > 0 ? tag : undefined, sort: view.sort }),
    };
  } catch {
    return undefined;
  }
}

/** `view` after asking for its next page: added at its foot, or marked as failed. */
function withNextPage(view: View, answer: { page: PublicPostList | undefined } | undefined): View {
  if (answer === undefined) {
    return { ...view, pending: false, moreFailed: true };
  }
  const added = answer.page?.items ?? [];
  return {
    ...view,
    pending: false,
    posts: [...view.posts, ...added],
    cursor: answer.page?.nextCursor,
    focusId: added.find((post) => post.images.length > 0)?.id,
  };
}

interface GalleryPages extends Omit<View, "initial"> {
  /** The loader could not get the page the URL asks for; what was shown is still shown. */
  filterFailed: boolean;
  focused: () => void;
  loadMore: () => void;
}

/**
 * The posts shown so far and "Ver mais" (the next page after the cursor, added in place). A new answer
 * from the loader, which is a change of the URL's filter, starts again from its first page.
 */
function useGalleryPages(slug: string, initial: PublicPostList | undefined, sort: GallerySearch["sort"]): GalleryPages {
  const [view, setView] = useState(() => viewOf(initial, sort));
  // Adjusted while rendering, so the old filter's posts are never painted under the new one.
  if (view.initial !== initial) {
    setView(viewOf(initial, sort, view));
  }
  const loadMore = useCallback(() => {
    if (view.cursor === undefined) {
      return;
    }
    const { version } = view;
    setView((current) => ({ ...current, pending: true, moreFailed: false }));
    void (async () => {
      const answer = await tryLoad(slug, view);
      setView((current) => (current.version === version ? withNextPage(current, answer) : current));
    })();
  }, [slug, view]);
  const focused = useCallback(() => {
    setView((current) => ({ ...current, focusId: undefined }));
  }, []);
  return { ...view, filterFailed: view.initial === undefined, focused, loadMore };
}

export type { GalleryPages };
export { useGalleryPages };
