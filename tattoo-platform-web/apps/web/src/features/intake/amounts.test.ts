import { describe, expect, it } from "vite-plus/test";

import { chosenCents, parseCm, parseEuros } from "./amounts.ts";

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

describe(chosenCents, () => {
  it.each([
    ["8000", 8000],
    ["10000000", 10_000_000],
  ])("reads the chip %j", (budget, cents) => {
    expect(chosenCents(budget)).toBe(cents);
  });

  it.each(["", "more", "unsure", "0", "-1", "080", "80.5", "1e3", "999999999"])("finds no amount in %j", (budget) => {
    expect(chosenCents(budget)).toBeUndefined();
  });
});
