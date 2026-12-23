import type { components } from "@tp/api-client";

import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

type Rule = components["schemas"]["AgendaRule"];

const DAYS = 7;
const MAX_RANGES = 4;
const MINUTES_PER_HOUR = 60;
const MINUTES_PER_DAY = 1440;
const CLOCK_DIGITS = 2;
/** 1 January 2024 was a Monday. */
const YEAR_FROM_MONDAY = 2024;
/** What a closed day opens with: the fields then only need adjusting. */
const FIRST_START = "10:00";
const FIRST_END = "19:00";

/** An opening as it is typed; `end` "00:00" is the end of the day. */
interface RangeDraft {
  key: string;
  start: string;
  end: string;
}

/** The ranges of each weekday, Monday first. */
type WeekDraft = readonly (readonly RangeDraft[])[];

/** Minutes from midnight as a time input has them; the end of the day is "00:00". */
function clock(minutes: number): string {
  const rest = minutes % MINUTES_PER_HOUR;
  const hours = ((minutes - rest) % MINUTES_PER_DAY) / MINUTES_PER_HOUR;
  return `${String(hours).padStart(CLOCK_DIGITS, "0")}:${String(rest).padStart(CLOCK_DIGITS, "0")}`;
}

function minutesOf(time: string): number | undefined {
  const [hours = "", minutes = ""] = time.split(":");
  return hours === "" || minutes === "" ? undefined : Number(hours) * MINUTES_PER_HOUR + Number(minutes);
}

/** The weekday `index` places after Monday in the page's language, with a capital: it heads its row. */
function weekdayName(index: number): string {
  const format = new Intl.DateTimeFormat(getLocale(), { weekday: "long", timeZone: "UTC" });
  const name = format.format(Date.UTC(YEAR_FROM_MONDAY, 0, index + 1));
  return name.charAt(0).toLocaleUpperCase(getLocale()) + name.slice(1);
}

function newRange(start: string, end: string): RangeDraft {
  return { key: crypto.randomUUID(), start, end };
}

/** A new range for a day that has `day`: usual hours when it was closed, blank after that. */
function nextRange(day: readonly RangeDraft[]): RangeDraft {
  return day.length === 0 ? newRange(FIRST_START, FIRST_END) : newRange("", "");
}

function weekOf(rules: readonly Rule[]): WeekDraft {
  return Array.from({ length: DAYS }, (_unused, index) =>
    rules
      .filter(({ weekday }) => weekday === index + 1)
      .map(({ startMin, endMin }) => newRange(clock(startMin), clock(endMin))),
  );
}

interface Opening {
  key: string;
  startMin: number;
  endMin: number;
}

/** One range in minutes, or what is wrong with it alone. */
function openingOf({ key, start, end }: RangeDraft): Opening | string {
  const startMin = minutesOf(start);
  const endMin = minutesOf(end);
  if (startMin === undefined || endMin === undefined) {
    return m.agenda_error_range_blank();
  }
  const opening = { key, startMin, endMin: endMin === 0 ? MINUTES_PER_DAY : endMin };
  return opening.endMin > startMin ? opening : m.agenda_error_range_order();
}

/** What is wrong with the ranges of one day, by range: each alone, then the ones that start inside another. */
function checkDay(day: readonly RangeDraft[]): { errors: Record<string, string>; openings: Opening[] } {
  const errors: Record<string, string> = {};
  const openings: Opening[] = [];
  for (const range of day) {
    const opening = openingOf(range);
    if (typeof opening === "string") {
      errors[range.key] = opening;
    } else {
      openings.push(opening);
    }
  }
  openings.sort((one, other) => one.startMin - other.startMin);
  let end = 0;
  for (const opening of openings) {
    if (opening.startMin < end) {
      errors[opening.key] = m.agenda_error_range_overlap();
    }
    end = Math.max(end, opening.endMin);
  }
  return { errors, openings };
}

/** The API's rules for a week (`cleanWeek` in internal/features/agenda/availability.go), said on each range. */
function checkWeek(week: WeekDraft): { errors: Record<string, string>; rules: Rule[] } {
  const days = week.map((day) => checkDay(day));
  return {
    errors: Object.fromEntries(days.flatMap(({ errors }) => Object.entries(errors))),
    rules: days.flatMap(({ openings }, index) =>
      openings.map(({ startMin, endMin }) => ({ weekday: index + 1, startMin, endMin })),
    ),
  };
}

export type { RangeDraft, Rule, WeekDraft };
export { checkWeek, clock, MAX_RANGES, nextRange, weekdayName, weekOf };
