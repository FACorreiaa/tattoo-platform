type StepId = "style" | "idea" | "placement" | "size" | "contact";
/** What the page can show: a step, or the summary after the last one. */
type ScreenId = StepId | "summary";

/** The steps with questions, in order. Another one, in front or between, is an entry here and its screen. */
const STEPS: readonly StepId[] = ["style", "idea", "placement", "size", "contact"];
const WITHOUT_STYLE: readonly StepId[] = STEPS.filter((step) => step !== "style");

/** The steps a studio asks: with no styles to offer there is none to pick. */
function stepsFor(offersStyles: boolean): readonly StepId[] {
  return offersStyles ? STEPS : WITHOUT_STYLE;
}

/** The screen an address names in its hash; the first step for anything else. */
function screenOf(steps: readonly StepId[], hash: string): ScreenId {
  return hash === "summary" ? hash : (steps.find((step) => step === hash) ?? steps[0] ?? "summary");
}

/** The screen after `screen`; the summary is the last. */
function screenAfter(steps: readonly StepId[], screen: ScreenId): ScreenId {
  return screen === "summary" ? screen : (steps[steps.indexOf(screen) + 1] ?? "summary");
}

/** The screen before `screen`, or undefined on the first step. */
function screenBefore(steps: readonly StepId[], screen: ScreenId): ScreenId | undefined {
  return screen === "summary" ? steps.at(-1) : steps[steps.indexOf(screen) - 1];
}

/** `wanted`, or the first step before it that is not done: no step is skipped by its address. */
function reachable(steps: readonly StepId[], wanted: ScreenId, isDone: (step: StepId) => boolean): ScreenId {
  const before = wanted === "summary" ? steps : steps.slice(0, steps.indexOf(wanted));
  return before.find((step) => !isDone(step)) ?? wanted;
}

export type { ScreenId, StepId };
export { reachable, screenAfter, screenBefore, screenOf, stepsFor };
