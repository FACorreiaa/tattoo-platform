import { describe, expect, it } from "vite-plus/test";

import type { StepId } from "./steps.ts";
import { reachable, screenAfter, screenBefore, screenOf, SCREENS, STEPS } from "./steps.ts";

describe("the order of the intake's screens", () => {
  it("goes forward and back through every step and the summary", () => {
    expect(SCREENS.map((screen) => screenAfter(screen))).toStrictEqual([...SCREENS.slice(1), "summary"]);
    expect(SCREENS.map((screen) => screenBefore(screen))).toStrictEqual([undefined, ...STEPS]);
  });

  it("reads the screen from the address, and starts at the first step for anything else", () => {
    expect(screenOf("size")).toBe("size");
    expect(screenOf("summary")).toBe("summary");
    expect(screenOf("")).toBe(STEPS[0]);
    expect(screenOf("nowhere")).toBe(STEPS[0]);
  });

  it.each<[string, StepId[], string]>([
    ["nothing answered", [], "idea"],
    ["the first two answered", ["idea", "placement"], "size"],
    ["a gap in the middle", ["idea", "size", "contact"], "placement"],
    ["everything answered", [...STEPS], "summary"],
  ])("opens the summary only after every step: %s", (_name, done, screen) => {
    expect(reachable("summary", (step) => done.includes(step))).toBe(screen);
  });

  it("lets a visitor go back to a step with everything answered", () => {
    expect(reachable("idea", () => true)).toBe("idea");
  });
});
