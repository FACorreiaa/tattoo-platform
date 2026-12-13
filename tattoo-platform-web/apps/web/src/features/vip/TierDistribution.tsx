import { useQuery } from "@tanstack/react-query";
import type { CSSProperties, ReactElement } from "react";
import { useMemo } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { cn } from "@/lib/cn.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { TierBadge } from "./TierBadge.tsx";
import { formatNumber } from "./vipFormat.ts";
import type { VipDistribution } from "./vipQueries.ts";
import { distributionQuery, vipFailureMessage } from "./vipQueries.ts";

const PERCENT = 100;

/**
 * Each rank's bar fill. Tier colours are for badges and this chart only (DESIGN.md section 3); Black
 * carries the badge's `line-strong` border, or it would vanish on `canvas`.
 */
const BAR_BY_RANK: Readonly<Record<number, string>> = {
  1: "bg-tier-bronze",
  2: "bg-tier-silver",
  3: "bg-tier-gold",
  4: "border border-line-strong bg-tier-black",
};

function Bar({ count, max, rank }: { count: number; max: number; rank: number }): ReactElement {
  const width = useMemo<CSSProperties>(
    () => ({ width: `${max === 0 ? 0 : Math.round((count / max) * PERCENT)}%` }),
    [count, max],
  );
  return (
    <div className="h-3 w-full">
      <div
        data-testid="tier-bar"
        style={width}
        // An empty bar draws nothing, not even Black's border.
        className={cn("h-full rounded-sm", BAR_BY_RANK[rank] ?? "bg-surface-overlay", count === 0 && "invisible")}
      />
    </div>
  );
}

/** The bars, for the eye only: the table below says the same to a screen reader. */
function Bars({ distribution }: { distribution: VipDistribution }): ReactElement {
  const max = Math.max(0, ...distribution.tiers.map(({ count }) => count));
  return (
    <div aria-hidden="true" className="flex flex-col gap-4">
      {distribution.tiers.map(({ tier, count }) => (
        <div key={tier.rank} className="flex flex-col gap-2">
          <div className="flex items-center justify-between gap-4">
            <TierBadge tier={tier} />
            <span className="text-base text-fg tabular-nums">{formatNumber(count)}</span>
          </div>
          <Bar count={count} max={max} rank={tier.rank} />
        </div>
      ))}
      <p className="text-sm text-fg-muted tabular-nums">
        {m.distribution_untiered_line({ count: formatNumber(distribution.untiered) })}
      </p>
    </div>
  );
}

/** The same counts as an accessible table, visually hidden: the bars are what the eye reads. */
function CountsTable({ distribution }: { distribution: VipDistribution }): ReactElement {
  return (
    <table className="sr-only">
      <caption>{m.distribution_caption()}</caption>
      <thead>
        <tr>
          <th scope="col">{m.distribution_tier_header()}</th>
          <th scope="col">{m.distribution_count_header()}</th>
        </tr>
      </thead>
      <tbody>
        {distribution.tiers.map(({ tier, count }) => (
          <tr key={tier.rank}>
            <th scope="row">{tier.name}</th>
            <td>{formatNumber(count)}</td>
          </tr>
        ))}
        <tr>
          <th scope="row">{m.distribution_untiered()}</th>
          <td>{formatNumber(distribution.untiered)}</td>
        </tr>
      </tbody>
    </table>
  );
}

/**
 * How many clients hold each tier: a row per tier with its badge, a bar in the tier's colour whose width
 * is its share of the largest count, and the count; then the clients with no tier. No chart library.
 */
function TierDistribution({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const distribution = useQuery(distributionQuery(studioSlug));
  if (distribution.isPending) {
    return (
      <div aria-busy="true">
        <output className="sr-only">{m.common_loading()}</output>
        <span aria-hidden="true" className="block h-32 w-full rounded-sm bg-surface-raised motion-safe:animate-pulse" />
      </div>
    );
  }
  if (distribution.isError) {
    return isStudioSwitch(distribution.error) ? undefined : (
      <ErrorNote>{vipFailureMessage(distribution.error, () => m.distribution_failed())}</ErrorNote>
    );
  }
  return (
    <div className="max-w-(--container-prose)">
      <Bars distribution={distribution.data} />
      <CountsTable distribution={distribution.data} />
    </div>
  );
}

export { TierDistribution };
