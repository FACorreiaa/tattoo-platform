import type { ReactElement } from "react";

import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table.tsx";
import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";

import { MoreRows } from "./MoreRows.tsx";
import type { RequestRow } from "./requestRows.ts";
import { useFirstRows } from "./useFirstRows.ts";

/**
 * Three numbers and a name fit a 360 px phone only without the space before the numbers, with small headings, and
 * with a name that may break anywhere: a studio writes its own style names.
 */
const NUMBER = "ps-0 text-end tabular-nums";
const NUMBER_HEAD = "ps-0 text-end max-sm:text-xs";

interface RequestsTableProps {
  /** The id of the heading. */
  id: string;
  title: string;
  /** The first column's heading: what the requests are split by. */
  subject: string;
  rows: readonly RequestRow[];
}

/** The requests split one way: received, answered and booked in each row, the rest behind "Ver mais". */
function RequestsTable({ id, title, subject, rows }: RequestsTableProps): ReactElement {
  const { shown, hasMore, isOpen, toggle } = useFirstRows(rows);
  return (
    <section aria-labelledby={id} className="flex flex-col gap-2">
      <h3 id={id} className="text-base font-semibold">
        {title}
      </h3>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{subject}</TableHead>
            <TableHead className={NUMBER_HEAD}>{m.insights_col_received()}</TableHead>
            <TableHead className={NUMBER_HEAD}>{m.insights_col_answered()}</TableHead>
            <TableHead className={NUMBER_HEAD}>{m.insights_col_booked()}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {shown.map((row) => (
            <TableRow key={row.key}>
              <TableCell className="wrap-anywhere whitespace-normal">{row.name}</TableCell>
              <TableCell className={NUMBER}>{formatNumber(row.counts.received)}</TableCell>
              <TableCell className={NUMBER}>{formatNumber(row.counts.answered)}</TableCell>
              <TableCell className={NUMBER}>{formatNumber(row.counts.booked)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {hasMore ? <MoreRows isOpen={isOpen} onToggle={toggle} headingId={id} /> : undefined}
    </section>
  );
}

export type { RequestsTableProps };
export { RequestsTable };
