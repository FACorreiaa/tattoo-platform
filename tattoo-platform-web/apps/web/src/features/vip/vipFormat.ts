import { getLocale } from "@/paraglide/runtime.js";

const CENTS_PER_EURO = 100;
/** The API's ceiling for one event's value: 1 000 000 000 cents, ten million euros. */
const MAX_CENTS = 1_000_000_000;
const DAY_MS = 86_400_000;
const DAYS_IN_MONTH = 30.44;
const DAYS_IN_YEAR = 365.25;
const MONTH_FROM_DAYS = 30;
const YEAR_FROM_DAYS = 365;
const FACTOR_DIGITS = 2;
const GROUP_LENGTH = 3;

const DIGITS_AND_SEPARATORS = /^\d[\d.,]*$/u;
const SEPARATOR = /[.,]/gu;
const ALL_SPACE_AND_EURO = /[\s€]/gu;

/** True when `text` is digits in groups of three after a lead of one to three, all split by `separator`. */
function isGrouped(text: string, separator: string | undefined): boolean {
  const groups = separator === undefined ? [text] : text.split(separator);
  const [lead = "", ...rest] = groups;
  if (separator === undefined) {
    return /^\d+$/u.test(lead);
  }
  return /^\d{1,3}$/u.test(lead) && rest.every((group) => group.length === GROUP_LENGTH && /^\d+$/u.test(group));
}

/** The one separator `text` uses, undefined for none, or "mixed" when it uses both. */
function separatorOf(text: string): string | undefined {
  const found = new Set(text.match(SEPARATOR));
  if (found.size > 1) {
    return "mixed";
  }
  return [...found][0];
}

/**
 * Euros as typed, in cents, or undefined when it is not an amount from 0 to ten million. Locale-free:
 * the last `,` or `.` is the decimal mark when one or two digits follow it ("12,50", "12.50"); any other
 * is a thousands mark ("1.250,00", "1,250.00", "1 250"). Read as text, so no float rounding creeps in.
 */
function parseEuros(input: string): number | undefined {
  const text = input.replaceAll(ALL_SPACE_AND_EURO, "");
  if (!DIGITS_AND_SEPARATORS.test(text)) {
    return undefined;
  }
  const last = Math.max(text.lastIndexOf(","), text.lastIndexOf("."));
  const tail = last === -1 ? "" : text.slice(last + 1);
  const decimal = tail.length > 0 && tail.length < GROUP_LENGTH;
  const whole = decimal ? text.slice(0, last) : text;
  const grouping = separatorOf(whole);
  if (grouping === "mixed" || (decimal && grouping === text[last]) || !isGrouped(whole, grouping)) {
    return undefined;
  }
  const euros = Number(whole.replaceAll(SEPARATOR, ""));
  const cents = euros * CENTS_PER_EURO + (decimal ? Number(tail.padEnd(FACTOR_DIGITS, "0")) : 0);
  return cents <= MAX_CENTS ? cents : undefined;
}

/** Cents as euros in the active locale: `1 250,00 €`, `€1,250.00`. */
function formatEuros(cents: number): string {
  return new Intl.NumberFormat(getLocale(), { style: "currency", currency: "EUR" }).format(cents / CENTS_PER_EURO);
}

/** A whole number in the active locale. */
function formatNumber(value: number): string {
  return new Intl.NumberFormat(getLocale()).format(value);
}

/** The recency multiplier in the active locale, as few decimals as it needs: `0,75`, `1`. */
function formatFactor(value: number): string {
  return new Intl.NumberFormat(getLocale(), { maximumFractionDigits: FACTOR_DIGITS }).format(value);
}

/** A day in the active locale: `12 de março de 2026`. */
function formatDay(iso: string): string {
  const format = new Intl.DateTimeFormat(getLocale(), { day: "numeric", month: "long", year: "numeric" });
  return format.format(new Date(iso));
}

function startOfDay(time: number): number {
  const date = new Date(time);
  return new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
}

/**
 * How long ago `iso` was, in words and in the active locale: "hoje", "ontem", "há 12 dias", "há 3 meses",
 * "há 2 anos". Days are counted on the viewer's calendar; a time ahead of now reads as today.
 */
function formatAgo(iso: string, now: number = Date.now()): string {
  const say = new Intl.RelativeTimeFormat(getLocale(), { numeric: "auto" });
  const then = startOfDay(Date.parse(iso));
  const days = Math.max(0, Math.round((startOfDay(now) - then) / DAY_MS));
  if (days < MONTH_FROM_DAYS) {
    return say.format(-days, "day");
  }
  if (days < YEAR_FROM_DAYS) {
    const months = Math.max(1, Math.round(days / DAYS_IN_MONTH));
    return say.format(-months, "month");
  }
  const years = Math.max(1, Math.round(days / DAYS_IN_YEAR));
  return say.format(-years, "year");
}

/** `one` when the active locale counts `count` as one ("1 sessão"), `other` for the rest ("2 sessões"). */
function plural<Result>(count: number, one: () => Result, other: () => Result): Result {
  return new Intl.PluralRules(getLocale()).select(count) === "one" ? one() : other();
}

export { formatAgo, formatDay, formatEuros, formatFactor, formatNumber, parseEuros, plural };
