import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import type { PublicImage, PublicPost } from "@/features/studio/loadStudio.ts";
import { StudioImage } from "@/features/studio/StudioImage.tsx";
import { m } from "@/paraglide/messages.js";

/** How tall the pictures are, in rem: the row's `h-60` without its `p-1`. */
const IMAGE_REM = 14.5;

/** One post's cover, uncropped: its shape is known before it loads, so the row does not move. */
function PostLink({ slug, postId, image }: { slug: string; postId: string; image: PublicImage }): ReactElement {
  const params = useMemo(() => ({ slug, postId }), [slug, postId]);
  return (
    // `relative` holds the hidden text inside the row, which would otherwise widen the page.
    <li className="relative shrink-0">
      <Link
        to="/$slug/p/$postId"
        params={params}
        // A tab of its own: the form stays where it is.
        target="_blank"
        rel="noopener noreferrer"
        className="block h-full rounded-sm"
      >
        <StudioImage
          image={image}
          sizes={`${Math.ceil((IMAGE_REM * image.width) / image.height)}rem`}
          load="lazy"
          className="h-full w-auto max-w-none rounded-sm bg-card"
        />{" "}
        <span className="sr-only">{m.intake_style_new_tab()}</span>
      </Link>
    </li>
  );
}

/** The studio's posts in a style, in a row to swipe through, each to its page. In its own chunk. */
function StylePosts({ slug, posts }: { slug: string; posts: readonly PublicPost[] }): ReactElement {
  return (
    // Edge to edge on a phone; from `sm` the padding is only the room a focus ring needs.
    <ul className="-mx-4 flex h-full gap-2 overflow-x-auto px-4 py-1 sm:-mx-1 sm:px-1">
      {posts.map(({ id, images, cover }) => {
        const image = images[cover] ?? images[0];
        return image === undefined ? undefined : <PostLink key={id} slug={slug} postId={id} image={image} />;
      })}
    </ul>
  );
}

export { StylePosts };
