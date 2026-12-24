import { CENTS_PER_EURO } from "@/lib/euros.ts";
import { getLocale } from "@/paraglide/runtime.js";

import type { IntakeAnswers } from "./answers.ts";

const MIN_CM = 1;
const MAX_CM = 200;
/** A comma or a point, whichever the visitor's keyboard has; zeros past the first decimal say nothing. */
const CM = /^\d{1,3}(?:[.,]\d0*)?$/u;
const THOUSANDS = /^\d{1,3}(?:[.,]\d{3})+$/u;
const EUROS = /^\d{1,7}$/u;
/** A chip's amount in cents, as the draft holds it. */
const CENTS = /^[1-9]\d{0,7}$/u;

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

/** The amount of the chip the visitor chose, in cents; undefined when their answer is not one. */
function chosenCents(budget: string): number | undefined {
  return CENTS.test(budget) ? Number(budget) : undefined;
}

function cmText(text: string): string {
  const size = parseCm(text);
  return size === undefined ? "" : new Intl.NumberFormat(getLocale()).format(size);
}

/** The tattoo's size as the visitor reads it; empty without one. */
function sizeOf({ widthCm, heightCm }: IntakeAnswers): string {
  const sides = [cmText(widthCm), cmText(heightCm)].filter((side) => side !== "");
  return sides.length === 0 ? "" : `${sides.join(" × ")} cm`;
}

export { chosenCents, parseCm, parseEuros, sizeOf };
