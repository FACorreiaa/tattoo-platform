import type { ReactElement, ReactNode } from "react";

import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table.tsx";
import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";

import { MoreRows } from "./MoreRows.tsx";
import type { FirstRows } from "./useFirstRows.ts";

const SECTION_TITLE = "text-xl font-semibold";
const NUMBER = "text-end tabular-nums";

/** What a style and a post are both counted by. */
interface Views {
  clients: number;
  attributedViews: number;
  anonymousViews: number;
}

function ViewCells({ views }: { views: Views }): ReactElement {
  return (
    <>
      <TableCell className={NUMBER}>{formatNumber(views.clients)}</TableCell>
      <TableCell className={NUMBER}>{formatNumber(views.attributedViews)}</TableCell>
      <TableCell className={NUMBER}>{formatNumber(views.anonymousViews)}</TableCell>
    </>
  );
}

interface ViewsTableProps {
  /** The first column's heading: what is counted. */
  subject: string;
  children: ReactNode;
}

/** Clients, their attributed views and the anonymous views, apart, for each row. */
function ViewsTable({ subject, children }: ViewsTableProps): ReactElement {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{subject}</TableHead>
          <TableHead className="text-end">{m.insights_col_clients()}</TableHead>
          <TableHead className="text-end">{m.insights_col_attributed()}</TableHead>
          <TableHead className="text-end">{m.insights_col_anonymous()}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>{children}</TableBody>
    </Table>
  );
}

interface TopSectionProps {
  id: string;
  title: string;
  lead: string;
  rows: FirstRows<unknown>;
  children: ReactNode;
}

/** A list of what people look at: its title, what it counts, its first rows, and the rest behind "Ver mais". */
function TopSection({ id, title, lead, rows, children }: TopSectionProps): ReactElement {
  const { hasMore, isOpen, toggle } = rows;
  return (
    <section aria-labelledby={id} className="flex flex-col gap-4">
      <div className="flex max-w-(--container-prose) flex-col gap-2">
        <h2 id={id} className={SECTION_TITLE}>
          {title}
        </h2>
        <p className="text-base text-muted-foreground">{lead}</p>
      </div>
      {children}
      {hasMore ? <MoreRows isOpen={isOpen} onToggle={toggle} headingId={id} /> : undefined}
    </section>
  );
}

export type { TopSectionProps, Views, ViewsTableProps };
export { TopSection, ViewCells, ViewsTable };
