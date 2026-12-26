import type { ReactElement } from "react";
import { useCallback } from "react";

import type { Post } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { CrosspostForm } from "./CrosspostForm.tsx";
import { crosspostObstacle } from "./crosspostObstacle.tsx";
import type { CrosspostView } from "./instagramQueries.ts";
import type { SendToInstagram } from "./useSendToInstagram.ts";

interface CrosspostActionProps {
  post: Post;
  view: CrosspostView;
  sending: SendToInstagram;
  isOpen: boolean;
  onOpen: () => void;
  onCancel: () => void;
}

/** The way to send it, or why there is none; nothing for a post that is there or on its way. */
function CrosspostAction({
  post,
  view,
  sending,
  isOpen,
  onOpen,
  onCancel,
}: CrosspostActionProps): ReactElement | undefined {
  const { crosspost, connection, shape } = view;
  const { send, isPending, failure } = sending;
  const ask = useCallback(() => {
    send(post.caption);
  }, [post.caption, send]);
  if (crosspost !== undefined && crosspost.state !== "failed") {
    return undefined;
  }
  // Nobody knows whether it was published: asking about it makes no second post, whatever the post is like by now.
  if (crosspost?.errorCode === "check_instagram" && connection.status === "active") {
    return (
      <div className="flex flex-col items-start gap-4">
        {failure === undefined ? undefined : <ErrorNote>{failure}</ErrorNote>}
        <Button variant="secondary" isPending={isPending} onPress={ask}>
          {m.instagram_check()}
        </Button>
      </div>
    );
  }
  const why = crosspostObstacle(post, view);
  if (why !== undefined || shape === undefined) {
    return why;
  }
  if (!isOpen) {
    return (
      <Button variant="secondary" className="self-start" onPress={onOpen}>
        {m.instagram_publish()}
      </Button>
    );
  }
  return (
    <CrosspostForm
      post={post}
      shape={shape}
      username={connection.username}
      isPending={isPending}
      failure={failure}
      onSend={send}
      onCancel={onCancel}
    />
  );
}

export { CrosspostAction };
