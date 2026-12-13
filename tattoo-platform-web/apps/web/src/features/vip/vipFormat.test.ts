import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";

import { formatAgo, formatEuros, parseEuros } from "./vipFormat.ts";

const DAY_MS = 86_400_000;
const NOW = Date.parse("2026-12-13T12:00:00Z");

describe(parseEuros, () => {
  it.each([
    ["12,50", 1250],
    ["12.50", 1250],
    ["12,5", 1250],
    ["12", 1200],
    ["0", 0],
    ["400", 40_000],
    ["1 250,00", 125_000],
    ["1 250,00", 125_000],
    ["1.250,00", 125_000],
    ["1,250.00", 125_000],
    ["1.250", 125_000],
    ["12,50 €", 1250],
    ["€12.50", 1250],
    ["10000000", 1_000_000_000],
  ])("reads %j as %i cents", (text, cents) => {
    expect(parseEuros(text)).toBe(cents);
  });

  it.each(["", "  ", "abc", "-5", "12,345,6", "1,2,3", "12,", "10000000,01", "1e3"])("refuses %j", (text) => {
    expect(parseEuros(text)).toBeUndefined();
  });
});

describe(formatEuros, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    localStorage.clear();
  });

  it("prints cents as euros in the active locale", () => {
    const expected = new Intl.NumberFormat("pt-PT", { style: "currency", currency: "EUR" }).format(1250.5);

    expect(formatEuros(125_050)).toBe(expected);
  });
});

describe(formatAgo, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    localStorage.clear();
  });

  const say = new Intl.RelativeTimeFormat("pt-PT", { numeric: "auto" });

  it.each<{ label: string; daysAgo: number; value: number; unit: Intl.RelativeTimeFormatUnit }>([
    { label: "today", daysAgo: 0, value: 0, unit: "day" },
    { label: "yesterday", daysAgo: 1, value: -1, unit: "day" },
    { label: "days", daysAgo: 12, value: -12, unit: "day" },
    { label: "months", daysAgo: 100, value: -3, unit: "month" },
    { label: "years", daysAgo: 800, value: -2, unit: "year" },
  ])("says $label in the active locale", ({ daysAgo, value, unit }) => {
    const iso = new Date(NOW - daysAgo * DAY_MS).toISOString();

    expect(formatAgo(iso, NOW)).toBe(say.format(value, unit));
  });
});
