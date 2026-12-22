/** The steps with questions, in order. Another one, in front or between, is an entry here and its screen. */
const STEPS = ["idea", "placement", "size", "contact"] as const;

type StepId = (typeof STEPS)[number];
/** What the page can show: a step, or the summary after the last one. */
type ScreenId = StepId | "summary";

const SCREENS: readonly ScreenId[] = [...STEPS, "summary"];

/** The screen an address names in its hash; the first step for anything else. */
function screenOf(hash: string): ScreenId {
  return SCREENS.find((screen) => screen === hash) ?? STEPS[0];
}

/** The screen after `screen`; the summary is the last. */
function screenAfter(screen: ScreenId): ScreenId {
  return SCREENS[SCREENS.indexOf(screen) + 1] ?? "summary";
}

/** The screen before `screen`, or undefined on the first step. */
function screenBefore(screen: ScreenId): ScreenId | undefined {
  return SCREENS[SCREENS.indexOf(screen) - 1];
}

/** `wanted`, or the first step before it that is not done: no step is skipped by its address. */
function reachable(wanted: ScreenId, isDone: (step: StepId) => boolean): ScreenId {
  return STEPS.slice(0, SCREENS.indexOf(wanted)).find((step) => !isDone(step)) ?? wanted;
}

export type { ScreenId, StepId };
export { reachable, screenAfter, screenBefore, screenOf, SCREENS, STEPS };
