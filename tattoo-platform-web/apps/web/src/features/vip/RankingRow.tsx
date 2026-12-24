import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import { TierBadge } from "./TierBadge.tsx";
import { formatAgo, formatNumber, plural } from "./vipFormat.ts";
import type { VipRankingEntry } from "./vipQueries.ts";

/** One place: the position, the client's name, score and last activity, the badge at the end. The name's link covers the row. */
function RankingRow({ entry }: { entry: VipRankingEntry }): ReactElement {
  const params = useMemo(() => ({ clientId: entry.client.id }), [entry.client.id]);
  const score = formatNumber(entry.score);
  const points = plural(
    entry.score,
    () => m.vip_points_one({ score }),
    () => m.vip_points_other({ score }),
  );
  const activity =
    entry.lastActivity === null ? m.vip_no_activity() : m.vip_last_activity({ ago: formatAgo(entry.lastActivity) });
  return (
    <li className="group relative flex min-h-14 items-center gap-4 py-3 transition-colors duration-fast ease-out hover:bg-card">
      <span className="w-6 shrink-0 text-right text-sm text-subtle-foreground tabular-nums">
        {formatNumber(entry.rank)}
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <Link
          to="/app/clients/$clientId"
          params={params}
          className="self-start text-base break-words text-foreground group-hover:text-primary-text after:absolute after:inset-0"
        >
          {entry.client.name}
        </Link>
        <span className="flex flex-wrap gap-x-4 text-sm text-muted-foreground tabular-nums">
          <span>{points}</span>
          <span>{activity}</span>
        </span>
      </div>
      <TierBadge tier={entry.tier} className="shrink-0" />
    </li>
  );
}

export { RankingRow };
