import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useRef, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import type { Post } from "@/features/portfolio/portfolioQueries.ts";
import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import { m } from "@/paraglide/messages.js";

import { CrosspostAction } from "./CrosspostAction.tsx";
import { CrosspostOutcome } from "./CrosspostOutcome.tsx";
import type { CrosspostView } from "./instagramQueries.ts";
import { crosspostQuery } from "./instagramQueries.ts";
import { useSendToInstagram } from "./useSendToInstagram.ts";

const TITLE_ID = "crosspost-title";

/** Whether there is anything to say: the studio has an Instagram, and the post can go there or already did. */
function hasPanel(post: Post, { connection, crosspost }: CrosspostView): boolean {
  const isThere =
    crosspost !== undefined && (crosspost.state !== "failed" || crosspost.errorCode === "check_instagram");
  return connection.status !== "off" && (post.state === "published" || isThere);
}

/**
 * Under a saved post, the owner's alone: "Publicar no Instagram" opens a form in place, then what became of it. What
 * is sent is the post as it was saved. A read that fails says nothing: the page is about the post.
 */
function CrosspostPanel({ studioSlug, post }: { studioSlug: string; post: Post }): ReactElement | undefined {
  const isOwner = standing(useActiveSession()).role === "owner";
  const { data: view, error } = useQuery({
    ...crosspostQuery(studioSlug, post.id),
    enabled: isOwner && post.state !== "draft",
  });
  useRecheckWhenLost(error);
  const [isOpen, setIsOpen] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  // What was pressed goes away each time, so the heading takes the focus.
  const show = useCallback((next: boolean) => {
    setIsOpen(next);
    heading.current?.focus();
  }, []);
  const open = useCallback(() => {
    show(true);
  }, [show]);
  const close = useCallback(() => {
    show(false);
  }, [show]);
  const sending = useSendToInstagram(studioSlug, post.id, close);
  if (!isOwner || view === undefined || !hasPanel(post, view)) {
    return undefined;
  }
  const { crosspost } = view;
  return (
    <section
      aria-labelledby={TITLE_ID}
      className="flex max-w-(--container-prose) flex-col gap-6 border-t border-border pt-8"
    >
      <h2 id={TITLE_ID} ref={heading} tabIndex={-1} className="scroll-mt-4 text-xl font-semibold">
        {m.instagram_title()}
      </h2>
      {/* Always there, so that what comes of it is announced, politely. Why it failed before goes while it is sent again. */}
      <output className="text-base empty:hidden">
        {crosspost === undefined || (isOpen && crosspost.state === "failed") ? undefined : (
          <CrosspostOutcome crosspost={crosspost} />
        )}
      </output>
      <CrosspostAction post={post} view={view} sending={sending} isOpen={isOpen} onOpen={open} onCancel={close} />
    </section>
  );
}

export { CrosspostPanel };
