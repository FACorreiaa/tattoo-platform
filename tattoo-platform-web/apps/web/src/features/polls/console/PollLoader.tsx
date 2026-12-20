import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { PollLoadState } from "./PollLoadState.tsx";
import { pollsQuery } from "./pollQueries.ts";
import { PollView } from "./PollView.tsx";

/** The poll with this id among the studio's (the API has no read of one poll): loading, missing, or its page. */
function PollLoader({ studioSlug, pollId }: { studioSlug: string; pollId: string }): ReactElement {
  const polls = useQuery(pollsQuery(studioSlug));
  if (polls.isPending || polls.isError) {
    return <PollLoadState isPending={polls.isPending} error={polls.error} failed={m.polls_failed} />;
  }
  const poll = polls.data.find(({ id }) => id === pollId);
  if (poll === undefined) {
    return (
      <div className="flex flex-col items-start gap-4">
        <ErrorNote>{m.poll_error_not_found()}</ErrorNote>
        <Link to="/app/polls" className={linkButtonStyles("ghost")}>
          {m.poll_back()}
        </Link>
      </div>
    );
  }
  return <PollView studioSlug={studioSlug} poll={poll} />;
}

export { PollLoader };
