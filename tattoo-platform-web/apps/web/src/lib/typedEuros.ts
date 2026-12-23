import { getLocale } from "@/paraglide/runtime.js";

import { CENTS_PER_EURO } from "./euros.ts";

const AMOUNT = /^(?<euros>0|[1-9]\d{0,6})(?:[.,](?<cents>\d{2}))?$/u;

/**
 * Euros as typed, in cents: "80", "80,50" or "80.50". Anything else is undefined rather than a guess ("1.250" is a
 * thousand to some and one euro to others). Read as two whole numbers, so nothing is rounded.
 */
function parseCents(text: string): number | undefined {
  const groups = AMOUNT.exec(text.trim())?.groups;
  if (groups === undefined) {
    return undefined;
  }
  return Number(groups["euros"]) * CENTS_PER_EURO + Number(groups["cents"] ?? "0");
}

/** `cents` as the owner would type them. */
function typedEuros(cents: number): string {
  const rest = cents % CENTS_PER_EURO;
  const euros = String((cents - rest) / CENTS_PER_EURO);
  const mark = getLocale() === "en" ? "." : ",";
  return rest === 0 ? euros : `${euros}${mark}${String(rest).padStart(2, "0")}`;
}

export { parseCents, typedEuros };
