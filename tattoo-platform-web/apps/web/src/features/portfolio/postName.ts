import { m } from "@/paraglide/messages.js";

import type { Post } from "./portfolioQueries.ts";

/** A post's name: the title, else the caption's first line, else "Sem título". */
function postName(post: Post): string {
  const title = post.title?.trim() ?? "";
  if (title !== "") {
    return title;
  }
  const firstLine = post.caption.split("\n").find((line) => line.trim() !== "");
  return firstLine?.trim() ?? m.portfolio_untitled();
}

export { postName };
