import { describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import type { RulesDraft } from "./rulesForm.ts";
import { checkRules, draftOf, parseCents } from "./rulesForm.ts";
import type { IntakeRules } from "./rulesQueries.ts";

const RULES: IntakeRules = {
  excludedStyleIds: ["s1"],
  excludedZones: ["fingers"],
  acceptsCoverUps: true,
  minSessionCents: 6000,
  replyDays: 2,
  budgetOptionsCents: [8000, 15_050],
  privacyText: "Um\n<b>dois</b>",
};

function draft(patch: Partial<RulesDraft> = {}): RulesDraft {
  return { ...draftOf(RULES), ...patch };
}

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

describe(draftOf, () => {
  it("shows the rules as they would be typed", () => {
    expect(draftOf(RULES)).toMatchObject({
      minimum: "60",
      replyDays: "2",
      budgets: ["80", "150,50", "", ""],
      privacyText: "Um\n<b>dois</b>",
    });
  });

  it("leaves blank what is not set", () => {
    expect(
      draftOf({
        excludedStyleIds: [],
        excludedZones: [],
        acceptsCoverUps: false,
        minSessionCents: 0,
        budgetOptionsCents: [],
      }),
    ).toMatchObject({ minimum: "", replyDays: "", budgets: ["", "", "", ""], privacyText: "" });
  });
});

describe(checkRules, () => {
  it("sends back every rule it was given", () => {
    expect(checkRules(draft())).toStrictEqual({ errors: {}, input: RULES });
  });

  it("sends what is blank as none", () => {
    const { input } = checkRules(
      draft({ minimum: " ", replyDays: "", budgets: ["", " ", "", ""], privacyText: " \n\u200B" }),
    );

    expect(input).toStrictEqual({
      excludedStyleIds: ["s1"],
      excludedZones: ["fingers"],
      acceptsCoverUps: true,
      minSessionCents: 0,
      budgetOptionsCents: [],
    });
  });

  it("skips a blank amount between two others", () => {
    expect(checkRules(draft({ budgets: ["80", "", "150", ""] })).input?.budgetOptionsCents).toStrictEqual([
      8000, 15_000,
    ]);
  });

  it.each(["10000,01", "abc", "-1"])("refuses %j as a minimum", (minimum) => {
    const { errors, input } = checkRules(draft({ minimum }));

    expect(errors.minimum).toBeDefined();
    expect(input).toBeUndefined();
  });

  it.each(["0", "31", "2,5", "x"])("refuses %j reply days", (replyDays) => {
    expect(checkRules(draft({ replyDays })).errors).toStrictEqual({ replyDays: m.rules_error_reply_days() });
  });

  it.each<[string, readonly string[], { index: number; message: () => string }]>([
    [
      "an amount it cannot read",
      ["80", "1.250", "", ""],
      { index: 1, message: (): string => m.rules_error_minimum({ max: "100\u00A0000\u00A0€" }) },
    ],
    [
      "one under the minimum",
      ["59,99", "150", "", ""],
      { index: 0, message: (): string => m.rules_error_budget_low({ amount: "60\u00A0€" }) },
    ],
    ["one that does not rise", ["80", "", "80", ""], { index: 2, message: (): string => m.rules_error_budget_order() }],
    [
      "one amount alone, on the field to fill",
      ["80", "", "", ""],
      { index: 1, message: (): string => m.rules_error_budget_two() },
    ],
    [
      "one amount alone in the last field",
      ["", "", "", "80"],
      { index: 0, message: (): string => m.rules_error_budget_two() },
    ],
  ])("refuses %s", (_what, budgets, { index, message }) => {
    const { errors } = checkRules(draft({ budgets }));

    expect(errors).toStrictEqual({ budget: { index, message: message() } });
  });

  it("refuses an amount of nothing when there is no minimum", () => {
    expect(checkRules(draft({ minimum: "", budgets: ["0", "80", "", ""] })).errors).toStrictEqual({
      budget: { index: 0, message: m.rules_error_budget_zero() },
    });
  });

  it("counts the privacy text in characters, as the API does", () => {
    const longest = draft({ privacyText: `  ${"😀".repeat(5000)}\n` });
    const tooLong = draft({ privacyText: "a".repeat(5001) });

    expect(checkRules(longest).errors).toStrictEqual({});
    expect(checkRules(tooLong).errors).toStrictEqual({ privacyText: m.rules_error_privacy() });
  });
});
