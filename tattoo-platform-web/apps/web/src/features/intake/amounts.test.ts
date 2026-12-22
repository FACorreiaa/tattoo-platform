import { describe, expect, it } from "vite-plus/test";

import { budgetSteps, parseCm, parseEuros } from "./amounts.ts";

describe(parseCm, () => {
  it.each([
    ["1", 1],
    ["12,5", 12.5],
    ["12.5", 12.5],
    [" 8 ", 8],
    ["200", 200],
    ["200,0", 200],
  ])("takes %j", (text, cm) => {
    expect(parseCm(text)).toBe(cm);
  });

  it.each(["", "0,9", "200,1", "12,55", "-3", "1e2", "12 cm", "dez"])("refuses %j", (text) => {
    expect(parseCm(text)).toBeUndefined();
  });
});

describe(parseEuros, () => {
  it.each([
    ["250", 25_000],
    ["1.500", 150_000],
    ["1 500", 150_000],
    ["1,500", 150_000],
    [" 250 € ", 25_000],
  ])("takes %j", (text, cents) => {
    expect(parseEuros(text)).toBe(cents);
  });

  it.each(["", "0", "-5", "12,5", "250,50", "muito", "99999999"])("refuses %j", (text) => {
    expect(parseEuros(text)).toBeUndefined();
  });
});

describe(budgetSteps, () => {
  it("starts at the studio's minimum", () => {
    expect(budgetSteps(6000)).toStrictEqual([6000, 12_000, 24_000]);
  });

  it("is 100, 200 and 400 euros without a minimum", () => {
    expect(budgetSteps(0)).toStrictEqual([10_000, 20_000, 40_000]);
  });
});
