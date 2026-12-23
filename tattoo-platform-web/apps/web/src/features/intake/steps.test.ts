import { describe, expect, it } from "vite-plus/test";

import type { StepId } from "./steps.ts";
import { reachable, screenAfter, screenBefore, screenOf, stepsFor } from "./steps.ts";

const STEPS = stepsFor(true);
const WITHOUT_STYLE = stepsFor(false);

describe("the order of the intake's screens", () => {
  it("starts with the style, unless the studio offers none", () => {
    expect(STEPS).toStrictEqual(["style", "idea", "placement", "size", "contact"]);
    expect(WITHOUT_STYLE).toStrictEqual(["idea", "placement", "size", "contact"]);
  });

  it.each([
    ["with styles", STEPS],
    ["without", WITHOUT_STYLE],
  ])("goes forward and back through every step and the summary, %s", (_name, steps) => {
    const screens = [...steps, "summary"] as const;

    expect(screens.map((screen) => screenAfter(steps, screen))).toStrictEqual([...screens.slice(1), "summary"]);
    expect(screens.map((screen) => screenBefore(steps, screen))).toStrictEqual([undefined, ...steps]);
  });

  it("reads the screen from the address, and starts at the first step for anything else", () => {
    expect(screenOf(STEPS, "size")).toBe("size");
    expect(screenOf(STEPS, "summary")).toBe("summary");
    expect(screenOf(STEPS, "")).toBe("style");
    expect(screenOf(WITHOUT_STYLE, "")).toBe("idea");
    expect(screenOf(WITHOUT_STYLE, "style")).toBe("idea");
  });

  it.each<[string, StepId[], string]>([
    ["nothing answered", [], "idea"],
    ["the first two answered", ["idea", "placement"], "size"],
    ["a gap in the middle", ["idea", "size", "contact"], "placement"],
    ["everything answered", [...WITHOUT_STYLE], "summary"],
  ])("opens the summary only after every step: %s", (_name, done, screen) => {
    expect(reachable(WITHOUT_STYLE, "summary", (step) => done.includes(step))).toBe(screen);
  });

  it("lets a visitor go back to a step with everything answered", () => {
    expect(reachable(STEPS, "idea", () => true)).toBe("idea");
  });
});
