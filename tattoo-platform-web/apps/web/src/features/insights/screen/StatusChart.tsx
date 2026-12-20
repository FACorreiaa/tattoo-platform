import type { ReactElement, ReactNode } from "react";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";

import { ChartContainer, ChartTooltip, ChartTooltipContent } from "@/components/ui/chart.tsx";
import { ENGAGEMENT_LABELS } from "@/features/insights/insightsQueries.ts";
import { formatNumber } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";

import type { MonthRow, StatusKey } from "./statusChartData.ts";
import { STATUS_CHART_CONFIG, STATUS_SERIES } from "./statusChartData.ts";

// The one file that draws with Recharts. Only the lazy `/app/insights` chunk may import it
// (`components/ui/chart.tsx`; `tools/check-bundle.ts`).

/** Each series' fill: the variable `ChartStyle` defines from the config, per chart. */
const FILL = {
  new: "var(--color-new)",
  active: "var(--color-active)",
  fading: "var(--color-fading)",
  lost: "var(--color-lost)",
} as const satisfies Record<StatusKey, string>;

/** The legend's swatches: the same contract colours as utilities. */
const SWATCH = {
  new: "bg-chart-4",
  active: "bg-chart-1",
  fading: "bg-chart-3",
  lost: "bg-chart-2",
} as const satisfies Record<StatusKey, string>;

const MARGIN = { top: 8, right: 0, bottom: 0, left: 0 };
const Y_AXIS_WIDTH = 32;
const TICK_GAP = 8;
/** A line of the page's surface between segments, so neighbours never touch. */
const SEGMENT_GAP = 2;

function isStatus(name: unknown): name is StatusKey {
  return STATUS_SERIES.some((status) => status === name);
}

interface StatusValueProps {
  status: StatusKey;
  value: number;
}

/** One line of the tooltip: the status's colour and name, and its count in the app's locale. */
function StatusValue({ status, value }: StatusValueProps): ReactElement {
  return (
    <>
      <span aria-hidden="true" className={`h-2.5 w-2.5 shrink-0 rounded-sm ${SWATCH[status]}`} />
      <span className="flex flex-1 items-center justify-between gap-4 leading-none">
        <span className="text-muted-foreground">{ENGAGEMENT_LABELS[status]()}</span>
        <span className="font-medium text-popover-foreground tabular-nums">{formatNumber(value)}</span>
      </span>
    </>
  );
}

/**
 * The vendored tooltip prints numbers with the browser's locale unless it is given a formatter: this
 * one prints them in the app's (Paraglide's), whatever the browser speaks.
 */
function tooltipValue(value: unknown, name: unknown): ReactNode {
  return isStatus(name) && typeof value === "number" ? <StatusValue status={name} value={value} /> : undefined;
}

function isRow(value: unknown): value is { name: string } {
  return typeof value === "object" && value !== null && "name" in value && typeof value.name === "string";
}

/** The tooltip's heading: the month in full, from the hovered row. */
function tooltipMonth(_label: unknown, payload: readonly { payload?: unknown }[]): ReactNode {
  const row = payload[0]?.payload;
  return isRow(row) ? row.name : undefined;
}

function axisCount(value: unknown): string {
  return typeof value === "number" ? formatNumber(value) : "";
}

const TOOLTIP = <ChartTooltipContent formatter={tooltipValue} labelFormatter={tooltipMonth} />;

/** The four statuses in words beside their colours, in stacking order: colour is never the only signal. */
function Legend(): ReactElement {
  return (
    <ul aria-label={m.insights_col_status()} className="flex flex-wrap gap-x-4 gap-y-2 text-sm text-muted-foreground">
      {STATUS_SERIES.map((status) => (
        <li key={status} className="flex items-center gap-2">
          <span aria-hidden="true" className={`h-3 w-3 shrink-0 rounded-sm ${SWATCH[status]}`} />
          {ENGAGEMENT_LABELS[status]()}
        </li>
      ))}
    </ul>
  );
}

/**
 * Clients by status in each month, stacked. To assistive technology it is a labelled figure with its
 * legend, and the drawing itself is hidden: the numbers are in the table beside it (`MonthNumbers`). The series are fixed and in a fixed order, so the
 * vendored tooltip's index keys stay stable, and nothing animates: the bars are there at once.
 */
function StatusChart({ rows }: { rows: MonthRow[] }): ReactElement {
  return (
    <figure aria-label={m.insights_chart_label()} className="flex flex-col gap-4">
      <div aria-hidden="true">
        <ChartContainer config={STATUS_CHART_CONFIG} className="aspect-video w-full">
          <BarChart data={rows} margin={MARGIN} accessibilityLayer={false}>
            <CartesianGrid vertical={false} />
            <XAxis dataKey="label" tickLine={false} axisLine={false} minTickGap={TICK_GAP} />
            <YAxis
              allowDecimals={false}
              tickLine={false}
              axisLine={false}
              width={Y_AXIS_WIDTH}
              tickFormatter={axisCount}
            />
            <ChartTooltip content={TOOLTIP} />
            {STATUS_SERIES.map((status) => (
              <Bar
                key={status}
                dataKey={status}
                stackId="status"
                fill={FILL[status]}
                stroke="var(--background)"
                strokeWidth={SEGMENT_GAP}
                isAnimationActive={false}
              />
            ))}
          </BarChart>
        </ChartContainer>
      </div>
      <Legend />
    </figure>
  );
}

export type { StatusValueProps };
export { StatusChart, StatusValue };
