import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import type { PublicStudio, PublicStyle } from "./loadStudio.ts";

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

/** A 20 px, 1.5 px-stroke arrow pointing back, in `currentColor` (DESIGN.md section 7). */
function BackArrow(): ReactElement {
  return (
    <svg
      aria-hidden="true"
      className="size-5 shrink-0"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
      viewBox="0 0 20 20"
    >
      <path d="M16.25 10H3.75M8.75 5 3.75 10l5 5" />
    </svg>
  );
}

/** "Voltar a {studio}": a text link in the ink, 44 px tall. */
function BackToStudio({ studio }: { studio: Pick<PublicStudio, "name" | "slug"> }): ReactElement {
  const params = useMemo(() => ({ slug: studio.slug }), [studio.slug]);
  return (
    <Link
      to="/$slug"
      params={params}
      className="inline-flex min-h-11 items-center gap-2 self-start text-base text-primary-text underline decoration-1 underline-offset-4"
    >
      <BackArrow />
      {m.post_back({ studio: studio.name })}
    </Link>
  );
}

export { BackToStudio, PostTags };
