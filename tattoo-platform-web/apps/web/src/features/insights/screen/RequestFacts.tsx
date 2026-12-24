import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { formatNumber, plural } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";

import { replyTime } from "./requestRows.ts";
import type { InsightsRequests } from "./requestsQuery.ts";

const FACT = "flex flex-wrap items-center justify-between gap-x-6 gap-y-1 py-3";
const VALUE = "text-xl font-semibold tabular-nums";
const NOTE = "text-sm text-muted-foreground";

/** The time to the first reply, and how many replies it is drawn from: a median of one says little. */
function ReplyTime({ minutes, replies }: { minutes: number | undefined; replies: number }): ReactElement {
  if (minutes === undefined) {
    return <dd className="text-base text-muted-foreground">{m.insights_requests_reply_none()}</dd>;
  }
  return (
    <>
      <dd className={VALUE}>{replyTime(minutes)}</dd>
      <dd className={`w-full ${NOTE}`}>
        {plural(
          replies,
          () => m.insights_requests_reply_one(),
          () => m.insights_requests_reply_many({ count: formatNumber(replies) }),
        )}
      </dd>
    </>
  );
}

/** What the artist can act on: who still waits for an answer, and how long an answer takes. */
function RequestFacts({ requests }: { requests: InsightsRequests }): ReactElement {
  return (
    <dl className="divide-y divide-border border-y border-border">
      <div className={FACT}>
        <dt className="text-base">{m.insights_requests_waiting()}</dt>
        <dd className={VALUE}>{formatNumber(requests.waiting)}</dd>
        {requests.waiting > 0 ? (
          <dd className="w-full">
            <Link
              to="/app/intakes"
              className="inline-flex min-h-11 items-center font-medium text-primary-text underline underline-offset-4"
            >
              {m.insights_requests_waiting_open()}
            </Link>
          </dd>
        ) : undefined}
      </div>
      <div className={FACT}>
        <dt className="text-base">{m.insights_requests_reply()}</dt>
        <ReplyTime minutes={requests.medianReplyMinutes} replies={requests.replies} />
      </div>
    </dl>
  );
}

export { RequestFacts };
