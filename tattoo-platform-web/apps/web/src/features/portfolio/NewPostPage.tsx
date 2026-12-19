import { useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { BackToPortfolio } from "./BackToPortfolio.tsx";
import { rememberCreated } from "./createdNote.ts";
import { PortfolioGate } from "./PortfolioGate.tsx";
import type { PostEditorProps } from "./PostEditor.tsx";
import { PostEditor } from "./PostEditor.tsx";

function NewPost(): ReactElement {
  const { studio } = useActiveSession();
  const navigate = useNavigate();
  useDocumentTitle(`${m.portfolio_new()} · ${studio.name}`);
  const created = useCallback<NonNullable<PostEditorProps["onCreated"]>>(
    (post, note) => {
      rememberCreated(post.id, note);
      void navigate({ to: "/app/portfolio/$postId", params: { postId: post.id }, replace: true });
    },
    [navigate],
  );
  return (
    <section aria-labelledby="post-title" className="flex flex-col gap-8">
      <BackToPortfolio />
      <h1 id="post-title" className={CONSOLE_TITLE}>
        {m.portfolio_new()}
      </h1>
      <PostEditor studioSlug={studio.slug} onCreated={created} />
    </section>
  );
}

/** `/app/portfolio/new`: an empty editor; once saved, the post moves to its own address. */
function NewPostPage(): ReactElement {
  return (
    <PortfolioGate>
      <NewPost />
    </PortfolioGate>
  );
}

export { NewPostPage };
