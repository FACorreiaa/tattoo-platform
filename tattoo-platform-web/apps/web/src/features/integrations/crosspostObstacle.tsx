import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import type { Post } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";

import type { CrosspostView } from "./instagramQueries.ts";
import { INSTAGRAM_ID } from "./instagramQueries.ts";
import { LINK } from "./linkStyle.ts";
import { WarningNote } from "./WarningNote.tsx";

/** Why the post cannot be sent as things are; undefined when it can. */
function crosspostObstacle(post: Post, { connection, problem }: CrosspostView): ReactElement | undefined {
  if (connection.status !== "active") {
    return (
      <div className="flex flex-col gap-2 text-base">
        <p>{connection.status === "none" ? m.instagram_connect_first() : m.instagram_broken()}</p>
        <Link to="/app/studio" hash={INSTAGRAM_ID} className={LINK}>
          {connection.status === "none" ? m.instagram_connect() : m.instagram_reconnect()}
        </Link>
      </div>
    );
  }
  if (problem === undefined) {
    return undefined;
  }
  const number = post.media.findIndex(({ mediaId }) => mediaId === problem.mediaId) + 1;
  return (
    <WarningNote>
      <p>
        {problem.code === "aspect_mixed"
          ? m.instagram_problem_mixed({ number })
          : m.instagram_problem_shape({ number })}
      </p>
    </WarningNote>
  );
}

export { crosspostObstacle };
