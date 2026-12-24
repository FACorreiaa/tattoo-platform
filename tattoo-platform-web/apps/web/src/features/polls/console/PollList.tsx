import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { StatusBadge } from "@/ui/StatusBadge.tsx";

import { PollLoadState } from "./PollLoadState.tsx";
import type { Poll } from "./pollQueries.ts";
import { pollsQuery } from "./pollQueries.ts";
import { stateBadge, stateLabel } from "./pollState.ts";

/** The question's link covers the whole row, so a tap anywhere opens the poll. */
function PollRow({ poll }: { poll: Poll }): ReactElement {
  const params = useMemo(() => ({ pollId: poll.id }), [poll.id]);
  return (
    <li className="group relative flex min-h-14 flex-wrap items-center justify-between gap-3 py-4 transition-colors duration-fast ease-out hover:bg-card">
      <Link
        to="/app/polls/$pollId"
        params={params}
        className="min-w-0 flex-1 self-start text-base font-semibold break-words text-foreground group-hover:text-primary-text after:absolute after:inset-0"
      >
        {poll.question}
      </Link>
      <StatusBadge state={stateBadge(poll.state)}>{stateLabel(poll.state)}</StatusBadge>
    </li>
  );
}

/** The studio's polls, newest first: the question, linking to its page, and its state. */
function PollList({ studioSlug }: { studioSlug: string }): ReactElement {
  const polls = useQuery(pollsQuery(studioSlug));
  if (polls.isPending || polls.isError) {
    return <PollLoadState isPending={polls.isPending} error={polls.error} failed={m.polls_failed} />;
  }
  if (polls.data.length === 0) {
    return <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.polls_empty()}</p>;
  }
  return (
    <ul className="divide-y divide-border border-y border-border">
      {polls.data.map((poll) => (
        <PollRow key={poll.id} poll={poll} />
      ))}
    </ul>
  );
}

export { PollList };
