import { describe, expect, it } from "vite-plus/test";

import { parseCents } from "./typedEuros.ts";

describe(parseCents, () => {
  it.each([
    ["80", 8000],
    ["80,50", 8050],
    ["80.50", 8050],
    [" 80 ", 8000],
    ["0", 0],
    ["0,05", 5],
    // Each is off by one cent, or worse, when a float does the sum.
    ["1,15", 115],
    ["4.35", 435],
    ["1136,10", 113_610],
    ["100000", 10_000_000],
  ])("reads %j", (text, cents) => {
    expect(parseCents(text)).toBe(cents);
  });

  it.each([
    "",
    "80,5",
    "80,555",
    "1.250",
    "1 250",
    "1.250,50",
    "€80",
    "80 €",
    "-80",
    "+80",
    "8e1",
    "080",
    ",50",
    "80,",
    "abc",
    "٨٠",
  ])("refuses %j", (text) => {
    expect(parseCents(text)).toBeUndefined();
  });
});
