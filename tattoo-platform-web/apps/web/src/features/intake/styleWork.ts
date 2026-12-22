import type { PublicPost } from "@/features/studio/loadStudio.ts";
import { apiClient } from "@/lib/api.ts";

/** The studio's posts in one style: at most six, newest first. */
interface StyleWork {
  posts: PublicPost[];
}

const MOST_POSTS = 6;

/**
 * The work to show for a style, from the public gallery's own filter; null when it could not be asked. The
 * API ignores a tag it does not know and lists everything: that is no work in this style.
 */
async function fetchStyleWork(slug: string, styleId: string): Promise<StyleWork | null> {
  try {
    const { data } = await apiClient.GET("/public/studios/{slug}/posts", {
      params: { path: { slug }, query: { tag: [styleId], limit: MOST_POSTS } },
    });
    if (data !== undefined) {
      return { posts: data.applied.some(({ id }) => id === styleId) ? data.items : [] };
    }
  } catch {
    // No answer, as with one that is not the list.
  }
  // oxlint-disable-next-line unicorn/no-null -- the plan's contract for "cannot tell"
  return null;
}

export type { StyleWork };
export { fetchStyleWork };
