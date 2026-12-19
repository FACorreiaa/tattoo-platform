import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import type { Post } from "@/features/portfolio/portfolioQueries.ts";
import {
  portfolioFailureMessage,
  postsQuery,
  smallestSource,
  srcSetOf,
} from "@/features/portfolio/portfolioQueries.ts";
import { postName } from "@/features/portfolio/postName.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { newestPublished } from "./newestPublished.ts";

const SKELETON_TILES = ["a", "b", "c", "d", "e", "f"] as const;
/** Three tiles across a phone, six across the content column from `sm` up (`container-page` is 72rem). */
const TILE_SIZES = "(min-width: 40rem) 12rem, 33vw";
const GRID = "grid grid-cols-3 gap-2 sm:grid-cols-6";

function Tile({ post }: { post: Post }): ReactElement {
  const params = useMemo(() => ({ postId: post.id }), [post.id]);
  const [first] = post.media;
  const source = first === undefined ? undefined : smallestSource(first.sources);
  return (
    <Link
      to="/app/portfolio/$postId"
      params={params}
      className="block overflow-hidden rounded-sm bg-card transition-opacity duration-fast ease-out hover:opacity-90"
    >
      {first !== undefined && source !== undefined ? (
        <img
          src={source.url}
          srcSet={srcSetOf(first.sources)}
          sizes={TILE_SIZES}
          width={first.width ?? source.width}
          height={first.height ?? source.height}
          alt={postName(post)}
          loading="lazy"
          className="aspect-square w-full object-cover"
        />
      ) : (
        <span className="block aspect-square w-full">
          <span className="sr-only">{postName(post)}</span>
        </span>
      )}
    </Link>
  );
}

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

function Strip({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const posts = useQuery({ ...postsQuery(studioSlug), select: newestPublished });
  if (posts.isError) {
    // A studio switched in another tab is said once, by the console's notice; a lost session, by the
    // client list below, which rechecks it.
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
          <Tile post={post} />
        </li>
      ))}
    </ul>
  );
}

/**
 * The home's lead: the six newest published posts (a guest's, their own), each opening the post in the
 * console, and "Nova publicação", the home's one primary action. Nothing published yet: one sentence.
 */
function RecentPosts({ studioSlug }: { studioSlug: string }): ReactElement {
  return (
    <section aria-labelledby="recent-title" className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h2 id="recent-title" className="text-xl font-semibold">
          {m.home_recent_title()}
        </h2>
        <Link to="/app/portfolio/new" className={linkButtonStyles("primary")}>
          {m.portfolio_new()}
        </Link>
      </div>
      <Strip studioSlug={studioSlug} />
    </section>
  );
}

export { RecentPosts };
