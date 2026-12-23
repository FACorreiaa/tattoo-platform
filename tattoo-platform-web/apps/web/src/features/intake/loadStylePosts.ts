import type { StylePosts } from "./StylePosts.tsx";

/** The pictures' chunk: only a visitor who picks a style needs it. */
function loadStylePosts(): Promise<{ StylePosts: typeof StylePosts }> {
  return import("./StylePosts.tsx");
}

export { loadStylePosts };
