import { getLocale } from "@/paraglide/runtime.js";

const CENTS_PER_EURO = 100;
/** The amounts without a studio minimum start at 100 €. */
const DEFAULT_STEP_CENTS = 10_000;
const DOUBLE = 2;
const QUADRUPLE = 4;

/**
 * The amounts the intake's budget chips offer, in cents, smallest first: the studio's `own`, or without any its
 * minimum once, twice and four times.
 */
function budgetSteps(minimumCents: number, own: readonly number[]): readonly number[] {
  if (own.length > 0) {
    return own;
  }
  const first = minimumCents === 0 ? DEFAULT_STEP_CENTS : minimumCents;
  return [first, first * DOUBLE, first * QUADRUPLE];
}

/** An amount in the page's language, without ",00" when it is whole euros. */
function formatCents(cents: number): string {
  const digits = cents % CENTS_PER_EURO === 0 ? { minimumFractionDigits: 0, maximumFractionDigits: 0 } : {};
  return new Intl.NumberFormat(getLocale(), { style: "currency", currency: "EUR", ...digits }).format(
    cents / CENTS_PER_EURO,
  );
}

export { budgetSteps, CENTS_PER_EURO, formatCents };
