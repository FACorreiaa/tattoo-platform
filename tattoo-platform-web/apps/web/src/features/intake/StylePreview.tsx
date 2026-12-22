import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useId, useMemo } from "react";

import { Skeleton } from "@/components/ui/skeleton.tsx";
import type { PublicPost } from "@/features/studio/loadStudio.ts";
import { m } from "@/paraglide/messages.js";

import type { PublicIntake } from "./decline.ts";
import { useStyleWork } from "./useStyleWork.ts";

/** "Ver o portfólio": the studio's page, in a tab of its own so that the form stays. */
function PortfolioLink({ slug }: { slug: string }): ReactElement {
  const params = useMemo(() => ({ slug }), [slug]);
  return (
    <Link
      to="/$slug"
      params={params}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex min-h-11 items-center rounded-sm text-base text-primary-text underline decoration-1 underline-offset-4"
    >
      {m.intake_style_portfolio()} <span className="sr-only">{m.intake_style_new_tab()}</span>
    </Link>
  );
}

/** The shapes of three pictures on their way. */
function Loading(): ReactElement {
  return (
    <div aria-hidden="true" className="-mx-4 flex h-full gap-2 overflow-hidden px-4 py-1 sm:-mx-1 sm:px-1">
      <Skeleton className="w-40 shrink-0 rounded-sm" />
      <Skeleton className="w-40 shrink-0 rounded-sm" />
      <Skeleton className="w-40 shrink-0 rounded-sm" />
    </div>
  );
}

/** What is said about the work: read out always, and shown when there are no pictures to say it. */
function statusOf(kind: "failed" | "loading" | "ready", posts: readonly PublicPost[]): string {
  if (kind === "loading") {
    return m.common_loading();
  }
  if (kind === "failed") {
    return m.intake_style_failed();
  }
  return posts.length === 0 ? m.intake_style_empty() : m.studio_gallery_shown({ count: String(posts.length) });
}

const NO_POSTS: readonly PublicPost[] = [];

interface StylePreviewProps {
  slug: string;
  style: PublicIntake["styles"][number];
}

/**
 * The studio's latest work in the style the visitor is looking at. Its place is as tall whatever there is to
 * show, so the buttons below never move while it loads.
 */
function StylePreview({ slug, style }: StylePreviewProps): ReactElement {
  const titleId = useId();
  const work = useStyleWork(slug, style.id);
  const posts = work.kind === "ready" ? work.posts : NO_POSTS;
  const isTold = work.kind === "failed" || (work.kind === "ready" && posts.length === 0);
  return (
    <section aria-labelledby={titleId} className="flex flex-col gap-2">
      <h2 id={titleId} className="text-sm font-medium wrap-anywhere text-muted-foreground">
        {m.intake_style_work({ style: style.name })}
      </h2>
      <div
        className={
          isTold
            ? "flex h-60 flex-col items-center justify-center gap-2 rounded-md border border-border p-4 text-center"
            : "h-60"
        }
      >
        <output className={isTold ? "text-base text-muted-foreground" : "sr-only"}>{statusOf(work.kind, posts)}</output>
        {work.kind === "loading" && <Loading />}
        {work.kind === "failed" && <PortfolioLink slug={slug} />}
        {work.kind === "ready" && posts.length > 0 && <work.Posts slug={slug} posts={posts} />}
      </div>
    </section>
  );
}

export { StylePreview };
