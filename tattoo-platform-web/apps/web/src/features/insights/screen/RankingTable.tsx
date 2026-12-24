import type { ReactElement } from "react";

import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table.tsx";
import { ENGAGEMENT_BADGES, ENGAGEMENT_LABELS } from "@/features/insights/insightsQueries.ts";
import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";
import { StatusBadge } from "@/ui/StatusBadge.tsx";

import { ClientCell } from "./ClientCell.tsx";
import type { EngagementItem } from "./overviewQueries.ts";

const NUMBER = "text-end tabular-nums";

/** A ranking of clients: who, where they stand in words, and their engagement points. */
function RankingTable({ items }: { items: readonly EngagementItem[] }): ReactElement {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{m.insights_col_client()}</TableHead>
          <TableHead>{m.insights_col_status()}</TableHead>
          <TableHead className="text-end">{m.insights_col_score()}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {items.map((item) => (
          <TableRow key={item.clientId}>
            <ClientCell item={item} />
            <TableCell className="whitespace-normal">
              <StatusBadge state={ENGAGEMENT_BADGES[item.status]}>{ENGAGEMENT_LABELS[item.status]()}</StatusBadge>
            </TableCell>
            <TableCell className={NUMBER}>{formatNumber(item.score)}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

export { RankingTable };
