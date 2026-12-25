import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useEffect, useMemo } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { CrosspostPanel } from "@/features/integrations/CrosspostPanel.tsx";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { createdNoteFor, forgetCreated } from "./createdNote.ts";
import { portfolioFailureMessage, postQuery } from "./portfolioQueries.ts";
import { PostEditor } from "./PostEditor.tsx";

/** The post in the editor once loaded, and Instagram under it; while it loads, "A carregar…"; if it cannot be, why. */
function PostLoader({ studioSlug, postId }: { studioSlug: string; postId: string }): ReactElement | undefined {
  const post = useQuery(postQuery(studioSlug, postId));
  useRecheckWhenLost(post.error);
  // Said once: read for the first render, cleared after it (a render may run twice).
  const initialNote = useMemo(() => createdNoteFor(postId), [postId]);
  useEffect(() => {
    forgetCreated();
  }, []);
  if (post.isError) {
    return isStudioSwitch(post.error) ? undefined : (
      <ErrorNote>{portfolioFailureMessage(post.error, m.post_load_failed)}</ErrorNote>
    );
  }
  if (post.isPending) {
    return <output className="text-base text-muted-foreground">{m.common_loading()}</output>;
  }
  return (
    <>
      <PostEditor key={post.data.id} studioSlug={studioSlug} post={post.data} initialNote={initialNote} />
      <CrosspostPanel key={`${post.data.id}-instagram`} studioSlug={studioSlug} post={post.data} />
    </>
  );
}

export { PostLoader };
