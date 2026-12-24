import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import type { Post } from "@/features/portfolio/portfolioQueries.ts";
import { smallestSource, srcSetOf } from "@/features/portfolio/portfolioQueries.ts";
import { postName } from "@/features/portfolio/postName.ts";

/** Three tiles across a phone, six across the content column from `sm` up (`container-page` is 72rem). */
const TILE_SIZES = "(min-width: 40rem) 12rem, 33vw";

/** One post of the home's strip: its first image, square, opening the post in the console. */
function PostTile({ post }: { post: Post }): ReactElement {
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

export { PostTile };
