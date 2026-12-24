import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { BackToPolls } from "./BackToPolls.tsx";
import type { Poll } from "./pollQueries.ts";
import { formatClosesOn } from "./pollQueries.ts";
import { stateLabel } from "./pollState.ts";

/** The way back to the list, the poll's question as the page's title, its state, and an open poll's last day. */
function PollHeader({ poll }: { poll: Poll }): ReactElement {
  return (
    <>
      <BackToPolls />
      <div className="flex flex-col gap-3">
        <h1 id="polls-title" className={CONSOLE_TITLE}>
          {poll.question}
        </h1>
        <div className="flex flex-wrap items-center gap-3">
          <Badge>{stateLabel(poll.state)}</Badge>
          {poll.state === "open" && poll.closesOn !== undefined ? (
            <p className="text-base text-muted-foreground">
              {m.poll_closes_on({ date: formatClosesOn(poll.closesOn) })}
            </p>
          ) : undefined}
        </div>
      </div>
    </>
  );
}

export { PollHeader };
