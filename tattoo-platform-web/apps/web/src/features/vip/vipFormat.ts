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

const EURO_SIGN = /€/gu;
const ANY_SPACE = /\s/gu;

/** The decimal mark in each app locale; the other mark (or a space) groups thousands. */
function decimalMark(locale: string): "," | "." {
  return locale === "en" ? "." : ",";
}

function escaped(mark: string): string {
  return mark === "." ? String.raw`\.` : mark;
}

/**
 * An amount: the integer part either plain (`0`, or digits not starting with 0) or grouped in threes
 * after a lead of 1 to 3 digits not starting with 0; then, optionally, the decimal mark and 1 or 2 digits.
 */
function amountPattern(decimal: string, group: string): RegExp {
  const [dec, grp] = [escaped(decimal), escaped(group)];
  return new RegExp(String.raw`^(?<whole>0|[1-9]\d*|[1-9]\d{0,2}(?:${grp}\d{3})+)(?:${dec}(?<cents>\d{1,2}))?$`, "u");
}

/**
 * Euros as typed, in cents, or undefined when it is not an amount from 0 to ten million. The decimal
 * mark is the locale's (`,` in pt-PT and es, `.` in en) and takes at most two digits, so "12,555" is
 * refused rather than read as twelve thousand. The other mark, or a space, groups thousands only in
 * well-formed groups of three ("1.250,50", "1 250,50", "1,250.50"). Read as text: no float rounding.
 */
function parseEuros(input: string, locale: string = getLocale()): number | undefined {
  const decimal = decimalMark(locale);
  const group = decimal === "," ? "." : ",";
  const text = input.replaceAll(EURO_SIGN, "").trim().replaceAll(ANY_SPACE, group);
  const match = amountPattern(decimal, group).exec(text);
  if (match?.groups === undefined) {
    return undefined;
  }
  const { whole = "", cents = "" } = match.groups;
  const total = Number(whole.replaceAll(group, "")) * CENTS_PER_EURO + Number(cents.padEnd(FACTOR_DIGITS, "0"));
  return total <= MAX_CENTS ? total : undefined;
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
