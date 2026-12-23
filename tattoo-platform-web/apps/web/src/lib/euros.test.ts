import { describe, expect, it } from "vite-plus/test";

import { budgetSteps } from "./euros.ts";

describe(budgetSteps, () => {
  it("starts at the studio's minimum", () => {
    expect(budgetSteps(6000, [])).toStrictEqual([6000, 12_000, 24_000]);
  });

  it("is 100, 200 and 400 euros without a minimum", () => {
    expect(budgetSteps(0, [])).toStrictEqual([10_000, 20_000, 40_000]);
  });

  it("is the studio's own amounts when it set them, whatever its minimum", () => {
    expect(budgetSteps(6000, [8000, 15_000])).toStrictEqual([8000, 15_000]);
    expect(budgetSteps(0, [8000, 15_000])).toStrictEqual([8000, 15_000]);
  });
});
