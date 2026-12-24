import type { ReactElement } from "react";

import { formatNumber } from "@/features/vip/vipFormat.ts";
import { cn } from "@/lib/cn.ts";
import { m } from "@/paraglide/messages.js";

import type { Campaign } from "./campaignQueries.ts";

type Counts = Campaign["counts"];

const ROWS: readonly { key: keyof Counts; label: () => string }[] = [
  { key: "queued", label: () => m.campaign_counts_queued() },
  { key: "sent", label: () => m.campaign_counts_sent() },
  { key: "skipped", label: () => m.campaign_counts_skipped() },
  { key: "failed", label: () => m.campaign_counts_failed() },
];

/** How many of a campaign's messages were sent, and how many are queued, skipped or failed when any are. */
function CampaignCounts({ counts, dense = false }: { counts: Counts; dense?: boolean }): ReactElement {
  return (
    <dl className={cn("flex flex-wrap gap-x-6 gap-y-2", dense ? "text-sm" : "text-base")}>
      {ROWS.filter(({ key }) => key === "sent" || counts[key] > 0).map(({ key, label }) => (
        <div key={key} className={cn("flex gap-2", dense ? "" : "flex-col")}>
          <dt className="text-muted-foreground">{label()}</dt>
          <dd className={cn("tabular-nums", dense ? "text-muted-foreground" : "text-xl font-semibold")}>
            {formatNumber(counts[key])}
          </dd>
        </div>
      ))}
    </dl>
  );
}

export { CampaignCounts };
