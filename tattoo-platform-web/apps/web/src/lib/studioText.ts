import { getLocale } from "@/paraglide/runtime.js";

import { formatInStudio } from "./studioTime.ts";

const MINUTES_PER_HOUR = 60;

/** The hour in the studio, to be read: "09:00", or "9:00 AM" in English, which writes no zero before it. */
function clockTime(iso: string, timeZone: string): string {
  const locale = getLocale();
  return formatInStudio(iso, timeZone, locale, { hour: locale === "en" ? "numeric" : "2-digit", minute: "2-digit" });
}

function yearOf(day: string): string {
  return day.slice(0, "2027".length);
}

/** Midnight UTC of a calendar day, to be formatted in UTC: no zone can shift it. */
function atMidnight(day: string): Date {
  return new Date(`${day}T00:00:00Z`);
}

const FULL_DAY = { weekday: "long", day: "numeric", month: "long" } as const;
const SHORT_DAY = { weekday: "short", day: "numeric", month: "short" } as const;

/** "segunda-feira, 4 de janeiro", or "segunda, 4/01" when `isShort`; with the year when it is not the studio's today's. */
function dayTitle(day: string, today: string, isShort = false): string {
  return new Intl.DateTimeFormat(getLocale(), {
    ...(isShort ? SHORT_DAY : FULL_DAY),
    ...(yearOf(day) === yearOf(today) ? {} : { year: "numeric" }),
    timeZone: "UTC",
  }).format(atMidnight(day));
}

function unit(value: number, name: "hour" | "minute"): string {
  return new Intl.NumberFormat(getLocale(), { style: "unit", unit: name, unitDisplay: "short" }).format(value);
}

/** Minutes in words of the page's language: "45 min", "2 h", "2 h 30 min". */
function formatDuration(minutes: number): string {
  const rest = minutes % MINUTES_PER_HOUR;
  const hours = (minutes - rest) / MINUTES_PER_HOUR;
  return [hours > 0 ? unit(hours, "hour") : "", rest > 0 ? unit(rest, "minute") : ""].filter(Boolean).join(" ");
}

export { atMidnight, clockTime, dayTitle, formatDuration, yearOf };
