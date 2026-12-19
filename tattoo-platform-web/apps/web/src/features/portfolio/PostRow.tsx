import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { formatDay } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";

import { UploadThumb } from "./MediaUploader.tsx";
import type { Post } from "./portfolioQueries.ts";
import { STATE_LABELS } from "./portfolioQueries.ts";

/** The row's name: the title, else the caption's first line, else "Sem título". */
function nameOf(post: Post): string {
  const title = post.title?.trim() ?? "";
  if (title !== "") {
    return title;
  }
  const firstLine = post.caption.split("\n").find((line) => line.trim() !== "");
  return firstLine?.trim() ?? m.portfolio_untitled();
}

/** One post: its first image, its name, the day it was first published, and its state. */
function PostRow({ post }: { post: Post }): ReactElement {
  const params = useMemo(() => ({ postId: post.id }), [post.id]);
  const [first] = post.media;
  const thumb = useMemo(
    () => ({
      id: first?.mediaId ?? post.id,
      state: "ready" as const,
      progress: 100,
      sources: first?.sources ?? [],
      width: first?.width,
      height: first?.height,
    }),
    [first, post.id],
  );
  return (
    <li>
      <Link
        to="/app/portfolio/$postId"
        params={params}
        className="group flex min-h-14 items-center gap-4 py-3 transition-colors duration-fast ease-out hover:bg-card"
      >
        <UploadThumb item={thumb} className="size-14" />
        <span className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="text-base font-semibold break-words text-foreground group-hover:text-primary-text">
            {nameOf(post)}
          </span>
          {post.publishedAt !== undefined && (
            <span className="text-sm text-muted-foreground">
              {m.portfolio_published_on({ date: formatDay(post.publishedAt) })}
            </span>
          )}
        </span>
        <Badge>{STATE_LABELS[post.state]()}</Badge>
      </Link>
    </li>
  );
}

export { PostRow };
