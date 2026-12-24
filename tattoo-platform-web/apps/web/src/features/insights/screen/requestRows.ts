import { SOURCE_LABELS } from "@/features/clients/clientQueries.ts";
import { ZONE_LABELS } from "@/lib/intakeTerms.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import { monthNamer } from "./monthName.ts";
import type { InsightsRequests } from "./requestsQuery.ts";

interface RequestCounts {
  received: number;
  answered: number;
  booked: number;
}

/** A line of one of the section's tables: some of the requests, and what became of them. */
interface RequestRow {
  key: string;
  name: string;
  counts: RequestCounts;
}

const MINUTES_IN_HOUR = 60;
const HOURS_IN_DAY = 24;
/** Hours are told up to two days, days from there on. */
const DAYS_FROM_HOURS = 48;

/** The months newest first, back to the first one with a request: a new studio does not read a year of zeros. */
function monthRows(months: InsightsRequests["months"], locale: string = getLocale()): RequestRow[] {
  const name = monthNamer(locale, "long");
  const first = months.findIndex((month) => month.received > 0);
  return first === -1
    ? []
    : months
        .slice(first)
        .toReversed()
        .map((counts) => ({ key: counts.month, name: name(counts.month), counts }));
}

function sourceRows(sources: InsightsRequests["sources"]): RequestRow[] {
  return sources.map((counts) => ({
    key: counts.source ?? "",
    name: counts.source === undefined ? m.insights_requests_no_source() : SOURCE_LABELS[counts.source](),
    counts,
  }));
}

function styleRows(styles: InsightsRequests["styles"]): RequestRow[] {
  return styles.map((counts) => ({
    key: counts.styleId ?? "",
    name: counts.name ?? m.insights_requests_no_style(),
    counts,
  }));
}

function zoneRows(zones: InsightsRequests["zones"]): RequestRow[] {
  return zones.map((counts) => ({ key: counts.zone, name: ZONE_LABELS[counts.zone](), counts }));
}

/** A reply time in the largest unit that says something: "35 minutos", "5 horas", "3 dias". Never zero. */
function replyTime(minutes: number, locale: string = getLocale()): string {
  const say = (value: number, unit: "day" | "hour" | "minute"): string =>
    new Intl.NumberFormat(locale, { style: "unit", unit, unitDisplay: "long" }).format(value);
  const hours = Math.round(minutes / MINUTES_IN_HOUR);
  if (minutes < MINUTES_IN_HOUR) {
    return say(Math.max(1, minutes), "minute");
  }
  return hours < DAYS_FROM_HOURS ? say(hours, "hour") : say(Math.round(hours / HOURS_IN_DAY), "day");
}

/** Whether the section has a number to show. */
function hasRequests(requests: InsightsRequests): boolean {
  return requests.waiting > 0 || requests.months.some((month) => month.received > 0);
}

export type { RequestRow };
export { hasRequests, monthRows, replyTime, sourceRows, styleRows, zoneRows };
