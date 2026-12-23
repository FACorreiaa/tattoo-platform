import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import type { Poll } from "./pollQueries.ts";
import { formatClosesOn } from "./pollQueries.ts";
import { stateLabel } from "./pollState.ts";

/** The way back to the list, the poll's state, its question as the page's title, and an open poll's last day. */
function PollHeader({ poll }: { poll: Poll }): ReactElement {
  return (
    <>
      <div className="flex flex-wrap items-center gap-3">
        <Link to="/app/polls" className={linkButtonStyles("ghost")}>
          {m.poll_back()}
        </Link>
        <Badge>{stateLabel(poll.state)}</Badge>
      </div>
      <h1 id="polls-title" className={CONSOLE_TITLE}>
        {poll.question}
      </h1>
      {poll.state === "open" && poll.closesOn !== undefined ? (
        <p className="text-base text-muted-foreground">{m.poll_closes_on({ date: formatClosesOn(poll.closesOn) })}</p>
      ) : undefined}
    </>
  );
}

export { PollHeader };
