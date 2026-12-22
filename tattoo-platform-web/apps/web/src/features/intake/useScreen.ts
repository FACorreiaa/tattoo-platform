import { useCallback, useEffect } from "react";

import type { ScreenId, StepId } from "./steps.ts";
import { reachable, screenAfter, screenBefore } from "./steps.ts";
import type { FormPlace } from "./useFormPlace.ts";

interface ScreenNavigation {
  /** The form's steps, in order. */
  steps: readonly StepId[];
  screen: ScreenId;
  /** Where "Voltar" goes: the step before, or the summary a step was opened from. Undefined on the first step. */
  before: ScreenId | undefined;
  /** On from a finished step: to the next, or back to the summary when it was opened from there. */
  advance: () => void;
  /** "Voltar", which is the browser's back. */
  back: () => void;
  /** Opens a step from the summary. */
  edit: (step: StepId) => void;
}

/**
 * Which screen shows, kept in the address's hash: a reload stays on its step, and the browser's back goes
 * to the step before. An address ahead of a step that is not `isDone` shows that step, and then names it.
 * Once the intake `isSent` there are no steps to go to: its entries lead back to the form's first one.
 */
function useScreen(place: FormPlace, isDone: (step: StepId) => boolean, isSent: boolean): ScreenNavigation {
  const { steps, named, mark, trail, open, backTo, rename, rewind } = place;
  const screen = reachable(steps, named, isDone);
  const before = mark === "editing" ? "summary" : screenBefore(steps, screen);
  useEffect(() => {
    if (!isSent && screen !== named) {
      rename(screen);
    }
  }, [isSent, named, rename, screen]);
  useEffect(() => {
    if (isSent && trail.length > 0) {
      rewind();
    }
  }, [isSent, rewind, trail]);
  const advance = useCallback(() => {
    if (mark === "editing") {
      backTo("summary");
    } else {
      open(screenAfter(steps, screen));
    }
  }, [backTo, mark, open, screen, steps]);
  const back = useCallback(() => {
    if (before !== undefined) {
      backTo(before);
    }
  }, [backTo, before]);
  const edit = useCallback(
    (step: StepId) => {
      open(step, "editing");
    },
    [open],
  );
  return { steps, screen, before, advance, back, edit };
}

export type { ScreenNavigation };
export { useScreen };
