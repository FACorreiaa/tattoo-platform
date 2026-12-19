import { useQuery } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { LoadState } from "@/features/campaigns/LoadState.tsx";
import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import type { Post } from "./portfolioQueries.ts";
import { postsQuery } from "./portfolioQueries.ts";
import { PostRow } from "./PostRow.tsx";

const SKELETON_WIDTHS = ["w-48", "w-40", "w-56"] as const;

function SkeletonRows(): ReactElement {
  return (
    <div aria-busy="true">
      <output className="sr-only">{m.common_loading()}</output>
      <ul aria-hidden="true" className="divide-y divide-border">
        {SKELETON_WIDTHS.map((width) => (
          <li key={width} className="flex min-h-14 items-center gap-4 py-3">
            <span className="size-14 rounded-sm bg-muted motion-safe:animate-pulse" />
            <span className={`h-4 rounded-sm bg-muted motion-safe:animate-pulse ${width}`} />
          </li>
        ))}
      </ul>
    </div>
  );
}

function NewPostLink(): ReactElement {
  return (
    <Link to="/app/portfolio/new" className={linkButtonStyles("primary")}>
      {m.portfolio_new()}
    </Link>
  );
}

/** The list, or what stands in for it: skeleton rows, why it failed, or the empty state. */
function PostsBody({ posts }: { posts: UseQueryResult<Post[], unknown> }): ReactElement {
  if (posts.isError) {
    return <LoadState isPending={false} error={posts.error} failed={m.portfolio_failed} />;
  }
  if (posts.isPending) {
    return <SkeletonRows />;
  }
  if (posts.data.length === 0) {
    return (
      <div className="flex flex-col items-start gap-4">
        <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.portfolio_empty()}</p>
        <NewPostLink />
      </div>
    );
  }
  return (
    <ul className="divide-y divide-border border-y border-border">
      {posts.data.map((post) => (
        <PostRow key={post.id} post={post} />
      ))}
    </ul>
  );
}

/**
 * The posts the member may see (a guest, their own), most recently changed first: the first image, the
 * title or the caption's first line, the state, and the day it was first published. Empty: one sentence
 * and one button; otherwise the button sits beside the title.
 */
function PortfolioList({ studioSlug }: { studioSlug: string }): ReactElement {
  const posts = useQuery(postsQuery(studioSlug));
  const hasPosts = posts.data !== undefined && posts.data.length > 0;
  return (
    <section aria-labelledby="portfolio-title" className="flex flex-col gap-8">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 id="portfolio-title" className={CONSOLE_TITLE}>
          {m.portfolio_title()}
        </h1>
        {hasPosts && <NewPostLink />}
      </div>
      <PostsBody posts={posts} />
    </section>
  );
}

export { PortfolioList };
