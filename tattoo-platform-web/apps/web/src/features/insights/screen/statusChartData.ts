import { getLocale } from "@/paraglide/runtime.js";

import type { InsightsMonth, InsightsOverview } from "./overviewQueries.ts";

/**
 * The statuses a month counts, in the order a client moves through them, which is the order they stack
 * in, bottom to top, and are listed in. Constant: a series is never added from data.
 */
const STATUS_SERIES = ["new", "active", "fading", "lost"] as const;
type StatusKey = (typeof STATUS_SERIES)[number];

/**
 * The series' colours. The vendored `ChartStyle` writes these keys and colours into a `<style>` with
 * `dangerouslySetInnerHTML`, so both are constants: the keys are the four statuses and every colour is a
 * theme-contract variable (DESIGN.md §3, `chart-1`…`chart-5`), never a value from data. Neighbours in
 * the stack (gold, vermilion, silver, bronze) are the order of the contract's chart set whose adjacent
 * pairs are furthest apart, also for colour-blind readers; the words in the legend, the tooltip and the
 * table carry the meaning either way.
 */
const STATUS_CHART_CONFIG = {
  new: { color: "var(--chart-4)" },
  active: { color: "var(--chart-1)" },
  fading: { color: "var(--chart-3)" },
  lost: { color: "var(--chart-2)" },
} as const satisfies Record<StatusKey, { color: string }>;

/** One month of the chart and of its table. */
interface MonthRow extends Record<StatusKey, number> {
  /** The month as the API names it, `2026-12`: the row's key. */
  month: string;
  /** For the axis: `dez.`, `Dec`. */
  label: string;
  /** For the tooltip and the table: `dezembro de 2026`. */
  name: string;
  total: number;
}

const MONTH = /^(?<year>\d{4})-(?<month>0[1-9]|1[0-2])$/u;

/**
 * The first day of a `YYYY-MM` month, in UTC, or undefined when it is not one. Built from its parts and
 * formatted in UTC: `new Date("2026-01")` is midnight UTC, which is still December west of Greenwich.
 */
function firstDay(month: string): Date | undefined {
  const parts = MONTH.exec(month)?.groups;
  if (parts === undefined) {
    return undefined;
  }
  return new Date(Date.UTC(Number(parts["year"]), Number(parts["month"]) - 1, 1));
}

/** The API's months as chart rows, in its order (oldest first), named in `locale`. */
function monthRows(months: readonly InsightsMonth[], locale: string = getLocale()): MonthRow[] {
  const short = new Intl.DateTimeFormat(locale, { month: "short", timeZone: "UTC" });
  const long = new Intl.DateTimeFormat(locale, { month: "long", year: "numeric", timeZone: "UTC" });
  return months.map((entry) => {
    const day = firstDay(entry.month);
    return {
      month: entry.month,
      label: day === undefined ? entry.month : short.format(day),
      name: day === undefined ? entry.month : long.format(day),
      new: entry.new,
      active: entry.active,
      fading: entry.fading,
      lost: entry.lost,
      total: entry.new + entry.active + entry.fading + entry.lost,
    };
  });
}

/**
 * Whether the studio has anything to show. The API always sends twelve months, all zero for a studio
 * nobody has visited, so the test is on the counts, not on the length.
 */
function hasActivity(overview: InsightsOverview): boolean {
  const counted = overview.months.some((month) => month.new + month.active + month.fading + month.lost > 0);
  return counted || overview.topStyles.length > 0 || overview.topPosts.length > 0;
}

export type { MonthRow, StatusKey };
export { hasActivity, monthRows, STATUS_CHART_CONFIG, STATUS_SERIES };
