import { getLocale } from "@/paraglide/runtime.js";

import { monthNamer } from "./monthName.ts";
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
 * theme-contract variable (DESIGN.md §3, `chart-1`…`chart-5`), never a value from data. In Studio
 * Ink they are one blue that gets fainter from new to lost, as the client's attention does; the words in
 * the legend, the tooltip and the table carry the meaning either way.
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

/** The API's months as chart rows, in its order (oldest first), named in `locale`. */
function monthRows(months: readonly InsightsMonth[], locale: string = getLocale()): MonthRow[] {
  const label = monthNamer(locale, "short");
  const name = monthNamer(locale, "long");
  return months.map((entry) => ({
    month: entry.month,
    label: label(entry.month),
    name: name(entry.month),
    new: entry.new,
    active: entry.active,
    fading: entry.fading,
    lost: entry.lost,
    total: entry.new + entry.active + entry.fading + entry.lost,
  }));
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
