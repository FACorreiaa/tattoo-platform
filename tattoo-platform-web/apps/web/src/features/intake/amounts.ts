import { getLocale } from "@/paraglide/runtime.js";

const CENTS_PER_EURO = 100;
const MIN_CM = 1;
const MAX_CM = 200;
/** A comma or a point, whichever the visitor's keyboard has; zeros past the first decimal say nothing. */
const CM = /^\d{1,3}(?:[.,]\d0*)?$/u;
const THOUSANDS = /^\d{1,3}(?:[.,]\d{3})+$/u;
const EUROS = /^\d{1,7}$/u;
/** The chips without a studio minimum start at 100 €. */
const DEFAULT_STEP_CENTS = 10_000;
/** A chip's amount in cents, as the draft holds it. */
const CENTS = /^[1-9]\d{0,7}$/u;
const DOUBLE = 2;
const QUADRUPLE = 4;

/** A size in centimetres as typed, "12,5" or "12.5": 1 to 200 with at most one decimal, else undefined. */
function parseCm(text: string): number | undefined {
  const typed = text.trim();
  if (!CM.test(typed)) {
    return undefined;
  }
  const cm = Number(typed.replace(",", "."));
  return cm >= MIN_CM && cm <= MAX_CM ? cm : undefined;
}

/** Whole euros as typed, thousands separators allowed, in cents; undefined when it is not an amount. */
function parseEuros(text: string): number | undefined {
  const typed = text.replace(/€\s*$/u, "").replaceAll(/\s/gu, "");
  const digits = THOUSANDS.test(typed) ? typed.replaceAll(/[.,]/gu, "") : typed;
  const euros = EUROS.test(digits) ? Number(digits) : 0;
  return euros === 0 ? undefined : euros * CENTS_PER_EURO;
}

/**
 * The amounts the budget chips offer, in cents, smallest first: the studio's `own`, or without any its minimum
 * once, twice and four times.
 */
function budgetSteps(minimumCents: number, own: readonly number[]): readonly number[] {
  if (own.length > 0) {
    return own;
  }
  const first = minimumCents === 0 ? DEFAULT_STEP_CENTS : minimumCents;
  return [first, first * DOUBLE, first * QUADRUPLE];
}

/** The amount of the chip the visitor chose, in cents; undefined when their answer is not one. */
function chosenCents(budget: string): number | undefined {
  return CENTS.test(budget) ? Number(budget) : undefined;
}

/** An amount in the visitor's language, without ",00" when it is whole euros. */
function formatCents(cents: number): string {
  const digits = cents % CENTS_PER_EURO === 0 ? { minimumFractionDigits: 0, maximumFractionDigits: 0 } : {};
  return new Intl.NumberFormat(getLocale(), { style: "currency", currency: "EUR", ...digits }).format(
    cents / CENTS_PER_EURO,
  );
}

export { budgetSteps, chosenCents, formatCents, parseCm, parseEuros };
