import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { formatAgo, formatFactor, formatNumber, plural } from "./vipFormat.ts";
import type { ScoreComponents } from "./vipQueries.ts";
import { scoreQuery, vipFailureMessage } from "./vipQueries.ts";

/** The API's weights (ScoreComponents in the contract); the messages print them in each formula. */
const POINTS_SESSION = 40;
const POINTS_BOOKING = 10;
const POINTS_SHOP = 15;
const POINTS_REFERRAL = 25;
const POINTS_REPLY = 2;

type Say = (inputs: { count: string; points: string }) => string;

interface Component {
  count: number;
  weight: number;
  one: Say;
  other: Say;
}

/** A counted component as its formula: `40 × 2 sessões = 80`, singular or plural; none for a count of zero. */
function formula({ count, weight, one, other }: Component): string | undefined {
  if (count === 0) {
    return undefined;
  }
  const inputs = { count: formatNumber(count), points: formatNumber(count * weight) };
  return plural(
    count,
    () => one(inputs),
    () => other(inputs),
  );
}

/** A line for each thing that gave points. */
function lines(parts: ScoreComponents): string[] {
  const all = [
    formula({
      count: parts.sessions,
      weight: POINTS_SESSION,
      one: m.score_sessions_one,
      other: m.score_sessions_other,
    }),
    parts.spendPoints === 0 ? undefined : m.score_spend({ points: formatNumber(parts.spendPoints) }),
    formula({
      count: parts.bookingsKept,
      weight: POINTS_BOOKING,
      one: m.score_bookings_one,
      other: m.score_bookings_other,
    }),
    formula({ count: parts.shopPurchases, weight: POINTS_SHOP, one: m.score_shop_one, other: m.score_shop_other }),
    formula({
      count: parts.referralsConverted,
      weight: POINTS_REFERRAL,
      one: m.score_referrals_one,
      other: m.score_referrals_other,
    }),
    formula({ count: parts.replies, weight: POINTS_REPLY, one: m.score_replies_one, other: m.score_replies_other }),
  ];
  return all.filter((line) => line !== undefined);
}

/** The recency factor in words: how long since the last activity, and what it multiplies by. */
function recencyLine(parts: ScoreComponents): string {
  return parts.lastActivity === null
    ? m.score_no_activity()
    : m.score_recency({ ago: formatAgo(parts.lastActivity), factor: formatFactor(parts.recency) });
}

/**
 * The formula lines in `muted-foreground`, the sum, the recency, and the total in `foreground` at weight 600.
 * With nothing scored there is no sum to show, and the recency line already names the 24 months.
 */
function Breakdown({ parts }: { parts: ScoreComponents }): ReactElement {
  const scored = lines(parts);
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-4">
      {scored.length === 0 ? undefined : (
        <ul className="flex flex-col gap-1 border-b border-border pb-4 text-base text-muted-foreground tabular-nums">
          {scored.map((line) => (
            <li key={line}>{line}</li>
          ))}
        </ul>
      )}
      <div className="flex flex-col gap-1 text-base tabular-nums">
        {scored.length === 0 ? undefined : (
          <p className="text-muted-foreground">{m.score_raw({ points: formatNumber(parts.raw) })}</p>
        )}
        <p className="text-muted-foreground">{recencyLine(parts)}</p>
        <p className="text-lg font-semibold text-foreground">{m.score_total({ score: formatNumber(parts.score) })}</p>
      </div>
      {parts.lastActivity === null ? undefined : <p className="text-sm text-subtle-foreground">{m.score_window()}</p>}
    </div>
  );
}

interface ScoreBreakdownProps {
  studioSlug: string;
  clientId: string;
}

/**
 * Staff only: what the client's score is made of, each component as its formula, then the recency
 * factor in words and the total. The caller never mounts it for a guest, so a guest never asks.
 */
function ScoreBreakdown({ studioSlug, clientId }: ScoreBreakdownProps): ReactElement | undefined {
  const score = useQuery(scoreQuery(studioSlug, clientId));
  if (score.isPending) {
    return (
      <div aria-busy="true" className="flex flex-col gap-2">
        <output className="sr-only">{m.common_loading()}</output>
        <span aria-hidden="true" className="h-4 w-64 rounded-sm bg-muted motion-safe:animate-pulse" />
        <span aria-hidden="true" className="h-4 w-56 rounded-sm bg-muted motion-safe:animate-pulse" />
      </div>
    );
  }
  if (score.isError) {
    return isStudioSwitch(score.error) ? undefined : (
      <ErrorNote>{vipFailureMessage(score.error, () => m.score_failed())}</ErrorNote>
    );
  }
  if (score.data.computedAt === null) {
    return <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.score_not_yet()}</p>;
  }
  return <Breakdown parts={score.data.components} />;
}

export type { ScoreBreakdownProps };
export { ScoreBreakdown };
