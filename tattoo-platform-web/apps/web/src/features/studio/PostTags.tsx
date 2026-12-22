import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import type { PublicStyle } from "./loadStudio.ts";

/** A tag of the post: the studio's gallery filtered by it, 44 px tall. */
function TagLink({ slug, tag }: { slug: string; tag: PublicStyle }): ReactElement {
  const params = useMemo(() => ({ slug }), [slug]);
  const search = useMemo(() => ({ tag: [tag.id] }), [tag.id]);
  return (
    <Link
      to="/$slug"
      params={params}
      search={search}
      className="inline-flex min-h-11 min-w-11 items-center rounded-sm wrap-anywhere text-primary-text underline decoration-1 underline-offset-4"
    >
      {tag.name}
    </Link>
  );
}

/** The post's tags, each a way to more work like it. Nothing when it has none. */
function PostTags({ slug, tags }: { slug: string; tags: readonly PublicStyle[] }): ReactElement | undefined {
  if (tags.length === 0) {
    return undefined;
  }
  return (
    <ul aria-label={m.post_styles_public()} className="flex flex-wrap gap-x-4 text-sm">
      {tags.map((tag) => (
        <li key={tag.id} className="max-w-full">
          <TagLink slug={slug} tag={tag} />
        </li>
      ))}
    </ul>
  );
}

export { PostTags };
