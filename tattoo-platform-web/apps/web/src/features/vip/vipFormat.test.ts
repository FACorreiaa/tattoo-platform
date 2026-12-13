import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";

import { formatAgo, formatEuros, parseEuros } from "./vipFormat.ts";

const DAY_MS = 86_400_000;
const NOW = Date.parse("2026-12-13T12:00:00Z");

describe(parseEuros, () => {
  // pt-PT and es: `,` is the decimal mark; `.` or a space groups thousands.
  it.each<[string, string, number]>([
    ["pt-PT", "12,50", 1250],
    ["pt-PT", "12,5", 1250],
    ["pt-PT", "12", 1200],
    ["pt-PT", "0", 0],
    ["pt-PT", "0,5", 50],
    ["pt-PT", "1250", 125_000],
    ["pt-PT", "1.250,50", 125_050],
    ["pt-PT", "1 250,50", 125_050],
    ["pt-PT", "1\u202F250,50", 125_050],
    ["pt-PT", "1\u00A0250,50", 125_050],
    ["pt-PT", "1.250", 125_000],
    ["pt-PT", "12,50 €", 1250],
    ["pt-PT", "10000000", 1_000_000_000],
    ["es", "1.250,50", 125_050],
    ["en", "12.50", 1250],
    ["en", "1,250.50", 125_050],
    ["en", "1 250.50", 125_050],
    ["en", "€12.50", 1250],
  ])("reads %s %j as %i cents", (locale, text, cents) => {
    expect(parseEuros(text, locale)).toBe(cents);
  });

  it.each<[string, string]>([
    // More than two decimals after the locale's decimal mark is a typo, never a thousands mark.
    ["pt-PT", "0,125"],
    ["pt-PT", "12,555"],
    ["pt-PT", "12,345"],
    ["pt-PT", "1,250"],
    // In pt-PT `.` only groups thousands, so "12.50" is a malformed group.
    ["pt-PT", "12.50"],
    ["pt-PT", "01.250"],
    ["pt-PT", "0.250"],
    ["pt-PT", "1.25.000"],
    ["pt-PT", "1,250.00"],
    ["pt-PT", "12,"],
    ["pt-PT", ",50"],
    ["pt-PT", "10000000,01"],
    ["es", "12,555"],
    ["en", "12.555"],
    ["en", "12,50"],
    ["en", "1.250,00"],
    ["pt-PT", ""],
    ["pt-PT", "  "],
    ["pt-PT", "abc"],
    ["pt-PT", "-5"],
    ["pt-PT", "1e3"],
  ])("refuses %s %j", (locale, text) => {
    expect(parseEuros(text, locale)).toBeUndefined();
  });

  it("follows the active locale when none is given", () => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");

    expect([parseEuros("12,50"), parseEuros("12.50")]).toStrictEqual([1250, undefined]);

    localStorage.clear();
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
