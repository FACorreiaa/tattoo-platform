import { useEffect, useState } from "react";

import type { PublicPost } from "@/features/studio/loadStudio.ts";

import { loadStylePosts } from "./loadStylePosts.ts";
import type { StylePosts } from "./StylePosts.tsx";
import { fetchStyleWork } from "./styleWork.ts";

/** What there is to show for a style: nothing yet, nothing that could be asked for, or its posts. */
type WorkState =
  | { kind: "loading" }
  | { kind: "failed" }
  | { kind: "ready"; posts: readonly PublicPost[]; Posts: typeof StylePosts };

/** The posts and the code that shows them, at once. A chunk that does not arrive is work that cannot be shown. */
async function load(slug: string, styleId: string): Promise<WorkState> {
  try {
    const [work, { StylePosts: Posts }] = await Promise.all([fetchStyleWork(slug, styleId), loadStylePosts()]);
    if (work !== null) {
      // A post whose images are not ready has none to show.
      return { kind: "ready", posts: work.posts.filter(({ images }) => images.length > 0), Posts };
    }
  } catch {
    // The chunk did not arrive.
  }
  return { kind: "failed" };
}

/** The studio's work in the style `styleId`. An answer about another style is never shown for it. */
function useStyleWork(slug: string, styleId: string): WorkState {
  const [answer, setAnswer] = useState<{ styleId: string; state: WorkState }>();
  useEffect(() => {
    let live = true;
    const ask = async (): Promise<void> => {
      const state = await load(slug, styleId);
      if (live) {
        setAnswer({ styleId, state });
      }
    };
    void ask();
    return () => {
      live = false;
    };
  }, [slug, styleId]);
  return answer?.styleId === styleId ? answer.state : { kind: "loading" };
}

export { useStyleWork };
