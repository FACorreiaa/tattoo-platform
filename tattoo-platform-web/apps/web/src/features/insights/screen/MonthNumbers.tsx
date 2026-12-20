import type { ReactElement } from "react";

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible.tsx";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table.tsx";
import { ENGAGEMENT_LABELS } from "@/features/insights/insightsQueries.ts";
import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { MonthRow } from "./statusChartData.ts";
import { STATUS_SERIES } from "./statusChartData.ts";

const NUMBER = "text-end tabular-nums";

/**
 * The chart's numbers as a table, behind "Ver os números": what a screen reader gets for the chart, and
 * what anyone gets who cannot tell two of its colours apart.
 */
function MonthNumbers({ rows }: { rows: MonthRow[] }): ReactElement {
  return (
    <Collapsible className="flex flex-col items-start gap-3">
      <CollapsibleTrigger asChild>
        <Button variant="ghost">{m.insights_chart_numbers()}</Button>
      </CollapsibleTrigger>
      <CollapsibleContent className="w-full">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{m.insights_col_month()}</TableHead>
              {STATUS_SERIES.map((status) => (
                <TableHead key={status} className="text-end whitespace-normal">
                  {ENGAGEMENT_LABELS[status]()}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((row) => (
              <TableRow key={row.month}>
                <TableCell className="whitespace-normal">{row.name}</TableCell>
                {STATUS_SERIES.map((status) => (
                  <TableCell key={status} className={NUMBER}>
                    {formatNumber(row[status])}
                  </TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CollapsibleContent>
    </Collapsible>
  );
}

export { MonthNumbers };
