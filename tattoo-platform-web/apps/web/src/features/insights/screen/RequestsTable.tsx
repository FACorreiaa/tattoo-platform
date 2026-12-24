import type { ReactElement } from "react";

import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table.tsx";
import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";

import { COUNT_CELL, COUNT_HEAD, NAME_CELL } from "./countCells.ts";
import { MoreRows } from "./MoreRows.tsx";
import type { RequestRow } from "./requestRows.ts";
import { useFirstRows } from "./useFirstRows.ts";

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
            <TableHead className={COUNT_HEAD}>{m.insights_col_received()}</TableHead>
            <TableHead className={COUNT_HEAD}>{m.insights_col_answered()}</TableHead>
            <TableHead className={COUNT_HEAD}>{m.insights_col_booked()}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {shown.map((row) => (
            <TableRow key={row.key}>
              <TableCell className={NAME_CELL}>{row.name}</TableCell>
              <TableCell className={COUNT_CELL}>{formatNumber(row.counts.received)}</TableCell>
              <TableCell className={COUNT_CELL}>{formatNumber(row.counts.answered)}</TableCell>
              <TableCell className={COUNT_CELL}>{formatNumber(row.counts.booked)}</TableCell>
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
