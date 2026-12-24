import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { StatusBadge } from "@/ui/StatusBadge.tsx";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { BackToPortfolio } from "./BackToPortfolio.tsx";
import { postQuery, STATE_LABELS, stateBadge } from "./portfolioQueries.ts";
import { PostLoader } from "./PostLoader.tsx";

/** `/app/portfolio/$postId`: the post in the editor, with its state beside the title. */
function EditPostPage({ postId }: { postId: string }): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.post_edit_title()} · ${studio.name}`);
  const post = useQuery(postQuery(studio.slug, postId));
  return (
    <section aria-labelledby="post-title" className="flex flex-col gap-8">
      <BackToPortfolio />
      <div className="flex flex-wrap items-center gap-4">
        <h1 id="post-title" className={CONSOLE_TITLE}>
          {m.post_edit_title()}
        </h1>
        {post.data !== undefined && (
          <StatusBadge state={stateBadge(post.data.state)}>{STATE_LABELS[post.data.state]()}</StatusBadge>
        )}
      </div>
      <PostLoader studioSlug={studio.slug} postId={postId} />
    </section>
  );
}

export { EditPostPage };
