import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { portfolioFailureMessage, postsQuery } from "@/features/portfolio/portfolioQueries.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { newestPublished } from "./newestPublished.ts";
import { PostTile } from "./PostTile.tsx";

const SKELETON_TILES = ["a", "b", "c", "d", "e", "f"] as const;
const GRID = "grid grid-cols-3 gap-2 sm:grid-cols-6";

function SkeletonTiles(): ReactElement {
  return (
    <div aria-busy="true">
      <output className="sr-only">{m.common_loading()}</output>
      <ul aria-hidden="true" className={GRID}>
        {SKELETON_TILES.map((key) => (
          <li key={key} className="aspect-square rounded-sm bg-muted motion-safe:animate-pulse" />
        ))}
      </ul>
    </div>
  );
}

/** The six newest published posts, or why there are none. */
function PostStrip({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const posts = useQuery({ ...postsQuery(studioSlug), select: newestPublished });
  useRecheckWhenLost(posts.error);
  if (posts.isError) {
    // A studio switched in another tab is said once, by the console's notice.
    return isStudioSwitch(posts.error) ? undefined : (
      <ErrorNote>{portfolioFailureMessage(posts.error, m.portfolio_failed)}</ErrorNote>
    );
  }
  if (posts.isPending) {
    return <SkeletonTiles />;
  }
  if (posts.data.length === 0) {
    return <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.portfolio_empty()}</p>;
  }
  return (
    <ul className={GRID}>
      {posts.data.map((post) => (
        <li key={post.id}>
          <PostTile post={post} />
        </li>
      ))}
    </ul>
  );
}

export { PostStrip };
